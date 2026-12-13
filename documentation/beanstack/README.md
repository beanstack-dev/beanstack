# beanstack

beanstack manages virtual machines, microVMs and containers, with their networks and volumes, on a cluster of Linux nodes.

beanstack authenticates machines (control plane and nodes) to each other. It has no user authentication, authorization or tenancy; those are left to a layer above it.

## CLI

`beanstack` manages nodes, instances, images, networks, vips, pools and volumes. Profiles select the control plane to talk to. Output is human-readable by default, or JSON or YAML with `-o`.

## Control plane

The entry point for all operations. Its northbound API validates requests, schedules instances, reserves resources and persists them; a reconciler then dispatches the work to the nodes' agents. State is stored in an rqlite cluster, which is run separately from the control plane, on the same or other machines. Control-plane instances are stateless and scale horizontally; every instance runs the reconciler, but only the leader elected through NATS drives it, and the other instances forward requests to it over NATS. Three or more of each are recommended for high availability.

## Supervisor

The node's trust anchor. On a node that has not joined a cluster, it is the only running service and serves a bootstrap API. Joining exchanges credentials with the control plane over that API, and the supervisor writes them to the node configuration (`node.yaml`), then exits; systemd restarts it, which also starts the other services. After joining, the supervisor serves monitoring and health endpoints. The bootstrap exchange is unauthenticated; all later communication uses mutual TLS with pinned certificate fingerprints.

## Agent

Serves the control plane's per-node API and reconciles the node's instances, networks and volumes by calling the other per-node services. Those services report state and events back to it. Node state is kept in a local SQLite database.

## Network manager

Configures networks and instance network adapters on the node: VLAN segments, macvtap and macvlan devices, veth pairs for containers, NAT, and the eBPF programs of the datapath (source guard, ARP and NDP responders, DHCP relay, metadata redirect).

## QEMU manager, microVM manager, container manager

Run instances of one kind each: virtual machines through QEMU, microVMs through cloud-hypervisor, containers through crun.

## Volume service and storage manager

The volume service is the node's local storage pool: sparse files for block volumes, directories for filesystem volumes. The storage manager attaches volumes to instances at start. Ceph pools and volumes are not built.

## Metadata, DHCP and DNS

Per-node services for instances, reached at `169.254.169.254` (IPv4) and `fd00:6d65:7461::254` (IPv6). The metadata service serves cloud-init data and proxies other requests to an optional external extension API, through the metadata relay. The DHCP and DHCPv6 services hand out the addresses beanstack allocated, and the DNS service resolves instance names. Instance identity is derived from the network interface the request arrived on, which the eBPF datapath records.

## Terminal server

Proxies an instance's serial console. Each console session is a separate terminal server process listening on a random TCP port. It requires no credentials.

## certutil

Creates self-signed certificates, used during bootstrap to create the node's initial certificates.

## guestinit

The init process in beanstack's initramfs for microVMs whose root filesystem was converted from an OCI image. It mounts the root filesystem, applies cloud-init (users, files, commands, network configuration), runs the DHCP client and an SSH server, and starts the image's entrypoint.
