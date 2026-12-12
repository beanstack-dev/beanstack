FROM golang:1.27.5-trixie AS builder

RUN --mount=type=cache,target=/var/cache/apt \
    apt-get update && \
    apt-get -y install --no-install-recommends libbtrfs-dev libgpgme-dev librados-dev librbd-dev pkg-config cpio

WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . /src
ARG GO_BUILD_FLAGS=""
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build $GO_BUILD_FLAGS -o /out/  \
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
    find . | cpio -o -H newc | gzip > /out/beanstack-guest-initramfs.img

RUN cd /out && \
    for f in *; do \
        case "$f" in \
            beanstack|beanstack-*) ;; \
            *) mv "$f" "beanstack-$f" ;; \
        esac; \
    done

FROM scratch

COPY --from=builder /out/ /
