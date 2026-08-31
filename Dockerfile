FROM golang:1.25.5-trixie AS builder

RUN --mount=type=cache,target=/var/cache/apt \
    apt-get update && \
    apt-get -y install --no-install-recommends libbtrfs-dev libgpgme-dev librados-dev librbd-dev pkg-config cpio

WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . /src
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -o .  \
    "./cmd/osmanager"  \
    "./cmd/networkmanager"  \
    "./cmd/qemumanager"  \
    "./cmd/containermanager"  \
    "./cmd/microvmmanager"  \
    "./cmd/volumeservice"  \
    "./cmd/storagemanager"  \
    "./cmd/metadata"  \
    "./cmd/dhcp"  \
    "./cmd/dns"  \
    "./cmd/dhcp6"  \
    "./cmd/metadata-relay"  \
    "./cmd/terminalserver"  \
    "./cmd/dhcpclient"  \
    "./cmd/ra"  \
    "./cmd/beanstack"  \
    "./cmd/supervisor"  \
    "./cmd/certutil"  \
    "./cmd/controlplane"  \
    "./cmd/agent"

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -o guestinit ./cmd/guestinit

RUN mkdir /initramfs && \
    cp guestinit /initramfs/init && \
    cd /initramfs && \
    find . | cpio -o -H newc | gzip > /src/beanstack-guest-initramfs.img

FROM scratch

COPY --from=builder /src/osmanager /beanstack-osmanager
COPY --from=builder /src/controlplane /beanstack-controlplane
COPY --from=builder /src/agent /beanstack-agent
COPY --from=builder /src/supervisor /beanstack-supervisor
COPY --from=builder /src/qemumanager /beanstack-qemumanager
COPY --from=builder /src/containermanager /beanstack-containermanager
COPY --from=builder /src/microvmmanager /beanstack-microvmmanager
COPY --from=builder /src/volumeservice /beanstack-volumeservice
COPY --from=builder /src/storagemanager /beanstack-storagemanager
COPY --from=builder /src/networkmanager /beanstack-networkmanager
COPY --from=builder /src/metadata /beanstack-metadata
COPY --from=builder /src/dhcp /beanstack-dhcp
COPY --from=builder /src/dns /beanstack-dns
COPY --from=builder /src/dhcp6 /beanstack-dhcp6
COPY --from=builder /src/metadata-relay /beanstack-metadata-relay
COPY --from=builder /src/terminalserver /beanstack-terminalserver
COPY --from=builder /src/dhcpclient /beanstack-dhcpclient
COPY --from=builder /src/ra /beanstack-ra
COPY --from=builder /src/certutil /beanstack-certutil
COPY --from=builder /src/beanstack-guest-initramfs.img /beanstack-guest-initramfs.img
COPY --from=builder /src/beanstack /beanstack
