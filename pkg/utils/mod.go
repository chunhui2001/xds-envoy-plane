package utils

import (
	"fmt"
	"os"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

const TimeStampFormat = "2006-01-02T15:04:05.000Z07:00"

func ToDateTimeUTCString(tm time.Time) string {
	return tm.UTC().Format(TimeStampFormat)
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

func Default[T comparable](s T, val T) T {
	var zero T

	if s == zero {
		return val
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
