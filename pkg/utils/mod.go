package utils

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/dustin/go-humanize"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

const TimeStampFormat = "2006-01-02T15:04:05.000Z07:00"

func Now() int64 {
	return time.Now().UTC().UnixMilli()
}

func ToDateTimeUTCString(tm time.Time) string {
	return tm.UTC().Format(TimeStampFormat)
}

func HumanBytes(c uint64) string {
	return strings.Join(strings.Fields(humanize.Bytes(c)), "")
}

func MustAny(m proto.Message) *anypb.Any {
	a, err := anypb.New(m)

	if err != nil {
		panic(err)
	}

	return a
}

func OfMap(kv ...string) map[string]string {
	if kv == nil {
		return make(map[string]string)
	}

	if len(kv)%2 != 0 {
		panic(fmt.Sprintf("Invalid map size: currentSize=%d", len(kv)))
	}

	m := make(map[string]string)

	for i := 0; i < len(kv); i++ {
		k := kv[i]
		m[k] = kv[i+1]

		i++
	}

	return m
}

func MapKeys[K comparable, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))

	for k := range m {
		keys = append(keys, k)
	}

	return keys
}

func Default[T comparable](s T, _default T) T {
	var zero T

	if s == zero {
		return _default
	}

	return s
}

func RootDir() string {
	var appRoot = os.Getenv("WORK_ROOT")

	if appRoot != "" {
		return appRoot
	}

	dir, _ := os.Getwd()

	return dir
}

func TmpDir(name string) string {
	dir, _ := os.MkdirTemp("", name)

	return dir
}

// EnvoyLogFile is a path Envoy itself will open. Always /tmp on the Envoy
// process (not the control plane's os.TempDir / MkdirTemp).
func EnvoyLogFile(name string) string {
	return "/tmp/" + name
}

func EnsureDir(filePath string) error {
	dir := filepath.Dir(filePath)

	return os.MkdirAll(dir, 0755)
}

// 整数或浮点数
// 不支持：
// 123.
// .45
// abc
func IsNumber(s string) bool {
	re := regexp.MustCompile(`^-?\d+(\.\d+)?$`)

	return re.MatchString(s)
}

func ToJsonString(v any) string {
	if v == nil {
		return ""
	}

	if reflect.TypeOf(v).String() == "string" {
		return v.(string)
	}

	b, err := json.Marshal(v)

	if err != nil {
		panic(err)
	}

	return string(b)
}

// | ----------------------- | ---- |
// | `SampleByKey(id, 10)`   | 10%  |
// | `SampleByKey(id, 20)`   | 5%   |
// | `SampleByKey(id, 50)`   | 2%   |
// | `SampleByKey(id, 100)`  | 1%   |
// | `SampleByKey(id, 1000)` | 0.1% |
func SampleLogByKey(key string, rate int) bool {
	h := fnv.New32a()
	h.Write([]byte(key))

	return h.Sum32()%uint32(rate) == 0
}

// 100 > 1%
func SampleLog(rate int) bool {
	if rand.Intn(rate) == 0 {
		return true
	}

	return false
}

func IsGzip(body []byte) bool {
	return len(body) > 2 && body[0] == 0x1f && body[1] == 0x8b
}

func GzipUnZip(body []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(body))

	if err != nil {
		return nil, err
	}

	defer r.Close()

	return io.ReadAll(r)
}

func GZipCompress(data []byte) ([]byte, error) {
	var buf bytes.Buffer

	w := gzip.NewWriter(&buf)

	_, err := w.Write(data)
	if err != nil {
		return nil, err
	}

	w.Close()

	return buf.Bytes(), nil
}

func GenerateETag(path, lastModified string) string {
	h := sha1.New()
	h.Write([]byte(path + lastModified))

	return `W/"` + hex.EncodeToString(h.Sum(nil)) + `"`
}

func NormalizeSpace(s string) string {
	// 1. 去掉所有换行符
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ") // Windows 换行

	// 2. 将一个或多个空格替换为单个空格
	re := regexp.MustCompile(`\s+`)
	s = re.ReplaceAllString(s, " ")

	// 3. 去掉首尾空格
	return strings.TrimSpace(s)
}
func Join(elem ...string) string {
	return filepath.Join(elem...)
}

func Delayed(v string, d time.Duration) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		select {
		case <-time.After(d):
			return v, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}
