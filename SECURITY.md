# Security policy

beanstack runs other people's workloads next to each other on the same machines, so a vulnerability in it can let one tenant reach another tenant or the host. Please report vulnerabilities privately and don't open a public issue.

## Report a vulnerability

Report it through GitHub's [private vulnerability reporting](https://github.com/beanstack-dev/beanstack/security/advisories/new).

Describe the problem, the commit you found it on, your setup and the steps to reproduce it. We respond as soon as we can. There is no bug bounty.

## Supported versions

beanstack has no releases. Only the `main` branch is supported, and fixes land there.

## Disclosure

Once a fix is on `main`, we publish the vulnerability as a [GitHub security advisory](https://github.com/beanstack-dev/beanstack/security/advisories).

## Scope

Of particular interest are issues in:

- the boundary between an instance and its node: a virtual machine, microVM or container reaching the host, its devices or another instance's files
- the network datapath: an instance sending from an address it was not given, reaching a network it isn't attached to, or forging the identity the metadata service, DHCP or DNS read from its traffic
- the metadata service: one instance getting another instance's cloud-init data or the identity the extension proxy passes on
- image and volume handling: an imported image or a volume writing outside the place it belongs to on the host
- the communication between nodes and the control plane: joining a cluster, or talking to the southbound API or an agent, without the certificate it is pinned to

## Known gaps

These are known and not built yet. Please don't report them, unless you find a way around them that this list doesn't describe:

- The control plane's API (northbound) has no authentication and no TLS. Anyone who can reach it controls the cluster, so don't expose it beyond a network you trust.
- The terminal server, which serves instance consoles, has no authentication. It listens on all addresses of the node.
- The per-node services' unix sockets are writable by every local user of the node, and those services can load eBPF programs and create devices. Treat every local user of a node as root.
- An agent can claim a virtual IP for any instance, not only for instances on its own node.
