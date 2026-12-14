#!/usr/bin/env bash
# M5 build gate: gateway (Go) and Flask app (Python venv).
set -euo pipefail
R="${TRACE_ROOT:-$HOME/TraceOlive}"
cd "$R/gateway"
echo "== gateway: go mod tidy / vet / build"
go mod tidy
go vet ./...
go build -o gateway .
grep -E 'fabric-gateway|google.golang.org/grpc ' go.mod
cd "$R/app"
echo "== app: python venv"
python3 -m venv .venv
.venv/bin/pip install -q -r requirements.txt
.venv/bin/python -c "import flask, segno; print('flask', flask.__version__, 'segno', segno.__version__)"
echo "M5 build gate: OK"
