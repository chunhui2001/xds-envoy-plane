package tlsutil

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"mime/multipart"
	"strings"
	"sync"
	"time"
)

type CertInfo struct {
	Subject   string    `json:"subject"`
	Issuer    string    `json:"issuer"`
	NotBefore time.Time `json:"not_before"`
	NotAfter  time.Time `json:"not_after"`
	Algorithm string    `json:"algorithm"`
	Serial    string    `json:"serial"`
	SANs      []string  `json:"sans"`
	Role      string    `json:"role"`       // ca / server / client / unknown
	EKU       []string  `json:"eku"`        // 扩展密钥用途: serverAuth / clientAuth ...
	SpiffeIDs []string  `json:"spiffe_ids"` // SAN 中 spiffe:// URI 列表
}

func ParseCertFromPEM(pemData []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(pemData)
	if block == nil {
		return nil, fmt.Errorf("failed to decode PEM")
	}

	return x509.ParseCertificate(block.Bytes)
}

func ParseCertFromMultipart(fh *multipart.FileHeader) (*x509.Certificate, error) {
	f, err := fh.Open()

	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}

	defer f.Close()

	data, err := io.ReadAll(f)

	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	block, _ := pem.Decode(data)

	if block == nil {
		return nil, fmt.Errorf("failed to decode PEM")
	}

	cert, err := x509.ParseCertificate(block.Bytes)

	if err != nil {
		return nil, fmt.Errorf("parse certificate: %w", err)
	}

	return cert, nil
}

func CertCoversAllDomains(cert *x509.Certificate, domains []string) (uncovered []string) {
	for _, domain := range domains {
		domain = strings.TrimSpace(domain)

		if domain == "" {
			continue
		}

		if !certCoversDomain(cert, domain) {
			uncovered = append(uncovered, domain)
		}
	}

	return uncovered
}

func certCoversDomain(cert *x509.Certificate, domain string) bool {
	if err := cert.VerifyHostname(domain); err == nil {
		return true
	}

	return false
}

type DomainCert struct {
	Domain      string   `json:"domain"`
	CrtData     []byte   `json:"crt_data"`
	KeyData     []byte   `json:"key_data"`
	CaData      []byte   `json:"ca_data"`      // mTLS 场景下信任的 CA 证书 PEM(CA 行存自身 PEM, 叶子行存信任根)
	CrtFilename string   `json:"crt_filename"` // 叶子证书(server/client)原始文件名, 便于回显
	KeyFilename string   `json:"key_filename"` // 私钥原始文件名, 便于回显(CA 行为空)
	CaFilename  string   `json:"ca_filename"`  // CA 证书原始文件名, 便于回显(叶子行为空)
	CertInfo    CertInfo `json:"cert_info"`
}

// DomainCertFromPEM 把内联 PEM 转成 DomainCert, 供 JSON API 与表单上传共用后续校验/落库。
func DomainCertFromPEM(domain string, crtPEM, keyPEM []byte) (DomainCert, error) {
	cert, err := ParseCertFromPEM(crtPEM)
	if err != nil {
		return DomainCert{}, fmt.Errorf("证书解析失败: %w", err)
	}

	return DomainCert{
		Domain:   domain,
		CrtData:  crtPEM,
		KeyData:  keyPEM,
		CertInfo: extractCertInfo(cert),
	}, nil
}

// formatSerial matches frontend pem-parser.js: colon-separated uppercase hex
// from the ASN.1 INTEGER content bytes (incl. leading 0x00 when high bit is set).
func formatSerial(serial *big.Int) string {
	if serial == nil {
		return ""
	}

	b := serial.Bytes()

	if len(b) == 0 {
		b = []byte{0}
	} else if b[0]&0x80 != 0 {
		// ASN.1 INTEGER keeps positive values with a leading 0x00 when MSB is set.
		b = append([]byte{0x00}, b...)
	}

	if len(b) > 20 {
		b = b[:20]
	}

	parts := make([]string, len(b))

	for i, v := range b {
		parts[i] = fmt.Sprintf("%02X", v)
	}

	return strings.Join(parts, ":")
}

