#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
coverage_file="$root/coverage/api-storagemanager.out"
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
(cd "$root" && go build -cover -coverpkg=beanstack/... -o "$work/bin/storagemanager" ./cmd/storagemanager)
(cd "$root" && go build -o "$work/bin/volumeservice" ./cmd/volumeservice)

export OTEL_SDK_DISABLED=true

BEANSTACK_VOLUMESERVICE_SOCKETPATH=tcp://127.0.0.1:14550 \
    BEANSTACK_VOLUMESERVICE_VOLUMESTORAGEDIRECTORY="$work/volumes" \
    BEANSTACK_VOLUMESERVICE_HEALTHSOCKETPATH="$work/vh.sock" \
    "$work/bin/volumeservice" -config "" -environment DEVELOPMENT >"$work/volumeservice.log" 2>&1 &
volumeservice=$!
pids+=("$volumeservice")

GOCOVERDIR="$work/coverage" \
    BEANSTACK_STORAGEMANAGER_SOCKETPATH=tcp://127.0.0.1:14549 \
    BEANSTACK_STORAGEMANAGER_VOLUMESERVICEAPI=tcp://127.0.0.1:14550 \
    BEANSTACK_STORAGEMANAGER_HEALTHSOCKETPATH="$work/sh.sock" \
    "$work/bin/storagemanager" -config "" -environment DEVELOPMENT >"$work/storagemanager.log" 2>&1 &
storagemanager=$!
pids+=("$storagemanager")

listening() {
    grep -q "volume server started on tcp://127.0.0.1:14550" "$work/volumeservice.log" 2>/dev/null &&
        grep -q "storage server started on tcp://127.0.0.1:14549" "$work/storagemanager.log" 2>/dev/null
}
for _ in $(seq 100); do
    listening && break
    kill -0 "$storagemanager" 2>/dev/null || fail
    sleep 0.1
done
listening || fail

api_tests() {
    hurl --test --continue-on-error --error-format long \
        --variable storagemanager=http://127.0.0.1:14549 \
        --variable volumeservice=http://127.0.0.1:14550 \
        "$root/internal/storagemanager/api-tests/$1" || fail
}
api_tests volume.hurl

kill "$volumeservice"
wait "$volumeservice" || true
api_tests volume-service-down.hurl

kill "$storagemanager"
wait "$storagemanager" || fail
pids=()
go tool covdata textfmt -i="$work/coverage" -o "$coverage_file"
