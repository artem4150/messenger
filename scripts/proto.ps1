$ErrorActionPreference = "Stop"

$ROOT_DIR = Split-Path -Parent $PSScriptRoot
$TOOLS_DIR = Join-Path $ROOT_DIR ".tools"
$PROTOC_BIN = Join-Path $TOOLS_DIR "protoc/bin/protoc.exe"

if (-not (Get-Command protoc -ErrorAction SilentlyContinue)) {
    if (-not (Test-Path $PROTOC_BIN)) {
        New-Item -ItemType Directory -Force -Path $TOOLS_DIR | Out-Null
        $PROTOC_ZIP = "protoc-27.2-win64.zip"
        $URL = "https://github.com/protocolbuffers/protobuf/releases/download/v27.2/$PROTOC_ZIP"
        $ZIP_PATH = Join-Path $TOOLS_DIR "protoc.zip"
        
        Write-Host "Downloading protoc..."
        Invoke-WebRequest -Uri $URL -OutFile $ZIP_PATH
        
        $EXTRACT_PATH = Join-Path $TOOLS_DIR "protoc"
        if (Test-Path $EXTRACT_PATH) {
            Remove-Item -Recurse -Force $EXTRACT_PATH
        }
        
        Write-Host "Extracting protoc..."
        Expand-Archive -Path $ZIP_PATH -DestinationPath $EXTRACT_PATH
        Remove-Item $ZIP_PATH
    }
    $PROTOC_PATH = Join-Path $TOOLS_DIR "protoc/bin"
    $env:PATH = "$PROTOC_PATH;$env:PATH"
}

$GOPATH = go env GOPATH
$env:PATH = "$GOPATH\bin;$env:PATH"

Write-Host "Installing protoc-gen-go..."
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.34.2

Write-Host "Installing protoc-gen-go-grpc..."
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.4.0

$PROTO_DIR = Join-Path $ROOT_DIR "proto"
$FILES = @(
    "auth/auth.proto",
    "chat/chat.proto",
    "call/call.proto",
    "ai/ai.proto",
    "common/common.proto",
    "contacts/contacts.proto"
)

Write-Host "Generating code from proto files..."
& protoc -I "$PROTO_DIR" `
  --go_out="$PROTO_DIR" --go_opt=paths=source_relative `
  --go-grpc_out="$PROTO_DIR" --go-grpc_opt=paths=source_relative `
  $FILES