func extractCertInfo(cert *x509.Certificate) CertInfo {
	sans := buildSANList(cert)
	eku := buildEKUList(cert)
	spiffeIDs := extractSpiffeIDs(cert)
	role := classifyRole(cert)

	return CertInfo{
		Subject:   cert.Subject.String(),
		Issuer:    cert.Issuer.String(),
		NotBefore: cert.NotBefore,
		NotAfter:  cert.NotAfter,
		Algorithm: cert.SignatureAlgorithm.String(),
		Serial:    formatSerial(cert.SerialNumber),
		SANs:      sans,
		Role:      role,
		EKU:       eku,
		SpiffeIDs: spiffeIDs,
	}
}

// buildSANList 把证书 SAN 各类型拼成带前缀的字符串列表, 与前端 pem-parser.js 显示风格对齐。
func buildSANList(cert *x509.Certificate) []string {
	var sans []string

	for _, d := range cert.DNSNames {
		sans = append(sans, "DNS:"+d)
	}

	for _, ip := range cert.IPAddresses {
		sans = append(sans, "IP:"+ip.String())
	}

	for _, e := range cert.EmailAddresses {
		sans = append(sans, "email:"+e)
	}

	for _, u := range cert.URIs {
		sans = append(sans, "URI:"+u.String())
	}

	return sans
}

// buildEKUList 把 ExtKeyUsage 枚举转成可读字符串。
func buildEKUList(cert *x509.Certificate) []string {
	var eku []string

	names := map[x509.ExtKeyUsage]string{
		x509.ExtKeyUsageAny:                        "anyExtendedKeyUsage",
		x509.ExtKeyUsageServerAuth:                 "serverAuth",
		x509.ExtKeyUsageClientAuth:                 "clientAuth",
		x509.ExtKeyUsageCodeSigning:                "codeSigning",
		x509.ExtKeyUsageEmailProtection:            "emailProtection",
		x509.ExtKeyUsageIPSECEndSystem:             "ipsecEndSystem",
		x509.ExtKeyUsageIPSECTunnel:                "ipsecTunnel",
		x509.ExtKeyUsageIPSECUser:                  "ipsecUser",
		x509.ExtKeyUsageTimeStamping:               "timeStamping",
		x509.ExtKeyUsageOCSPSigning:                "OCSPSigning",
		x509.ExtKeyUsageMicrosoftServerGatedCrypto: "msSGC",
		x509.ExtKeyUsageNetscapeServerGatedCrypto:  "nsSGC",
	}

	for _, e := range cert.ExtKeyUsage {
		if n, ok := names[e]; ok {
			eku = append(eku, n)
		} else {
			eku = append(eku, fmt.Sprintf("ExtKeyUsage(%d)", int(e)))
		}
	}

	for _, oid := range cert.UnknownExtKeyUsage {
		eku = append(eku, oid.String())
	}

	return eku
}

// extractSpiffeIDs 从 SAN 的 URI 项里挑出 spiffe:// 开头的。
func extractSpiffeIDs(cert *x509.Certificate) []string {
	var ids []string

	for _, u := range cert.URIs {
		if u != nil && u.Scheme == "spiffe" {
			ids = append(ids, u.String())
		}
	}

	return ids
}

// isSelfSignedCA 依据 issuer==subject 判定自签 CA。
func isSelfSignedCA(cert *x509.Certificate) bool {
	return cert.Subject.String() == cert.Issuer.String()
}

// classifyRole 按自签/ExtKeyUsage 判定证书角色: ca / server / client / unknown。
// EKU 为空时(如 ../tls/Makefile 签的单向 TLS 证书未加 serverAuth)按 SAN 内容兜底:
// 有 spiffe URI → client, 有 DNS SAN → server, 否则 unknown。
func classifyRole(cert *x509.Certificate) string {
	if isSelfSignedCA(cert) {
		return "ca"
	}

	hasServer, hasClient := false, false

	for _, e := range cert.ExtKeyUsage {
		if e == x509.ExtKeyUsageClientAuth {
			hasClient = true
		}

		if e == x509.ExtKeyUsageServerAuth {
			hasServer = true
		}
	}

	if hasClient {
		return "client"
	}

	if hasServer {
		return "server"
	}

	if len(extractSpiffeIDs(cert)) > 0 {
		return "client"
	}

	if len(cert.DNSNames) > 0 {
		return "server"
	}

	return "unknown"
}

