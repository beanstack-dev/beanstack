# Security policy

beanstack runs workloads of different tenants on shared hosts. A vulnerability can allow one tenant to reach another tenant or the host. Report vulnerabilities privately, not in public issues.

## Reporting

Use GitHub [private vulnerability reporting](https://github.com/beanstack-dev/beanstack/security/advisories/new).

Include the problem, the commit, your setup and steps to reproduce. There is no bug bounty.

## Supported versions

No releases. Only `main` is supported, and fixes land there.

## Disclosure

Fixed vulnerabilities are published as [GitHub security advisories](https://github.com/beanstack-dev/beanstack/security/advisories) once the fix is on `main`.

## Scope

In particular:

- Instance isolation: a VM, microVM or container accessing the host, its devices or another instance's files.
- Network datapath: an instance sending from an unassigned address, reaching an unattached network, or forging the identity the metadata service, DHCP or DNS derive from its traffic.
- Metadata service: an instance obtaining another instance's cloud-init data or the identity forwarded by the extension proxy.
- Image and volume handling: an imported image or a volume writing outside its location on the host.
- Node and control-plane communication: joining a cluster, or calling the southbound API or an agent, without the pinned certificate.

## Known gaps

Not built yet. Don't report these unless you find a way around them not listed here:

- The control plane's northbound API has no authentication and no TLS. Anyone who can reach it controls the cluster; expose it only on a trusted network.
- The terminal server (instance consoles) has no authentication and listens on all node addresses.
- The per-node services' unix sockets are writable by all local users, and those services load eBPF programs and create devices. Every local user of a node is effectively root.
- An agent can claim a virtual IP for any instance, not only instances on its own node.
