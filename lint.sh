#!/usr/bin/env bash
set -euo pipefail

export GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off

cd "$(dirname "$0")"
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT

build_linter() {
    local module=$1 name=$2
    go mod download "$module"
    go build -C "$(go env GOMODCACHE)/$module" -o "$scratch/$name" "./cmd/$name"
}

build_linter github.com/golangci/golangci-lint/v2@v2.16.0 golangci-lint
build_linter honnef.co/go/tools@v0.8.2 staticcheck

"$scratch/golangci-lint" run --config "$PWD/.golangci.yml" ./...
"$scratch/staticcheck" -checks all ./...
echo "LINT PASSED"