func ValidateTLSForDomains(crtFiles, keyFiles []*multipart.FileHeader, domains []string) ([]DomainCert, []string, error) {
	if len(crtFiles) == 0 {
		return nil, nil, nil
	}

	type certEntry struct {
		cert     *x509.Certificate
		data     []byte
		filename string
	}

	var caCerts, serverCerts, clientCerts []certEntry

	for _, fh := range crtFiles {
		cert, data, err := parseCertAndRaw(fh)

		if err != nil {
			return nil, nil, fmt.Errorf("证书文件 %s 解析失败: %w", fh.Filename, err)
		}

		entry := certEntry{cert: cert, data: data, filename: fh.Filename}

		switch classifyRole(cert) {
		case "ca":
			caCerts = append(caCerts, entry)
		case "client":
			clientCerts = append(clientCerts, entry)
		case "server":
			serverCerts = append(serverCerts, entry)
		default:
			// 未知角色按 server 处理(保持向后兼容: 旧的单向 TLS 证书大多未带 serverAuth 也能跑)。
			serverCerts = append(serverCerts, entry)
		}
	}

	type keyEntry struct {
		data     []byte
		filename string
	}

	keyList := make([]keyEntry, 0, len(keyFiles))

	for _, fh := range keyFiles {
		data, err := readFileHeader(fh)

		if err != nil {
			return nil, nil, fmt.Errorf("私钥文件 %s 读取失败: %w", fh.Filename, err)
		}

		keyList = append(keyList, keyEntry{data: data, filename: fh.Filename})
	}

	// 收集所有 CA 证书 PEM, 合并到 CaData 字段(多 CA 用换行分隔)。
	var caData []byte

	for _, ca := range caCerts {
		if len(caData) > 0 {
			caData = append(caData, '\n')
		}

		caData = append(caData, ca.data...)
	}

	var result []DomainCert

	// 按文件名前缀(去扩展名)匹配私钥到证书, 与前端 matchAndStore 的 baseName 逻辑一致。
	used := make([]bool, len(keyList))

	takeKey := func(certFilename string) ([]byte, string) {
		base := fileBaseName(certFilename)

		for i, k := range keyList {
			if !used[i] && fileBaseName(k.filename) == base {
				used[i] = true

				return k.data, k.filename
			}
		}

		return nil, ""
	}

	// server 证书走域名校验(与单向 TLS 一致)。
	var uncovered []string

	for _, domain := range domains {
		domain = strings.TrimSpace(domain)

		if domain == "" {
			continue
		}

		matched := false

		for _, entry := range serverCerts {
			if entry.cert.VerifyHostname(domain) == nil {
				keyData, keyFilename := takeKey(entry.filename)

				result = append(result, DomainCert{
					Domain:      domain,
					CrtData:     entry.data,
					KeyData:     keyData,
					CaData:      caData,
					CrtFilename: entry.filename,
					KeyFilename: keyFilename,
					CertInfo:    extractCertInfo(entry.cert),
				})

				matched = true
				break
			}
		}

		if !matched {
			uncovered = append(uncovered, domain)
		}
	}

	// 注意: 即使 uncovered 非空也不提前 return, 否则会跳过下方 client/CA 证书的收集。
	// uncovered 由调用方(controller) 用 DB 已存证书兜底校验。

	// client 证书不参与域名校验, 按 SPIFFE 身份保存。
	for _, entry := range clientCerts {
		info := extractCertInfo(entry.cert)
		domain := clientDomain(entry.cert, info)

		keyData, keyFilename := takeKey(entry.filename)

		result = append(result, DomainCert{
			Domain:      domain,
			CrtData:     entry.data,
			KeyData:     keyData,
			CaData:      caData,
			CrtFilename: entry.filename,
			KeyFilename: keyFilename,
			CertInfo:    info,
		})
	}

	// CA 证书单独成行保存(无私钥)。CA 的 PEM 内容存 CaData、文件名存 CaFilename,
	// CrtData/CrtFilename/KeyData/KeyFilename 全部留空, 与叶子证书字段完全分离。
	// CA 无域名, f_domain_name 存其 subject CN(如 "snnmo.com CA"), 作为稳定标识且不与真实域名冲突。
	// 自签 CA 证书自身无法区分是 mTLS 信任根还是单向 TLS 签发 CA,
	// 用同批是否含 client 证书作为场景信号: 有 client → mtls-ca, 否则 ca。
	caRole := "ca"
	if len(clientCerts) > 0 {
		caRole = "mtls-ca"
	}

	for _, entry := range caCerts {
		info := extractCertInfo(entry.cert)
		info.Role = caRole
		domain := certSubjectCN(entry.cert)

		result = append(result, DomainCert{
			Domain:      domain,
			CrtData:     nil,
			KeyData:     nil,
			CaData:      entry.data,
			CrtFilename: "",
			KeyFilename: "",
			CaFilename:  entry.filename,
			CertInfo:    info,
		})
	}

	return result, uncovered, nil
}

