#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
TOOLS_DIR="$ROOT_DIR/.tools"
PROTOC_BIN="$TOOLS_DIR/protoc/bin/protoc"

if ! command -v protoc >/dev/null 2>&1; then
  if [ ! -x "$PROTOC_BIN" ]; then
    mkdir -p "$TOOLS_DIR"
    OS=$(uname -s | tr '[:upper:]' '[:lower:]')
    ARCH=$(uname -m)
    if [ "$OS" = "darwin" ] && [ "$ARCH" = "arm64" ]; then
      PROTOC_ZIP="protoc-27.2-osx-aarch_64.zip"
    elif [ "$OS" = "darwin" ]; then
      PROTOC_ZIP="protoc-27.2-osx-x86_64.zip"
    elif [ "$ARCH" = "x86_64" ]; then
      PROTOC_ZIP="protoc-27.2-linux-x86_64.zip"
    else
      PROTOC_ZIP="protoc-27.2-linux-aarch_64.zip"
    fi
    curl -sSL -o "$TOOLS_DIR/protoc.zip" "https://github.com/protocolbuffers/protobuf/releases/download/v27.2/$PROTOC_ZIP"
    rm -rf "$TOOLS_DIR/protoc"
    unzip -q "$TOOLS_DIR/protoc.zip" -d "$TOOLS_DIR/protoc"
  fi
  export PATH="$TOOLS_DIR/protoc/bin:$PATH"
fi

export PATH="$(go env GOPATH)/bin:$PATH"

go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.34.2

go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.4.0

PROTO_DIR="$ROOT_DIR/proto"

protoc -I "$PROTO_DIR" \
  --go_out="$PROTO_DIR" --go_opt=paths=source_relative \
  --go-grpc_out="$PROTO_DIR" --go-grpc_opt=paths=source_relative \
  auth/auth.proto chat/chat.proto call/call.proto ai/ai.proto common/common.proto contacts/contacts.proto
