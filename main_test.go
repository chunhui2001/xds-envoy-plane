package main

import (
	"context"
	"encoding/json"
	"strings"

	"net/http"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"xds-envoy-plane/pkg/httpx"
)

// grpcurl -plaintext localhost:10011 list
// grpcurl -plaintext -d '{"name":"keesh 阿斯顿发的啥饭"}' localhost:19151 rpc.Greeter/SayHello
// grpcurl -plaintext  -H "authorization: Bearer uTpmo5RJXL4DCejsLQiWnpL7Bd933LIuDDy" -H "network: /zero4go-mainnet-full" -d '{"name":"keesh 阿斯顿发的啥饭"}' localhost:19936 rpc.Greeter/SayHello
// go test -v -run TestEnvoyProxy_8000_AddZero4GoGrpc ./
func TestEnvoyProxy_8000_AddZero4GoGrpc(t *testing.T) {
	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-cluster/tenant-0",
		[]byte(`{
		    "cluster_name": "zero4go_grpc_cluster",
		    "service_name": "zero4go_grpc_service",
		    "discover_type": "EDS",
		    "protocol": "gRPC",
			"health_check_uri":"/info",
			"health_check_enable":false
		}`),
	); err != nil {
		t.Fatalf("request AddZero4GoGrpc-add-cluster failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-endpoint/tenant-0/zero4go_grpc_cluster",
		[]byte(`{
		    "socket_address": "127.0.0.1",
		    "port_value": 51051,
		    "load_balancing_weight": 100
		}`),
	); err != nil {
		t.Fatalf("request AddZero4GoGrpc-add-endpoint failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-route/tenant-0",
		[]byte(`{
		  "route_name": "zero4go_grpc_route",
		  "route_configs": [
		    {
		      "cluster_name": "zero4go_grpc_cluster",
		      "match_prefix": "/",
		      "rewrite_to": ""
		    }
		  ]
		}
		`),
	); err != nil {
		t.Fatalf("request AddZero4GoGrpc-add-route failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-listener/tenant-0",
		[]byte(`{
		    "listener_name": "zero4go_grpc_listener",
		    "listener_port": 19151,
		    "route_name": "zero4go_grpc_route"
		}`),
	); err != nil {
		t.Fatalf("request AddZero4GoGrpc-add-listener failed: %v", err)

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

// wscat --no-check -c http://localhost:19924/stream
// websocat -v --ping-interval=2 ws://127.0.0.1:10008/stream
// go test -v -run TestEnvoyProxy_8000_Zero4GoWebsocket ./
func TestEnvoyProxy_8000_Zero4GoWebsocket(t *testing.T) {
	wsURL := "ws" + strings.TrimPrefix("http://localhost:19924/stream", "http")
	c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)

	require.NoError(t, err)

	defer c.Close()

	// require.NoError(t, c.WriteMessage(websocket.TextMessage, []byte("hi")))
	_, msg, err2 := c.ReadMessage()

	require.NoError(t, err2)

	var m map[string]any

	if err := json.Unmarshal(msg, &m); err != nil {
		require.NoError(t, err)
	}

	require.Equal(t, "CONNECTED", m["ty"])
}

// wscat --no-check -c http://localhost:19925/devstream/ws
// wscat --no-check -c http://localhost:19925/websocat/echo/ws
// {"ty":"Subscribe","data":{"channel":"ServerTime"}}
// go test -v -run TestEnvoyProxy_8000_Zero4GoWebsocket ./
func TestEnvoyProxy_8000_Zero4RsWebsocket(t *testing.T) {
	wsURL := "ws" + strings.TrimPrefix("http://localhost:19925/websocat/echo/ws", "http")
	c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)

	require.NoError(t, err)

	defer c.Close()

	// require.NoError(t, c.WriteMessage(websocket.TextMessage, []byte("hi")))
	_, msg, err2 := c.ReadMessage()

	require.NoError(t, err2)

	var m map[string]any

	if err := json.Unmarshal(msg, &m); err != nil {
		require.NoError(t, err)
	}

	require.Equal(t, "Connected", m["ty"])
}

// wscat --no-check -c http://localhost:19936/solana-mainnet-full/afd
// { "jsonrpc": "2.0", "id": 1, "method": "slotSubscribe" }
func TestEnvoyProxy_8000_SolanaWebsocket(t *testing.T) {
	wsURL := "ws" + strings.TrimPrefix("http://localhost:19936/solana-mainnet-full/0s6Hzc5sxMH9W3RSqhOmyW4355qJSYq6aY9", "http")
	c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)

	require.NoError(t, err)

	defer c.Close()

	require.NoError(t, c.WriteMessage(websocket.TextMessage, []byte("hi")))
	_, msg, err2 := c.ReadMessage()

	require.NoError(t, err2)

	var m map[string]any

	if err := json.Unmarshal(msg, &m); err != nil {
		require.NoError(t, err)
	}

	require.Equal(t, "2.0", m["jsonrpc"])
	require.NotNil(t, m["error"])
}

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

// wscat --no-check -c ws://127.0.0.1:19936/solana-mainnet-full/ZFE2JomSXHX4i69COxfjjPvIW3PqCxQEfVx
// grpcurl -plaintext -H "authorization: Bearer ZFE2JomSXHX4i69COxfjjPvIW3PqCxQEfVx" -H "network: /cosmos-mainnet-full" localhost:19936 list
// grpcurl -plaintext -H "authorization: Bearer ZFE2JomSXHX4i69COxfjjPvIW3PqCxQEfVx" -H "network: /cosmos-mainnet-full" -d '{"name":"keesh 阿斯顿发的啥饭"}' localhost:19936 rpc.Greeter/SayHello
// go test -v -run TestEnvoyProxy_19873_AddInfuraMainnetListener ./
// grpcurl -plaintext -d '{"node":"tenant-0","type_url":"type.googleapis.com/envoy.config.cluster.v3.Cluster"}' -rpc-header 'xds:' localhost:18100 envoy.service.discovery.v3.AggregatedDiscoveryService/StreamAggregatedResources
func TestEnvoyProxy_19873_AddInfuraMainnetListener(t *testing.T) {
	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-cluster/tenant-0",
		[]byte(`{
		    "cluster_name": "infura_mainnet_eth_cluster",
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
		"http://localhost:8000/add-endpoint/tenant-0/infura_mainnet_eth_cluster",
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
		    "cluster_name": "infura_cosmos_grpc_cluster",
      		"service_name": "infura_service",
		    "discover_type": "EDS",
		    "protocol": "gRPC",
			"health_check_uri":"/info",
			"health_check_enable":false
		}`),
	); err != nil {
		t.Fatalf("request TestEnvoyProxy_19873_AddInfuraProxy-add-cluster failed: %v", err)

		assert.Equal(t, http.StatusOK, code)
	}

	if code, _, err := httpx.HttpDo(
		context.Background(),
		"POST",
		"http://localhost:8000/add-endpoint/tenant-0/infura_cosmos_grpc_cluster",
		[]byte(`{
		    "socket_address": "127.0.0.1",
		    "port_value": 51051,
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
  "cluster_name": "infura_mainnet_solana_cluster",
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
		  "route_name": "infura_mainnet_route",
		  "route_configs": [
		    {
		      "cluster_name": "infura_mainnet_eth_cluster",
		      "match_prefix": "/eth-mainnet-full",
        	  "rewrite_to": "/"
		    },
		    {
		      "cluster_name": "infura_mainnet_solana_cluster",
		      "match_prefix": "/solana-mainnet-full",
        	  "rewrite_to": "/"
		    },
		    {
		      "cluster_name": "infura_cosmos_grpc_cluster",
		      "match_prefix": "/cosmos-mainnet-full",
        	  "rewrite_to": ""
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
		    "listener_name": "listener_infura_mainnet",
		    "listener_port": 19936,
		    "route_name": "infura_mainnet_route"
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
