mod dev
mod e2e 'test/e2e'
mod os 'mkosi'
mod bpf 'internal/networkmanager/bpf'
mod proto 'api_proto'
mod terraform 'terraform/provider'
mod controlplane 'internal/controlplane'
mod agent 'internal/agent'
mod storagemanager 'internal/storagemanager'
mod volumeservice 'internal/volumeservice'

# List the recipes.
default:
    @{{just_executable()}} --list --list-submodules

# Run the unit tests with the race detector, and write their coverage to coverage/unit.out.
test:
    mkdir -p coverage
    go test -race -coverpkg=beanstack/... -coverprofile=coverage/unit.out ./...

# Run the unit and integration tests with the race detector, and write their coverage to coverage/integration.out.
test-integration:
    mkdir -p coverage
    go test -race -tags integration -coverpkg=beanstack/... -coverprofile=coverage/integration.out ./...

# Run the API tests of every program that has them, and write their coverage to coverage/api-<program>.out.
test-api: controlplane::test-api agent::test-api storagemanager::test-api volumeservice::test-api

# Run the end-to-end tests against the running dev cluster, except those tagged ceph.
test-e2e: e2e::test

# Mutation-test the Go code committed since the branch split off from base, in a clean worktree, as .gremlins.yaml says.
mutate $base="origin/main":
    #!/usr/bin/env sh
    set -eu
    if git diff --quiet --merge-base "$base" HEAD -- '*.go'; then
        echo "The branch commits no Go code since it split off from $base."
        exit 0
    fi
    worktree=$(mktemp -d)
    trap 'git worktree remove --force "$worktree"' EXIT
    git worktree add --quiet --detach "$worktree" HEAD
    cd "$worktree"
    go tool gremlins unleash --diff "$base"

# Build and vet the Go code.
vet:
    go build ./...
    go vet ./...

# Check the GitHub workflows for mistakes.
workflows:
    actionlint

# Lint the Go code, as .golangci.yml says, and the GitHub workflows.
lint: workflows
    golangci-lint run ./...

# Format the Go code in place.
fmt:
    golangci-lint fmt ./...

# Check the dependencies of the Go code, the Terraform provider and the Go tools for known vulnerabilities.
vuln: terraform::vuln
    govulncheck ./...
    govulncheck github.com/arch-go/arch-go/v2/...
    govulncheck github.com/cilium/ebpf/cmd/bpf2go/...
    govulncheck github.com/go-gremlins/gremlins/...

# Check every commit for secrets, like private keys.
secrets:
    gitleaks git --redact --no-banner --log-opts=HEAD

# Check which packages may import which, as arch-go.yml says.
arch:
    go tool arch-go

# Check that the Dockerfile builds with the same Go release as the Nix shell.
go-version:
    #!/usr/bin/env sh
    set -eu
    shell=$(go env GOVERSION | sed 's/^go//')
    dockerfile=$(sed -nE 's/^FROM golang:([0-9.]+)-.*/\1/p' Dockerfile)
    if [ -z "$dockerfile" ]; then
        echo "The Dockerfile has no FROM golang:<version>-<variant> line." >&2
        exit 1
    fi
    if [ "$shell" != "$dockerfile" ]; then
        echo "The Dockerfile builds with Go $dockerfile, the Nix shell has Go $shell." >&2
        exit 1
    fi

# Check that every file has a license and a copyright notice, as REUSE.toml says.
reuse:
    reuse lint

# Check that every Go module in beanstack's binaries and the Terraform provider uses a license .grant.yaml allows, and that every license file syft can't identify is in .licenses-reviewed.
licenses:
    #!/usr/bin/env sh
    set -eu
    work=$(mktemp -d)
    trap 'rm -rf "$work"' EXIT
    mkdir "$work/bin"
    go build -o "$work/bin/" ./cmd/...
    (cd terraform/provider && go build -o "$work/bin/terraform-provider-beanstack" .)
    syft scan "dir:$work/bin" --config .syft.yaml -q -o "syft-json=$work/sbom.json"
    if ! jq -e 'any(.artifacts[]; .type == "go-module")' "$work/sbom.json" > /dev/null; then
        echo "syft found no Go modules in the binaries" >&2
        exit 1
    fi
    unreviewed=$(jq -r '.artifacts[] | .name as $module | .licenses[]? | select(.value | startswith("sha256:")) | "\($module) \(.value) \(.urls[0] // "")"' "$work/sbom.json" \
        | awk 'NR == FNR { if (NF) reviewed[$1 " " $2] = 1; next } !reviewed[$1 " " $2]' .licenses-reviewed - | sort -u)
    if [ -n "$unreviewed" ]; then
        echo "syft can't identify these license files. Read them and add them to .licenses-reviewed:" >&2
        echo "$unreviewed" >&2
        exit 1
    fi
    grant check --config .grant.yaml "$work/sbom.json"

# Run every check CI runs, except mutate.
ci: secrets go-version vet lint arch vuln test test-integration proto::check-generated reuse licenses terraform::vet terraform::lint
