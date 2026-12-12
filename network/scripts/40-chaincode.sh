#!/usr/bin/env bash
# Stage 4: deploy a chaincode as CCaaS on all 4 peers.
#   ./40-chaincode.sh                                   -> zkpverifier (M2 verifier, no collections)
#   ./40-chaincode.sh pdcsmoke $NET/cc/pdcsmoke $BUILD/collections_config.json
# Lifecycle rule under test: 2 approvals are NOT enough, 3 of 4 peer organizations commit.
set -euo pipefail
source "$(dirname "$0")/env.sh"

CCX="${1:-$CC}"; SRC="${2:-$CC_SRC}"; COLL="${3:-}"
COLLARGS=(); [ -z "$COLL" ] || COLLARGS=(--collections-config "$COLL")
PK="$BUILD/cc/$CCX"; mkdir -p "$PK"; cd "$PK"
LABEL="${CCX}_${CC_VER}"
[ -f "$SRC/Dockerfile" ] || die "no Dockerfile in $SRC"
[ -z "$COLL" ] || [ -f "$COLL" ] || die "collections file not found: $COLL"

log "[$CCX] Package (one package for all orgs: the peer name is substituted from the peer's builder config)"
cat > connection.json <<EOF
{ "address": "{{.peername}}_${CCX}_ccaas:9999", "dial_timeout": "10s", "tls_required": false }
EOF
echo "{\"type\":\"ccaas\",\"label\":\"$LABEL\"}" > metadata.json
tar cfz code.tar.gz connection.json
tar cfz "$CCX.tgz" metadata.json code.tar.gz
use coop admin
PKGID=$(peer lifecycle chaincode calculatepackageid "$CCX.tgz")
echo "package id: $PKGID"

log "[$CCX] Build chaincode image (Go version comes from the Dockerfile)"
docker build -q -t "${CCX}_ccaas_image:latest" --build-arg CC_SERVER_PORT=9999 "$SRC" >/dev/null
ok "image ${CCX}_ccaas_image:latest"

log "[$CCX] Install on the 4 peers and start the 4 chaincode containers"
for o in "${PEER_ORGS[@]}"; do
  use "$o" admin
  peer lifecycle chaincode install "$PK/$CCX.tgz" || true   # already installed is fine
  docker rm -f "peer0${o}_${CCX}_ccaas" >/dev/null 2>&1 || true
  docker run -d --name "peer0${o}_${CCX}_ccaas" --network trace_net \
    -e CHAINCODE_SERVER_ADDRESS=0.0.0.0:9999 -e CHAINCODE_ID="$PKGID" -e CORE_CHAINCODE_ID_NAME="$PKGID" \
    "${CCX}_ccaas_image:latest" >/dev/null
  ok "peer0.$o: installed, container peer0${o}_${CCX}_ccaas started"
done

approve() {
  use "$1" admin
  # shellcheck disable=SC2046
  peer lifecycle chaincode approveformyorg $(ordargs coop) --channelID "$CHANNEL" --name "$CCX" \
    --version "$CC_VER" --package-id "$PKGID" --sequence "$CC_SEQ" --signature-policy "$POLICY" "${COLLARGS[@]}"
}
commit_with() { # commit_with <orgs...>
  use "${1}" admin
  local args=() e
  for e in "$@"; do args+=(--peerAddresses "localhost:${PEERPORT[$e]}" --tlsRootCertFiles "$(peertls "$e")"); done
  # shellcheck disable=SC2046
  peer lifecycle chaincode commit $(ordargs coop) --channelID "$CHANNEL" --name "$CCX" \
    --version "$CC_VER" --sequence "$CC_SEQ" --signature-policy "$POLICY" "${COLLARGS[@]}" "${args[@]}"
}

log "[$CCX] Approvals: coop and mill only"
approve coop; approve mill; sleep 6
log "[$CCX] Negative test: commit with only 2 approvals must be refused"
if commit_with coop mill >/dev/null 2>&1; then
  bad "commit succeeded with 2 of 4 approvals - lifecycle policy is NOT 3 of 4"
else
  ok "commit refused with 2 of 4 approvals"
fi

log "[$CCX] Third approval (lab), then commit"
approve lab; sleep 6
commit_with coop mill lab
sleep 6
log "[$CCX] Fourth approval (authority): a peer can only endorse a chaincode its organization has approved"
approve authority; sleep 6
use coop admin
peer lifecycle chaincode querycommitted -C "$CHANNEL" -n "$CCX"
ok "$CCX committed at sequence $CC_SEQ"
[ "$FAILS" -eq 0 ] || exit 1
