FROM golang:1.25.5-trixie AS builder

RUN --mount=type=cache,target=/var/cache/apt \
    apt-get update && \
    apt-get -y install libbtrfs-dev libgpgme-dev librados-dev librbd-dev pkg-config

COPY . /src
WORKDIR /src
RUN --mount=type=cache,target=/go/pkg/mod \
    go build -o .  \
    "./cmd/osmanager"  \
    "./cmd/imagemanager"  \
    "./cmd/networkmanager"  \
    "./cmd/qemumanager"  \
    "./cmd/containermanager"  \
    "./cmd/firecrackermanager"  \
    "./cmd/metadata"  \
    "./cmd/terminalserver"  \
    "./cmd/beanstack"  \
    "./cmd/supervisor"  \
    "./cmd/certutil"  \
    "./cmd/controlplane"  \
    "./cmd/agent"

FROM scratch

COPY --from=builder /src/osmanager /beanstack-osmanager
COPY --from=builder /src/controlplane /beanstack-controlplane
COPY --from=builder /src/agent /beanstack-agent
COPY --from=builder /src/supervisor /beanstack-supervisor
COPY --from=builder /src/imagemanager /beanstack-imagemanager
COPY --from=builder /src/qemumanager /beanstack-qemumanager
COPY --from=builder /src/containermanager /beanstack-containermanager
COPY --from=builder /src/firecrackermanager /beanstack-firecrackermanager
COPY --from=builder /src/networkmanager /beanstack-networkmanager
COPY --from=builder /src/metadata /beanstack-metadata
COPY --from=builder /src/terminalserver /beanstack-terminalserver
COPY --from=builder /src/certutil /beanstack-certutil
COPY --from=builder /src/beanstack /beanstack