// clientDomain 取 client 证书的稳定标识: 优先 spiffe id, 否则用 subject CN。
func clientDomain(cert *x509.Certificate, info CertInfo) string {
	if len(info.SpiffeIDs) > 0 {
		return info.SpiffeIDs[0]
	}

	return certSubjectCN(cert)
}

// certSubjectCN 从证书 DN 里取 CN。
func certSubjectCN(cert *x509.Certificate) string {
	return cert.Subject.CommonName
}

// fileBaseName 取文件名(去目录)并去掉最后一个扩展名, 用于证书-私钥按名配对。
// blog.snnmo.com.crt -> blog.snnmo.com ; ca.crt -> ca
func fileBaseName(filename string) string {
	base := filename
	if i := strings.LastIndexAny(base, "/\\"); i >= 0 {
		base = base[i+1:]
	}

	if i := strings.LastIndex(base, "."); i > 0 {
		base = base[:i]
	}

	return base
}

func parseCertAndRaw(fh *multipart.FileHeader) (*x509.Certificate, []byte, error) {
	data, err := readFileHeader(fh)

	if err != nil {

		return nil, nil, err
	}

	block, _ := pem.Decode(data)

	if block == nil {

		return nil, nil, fmt.Errorf("failed to decode PEM")
	}

	cert, err := x509.ParseCertificate(block.Bytes)

	if err != nil {

		return nil, nil, fmt.Errorf("parse certificate: %w", err)
	}

	return cert, data, nil
}

func readFileHeader(fh *multipart.FileHeader) ([]byte, error) {
	f, err := fh.Open()

	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}

	defer f.Close()

	return io.ReadAll(f)
}

var (
	selfSignedOnce sync.Once
	selfSignedCert []byte
	selfSignedKey  []byte
	selfSignedErr  error
)

// GenerateSelfSignedCert 生成一张 CN=unknown 的临时自签证书(进程内缓存),
// 用于 SNI 未匹配任何域名时的兜底 TLS handshake, 完成 handshake 后由 HCM 返回 421。
func GenerateSelfSignedCert() (certPEM, keyPEM []byte, err error) {
	selfSignedOnce.Do(func() {
		key, derr := rsa.GenerateKey(rand.Reader, 2048)
		if derr != nil {
			selfSignedErr = fmt.Errorf("generate rsa key: %w", derr)
			return
		}

		serial, derr := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
		if derr != nil {
			selfSignedErr = fmt.Errorf("generate serial: %w", derr)
			return
		}

		tmpl := &x509.Certificate{
			SerialNumber: serial,
			Subject: pkix.Name{
				CommonName:   "unknown",
				Organization: []string{"xds-envoy-plane"},
			},
			NotBefore:             time.Now().Add(-time.Hour),
			NotAfter:              time.Now().AddDate(10, 0, 0),
			KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
			ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			BasicConstraintsValid: true,
			IsCA:                  true,
			DNSNames:              []string{"unknown"},
		}

		der, derr := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
		if derr != nil {
			selfSignedErr = fmt.Errorf("create certificate: %w", derr)
			return
		}

		selfSignedCert = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
		selfSignedKey = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	})

	return selfSignedCert, selfSignedKey, selfSignedErr
}
