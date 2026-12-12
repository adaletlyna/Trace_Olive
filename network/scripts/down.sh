#!/usr/bin/env bash
# Remove the Trace Olive network completely (containers, volumes, generated crypto).
set -uo pipefail
source "$(dirname "$0")/env.sh"
[ -f "$BUILD/compose.yaml" ] && docker compose -f "$BUILD/compose.yaml" down --volumes --remove-orphans
for o in "${PEER_ORGS[@]}"; do docker rm -f "peer0${o}_${CC}_ccaas" >/dev/null 2>&1 || true; done
# CA containers wrote root-owned files into build/: delete them through a container
docker run --rm -v "$NET:/data" busybox sh -c 'rm -rf /data/build'
echo "network removed"
