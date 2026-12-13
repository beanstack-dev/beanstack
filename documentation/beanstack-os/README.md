# beanstack-os

beanstack-os is an immutable, Debian-based operating system image for beanstack nodes, built with mkosi (`just os::build`). The node services ship as systemd portable services: `vmhost` for the per-node services and `controlplane` for the control plane, installed and removed as needed. The OS itself is managed through osmanager and the `beanstack-os` CLI.

The image builds and boots. Development is paused.
