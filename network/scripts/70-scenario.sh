#!/usr/bin/env bash
# M4 end-to-end scenario and negative tests (chaincode "traceolive" must be deployed, see docs/M4-design.md).
set -uo pipefail
source "$(dirname "$0")/env.sh"
export CCN=traceolive
SRC="${CC_SRC_M4:-$HOME/TraceOlive/chaincode/trace-olive}"
ZK="$SRC/zk-artifacts"; PROVE="$SRC/bin/zkprove"; W="$BUILD/m4"; mkdir -p "$W"
RULE="evoo-test"
MAXV="80,200,250,22,10"                       # TEST-ONLY placeholders
RULEJSON='{"freeAcidityMax":80,"peroxideMax":200,"k232Max":250,"k270Max":22,"deltaKMax":10,"testOnly":true}'
PUB3=(coop mill lab)                          # endorsers of public transactions (3 of 4)
[ -x "$PROVE" ] && [ -f "$ZK/vk.bin" ] || die "run scripts/65-m4-build.sh first"

C()  { python3 -c 'import json,sys; print(json.dumps({"function":sys.argv[1],"Args":sys.argv[2:]}))' "$@"; }
jf() { python3 -c 'import sys,json; d=json.load(sys.stdin)
for k in sys.argv[1].split("."): d=d[int(k)] if isinstance(d,list) else d[k]
print(d if not isinstance(d,bool) else str(d).lower())' "$1"; }

# tx_ok <desc> <client-org> <user> <json> <endorser>...   passes if committed with validation flag 00
tx_ok() {
  local d=$1 co=$2 u=$3 j=$4; shift 4
  local h0 h1 i out flt; h0=$(height coop)
  if ! out=$(txn "$co" "$u" "$j" "$@"); then bad "$d :: $(echo "$out" | tail -2)"; return 1; fi
  for i in $(seq 1 30); do h1=$(height coop); [ "${h1:-0}" -gt "$h0" ] && break; sleep 1; done
  if [ "${h1:-0}" -gt "$h0" ]; then ok "$d"; else bad "$d (ledger did not grow: $h0 -> ${h1:-unknown})"; return 1; fi
}
# tx_fail <desc> <regex> <client-org> <user> <json> <endorser>...   passes if rejected with a matching message
tx_fail() {
  local d=$1 pat=$2 co=$3 u=$4 j=$5; shift 5
  local out
  if out=$(txn "$co" "$u" "$j" "$@"); then bad "$d :: was ACCEPTED"; return 1; fi
  if echo "$out" | grep -Eqi -- "$pat"; then ok "$d  [rejected: $pat]"; else bad "$d :: rejected for another reason: $(echo "$out" | tail -2)"; fi
}
# q_has <desc> <substring> <peer-org> <client-org> <user> <json>   polls until the output contains the substring
q_has() {
  local d=$1 sub=$2; shift 2; local i out=""
  for i in $(seq 1 15); do out=$(qry "$@" || true); echo "$out" | grep -Fq -- "$sub" && { ok "$d"; return 0; }; sleep 2; done
  bad "$d :: expected '$sub', got: $(echo "$out" | head -c 300)"; return 1
}
# q_fail <desc> <regex> <peer-org> <client-org> <user> <json>
q_fail() {
  local d=$1 pat=$2; shift 2; local out
  if out=$(qry "$@"); then bad "$d :: query SUCCEEDED: $(echo "$out" | head -c 200)"; return 1; fi
  if echo "$out" | grep -Eqi -- "$pat"; then ok "$d  [refused: $pat]"; else ok "$d  [refused]"; fi
}
tamper() { python3 -c 'import sys,base64; b=bytearray(base64.b64decode(sys.argv[1])); b[len(b)//2]^=1; print(base64.b64encode(bytes(b)).decode())' "$1"; }

# ---------------------------------------------------------------- unique ids per run
RUN=$(date +%m%d%H%M%S)
B1="OB-$RUN-1"; B2="OB-$RUN-2"; R1="R-$RUN-1"; R2="R-$RUN-2"; LOT="LOT-$RUN"
echo "run id $RUN  (batches $B1 $B2, lot $LOT)"
RV=1; EXISTING=$(qry coop coop app "$(C GetActiveRule "$RULE")" || true)
if echo "$EXISTING" | grep -q '"version"'; then
  RV=$(( $(echo "$EXISTING" | jf version) + 1 ))
else
  for v in $(seq 1 20); do
    R=$(qry coop coop app "$(C GetRule "$RULE" "$v")" || true)
    if echo "$R" | grep -q '"version"'; then RV=$((v + 1)); else break; fi
  done
fi
echo "rule $RULE: proposing version $RV"

log "S1  council: rule and verifying key (no Platform MSP; council seats are consortium identities)"
VKB64=$(b64 "$ZK/vk.bin")
tx_ok   "mill proposes $RULE v$RV with its verifying key" mill app "$(C ProposeRule "$RULE" "$RV" "$RULEJSON" "$VKB64")" "${PUB3[@]}"
CH=$(qry coop coop app "$(C GetRule "$RULE" "$RV")" | jf contentHash)
tx_fail "bottler cannot approve a rule" "council|may not call" bottler app "$(C ApproveRule "$RULE" "$RV" "$CH")" "${PUB3[@]}"
tx_fail "approval with a wrong content hash" "content hash" coop council "$(C ApproveRule "$RULE" "$RV" "deadbeef")" "${PUB3[@]}"
tx_fail "a non-council identity (coop app) cannot approve" "council" coop app "$(C ApproveRule "$RULE" "$RV" "$CH")" "${PUB3[@]}"
tx_ok   "council seat of coop approves (1/3)" coop council "$(C ApproveRule "$RULE" "$RV" "$CH")" "${PUB3[@]}"
tx_fail "coop cannot approve twice" "already approved" coop council "$(C ApproveRule "$RULE" "$RV" "$CH")" "${PUB3[@]}"
tx_ok   "council seat of mill approves (2/3)" mill council "$(C ApproveRule "$RULE" "$RV" "$CH")" "${PUB3[@]}"
q_has   "rule is still not active after 2 approvals" '"status":"PROPOSED"' coop coop app "$(C GetRule "$RULE" "$RV")"
tx_ok   "council seat of lab approves (3/3) and activates" lab council "$(C ApproveRule "$RULE" "$RV" "$CH")" "${PUB3[@]}"
q_has   "rule v$RV is ACTIVE" '"status":"ACTIVE"' coop coop app "$(C GetRule "$RULE" "$RV")"

log "S2  oil batches"
tx_ok   "mill registers $B1" mill app "$(C RegisterOilBatch "$B1" 2026-11-20 1000 true)" "${PUB3[@]}"
tx_ok   "mill registers $B2" mill app "$(C RegisterOilBatch "$B2" 2026-11-21 100 true)" "${PUB3[@]}"
tx_fail "cooperative (farmer role) cannot register batches" "may not call" coop app "$(C RegisterOilBatch "OB-X-$RUN" 2026-11-20 10 true)" "${PUB3[@]}"
tx_fail "duplicate batch id" "already exists" mill app "$(C RegisterOilBatch "$B1" 2026-11-20 1000 true)" "${PUB3[@]}"
tx_fail "empty batch id" "invalid" mill app "$(C RegisterOilBatch "" 2026-11-20 10 true)" "${PUB3[@]}"
q_has   "$B1 is PROCESSED" '"state":"PROCESSED"' coop coop app "$(C GetOilBatch "$B1")"

log "S3  bottling is impossible before a verified quality report"
tx_fail "bottler cannot bottle an untested batch" "not TESTED" bottler app "$(C CreateBottledLot "LOT-EARLY-$RUN" "$B1" 10 500 2026-12-01 2028-12-01)" "${PUB3[@]}"

log "S4  laboratory: Groth16 proof, private report, verification inside the chaincode"
if "$PROVE" -dir "$ZK" -batch "$B1" -ruleversion "$RV" -max "$MAXV" -measures "90,95,181,14,4" -report-id "BAD-$RUN" -sample S0 -out "$W/bad" >/dev/null 2>&1; then
  bad "prover produced a proof for a measurement over its threshold"; else ok "prover refuses to prove an over-threshold measurement"; fi
"$PROVE" -dir "$ZK" -batch "$B1" -ruleversion "$RV" -max "$MAXV" -measures "52,95,181,14,4" -report-id "$R1" -sample S-001 -out "$W/r1" >/dev/null || die "prover failed (B1)"
"$PROVE" -dir "$ZK" -batch "$B2" -ruleversion "$RV" -max "$MAXV" -measures "60,100,190,15,5" -report-id "$R2" -sample S-002 -out "$W/r2" >/dev/null || die "prover failed (B2)"
rd() { cat "$W/$1/$2"; }
T1='{"report":"'$(b64 "$W/r1/report.json")'"}'; T2='{"report":"'$(b64 "$W/r2/report.json")'"}'
TRANSIENT="$T1" tx_fail "mill cannot submit a laboratory report" "may not call" mill app "$(C SubmitLabReport "$B1" "$R1" "$RULE" "$RV")" lab authority
TRANSIENT="$T1" tx_fail "report whose commitment belongs to another batch" "commitment does not open" lab app "$(C SubmitLabReport "$B2" "$R1" "$RULE" "$RV")" lab authority
TRANSIENT="$T1" tx_ok   "lab submits private report $R1 (endorsed by lab+authority only)" lab app "$(C SubmitLabReport "$B1" "$R1" "$RULE" "$RV")" lab authority
TRANSIENT="$T2" tx_ok   "lab submits private report $R2" lab app "$(C SubmitLabReport "$B2" "$R2" "$RULE" "$RV")" lab authority

COM1=$(rd r1 commitment.hex); H1=$(rd r1 report.sha256); P1=$(rd r1 proof.b64)
COM2=$(rd r2 commitment.hex); H2=$(rd r2 report.sha256)
cert() { C CertifyQuality "$1" "$2" "$RULE" "$3" "$4" "$5" "$6"; }
tx_fail "wrong report hash" "report hash does not match" lab app "$(cert "$B1" "$R1" "$RV" "$COM1" "$(printf '0%.0s' $(seq 64))" "$P1")" "${PUB3[@]}"
tx_fail "wrong rule version" "not the active" lab app "$(cert "$B1" "$R1" $((RV+1)) "$COM1" "$H1" "$P1")" "${PUB3[@]}"
tx_fail "changed commitment" "commitment does not match" lab app "$(cert "$B1" "$R1" "$RV" "${COM1:0:63}0" "$H1" "$P1")" "${PUB3[@]}"
tx_fail "tampered proof" "proof rejected|cannot decode" lab app "$(cert "$B1" "$R1" "$RV" "$COM1" "$H1" "$(tamper "$P1")")" "${PUB3[@]}"
tx_fail "proof of $B1 replayed on $B2" "proof rejected" lab app "$(cert "$B2" "$R2" "$RV" "$COM2" "$H2" "$P1")" "${PUB3[@]}"
tx_fail "mill cannot certify quality" "may not call" mill app "$(cert "$B1" "$R1" "$RV" "$COM1" "$H1" "$P1")" "${PUB3[@]}"
tx_fail "claim without a private report" "no private report" lab app "$(cert "$B1" "NOREP-$RUN" "$RV" "$COM1" "$H1" "$P1")" "${PUB3[@]}"
q_has   "after all rejections $B1 is still PROCESSED" '"state":"PROCESSED"' coop coop app "$(C GetOilBatch "$B1")"
tx_ok   "lab certifies $B1: proof verified by 3 peers" lab app "$(cert "$B1" "$R1" "$RV" "$COM1" "$H1" "$P1")" "${PUB3[@]}"
q_has   "$B1 is TESTED with zkpVerified" '"state":"TESTED"' mill mill app "$(C GetOilBatch "$B1")"
tx_fail "a TESTED batch cannot be certified again" "only a PROCESSED" lab app "$(cert "$B1" "$R1" "$RV" "$COM1" "$H1" "$P1")" "${PUB3[@]}"
tx_fail "$B2 still cannot be bottled" "not TESTED" bottler app "$(C CreateBottledLot "LOT-B2-$RUN" "$B2" 10 500 2026-12-01 2028-12-01)" "${PUB3[@]}"

log "S5  bottling"
tx_fail "distributor cannot bottle" "may not call" distributor app "$(C CreateBottledLot "$LOT" "$B1" 600 500 2026-12-01 2028-12-01)" "${PUB3[@]}"
tx_fail "volume above what is left of the batch" "exceeds" bottler app "$(C CreateBottledLot "$LOT" "$B1" 3000 500 2026-12-01 2028-12-01)" "${PUB3[@]}"
tx_ok   "bottler creates $LOT (600 x 500 ml) and is its first custodian" bottler app "$(C CreateBottledLot "$LOT" "$B1" 600 500 2026-12-01 2028-12-01)" "${PUB3[@]}"
q_has   "custodian is BottlerMSP, state BOTTLED" '"custodian":"BottlerMSP"' coop bottler app "$(C GetLot "$LOT")"
q_has   "700000 ml remain in the batch" '"remainingMl":700000' coop mill app "$(C GetOilBatch "$B1")"

log "S6  custody: bottler -> distributor -> retailer (two-step)"
X1="CU-$LOT-0001"; X2="CU-$LOT-0002"
tx_fail "distributor is not the custodian yet" "current custodian" distributor app "$(C InitiateTransfer "$LOT" RetailerMSP)" "${PUB3[@]}"
tx_fail "bottler cannot skip the distributor" "authorized recipient" bottler app "$(C InitiateTransfer "$LOT" RetailerMSP)" "${PUB3[@]}"
tx_ok   "bottler initiates the transfer to DistributorMSP" bottler app "$(C InitiateTransfer "$LOT" DistributorMSP)" "${PUB3[@]}"
q_has   "custody has NOT changed yet" '"custodian":"BottlerMSP"' coop bottler app "$(C GetLot "$LOT")"
tx_fail "only one pending transfer per lot" "pending transfer" bottler app "$(C InitiateTransfer "$LOT" DistributorMSP)" "${PUB3[@]}"
tx_fail "retailer cannot accept a transfer addressed to the distributor" "recipient|may not" retailer app "$(C AcceptTransfer "$X1")" "${PUB3[@]}"
tx_fail "bottler cannot accept its own transfer" "may not call" bottler app "$(C AcceptTransfer "$X1")" "${PUB3[@]}"
tx_ok   "distributor accepts" distributor app "$(C AcceptTransfer "$X1")" "${PUB3[@]}"
q_has   "lot is IN_DISTRIBUTION, custodian DistributorMSP" '"state":"IN_DISTRIBUTION"' coop distributor app "$(C GetLot "$LOT")"
tx_fail "former custodian can no longer transfer" "current custodian" bottler app "$(C InitiateTransfer "$LOT" DistributorMSP)" "${PUB3[@]}"
tx_fail "transfer cannot be accepted twice" "not PENDING" distributor app "$(C AcceptTransfer "$X1")" "${PUB3[@]}"
tx_ok   "distributor initiates the transfer to RetailerMSP" distributor app "$(C InitiateTransfer "$LOT" RetailerMSP)" "${PUB3[@]}"
tx_ok   "retailer accepts" retailer app "$(C AcceptTransfer "$X2")" "${PUB3[@]}"
q_has   "lot is AT_RETAILER, custodian RetailerMSP" '"state":"AT_RETAILER"' coop retailer app "$(C GetLot "$LOT")"

log "S7  consumer view (read-only service identity, limited subset)"
VIEW=$(qry coop authority reader "$(C GetPublicView "$LOT")")
echo "$VIEW"
[ "$(echo "$VIEW" | jf quality.zkpVerified)" = true ] && ok "view shows quality status with zkpVerified" || bad "view lacks verified quality status"
[ "$(echo "$VIEW" | jf custodian)" = RetailerMSP ] && ok "view shows the current custodian" || bad "view custodian wrong"
[ "$(echo "$VIEW" | python3 -c 'import sys,json; print(len(json.load(sys.stdin)["custodyHistory"]))')" = 3 ] && ok "view shows 3 custody entries" || bad "custody history length"
if echo "$VIEW" | grep -Eqi 'salt|commitment|measure|acidity|peroxide|k232|k270|reportId'; then bad "public view leaks report details"; else ok "public view contains no measurements, salt, commitment or report id"; fi
tx_fail "the reader identity cannot write" "may not call" authority reader "$(C RegisterOilBatch "OB-R-$RUN" 2026-11-20 10 true)" "${PUB3[@]}"

log "S8  confidentiality of the laboratory report"
PUBREC=$(qry coop coop app "$(C GetQualityReport "$R1")")
echo "$PUBREC" | grep -Eqi 'salt|measures' && bad "public report record leaks private data" || ok "public report record has no measurements or salt"
q_has   "lab reads its report on its own peer" "\"reportId\":\"$R1\"" lab lab app "$(C GetLabReport "${MSP[lab]}" "$R1")"
q_has   "authority reads it on its own peer" "\"salt\"" authority authority app "$(C GetLabReport "${MSP[lab]}" "$R1")"
q_fail  "authority READER identity is refused (role check)" "may not call" authority authority reader "$(C GetLabReport "${MSP[lab]}" "$R1")"
q_fail  "cooperative peer cannot read the report" "" coop coop app "$(C GetLabReport "${MSP[lab]}" "$R1")"
q_fail  "mill cannot read the report" "" mill mill app "$(C GetLabReport "${MSP[lab]}" "$R1")"

echo
[ "$FAILS" -eq 0 ] && printf '\033[1;32mM4 SCENARIO: ALL CHECKS PASSED\033[0m\n' || { printf '\033[1;31mM4 SCENARIO: %s FAILED\033[0m\n' "$FAILS"; exit 1; }
