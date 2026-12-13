# beanstack

[![CI](https://github.com/beanstack-dev/beanstack/actions/workflows/ci.yaml/badge.svg?branch=main)](https://github.com/beanstack-dev/beanstack/actions/workflows/ci.yaml?query=branch%3Amain)
[![Coverage](https://codecov.io/gh/beanstack-dev/beanstack/graph/badge.svg)](https://codecov.io/gh/beanstack-dev/beanstack)

A virtualization platform for virtual machines, microVMs and containers, with their networks and volumes.

The documentation is in [documentation/](documentation/beanstack/README.md), and the image beanstack nodes can run is described in [documentation/beanstack-os](documentation/beanstack-os/README.md).

beanstack is in early development and has no release yet. To try it, build it from source as described under [Development](#development).

## Components

Everything runs on Linux on amd64. A node runs the per-node services; control-plane nodes also run the control plane, next to an rqlite cluster and NATS.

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
| osmanager, `beanstack-os` CLI | beanstack-os | The image builds; it has never been booted |

## Development

Development is supported on Linux only, because the per-node services need its kernel: eBPF, macvtap, network namespaces and KVM. The development machine is Fedora; with SELinux enforcing, microVMs cannot start there yet, so it runs in permissive mode.

If you use Nix and direnv, run `direnv allow` in the repository. It gives you a shell with the tools in the versions the project uses. Without direnv, run `nix develop`.

The Nix shell also installs a pre-commit hook that runs `just test`, `just lint`, `just terraform::lint`, `just arch` and `reuse lint` and checks the staged changes with gitleaks. A commit with a failing test, a lint finding, an import that `arch-go.yml` doesn't allow, a file without license information or a secret like a private key is refused.

If you don't use Nix, install these tools yourself:

- [actionlint](https://github.com/rhysd/actionlint) 1.7 or newer
- [Bats](https://bats-core.readthedocs.io/en/stable/installation.html) 1.14 or newer
- [bpftool](https://github.com/libbpf/bpftool) 7.8 or newer
- [buf](https://buf.build/docs/cli/installation/) 1.75 or newer
- the Ceph client headers and library (librados), which the control plane links against
- [curl](https://curl.se/download.html)
- [gitleaks](https://github.com/gitleaks/gitleaks) 8.30 or newer
- [GNU parallel](https://www.gnu.org/software/parallel/), which Bats needs to run the end-to-end tests in parallel
- [Go](https://go.dev/dl/) 1.27.5 or newer
- [golangci-lint](https://golangci-lint.run/docs/welcome/install/) 2.15 or newer
- [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck) 1.10 or newer
- [grant](https://github.com/anchore/grant) 0.7 or newer
- [Hurl](https://hurl.dev/docs/installation.html) 8.1 or newer, for the API tests
- [jq](https://jqlang.org/download/) 1.8 or newer
- [just](https://just.systems/)
- [NATS server](https://docs.nats.io/running-a-nats-service/introduction/installation) 2.15 or newer, for the API tests
- [OpenTofu](https://opentofu.org/docs/intro/install/) 1.13 or newer, for the Terraform provider's acceptance tests
- [protoc-gen-connect-go](https://connectrpc.com/docs/go/getting-started/) 1.21 or a newer 1.x release
- [protoc-gen-go](https://pkg.go.dev/google.golang.org/protobuf/cmd/protoc-gen-go) 1.36 or newer
- [REUSE](https://reuse.software/) 6.2 or newer
- [rqlite](https://rqlite.io/docs/install-rqlite/) 10.9 or newer, for the API tests
- [syft](https://github.com/anchore/syft) 1.57 or newer

The Nix shell doesn't provide these; install them from the distribution:

- [Podman](https://podman.io/docs/installation), which builds the binaries and runs rqlite, NATS and an OpenTelemetry collector with Grafana (`grafana/otel-lgtm`, on port 3000) for the development cluster
- clang from the distribution, to regenerate the eBPF programs with `just bpf::generate`
- QEMU, [cloud-hypervisor](https://www.cloudhypervisor.org/) and [crun](https://github.com/containers/crun), which the node runs instances with. cloud-hypervisor has to be a regular file with an SELinux label, not a link into a Nix profile
- apt and dpkg, to build the beanstack-os image with `just os::build`

Then run `just` to see the recipes. A development cluster on the local machine runs through four of them, in this order: `just dev::build`, `just dev::down`, `just dev::install` and `just dev::start`. `just test-e2e` runs the end-to-end tests against it. The [development docs](documentation/development.md) explain how to run beanstack locally, which rules the code follows and how to test a change.

## Contributing

Contributions are welcome, see [CONTRIBUTING.md](CONTRIBUTING.md).

## Security

Please report vulnerabilities privately, see [SECURITY.md](SECURITY.md).

## License

beanstack is licensed under the [GNU Affero General Public License v3.0 or later](LICENSE). The eBPF programs in `internal/networkmanager/bpf` are dual-licensed under [MIT](LICENSES/MIT.txt) and [GPL-2.0](LICENSES/GPL-2.0-only.txt), because the kernel only gives programs with a GPL-compatible license access to some of its functions.
