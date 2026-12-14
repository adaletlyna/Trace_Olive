#!/usr/bin/env bash
# M4 compile gate, run BEFORE deploying: tidy, vet, build, unit-test the circuit, build the lab tools,
# run the (prototype, single-party) Groth16 setup.
set -euo pipefail
SRC="${CC_SRC_M4:-$HOME/TraceOlive/chaincode/trace-olive}"
cd "$SRC"
echo "== go version";            go version
echo "== go mod tidy";           go mod tidy
echo "== go vet";                go vet ./...
echo "== go build";              go build ./...
echo "== circuit unit tests";    go test ./zkcircuit/ -count=1
mkdir -p bin zk-artifacts
go build -o bin/zksetup ./cmd/zksetup
go build -o bin/zkprove ./cmd/zkprove
if [ ! -f zk-artifacts/vk.bin ] || [ ! -f zk-artifacts/pk.bin ]; then
  echo "== zksetup (single-party, prototype only)"
  ./bin/zksetup -out zk-artifacts
fi
sha256sum zk-artifacts/vk.bin
echo "M4 build gate: OK"
