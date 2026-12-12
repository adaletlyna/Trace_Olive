#!/usr/bin/env bash
# Stage 6: private data collection tests (needs pdcsmoke deployed with collections_config.json).
set -uo pipefail
source "$(dirname "$0")/env.sh"
export CCN=pdcsmoke
COL="labReports_${MSP[lab]}"
KEY="report-001"
VAL="FA=0.30;PV=7.1;K232=1.90;K270=0.15;dK=0.004"      # TEST-ONLY sample record
VALB64=$(printf '%s' "$VAL" | base64 -w0)
VALHASH=$(printf '%s' "$VAL" | sha256sum | cut -d' ' -f1)
J() { printf '{"function":"%s","Args":[%s]}' "$1" "$2"; }

poll() { # poll <cmd...>  -> run until success (private data arrives a few seconds after commit)
  local i; for i in $(seq 1 20); do
    if out=$("$@" 2>&1); then echo "$out"; return 0; fi; sleep 2; done; echo "$out"; return 1
}

log "P0  collections are part of the committed definition"
use coop admin
out=$(peer lifecycle chaincode querycommitted -C "$CHANNEL" -n pdcsmoke 2>&1 || true)
echo "$out" | grep -q 'Sequence' && ok "pdcsmoke committed" || bad "pdcsmoke not committed: $out"
for o in "${PEER_ORGS[@]}"; do
  [ "$(docker inspect -f '{{.State.Running}}' "peer0${o}_pdcsmoke_ccaas" 2>/dev/null)" = true ] \
    && ok "peer0${o}_pdcsmoke_ccaas running" || bad "peer0${o}_pdcsmoke_ccaas not running"
done

log "P1  private write by the LAB, endorsed only by the member peers (lab + authority)"
H0=$(height coop)
if out=$(TRANSIENT='{"value":"'"$VALB64"'"}' txn lab app "$(J PutPrivate "\"$COL\",\"$KEY\"")" lab authority); then
  ok "private record written (collection $COL)"
else bad "private write failed: $out"; fi
sleep 6
H1=$(height coop)

log "P2  members can read the payload"
if out=$(poll qry lab lab app "$(J GetPrivate "\"$COL\",\"$KEY\"")") && [ "$out" = "$VAL" ]; then ok "lab reads it on its own peer"; else bad "lab read: $out"; fi
if out=$(poll qry authority authority app "$(J GetPrivate "\"$COL\",\"$KEY\"")") && [ "$out" = "$VAL" ]; then ok "authority reads it on its own peer (gossip delivered it)"; else bad "authority read: $out"; fi

log "P3  non-members cannot read the payload"
for pair in "coop coop" "mill mill" "coop bottler" "coop lab"; do
  set -- $pair
  if out=$(qry "$1" "$2" app "$(J GetPrivate "\"$COL\",\"$KEY\"")"); then
    bad "client of $2 on peer of $1 READ the private record: $out"
  else ok "client of $2 on peer of $1 refused"; fi
done

log "P4  the HASH of the private record is visible to every organization"
for o in coop mill; do
  out=$(qry "$o" "$o" app "$(J GetPrivateHash "\"$COL\",\"$KEY\"")" || true)
  [ "$out" = "$VALHASH" ] && ok "$o sees the correct SHA-256" || bad "$o hash: $out"
done

log "P5  confidentiality on the channel: the plaintext is not in any block written by the private write"
leak=0
for n in $(seq "$H0" "$((H1 - 1))"); do
  use coop admin
  # shellcheck disable=SC2046
  peer channel fetch "$n" "$BUILD/blk.$n" -c "$CHANNEL" $(ordargs coop) >/dev/null 2>&1 || true
  [ -f "$BUILD/blk.$n" ] && grep -aq "PV=7.1" "$BUILD/blk.$n" && leak=1
done
[ "$leak" -eq 0 ] && ok "no plaintext in blocks $H0..$((H1 - 1))" || bad "plaintext found in a block"

log "P6  public second step endorsed by 3 of 4 (including NON-members) using only the hash"
if out=$(txn lab app "$(J CertifyIfHashMatches "\"$COL\",\"$KEY\",\"$VALHASH\"")" coop mill lab); then
  ok "certification committed with endorsers coop, mill, lab"
else bad "certify: $out"; fi
out=$(poll qry coop coop app "$(J GetPublic "\"certified:$KEY\"")") && [ "$out" = "$VALHASH" ] \
  && ok "public state holds only the hash" || bad "public state: $out"

log "P7  wrong report hash is rejected"
if out=$(txn lab app "$(J CertifyIfHashMatches "\"$COL\",\"$KEY\",\"$(printf 'x%.0s' $(seq 64))\"")" coop mill lab 2>&1); then
  bad "mismatching hash was ACCEPTED"
else ok "mismatch rejected: $(echo "$out" | grep -o 'does not match[^"]*' | head -1)"; fi

log "P8  a non-member organization cannot write the collection"
if out=$(TRANSIENT='{"value":"'"$VALB64"'"}' txn bottler app "$(J PutPrivate "\"$COL\",\"intruder\"")" lab authority 2>&1); then
  bad "bottler wrote to $COL"
else ok "bottler refused: $(echo "$out" | grep -oE 'does not have write access[^"]*|not a member[^"]*' | head -1)"; fi

echo
if [ "$FAILS" -eq 0 ]; then printf '\033[1;32mPDC CHECKS: ALL PASSED\033[0m\n'; else printf '\033[1;31mPDC CHECKS: %s FAILED\033[0m\n' "$FAILS"; exit 1; fi
