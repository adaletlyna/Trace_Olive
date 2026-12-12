#!/usr/bin/env bash
# Stage 3: genesis block (SmartBFT, V3_0), start 4 orderers + 4 peers, join them to channel traceolive.
set -euo pipefail
source "$(dirname "$0")/env.sh"

[ -f "$BUILD/tls-bundle.pem" ] || die "run 20-enroll.sh first"

log "Channel genesis block"
mkdir -p "$BUILD/channel-artifacts"
BLOCK="$BUILD/channel-artifacts/$CHANNEL.block"
FABRIC_CFG_PATH="$BUILD" configtxgen -profile TraceOliveBFT -outputBlock "$BLOCK" -channelID "$CHANNEL"
INSPECT=$(FABRIC_CFG_PATH="$BUILD" configtxgen -inspectBlock "$BLOCK" 2>/dev/null || true)
echo "$INSPECT" | grep -q '"V3_0"' && ok "channel capability V3_0" || bad "V3_0 not found in genesis block"
echo "$INSPECT" | grep -q '"BFT"' && ok "consensus type BFT" || bad "BFT not found in genesis block"
[ "$FAILS" -eq 0 ] || die "genesis block checks failed"

log "Start orderers and peers"
svc=()
for o in "${PEER_ORGS[@]}"; do svc+=("orderer.$(dom "$o")" "peer0.$(dom "$o")"); done
docker compose -f "$BUILD/compose.yaml" up -d "${svc[@]}"

log "Join the 4 orderers (channel participation API)"
for o in "${PEER_ORGS[@]}"; do
  echo -n "orderer.$o admin API "
  for i in $(seq 1 30); do
    if osn "$o" channel list >/dev/null 2>&1; then echo "up"; break; fi
    echo -n "."; sleep 1
    [ "$i" -eq 30 ] && die "orderer.$o admin API not reachable (docker logs orderer.$(dom "$o"))"
  done
  osn "$o" channel join --channelID "$CHANNEL" --config-block "$BLOCK"
  echo
done
echo "waiting for the BFT view to settle..."; sleep 10

log "Join the 4 peers"
for o in "${PEER_ORGS[@]}"; do
  use "$o" admin
  for i in 1 2 3 4 5; do
    if peer channel join -b "$BLOCK" >/dev/null 2>&1; then break; fi
    sleep 3
    [ "$i" -eq 5 ] && die "peer0.$o could not join (docker logs peer0.$(dom "$o"))"
  done
  ok "peer0.$o joined $CHANNEL"
done
sleep 5
for o in "${PEER_ORGS[@]}"; do echo "$o height: $(height "$o")"; done
