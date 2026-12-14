#!/usr/bin/env bash
# M6 build gate: indexer (Go) and zkbench (in the chaincode module).
set -euo pipefail
R="${TRACE_ROOT:-$HOME/TraceOlive}"
cd "$R/indexer";  go mod tidy; go vet ./...; go build -o indexer .
grep -E 'pgx|fabric-gateway' go.mod
cd "$R/chaincode/trace-olive"; go mod tidy; go vet ./...; go build -o bin/zkbench ./cmd/zkbench
echo "M6 build gate: OK"
