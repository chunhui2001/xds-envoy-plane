package resource

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"

	discovery "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
)

func NewResource(name string, version string, src proto.Message) *discovery.Resource {
	any, _ := anypb.New(src)

	return &discovery.Resource{
		Name:     name,
		Version:  "1",
		Resource: any,
	}
}
