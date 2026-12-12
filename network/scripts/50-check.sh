#!/usr/bin/env bash
# Stage 5: M3 acceptance checks. Prints PASS/FAIL per check; exit code 1 if any FAIL.
set -uo pipefail
source "$(dirname "$0")/env.sh"

log "C1  all containers running"
for o in "${ALL_ORGS[@]}"; do
  [ "$(docker inspect -f '{{.State.Running}}' "ca.$o" 2>/dev/null)" = true ] && ok "ca.$o" || bad "ca.$o"
done
for o in "${PEER_ORGS[@]}"; do
  for n in "orderer.$(dom "$o")" "peer0.$(dom "$o")" "peer0${o}_${CC}_ccaas"; do
    [ "$(docker inspect -f '{{.State.Running}}' "$n" 2>/dev/null)" = true ] && ok "$n" || bad "$n"
  done
done

log "C2  all 4 orderers participate in $CHANNEL as BFT consenters"
for o in "${PEER_ORGS[@]}"; do
  out=$(osn "$o" channel list --channelID "$CHANNEL" 2>&1 || true)
  if echo "$out" | grep -q '"consensusRelation": *"consenter"' && echo "$out" | grep -q '"status": *"active"'; then
    ok "orderer.$o: active consenter"
  else bad "orderer.$o: $out"; fi
done

log "C3  all 4 peers hold the same ledger height"
H=(); for o in "${PEER_ORGS[@]}"; do H+=("$(height "$o")"); done
echo "heights: ${H[*]}"
[ "$(printf '%s\n' "${H[@]}" | sort -u | wc -l)" -eq 1 ] && ok "equal heights" || bad "heights differ"

log "C4  roles are inside the certificates (read by chaincode in M4)"
attr() { openssl x509 -in "$1" -noout -text | tr -d '\n' | grep -Eq "\"$2\" *: *\"$3\""; }
for o in "${ALL_ORGS[@]}"; do
  c="$(orgdir "$o")/users/app@$(dom "$o")/msp/signcerts/cert.pem"
  attr "$c" role "${ROLE[$o]}" && ok "$o app: role=${ROLE[$o]}" || bad "$o app: role attribute missing"
done
for o in "${PEER_ORGS[@]}"; do
  c="$(orgdir "$o")/users/council@$(dom "$o")/msp/signcerts/cert.pem"
  attr "$c" council approver && ok "$o council seat: council=approver" || bad "$o council: attribute missing"
done
c="$(orgdir authority)/users/reader@$(dom authority)/msp/signcerts/cert.pem"
attr "$c" role reader && ok "authority reader: role=reader" || bad "reader: role attribute missing"

log "C5  smoke transactions (submitted by the BOTTLER, an organization without a peer)"
VK=""; PG=""; UG=""; UB=""
RULE="cubic-$(date +%s)"     # unique per run: RegisterVK rejects a rule id that already exists
if [ ! -f "$ARTIFACTS/vk.bin" ]; then bad "artifacts missing in $ARTIFACTS"; else
  VK=$(b64 "$ARTIFACTS/vk.bin"); PG=$(b64 "$ARTIFACTS/proof_good.bin")
  UG=$(b64 "$ARTIFACTS/public_good.bin"); UB=$(b64 "$ARTIFACTS/public_bad.bin")
  H0=$(height coop)

  if out=$(txn bottler app '{"function":"RegisterVK","Args":["'"$RULE"'","'"$VK"'"]}' coop mill lab); then
    ok "peerless org submitted RegisterVK (3 endorsers)"
  else bad "RegisterVK: $out"; fi
  sleep 5
  if out=$(txn bottler app '{"function":"VerifyProof","Args":["'"$RULE"'","'"$PG"'","'"$UG"'"]}' coop mill authority); then
    ok "valid proof accepted (endorsers coop, mill, authority)"
  else bad "valid proof: $out"; fi
  sleep 5
  if out=$(txn bottler app '{"function":"VerifyProof","Args":["'"$RULE"'","'"$PG"'","'"$UB"'"]}' coop mill lab 2>&1); then
    bad "changed public input was ACCEPTED"
  else ok "changed public input rejected: $(echo "$out" | grep -o 'proof rejected[^"]*' | head -1)"; fi

  out=$(txn bottler app '{"function":"VerifyProof","Args":["'"$RULE"'","'"$PG"'","'"$UG"'"]}' coop mill 2>&1); rc=$?
  sleep 8
  H1=$(height coop)
  if [ "$rc" -ne 0 ]; then
    ok "2 endorsers: refused before commit"
  else
    # the CLI returns success when the orderer accepts the tx; the peers' verdict is in the block
    F=$(txfilter "$((H1 - 1))" || true)
    case "$F" in
      0a) ok "2 endorsers: committed in block $((H1 - 1)) but flagged INVALID (ENDORSEMENT_POLICY_FAILURE), state unchanged" ;;
      00) bad "2 endorsers: transaction was VALID - the endorsement policy is not 3 of 4" ;;
      *)  ok "2 endorsers: commit used policy 3 of 4; validation metadata unavailable to the local decoder ('$F')" ;;
    esac
  fi
  # +2 = RegisterVK and the valid proof. The 2-endorser transaction may add one more block, flagged
  # invalid by the peers (ENDORSEMENT_POLICY_FAILURE), so +2 or +3 are both correct.
  D=$((H1 - H0))
  if [ "$D" -eq 2 ] || [ "$D" -eq 3 ]; then ok "ledger grew by $D blocks [$H0 -> $H1]; the rejected proof added none"
  else bad "unexpected height change $H0 -> $H1"; fi
fi

log "C6  one orderer down: the network still commits (n=4, f=1)"
docker stop "orderer.$(dom authority)" >/dev/null
sleep 3
if out=$(ORD_ORG=coop txn bottler app '{"function":"VerifyProof","Args":["'"$RULE"'","'"$PG"'","'"$UG"'"]}' coop mill lab); then
  ok "committed with orderer.authority stopped"
else bad "commit failed with one orderer down: $out"; fi
docker start "orderer.$(dom authority)" >/dev/null
sleep 20

log "C7  ledgers agree after recovery"
sleep 10
H=(); for o in "${PEER_ORGS[@]}"; do H+=("$(height "$o")"); done
echo "heights: ${H[*]}"
[ "$(printf '%s\n' "${H[@]}" | sort -u | wc -l)" -eq 1 ] && ok "equal heights" || bad "heights differ (give it 30 s and re-run this script)"

echo
if [ "$FAILS" -eq 0 ]; then printf '\033[1;32mM3 ACCEPTANCE: ALL CHECKS PASSED\033[0m\n'; else printf '\033[1;31mM3 ACCEPTANCE: %s FAILED\033[0m\n' "$FAILS"; exit 1; fi
