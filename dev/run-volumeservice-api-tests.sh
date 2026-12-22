#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
coverage_file="$root/coverage/api-volumeservice.out"
mkdir -p "$root/coverage"

work=$(mktemp -d)
pids=()
cleanup() {
    for pid in ${pids[@]+"${pids[@]}"}; do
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

mkdir "$work/bin" "$work/coverage" "$work/volumes"
(cd "$root" && go build -cover -coverpkg=beanstack/... -o "$work/bin/volumeservice" ./cmd/volumeservice)

export GOCOVERDIR="$work/coverage"
export OTEL_SDK_DISABLED=true
export BEANSTACK_VOLUMESERVICE_SOCKETPATH=tcp://127.0.0.1:14551
export BEANSTACK_VOLUMESERVICE_VOLUMESTORAGEDIRECTORY="$work/volumes"
export BEANSTACK_VOLUMESERVICE_HEALTHSOCKETPATH="$work/h.sock"
"$work/bin/volumeservice" -config "" -environment DEVELOPMENT >"$work/volumeservice.log" 2>&1 &
volumeservice=$!
pids+=("$volumeservice")

listening() {
    grep -q "volume server started on tcp://127.0.0.1:14551" "$work/volumeservice.log" 2>/dev/null
}
for _ in $(seq 100); do
    listening && break
    kill -0 "$volumeservice" 2>/dev/null || fail
    sleep 0.1
done
listening || fail

hurl --test --continue-on-error --error-format long \
    --variable volumeservice=http://127.0.0.1:14551 \
    "$root"/internal/volumeservice/api-tests/*.hurl || fail

kill "$volumeservice"
wait "$volumeservice" || fail
pids=()
go tool covdata textfmt -i="$work/coverage" -o "$coverage_file"
