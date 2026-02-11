FROM golang:1.25.5-trixie AS builder

RUN --mount=type=cache,target=/var/cache/apt \
    apt-get update && \
    apt-get -y install libbtrfs-dev libgpgme-dev librados-dev librbd-dev pkg-config

COPY . /src
WORKDIR /src
RUN --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 go build ./cmd/imagemanager && \
    CGO_ENABLED=0 go build ./cmd/networkmanager && \
    CGO_ENABLED=0 go build ./cmd/qemumanager && \
    CGO_ENABLED=0 go build ./cmd/containermanager && \
    CGO_ENABLED=0 go build ./cmd/firecrackermanager && \
    CGO_ENABLED=0 go build ./cmd/metadata && \
    CGO_ENABLED=0 go build ./cmd/terminalserver && \
    CGO_ENABLED=0 go build ./cmd/beanstack && \
    CGO_ENABLED=0 go build ./cmd/supervisor && \
    CGO_ENABLED=0 go build ./cmd/certutil && \
    go build ./cmd/controlplane && \
    go build ./cmd/agent

FROM scratch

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
