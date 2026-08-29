#!/usr/bin/env just --justfile

build-all:
    rm -rf build
    mkdir -p build
    podman build . -o build

build-os:
    mkosi -C mkosi build --force

copy-to-beansnack:
    scp build/beanstack-{networkmanager,qemumanager,agent,metadata,metadata-relay,dhcp,terminalserver,dhcpclient} root@beansnack:/usr/local/bin

install-requirements:
    #!/usr/bin/env sh
    if [ "$(uname)" = "Darwin" ]; then
        brew install protobuf;
    elif [ "$(uname)" = "Linux" ]; then
        nix profile install nixpkgs#protobuf nixpkgs#protoc-gen-go nixpkgs#protoc-gen-go-grpc
        nix profile install nixpkgs#bats
    else
        echo "Unsupported OS: $(uname)";
        exit 1;
    fi

bpf:
    go generate ./internal/networkmanager/bpf

install:
    sudo mkdir -p /usr/local/bin
    sudo find /usr/local/bin -maxdepth 1 -name 'beanstack*' -delete
    sudo cp build/* /usr/local/bin/
    sudo mkdir -p /usr/local/lib/beanstack
    sudo find /usr/local/lib/beanstack -maxdepth 1 -name 'beanstack-*' -delete
    sudo mv /usr/local/bin/beanstack-guest-initramfs.img /usr/local/lib/beanstack/
    sudo mkdir -p /usr/local/lib/systemd/system
    sudo find /usr/local/lib/systemd/system -maxdepth 1 -name 'beanstack-*' -delete
    sudo cp systemd/beanstack* /usr/local/lib/systemd/system/
    sudo mkdir -p /usr/local/lib/tmpfiles.d
    sudo cp systemd/tmpfiles.d/beanstack.conf /usr/local/lib/tmpfiles.d/
    sudo systemctl daemon-reload

install-dev: install
    sudo systemd-tmpfiles --create
    sudo rm -rf /etc/beanstack
    sudo mkdir /etc/beanstack
    sudo cp ./cmd/agent/config.yaml /etc/beanstack/agent.yaml
    sudo cp ./cmd/containermanager/config.yaml /etc/beanstack/containermanager.yaml
    sudo cp ./cmd/microvmmanager/config.yaml /etc/beanstack/microvmmanager.yaml
    sudo cp ./cmd/qemumanager/config.yaml /etc/beanstack/qemumanager.yaml
    sudo cp ./cmd/networkmanager/config.yaml /etc/beanstack/networkmanager.yaml
    sudo cp ./cmd/volumeservice/config.yaml /etc/beanstack/volumeservice.yaml
    sudo cp ./cmd/storagemanager/config.yaml /etc/beanstack/storagemanager.yaml
    sudo cp ./cmd/metadata/config.yaml /etc/beanstack/metadata.yaml
    sudo cp ./cmd/dhcp/config.yaml /etc/beanstack/dhcp.yaml
    sudo cp ./cmd/dns/config.yaml /etc/beanstack/dns.yaml
    sudo cp ./cmd/metadata-relay/config.yaml /etc/beanstack/metadata-relay.yaml
    sudo cp ./cmd/controlplane/config.yaml /etc/beanstack/controlplane.yaml
    sudo cp ./cmd/supervisor/config.yaml /etc/beanstack/supervisor.yaml

start-dev:
    #!/usr/bin/env sh
    podman compose up -d
    sudo rm -rf /sys/fs/bpf/beanstack
    sudo systemctl start beanstack.target
    sleep 2
    sudo systemctl start beanstack-controlplane
    sleep 2
    beanstack profile discover local --force
    if [ ! -f /etc/beanstack/node.yaml ]; then
        beanstack cluster node join localhost --node-fingerprint $(/usr/local/bin/beanstack-certutil certificate fingerprint -n -c /etc/beanstack/agent-root.crt)
    fi

stop-dev:
    sudo systemctl stop beanstack.target beanstack-controlplane
    sudo pkill beanstack-term 2> /dev/null || true
    podman compose stop 2> /dev/null || true

down-dev: stop-dev
    sudo pkill qemu 2> /dev/null || true
    podman compose down 2> /dev/null || true
    sudo rm /var/lib/beanstack/agent.db 2> /dev/null || true
    sudo rm /etc/beanstack/node.yaml 2> /dev/null || true
    sudo rm -rf /var/lib/beanstack/vms/ 2> /dev/null || true
    sudo rm -rf /var/lib/beanstack/images 2> /dev/null || true
    sudo rm -rf /var/lib/beanstack/volumes 2> /dev/null || true
    sudo rm -rf /run/beanstack 2> /dev/null || true

integration-test:
    bats --filter-tags '!ceph' test/integration/*.bats

integration-test-ceph:
    bats --filter-tags 'ceph' test/integration/*.bats

grpc-generate:
    find ./api -name '*.pb.go' -delete
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/osmanager -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/supervisor -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/qemumanager -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/containermanager -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/microvmmanager -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/volumeservice -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/storagemanager -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/networkmanager -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/agent/management -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/agent/qemu -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/agent/microvm -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/agent/container -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/agent/metadata -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/agent/dhcp -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/agent/dns -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/agent/terminal -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/controlplane/northbound -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/controlplane/southbound -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/controlplane/cluster -name '*.proto') $(find ./api_proto/types -name '*.proto')
    sed -i -e '1h;2,$H;$!d;g' -re 's|// versions.+// source:|// source:|' $(find ./api -name '*.pb.go')
