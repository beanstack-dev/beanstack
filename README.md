# beanstack

<img src="documentation/logo.png" alt="Three beans with faces, stacked: green, red and black" width="128">

[![CI](https://github.com/beanstack-dev/beanstack/actions/workflows/ci.yaml/badge.svg?branch=main)](https://github.com/beanstack-dev/beanstack/actions/workflows/ci.yaml?query=branch%3Amain)
[![Coverage](https://codecov.io/gh/beanstack-dev/beanstack/graph/badge.svg)](https://codecov.io/gh/beanstack-dev/beanstack)

Your friendly neighborhood cloud substrate.

A virtualization platform for virtual machines, microVMs and containers, with their networks and volumes.

Documentation: [documentation/beanstack](documentation/beanstack/README.md) for the components, [documentation/beanstack-os](documentation/beanstack-os/README.md) for the node OS image.

Early development, no releases. Build from source, see [Development](#development).

## Components

Linux on amd64 only. Every node runs the per-node services; control-plane nodes also run the control plane, with an rqlite cluster and NATS.

| Component | Runs on | Status |
|---|---|---|
| `beanstack` CLI | the operator's machine | In development |
| Terraform provider (`terraform/provider`) | the operator's machine | In development |
| controlplane | control-plane nodes | In development |
| supervisor | every node; the node's trust anchor and its join endpoint | In development |
| agent | every node | In development |
| qemumanager | every node; virtual machines through QEMU | In development |
| microvmmanager | every node; microVMs through cloud-hypervisor | In development |
| containermanager | every node; containers through crun | In development |
| networkmanager | every node; the eBPF datapath, NAT | In development |
| volumeservice | every node; the local storage pool | In development; Ceph pools are not built |
| storagemanager | every node; attaches volumes to instances | In development; Ceph volumes are not built |
| metadata, metadata-relay | every node; instance metadata and cloud-init | In development |
| dhcp, dhcp6, dns | every node; address and name service for instances | In development |
| dhcpclient | every node; one per container on an unmanaged network | In development |
| terminalserver | every node; one per open console | In development |
| certutil | every node; the node's root certificate | In development |
| guestinit | inside microVM guests, from beanstack's initramfs | In development |
| osmanager, `beanstack-os` CLI | beanstack-os | Boots; development paused |

## Development

Development requires Linux: the per-node services use eBPF, macvtap, network namespaces and KVM. The reference development machine is Fedora with SELinux in permissive mode, because microVMs don't start under enforcing yet.

With Nix and direnv, run `direnv allow` in the repository; without direnv, `nix develop`. The shell provides the pinned tool versions.

The shell installs a pre-commit hook running `just test`, `just lint`, `just terraform::lint`, `just arch`, `reuse lint` and gitleaks on the staged changes.

Without Nix, install:

- [actionlint](https://github.com/rhysd/actionlint) 1.7 or newer
- [Bats](https://bats-core.readthedocs.io/en/stable/installation.html) 1.14 or newer
- [bpftool](https://github.com/libbpf/bpftool) 7.8 or newer
- [buf](https://buf.build/docs/cli/installation/) 1.75 or newer
- Ceph client headers and library (librados), linked by the control plane
- [curl](https://curl.se/download.html)
- [gitleaks](https://github.com/gitleaks/gitleaks) 8.30 or newer
- [GNU parallel](https://www.gnu.org/software/parallel/), for parallel Bats runs
- [Go](https://go.dev/dl/) 1.27.5 or newer
- [golangci-lint](https://golangci-lint.run/docs/welcome/install/) 2.15 or newer
- [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck) 1.10 or newer
- [grant](https://github.com/anchore/grant) 0.7 or newer
- [Hurl](https://hurl.dev/docs/installation.html) 8.1 or newer (API tests)
- [jq](https://jqlang.org/download/) 1.8 or newer
- [just](https://just.systems/)
- [NATS server](https://docs.nats.io/running-a-nats-service/introduction/installation) 2.15 or newer (API tests)
- [OpenTofu](https://opentofu.org/docs/intro/install/) 1.13 or newer (Terraform acceptance tests)
- [protoc-gen-connect-go](https://connectrpc.com/docs/go/getting-started/) 1.21 or a newer 1.x release
- [protoc-gen-go](https://pkg.go.dev/google.golang.org/protobuf/cmd/protoc-gen-go) 1.36 or newer
- [REUSE](https://reuse.software/) 6.2 or newer
- [rqlite](https://rqlite.io/docs/install-rqlite/) 10.9 or newer (API tests)
- [syft](https://github.com/anchore/syft) 1.57 or newer

Not provided by the Nix shell; install from the distribution:

- [Podman](https://podman.io/docs/installation): builds the binaries and runs rqlite, NATS and Grafana with an OpenTelemetry collector (`grafana/otel-lgtm`, port 3000) for the development cluster
- clang: regenerates the eBPF programs (`just bpf::generate`)
- QEMU, [cloud-hypervisor](https://www.cloudhypervisor.org/) and [crun](https://github.com/containers/crun): run the instances. cloud-hypervisor must be a regular file with an SELinux label, not a symlink into a Nix profile
- apt and dpkg: build the beanstack-os image (`just os::build`)

`just` lists the recipes. A local single-node cluster is set up with `just dev::build`, `just dev::down`, `just dev::install` and `just dev::start`, in that order; `just test-e2e` runs the end-to-end tests against it. See [documentation/development.md](documentation/development.md) for the dev loop, code rules and tests.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## Security

Report vulnerabilities privately, see [SECURITY.md](SECURITY.md).

## License

[AGPL-3.0-or-later](LICENSE). The eBPF programs in `internal/networkmanager/bpf` are dual-licensed [MIT](LICENSES/MIT.txt) or [GPL-2.0](LICENSES/GPL-2.0-only.txt), since the kernel restricts some helpers to GPL-compatible programs.
