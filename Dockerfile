FROM golang:1.25.5-trixie AS builder

COPY . /src
WORKDIR /src
RUN --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 go build ./cmd/networkmanager && \
    CGO_ENABLED=0 go build ./cmd/qemumanager && \
    CGO_ENABLED=0 go build ./cmd/metadata && \
    CGO_ENABLED=0 go build ./cmd/terminalserver && \
    go build ./cmd/agent

FROM scratch

COPY --from=builder /src/networkmanager /beanstack-networkmanager
COPY --from=builder /src/qemumanager /beanstack-qemumanager
COPY --from=builder /src/agent /beanstack-agent
COPY --from=builder /src/metadata /beanstack-metadata
COPY --from=builder /src/terminalserver /beanstack-terminalserver
