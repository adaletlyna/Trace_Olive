#!/usr/bin/env bash
# Stage 1: generate configs, start the 7 Fabric CAs (one per organization).
set -euo pipefail
source "$(dirname "$0")/env.sh"

log "Generate orgs.sh, configtx.yaml, compose.yaml"
python3 "$NET/topology.py" all
source "$BUILD/orgs.sh"

log "Peer core.yaml for the containers"
[ -d "$FS/test-network/compose/docker/peercfg" ] || die "peercfg not found under $FS"
rm -rf "$BUILD/peercfg"
cp -r "$FS/test-network/compose/docker/peercfg" "$BUILD/peercfg"

log "Start CAs"
for o in "${ALL_ORGS[@]}"; do mkdir -p "$BUILD/fabric-ca/$o"; done
svc=(); for o in "${ALL_ORGS[@]}"; do svc+=("ca.$o"); done
docker compose -f "$BUILD/compose.yaml" up -d "${svc[@]}"

export FABRIC_CA_CLIENT_HOME="$BUILD/tmp-ca-client"
mkdir -p "$FABRIC_CA_CLIENT_HOME"
for o in "${ALL_ORGS[@]}"; do
  echo -n "waiting for ca.$o "
  for i in $(seq 1 40); do
    if [ -f "$BUILD/fabric-ca/$o/ca-cert.pem" ] && \
       fabric-ca-client getcainfo -u "https://localhost:${CAPORT[$o]}" --caname "ca-$o" \
         --tls.certfiles "$BUILD/fabric-ca/$o/ca-cert.pem" >/dev/null 2>&1; then
      echo "ready"; break
    fi
    echo -n "."; sleep 1
    [ "$i" -eq 40 ] && die "ca.$o did not become ready (docker logs ca.$o)"
  done
done
ok "7 CAs running"
