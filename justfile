#!/usr/bin/env just --justfile

install-requirements:
    @if [ "$(uname)" = "Darwin" ]; then \
        brew install protobuf; \
    elif [ "$(uname)" = "Linux" ]; then \
        URL="https://github.com/protocolbuffers/protobuf/releases/download/v33.1/protoc-33.1-linux-x86_64.zip"; \
        curl -OL "$$URL"; \
        sudo unzip -o protoc-33.1-linux-x86_64.zip -d /usr/local bin/protoc include/*; \
        rm -f protoc-33.1-linux-x86_64.zip; \
    else \
        echo "Unsupported OS: $(uname)"; \
        exit 1; \
    fi


    go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

grpc-generate:
    rm -rf ./api/*
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/qemumanager -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/networkmanager -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/agent/management -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/agent/qemu -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/agent/bridge -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/controlplane/northbound -name '*.proto') $(find ./api_proto/types -name '*.proto')
    protoc --proto_path=./api_proto --go_out=./api --go_opt=paths=source_relative --go-grpc_out=./api --go-grpc_opt=paths=source_relative $(find ./api_proto/controlplane/southbound -name '*.proto') $(find ./api_proto/types -name '*.proto')
    sed -i -e '1h;2,$H;$!d;g' -re 's|// versions.+// source:|// source:|' $(find ./api -name '*.pb.go')
