#!/usr/bin/env bash
set -euo pipefail

export GOWORK=off GOTOOLCHAIN=local
cd "$(dirname "$0")"

go generate ./...
git diff --exit-code -- features service store/tables store/queries openapi.json client.ts topology.mmd anatomy.html || {
  echo "generated artifacts are out of date; commit the updated outputs" >&2
  exit 1
}

go build ./...
go vet ./...
go tool mtc check --fail-on ERROR
go test -race -count=1 -p 1 ./...
echo "VERIFY PASSED"
