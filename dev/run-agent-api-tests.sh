#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
coverage_file="$root/coverage/api-agent.out"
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

mkdir "$work/bin" "$work/coverage" "$work/tls" "$work/images" "$work/kernels" "$work/oci" "$work/converted"
(cd "$root" && go build -cover -coverpkg=beanstack/... -o "$work/bin/agent" ./cmd/agent)
(cd "$root" && go build -o "$work/bin/certutil" ./cmd/certutil)

"$work/bin/certutil" certificate generate -O beanstack -c "api test root" -D 1 -o "$work/tls/root.crt" >/dev/null
"$work/bin/certutil" certificate generate -O beanstack -c agent -D 1 -o "$work/tls/agent.crt" -r "$work/tls/root.crt" >/dev/null
fingerprint=$("$work/bin/certutil" certificate fingerprint -c "$work/tls/root.crt" -n)
printf 'controlPlaneAddress: tcp://127.0.0.1:14547\ncontrolPlaneFingerprint: %s\n' "$fingerprint" >"$work/node.yaml"

export GOCOVERDIR="$work/coverage"
export OTEL_SDK_DISABLED=true
export BEANSTACK_AGENT_NODECONFIGPATH="$work/node.yaml"
export BEANSTACK_AGENT_IMAGESTORAGEDIRECTORY="$work/images"
export BEANSTACK_AGENT_KERNELSTORAGEDIRECTORY="$work/kernels"
export BEANSTACK_AGENT_CONVERTEDOCIIMAGEDIRECTORY="$work/converted"
export BEANSTACK_AGENT_OCISTORAGEDIRECTORY="$work/oci"
export BEANSTACK_AGENT_CONTAINERMANAGERAPI="unix://$work/cm.sock"
export BEANSTACK_AGENT_QEMUMANAGERAPI="unix://$work/qm.sock"
export BEANSTACK_AGENT_MICROVMMANAGERAPI="unix://$work/mm.sock"
export BEANSTACK_AGENT_NETWORKMANAGERAPI="unix://$work/nm.sock"
export BEANSTACK_AGENT_VOLUMESERVICEAPI="unix://$work/vs.sock"
export BEANSTACK_AGENT_STORAGEMANAGERAPI="unix://$work/sm.sock"
export BEANSTACK_AGENT_SERVER_MANAGEMENTAPI=tcp://127.0.0.1:14548
export BEANSTACK_AGENT_SERVER_CONTAINERAPI="unix://$work/c.sock"
export BEANSTACK_AGENT_SERVER_MICROVMAPI="unix://$work/m.sock"
export BEANSTACK_AGENT_SERVER_QEMUAPI="unix://$work/q.sock"
export BEANSTACK_AGENT_SERVER_METADATAAPI="unix://$work/md.sock"
export BEANSTACK_AGENT_SERVER_DHCPAPI="unix://$work/dh.sock"
export BEANSTACK_AGENT_SERVER_DNSAPI="unix://$work/dn.sock"
export BEANSTACK_AGENT_SERVER_TERMINALAPI="unix://$work/t.sock"
export BEANSTACK_AGENT_DB_MODE=sqlite
export BEANSTACK_AGENT_DB_SQLITE_FILE="$work/agent.db"
export BEANSTACK_AGENT_TLS_CERTIFICATEPATH="$work/tls/agent.crt"
export BEANSTACK_AGENT_TLS_PRIVATEKEYPATH="$work/tls/agent.crt.key"
export BEANSTACK_AGENT_TLS_NOPEERVERIFICATION=true
export BEANSTACK_AGENT_MONITORING_HEALTHSOCKETPATH="$work/h.sock"
"$work/bin/agent" -config "" -environment DEVELOPMENT >"$work/agent.log" 2>&1 &
agent=$!
pids+=("$agent")

listening() {
    grep -q "management server started on tcp://127.0.0.1:14548" "$work/agent.log" 2>/dev/null
}
for _ in $(seq 100); do
    listening && break
    kill -0 "$agent" 2>/dev/null || fail
    sleep 0.1
done
listening || fail

hurl --test --continue-on-error --error-format long --insecure \
    --variable management=https://127.0.0.1:14548 "$root"/internal/agent/api-tests/*.hurl || fail

kill "$agent"
wait "$agent" || fail
pids=()
go tool covdata textfmt -i="$work/coverage" -o "$coverage_file"
