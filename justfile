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
    protoc --proto_path=./internal/agent/proto --go_out=./internal/agent/proto/ --go_opt=paths=source_relative --go-grpc_out=./internal/agent/proto/ --go-grpc_opt=paths=source_relative agent.proto
    protoc --proto_path=./internal/controlPlane/northbound --go_out=./internal/controlPlane/northbound/ --go_opt=paths=source_relative --go-grpc_out=./internal/controlPlane/northbound/ --go-grpc_opt=paths=source_relative northbound.proto
    protoc --proto_path=./internal/controlPlane/southbound --go_out=./internal/controlPlane/southbound/ --go_opt=paths=source_relative --go-grpc_out=./internal/controlPlane/southbound/ --go-grpc_opt=paths=source_relative southbound.proto
