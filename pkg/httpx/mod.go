package httpx

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"time"
)

var defaultHttpClient = &http.Client{
	Transport: defaultTransport(),
	Timeout:   35 * time.Second,
	// CheckRedirect: func(req *http.Request, via []*http.Request) error {
	// 	return http.ErrUseLastResponse
	// },
}

func defaultTransport() http.RoundTripper {
	return &http.Transport{
		Dial: (&net.Dialer{
			Timeout: time.Duration(35) * time.Second,
		}).Dial,
		TLSHandshakeTimeout: time.Duration(35) * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
		MaxIdleConns:        100,
		IdleConnTimeout:     time.Duration(150) * time.Second,
		MaxIdleConnsPerHost: 100,
		MaxConnsPerHost:     100,
		DisableCompression:  true,
		DisableKeepAlives:   false, // 默认选项
	}
}

func HttpGet(reqUrl string) ([]byte, error) {
	myHttpClient := &http.Client{
		Transport: defaultTransport(),
		Timeout:   time.Duration(35) * time.Second,
		// CheckRedirect: func(req *http.Request, via []*http.Request) error {
		// 	return http.ErrUseLastResponse
		// },
	}

	var req *http.Request

	req, _ = http.NewRequest("GET", reqUrl, nil)

	resp, err := myHttpClient.Do(req)

	if err != nil {
		log.Printf("HTTP GET error: %v", err)

		return nil, err
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)

	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode > 300 {
		log.Printf("HTTP %d: %s", resp.StatusCode, string(body))

		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

func HttpDo(ctx context.Context, method string, reqURL string, data []byte) (int, []byte, error) {

	var req *http.Request

	req, err := http.NewRequestWithContext(ctx, method, reqURL, bytes.NewReader(data))

	if err != nil {
		return 0, nil, err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := defaultHttpClient.Do(req)

	if err != nil {
		log.Printf("HTTP POST error: %v", err)

		return 0, nil, err
	}

	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, nil, fmt.Errorf(
			"http post %s failed: status=%d body=%s",
			reqURL,
			resp.StatusCode,
			string(respBody),
		)
	}

	return resp.StatusCode, respBody, err
}
