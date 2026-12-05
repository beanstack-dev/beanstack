mod dev
mod e2e 'test/e2e'
mod os 'mkosi'
mod bpf 'internal/networkmanager/bpf'
mod proto 'api_proto'
mod terraform 'terraform/provider'

# List the recipes.
default:
    @{{just_executable()}} --list --list-submodules

# Run the unit tests with the race detector.
test:
    go test -race ./...

# Run the end-to-end tests against the running dev cluster, except those tagged ceph.
e2e-test: e2e::test
