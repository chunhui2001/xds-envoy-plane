#!/usr/bin/env bash
set -euo pipefail

ADDR="${1:-localhost:18100}"
OUT_DIR="${2:-xds-dump}"
PLAINTEXT="${PLAINTEXT:-true}"
NODE_ID="${NODE_ID:-tenant-0}"

mkdir -p "$OUT_DIR"

grpc() {
  if [[ "$PLAINTEXT" == "true" ]]; then
    grpcurl -plaintext "$@"
  else
    grpcurl "$@"
  fi
}

NODE='{"id":"tenant-0"}'

dump() {
  local name="$1"
  local type="$2"

  echo "==> Dumping $name..."
  grpc -d "{
    \"node\": $NODE,
    \"type_url\": \"$type\"
  }" \
  "$ADDR" \
  envoy.service.discovery.v3.AggregatedDiscoveryService/StreamAggregatedResources \
  | tee "$OUT_DIR/$name.json"
}

dump CDS "type.googleapis.com/envoy.config.cluster.v3.Cluster"
dump LDS "type.googleapis.com/envoy.config.listener.v3.Listener"
dump RDS "type.googleapis.com/envoy.config.route.v3.RouteConfiguration"
dump EDS "type.googleapis.com/envoy.config.endpoint.v3.ClusterLoadAssignment"
dump SDS "type.googleapis.com/envoy.extensions.transport_sockets.tls.v3.Secret"

echo "✅ All xDS dumped into $OUT_DIR/"
