#!/bin/sh
set -eu

script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
cd "$script_dir"

mkdir -p dist
CGO_ENABLED=0 GOOS=linux go build -trimpath -o dist/keepassxc-proxy-go ./cmd/keepassxc-proxy-go
