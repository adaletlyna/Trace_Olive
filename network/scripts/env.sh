#!/usr/bin/env bash
# Shared settings and helpers. Source this file; do not execute it.
NET="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FS="${FS:-$HOME/trace-olive/fabric-samples}"
BUILD="$NET/build"
CHANNEL=traceolive
CC=zkpverifier            # M3 smoke chaincode (the M2 verifier). Replaced by the scenario chaincode in M4.
CC_VER=1.0
CC_SEQ="${CC_SEQ:-1}"
CC_SRC="${CC_SRC:-$HOME/TraceOlive/chaincode/zkp-verifier-spike}"
ARTIFACTS="${ARTIFACTS:-$HOME/TraceOlive/zkp-spike/artifacts}"

export PATH="$FS/bin:$PATH"
export FABRIC_CFG_PATH="$FS/config"
export FABRIC_LOGGING_SPEC=error

[ -f "$BUILD/orgs.sh" ] || python3 "$NET/topology.py" all >/dev/null
# shellcheck disable=SC1091
source "$BUILD/orgs.sh"

POLICY="OutOf(3"
for _o in "${PEER_ORGS[@]}"; do POLICY+=",'${MSP[$_o]}.peer'"; done
POLICY+=")"

FAILS=0
log()  { printf '\n\033[1;34m== %s\033[0m\n' "$*"; }
ok()   { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
bad()  { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; FAILS=$((FAILS+1)); }
die()  { printf '\033[1;31mERROR\033[0m %s\n' "$*" >&2; exit 1; }

dom()    { echo "$1.trace.local"; }
orgdir() { echo "$BUILD/organizations/$(dom "$1")"; }
peertls(){ echo "$(orgdir "$1")/peers/peer0.$(dom "$1")/tls/ca.crt"; }

# use <org> [user]  -> point the peer CLI at that org's identity.
# Peerless orgs (bottler, distributor, retailer) talk to the cooperative's peer.
use() {
  local o=$1 u=${2:-admin} pk=$1
  [ -n "${PEERPORT[$o]:-}" ] || pk=coop
  export CORE_PEER_LOCALMSPID="${MSP[$o]}"
  export CORE_PEER_TLS_ENABLED=true
  export CORE_PEER_MSPCONFIGPATH="$(orgdir "$o")/users/$u@$(dom "$o")/msp"
  export CORE_PEER_ADDRESS="localhost:${PEERPORT[$pk]}"
  export CORE_PEER_TLS_ROOTCERT_FILE="$(peertls "$pk")"
}

# ordargs <orderer-org>  -> orderer connection flags
ordargs() {
  echo "-o localhost:${ORDPORT[$1]} --ordererTLSHostnameOverride orderer.$(dom "$1") --tls --cafile $BUILD/tls-bundle.pem"
}

# osn <orderer-org> <osnadmin args...>
osn() {
  local o=$1; shift
  local d; d="$(orgdir "$o")/orderers/orderer.$(dom "$o")/tls"
  osnadmin "$@" -o "localhost:${ADMINPORT[$o]}" --ca-file "$BUILD/tls-bundle.pem" \
    --client-cert "$d/server.crt" --client-key "$d/server.key"
}

# txn <client-org> <client-user> '<json>' <endorser-org>...   (prints output, returns peer exit code)
# Optional env: CCN=<chaincode name> (default $CC), TRANSIENT='{"k":"base64"}', ORD_ORG=<orderer org>
txn() {
  local co=$1 u=$2 json=$3; shift 3
  use "$co" "$u"
  local args=() e
  for e in "$@"; do
    args+=(--peerAddresses "localhost:${PEERPORT[$e]}" --tlsRootCertFiles "$(peertls "$e")")
  done
  [ -z "${TRANSIENT:-}" ] || args+=(--transient "$TRANSIENT")
  # shellcheck disable=SC2046
  peer chaincode invoke $(ordargs "${ORD_ORG:-coop}") -C "$CHANNEL" -n "${CCN:-$CC}" "${args[@]}" -c "$json" 2>&1
}

# qry <peer-org> <client-org> <client-user> '<json>'  -> evaluate on that org's peer, as that client
qry() {
  local po=$1 co=$2 u=$3 json=$4
  use "$co" "$u"
  export CORE_PEER_ADDRESS="localhost:${PEERPORT[$po]}"
  export CORE_PEER_TLS_ROOTCERT_FILE="$(peertls "$po")"
  peer chaincode query -C "$CHANNEL" -n "${CCN:-$CC}" -c "$json" 2>&1
}

# height <peer-org>
height() {
  use "$1" admin
  peer channel getinfo -c "$CHANNEL" 2>&1 | sed -n 's/.*"height":\([0-9]*\).*/\1/p' | head -1
}

b64() { base64 -w0 "$1"; }

# txfilter <block-number> -> hex of the transaction validation flags of that block
# (00 = VALID, 0a = ENDORSEMENT_POLICY_FAILURE). The CLI exit code does NOT show this.
txfilter() {
  use coop admin
  local f="$BUILD/blk.flt.$1"
  # shellcheck disable=SC2046
  peer channel fetch "$1" "$f" -c "$CHANNEL" $(ordargs coop) >/dev/null 2>&1 || return 1
  configtxgen -inspectBlock "$f" 2>/dev/null | python3 -c 'import sys,json,base64; m=json.load(sys.stdin)["metadata"]["metadata"]; print(base64.b64decode(m[2]).hex())'
}
