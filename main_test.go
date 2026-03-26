package main

import (
	"context"
	// "log"
	"net/http"
	"testing"

	"github.com/alecthomas/assert/v2"
	// "github.com/stretchr/testify/require"
	// "google.golang.org/grpc"
	// "google.golang.org/grpc/credentials/insecure"

	// pb "github.com/chunhui2001/zero4go/rpc/gen"

	"xds-envoy/pkg/httpx"
)

// // grpcurl -plaintext localhost:10011 list
// // grpcurl -plaintext -d '{"name":"keesh 阿斯顿发的啥饭"}' localhost:10004 rpc.Greeter/SayHello
// // go test -v -run TestEnvoyProxy_10012_Grpc ./
// func TestEnvoyProxy_10012_Grpc(t *testing.T) {
// 	conn, err := grpc.NewClient("localhost:19181",
// 		grpc.WithTransportCredentials(insecure.NewCredentials()),
// 	)

// 	require.NoError(t, err)

// 	defer conn.Close()

// 	client := pb.NewGreeterClient(conn)
// 	resp, err := client.SayHello(context.Background(), &pb.HelloRequest{Name: "keesh2"})
// 	require.NoError(t, err)

// 	log.Printf("TestEnvoyProxy_10012_Grpc: message=%s", resp.Message)

// 	require.Equal(t, "keesh2", resp.Message)
// }

// go test -v -run TestEnvoyProxy_8000_AddZero4Go ./
func TestEnvoyProxy_8000_AddZero4Go(t *testing.T) {
	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-cluster/tenant-0",
		[]byte(`{
		    "cluster_name": "zero4go_cluster",
		    "service_name": "zero4go_service",
		    "discover_type": "EDS",
		    "protocol": "HTTP",
			"health_check_uri":"/info",
			"health_check_enable":true
		}`),
	); err != nil {
		t.Fatalf("request 8000_AddZero4Go-add-cluster failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-endpoint/tenant-0/zero4go_cluster",
		[]byte(`{
		    "socket_address": "127.0.0.1",
		    "port_value": 8111,
		    "load_balancing_weight": 100
		}`),
	); err != nil {
		t.Fatalf("request 8000_AddZero4Go-add-endpoint failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-route/tenant-0",
		[]byte(`{
		  "route_name": "zero4go_route",
		  "route_configs": [
		    {
		      "cluster_name": "zero4go_cluster",
		      "match_prefix": "/",
		      "rewrite_to": ""
		    }
		  ]
		}
		`),
	); err != nil {
		t.Fatalf("request 8000_AddZero4Go-add-route failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-listener/tenant-0",
		[]byte(`{
		    "listener_name": "zero4go_listener",
		    "listener_port": 19924,
		    "route_name": "zero4go_route"
		}`),
	); err != nil {
		t.Fatalf("request 8000_AddZero4Go-add-listener failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"GET",
		"http://localhost:8000/push-changed/tenant-0",
		nil,
	); err != nil {
		t.Fatalf("request 8000_AddZero4Go-push-changed failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}
}

// go test -v -run TestEnvoyProxy_8000_AddZero4Rs ./
func TestEnvoyProxy_8000_AddZero4Rs(t *testing.T) {
	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-cluster/tenant-0",
		[]byte(`{
		    "cluster_name": "zero4rs_cluster",
		    "service_name": "zero4rs_service",
		    "discover_type": "EDS",
		    "protocol": "HTTP",
			"health_check_uri":"/info",
			"health_check_enable":true
		}`),
	); err != nil {
		t.Fatalf("request 8000_AddZero4Rs-add-cluster failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-endpoint/tenant-0/zero4rs_cluster",
		[]byte(`{
		    "socket_address": "127.0.0.1",
		    "port_value": 9200,
		    "load_balancing_weight": 100
		}`),
	); err != nil {
		t.Fatalf("request 8000_AddZero4Rs-add-endpoint failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-route/tenant-0",
		[]byte(`{
		  "route_name": "zero4rs_route",
		  "route_configs": [
		    {
		      "cluster_name": "zero4rs_cluster",
		      "match_prefix": "/",
		      "rewrite_to": ""
		    }
		  ]
		}
		`),
	); err != nil {
		t.Fatalf("request 8000_AddZero4Rs-add-route failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-listener/tenant-0",
		[]byte(`{
		    "listener_name": "zero4rs_listener",
		    "listener_port": 19925,
		    "route_name": "zero4rs_route"
		}`),
	); err != nil {
		t.Fatalf("request 8000_AddZero4Rs-add-listener failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"GET",
		"http://localhost:8000/push-changed/tenant-0",
		nil,
	); err != nil {
		t.Fatalf("request 8000_AddZero4Rs-push-changed failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}
}

// go test -v -run TestEnvoyProxy_19873_AddInfuraService ./
func TestEnvoyProxy_19873_AddInfuraService(t *testing.T) {
	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-cluster/tenant-0",
		[]byte(`{
		    "cluster_name": "infura_mainnet_cluster",
      		"service_name": "infura_service",
		    "discover_type": "EDS",
		    "protocol": "HTTP",
			"health_check_uri":"/info",
			"health_check_enable":true
		}`),
	); err != nil {
		t.Fatalf("request TestEnvoyProxy_19873_AddInfuraProxy-add-cluster failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-endpoint/tenant-0/infura_mainnet_cluster",
		[]byte(`{
		    "socket_address": "127.0.0.1",
		    "port_value": 19873,
		    "load_balancing_weight": 100
		}`),
	); err != nil {
		t.Fatalf("request TestEnvoyProxy_19873_AddInfuraProxy-add-endpoint failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-cluster/tenant-0",
		[]byte(`{
  "cluster_name": "solana_mainnet_cluster",
  "service_name": "infura_service",
  "protocol": "HTTPs",
  "discover_type": "DNS",
  "host_write_literal": "api.mainnet-beta.solana.com",
  "ip_configs": [
    {
      "ip_address": "api.mainnet-beta.solana.com",
      "port_value": 443,
      "weight": 100
    }
  ],
  "health_check_uri": "/info",
  "health_check_enable": false
}
`),
	); err != nil {
		t.Fatalf("request TestEnvoyProxy_19873_AddInfuraProxy-add-cluster failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-route/tenant-0",
		[]byte(`{
		  "route_name": "infura_route",
		  "route_configs": [
		    {
		      "cluster_name": "infura_mainnet_cluster",
		      "match_prefix": "/eth-mainnet-full",
        	  "rewrite_to": "/"
		    },
		    {
		      "cluster_name": "solana_mainnet_cluster",
		      "match_prefix": "/solana-mainnet-full",
        	  "rewrite_to": "/"
		    }
		  ]
		}
		`),
	); err != nil {
		t.Fatalf("request TestEnvoyProxy_19873_AddInfuraProxy-add-route failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-listener/tenant-0",
		[]byte(`{
		    "listener_name": "listener_infura",
		    "listener_port": 19936,
		    "route_name": "infura_route"
		}`),
	); err != nil {
		t.Fatalf("request TestEnvoyProxy_19873_AddInfuraProxy-add-listener failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"GET",
		"http://localhost:8000/push-changed/tenant-0",
		nil,
	); err != nil {
		t.Fatalf("request TestEnvoyProxy_19873_AddInfuraProxy-push-changed failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}
}
