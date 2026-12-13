#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
coverage_file="$root/coverage/api-controlplane.out"
mkdir -p "$root/coverage"

work=$(mktemp -d)
pids=()
cleanup() {
    for pid in "${pids[@]}"; do
        kill "$pid" 2>/dev/null || true
        wait "$pid" 2>/dev/null || true
    done
    rm -rf "$work"
}
trap cleanup EXIT
fail() {
    for log in "$work"/*.log; do
        echo "== $log" >&2
        cat "$log" >&2
    done
    exit 1
}

mkdir "$work/bin" "$work/coverage" "$work/rqlite" "$work/images" "$work/images-temp" "$work/tls"
(cd "$root" && go build -cover -coverpkg=beanstack/... -o "$work/bin/controlplane" ./cmd/controlplane)
(cd "$root" && go build -o "$work/bin/certutil" ./cmd/certutil)

"$work/bin/certutil" certificate generate -O beanstack -c "api test root" -D 1 -o "$work/tls/root.crt" >/dev/null
"$work/bin/certutil" certificate generate -O beanstack -c controlplane -D 1 -o "$work/tls/controlplane.crt" -r "$work/tls/root.crt" >/dev/null

rqlited -fk -http-addr 127.0.0.1:14001 -raft-addr 127.0.0.1:14002 "$work/rqlite" >"$work/rqlite.log" 2>&1 &
pids+=($!)
nats-server -a 127.0.0.1 -p 14222 >"$work/nats.log" 2>&1 &
pids+=($!)

for _ in $(seq 100); do
    curl -sf http://127.0.0.1:14001/readyz >/dev/null 2>&1 && break
    sleep 0.1
done
curl -sf http://127.0.0.1:14001/readyz >/dev/null 2>&1 || fail

export GOCOVERDIR="$work/coverage"
export OTEL_SDK_DISABLED=true
export BEANSTACK_CONTROLPLANE_DB_MODE=rqlite
export BEANSTACK_CONTROLPLANE_DB_RQLITE_ADDRESS=http://127.0.0.1:14001
export BEANSTACK_CONTROLPLANE_NATS_ADDRESS=nats://127.0.0.1:14222
export BEANSTACK_CONTROLPLANE_SERVER_NORTHBOUND=tcp://127.0.0.1:14546
export BEANSTACK_CONTROLPLANE_SERVER_SOUTHBOUND=tcp://127.0.0.1:14547
export BEANSTACK_CONTROLPLANE_CLUSTER_SOUTHBOUNDADDRESS=tcp://127.0.0.1:14547
export BEANSTACK_CONTROLPLANE_SOUTHBOUNDTLS_CERTIFICATEPATH="$work/tls/controlplane.crt"
export BEANSTACK_CONTROLPLANE_SOUTHBOUNDTLS_PRIVATEKEYPATH="$work/tls/controlplane.crt.key"
export BEANSTACK_CONTROLPLANE_IMAGES_STORAGEPATH="$work/images"
export BEANSTACK_CONTROLPLANE_IMAGES_TEMPPATH="$work/images-temp"
export BEANSTACK_CONTROLPLANE_CEPHCONFIGPATH="$work/ceph.conf"
"$work/bin/controlplane" -config "" -single-node >"$work/controlplane.log" 2>&1 &
controlplane=$!
pids=("$controlplane" "${pids[@]}")

listening() {
    jq -e -s '[.[] | select(.msg == "northbound server started on tcp://127.0.0.1:14546")] | length == 1' "$work/controlplane.log" >/dev/null 2>&1
}
for _ in $(seq 100); do
    listening && break
    kill -0 "$controlplane" 2>/dev/null || fail
    sleep 0.1
done
listening || fail

hurl --test --continue-on-error --error-format long --variable northbound=http://127.0.0.1:14546 "$root"/internal/controlplane/api-tests/*.hurl || fail

kill "$controlplane"
wait "$controlplane" || fail
pids=("${pids[@]:1}")
go tool covdata textfmt -i="$work/coverage" -o "$coverage_file"
