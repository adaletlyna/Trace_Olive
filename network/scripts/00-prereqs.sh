#!/usr/bin/env bash
# Read-only checks. Changes nothing.
set -uo pipefail
source "$(dirname "$0")/env.sh"

log "Tools"
for t in peer configtxgen osnadmin fabric-ca-client docker python3 openssl; do
  if command -v "$t" >/dev/null 2>&1; then ok "$t found"; else bad "$t NOT found (PATH has $FS/bin)"; fi
done
peer version 2>/dev/null | grep -E 'Version' | head -1
fabric-ca-client version 2>/dev/null | grep -E 'Version' | head -1
docker compose version | head -1

log "Images (must already exist locally; nothing is pulled)"
for i in hyperledger/fabric-peer:3.1.5 hyperledger/fabric-orderer:3.1.5 hyperledger/fabric-ca:1.5.17 zkpverifier_ccaas_image:latest; do
  if docker image inspect "$i" >/dev/null 2>&1; then ok "$i"; else bad "$i missing"; fi
done

log "Files"
[ -d "$FS/test-network/compose/docker/peercfg" ] && ok "peer core.yaml folder" || bad "peercfg folder missing under $FS"
[ -f "$CC_SRC/Dockerfile" ] && ok "chaincode source $CC_SRC" || bad "chaincode source missing: $CC_SRC"
for f in vk.bin proof_good.bin public_good.bin public_bad.bin proof_tampered.bin; do
  [ -f "$ARTIFACTS/$f" ] && ok "artifact $f" || bad "artifact missing: $ARTIFACTS/$f (run zkp-spike/gen)"
done

log "Host ports that the new network needs"
for p in 7054 8054 9054 10054 11054 12054 13054 17050 17051 17053 17060 17061 17063 17070 17071 17073 17080 17081 17083; do
  if ss -ltn 2>/dev/null | awk '{print $4}' | grep -q ":$p\$"; then bad "port $p already in use"; fi
done
echo "(no FAIL lines above = ports free)"

log "Old test network"
docker ps --format '{{.Names}}' | grep -E 'example.com|zkpverifier_ccaas|basic_ccaas' || echo "none running"
echo "If listed: it does not conflict (different ports), but it uses memory. Stop it with:"
echo "  docker stop \$(docker ps -q --filter network=fabric_test)"

[ "$FAILS" -eq 0 ] && echo && echo "PREREQS OK" || { echo; echo "PREREQS: $FAILS problem(s)"; exit 1; }
