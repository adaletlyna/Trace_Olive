#!/usr/bin/env bash
# M6 KPI measurement run. Writes raw data + REPORT.md into docs/evidence/M6-kpi-<timestamp>/.
# K=<full pipelines> (default 10), N=<tx per concurrency level> (default 24), KPI_OUTAGE=0 to skip the orderer outage phase.
set -uo pipefail
source "$(dirname "$0")/env.sh"
export CCN=traceolive
R="${TRACE_ROOT:-$HOME/TraceOlive}"; SRC="$R/chaincode/trace-olive"; ZK="$SRC/zk-artifacts"
K="${K:-10}"; N="${N:-24}"; M="${M:-20}"; KPI_OUTAGE="${KPI_OUTAGE:-1}"
OUT="$R/docs/evidence/M6-kpi-$(date +%Y%m%d-%H%M)"; mkdir -p "$OUT/tmp"
[ -x "$SRC/bin/zkbench" ] && [ -x "$SRC/bin/zkprove" ] || die "run 105-m6-build.sh and 65-m4-build.sh first"
RUN=$(date +%m%d%H%M%S); MAXV="80,200,250,22,10"
now() { date +%s%3N; }
echo "run,op,ms,rc,visible_on_return" >"$OUT/latency.csv"
C() { python3 -c 'import json,sys; print(json.dumps({"function":sys.argv[1],"Args":sys.argv[2:]}))' "$@"; }
b64f() { base64 -w0 "$1"; }
tamper() { python3 -c 'import sys,base64; b=bytearray(base64.b64decode(sys.argv[1])); b[int(sys.argv[2])%len(b)]^=1<<(int(sys.argv[2])%8); print(base64.b64encode(bytes(b)).decode())' "$1" "$2"; }

# T <op> <run> <peer-org> <client-org> <user> <check-json> <expected-substring> -- <txn args...>
T() {
  local op=$1 run=$2 po=$3 co=$4 cu=$5 chk=$6 sub=$7; shift 8
  local t0 t1 out rc vis=0
  t0=$(now); out=$(txn "$@"); rc=$?; t1=$(now)
  if [ $rc -eq 0 ] && qry "$po" "$co" "$cu" "$chk" 2>&1 | grep -Fq -- "$sub"; then vis=1; fi
  echo "$run,$op,$((t1-t0)),$rc,$vis" >>"$OUT/latency.csv"; LAST="$out"; return $rc
}
PUB=(coop mill lab)

log "K0  test setup"
{
  echo "{"
  echo "  \"date\": \"$(date -Is)\", \"kernel\": \"$(uname -r)\", \"cpus\": $(nproc), \"memMB\": $(free -m | awk '/Mem:/{print $2}'),"
  echo "  \"docker\": \"$(docker version -f '{{.Server.Version}}' 2>/dev/null)\", \"go\": \"$(go version 2>/dev/null | awk '{print $3}')\","
  echo "  \"fabric\": \"$(peer version 2>/dev/null | awk '/ Version:/{print $2; exit}')\","
  echo "  \"chaincodeSequence\": \"$(use coop admin; peer lifecycle chaincode querycommitted -C $CHANNEL -n traceolive 2>&1 | sed -n 's/.*Sequence: \([0-9]*\).*/\1/p' | head -1)\","
  echo "  \"K\": $K, \"N\": $N, \"M\": $M, \"orderers\": 4, \"consensus\": \"SmartBFT\", \"run\": \"$RUN\""
  echo "}"
} >"$OUT/meta.json"; cat "$OUT/meta.json"

log "K1  proof generation and verification time (zkbench, in-process, same code path as the chaincode)"
"$SRC/bin/zkbench" -dir "$ZK" -n 20 -out "$OUT/zkbench.json" >/dev/null && ok "zkbench done" || bad "zkbench failed"

log "K2  end-to-end latency: $K full pipelines (register, prove, submit, certify, bottle, 2 custody transfers)"
: >"$OUT/ids.txt"
ACT=$(qry coop coop app "$(C GetActiveRule evoo-test)"); RV=$(echo "$ACT" | python3 -c 'import sys,json; print(json.load(sys.stdin)["version"])') || die "no active rule evoo-test (run 70-scenario.sh first)"
for i in $(seq 1 "$K"); do
  B="KPI-$RUN-$i"; RP="KR-$RUN-$i"; L="KL-$RUN-$i"; D="$OUT/tmp/$i"
  echo "batch:$B" >>"$OUT/ids.txt"; echo "lot:$L" >>"$OUT/ids.txt"
  T RegisterOilBatch "$i" coop mill app "$(C GetOilBatch "$B")" "$B" -- mill app "$(C RegisterOilBatch "$B" 2026-11-20 100 true)" "${PUB[@]}"
  t0=$(now); "$SRC/bin/zkprove" -dir "$ZK" -batch "$B" -ruleversion "$RV" -max "$MAXV" -measures "$((50+i)),95,181,14,4" -report-id "$RP" -sample "S-$i" -out "$D" >/dev/null 2>&1; rc=$?
  echo "$i,prove_cli,$(( $(now)-t0 )),$rc,0" >>"$OUT/latency.csv"; [ $rc -eq 0 ] || { bad "prover failed (run $i)"; continue; }
  TRANSIENT='{"report":"'$(b64f "$D/report.json")'"}' T SubmitLabReport "$i" lab lab app "$(C GetLabReport LabMSP "$RP")" "$RP" -- lab app "$(C SubmitLabReport "$B" "$RP" evoo-test "$RV")" lab authority
  T CertifyQuality "$i" coop mill app "$(C GetOilBatch "$B")" TESTED -- lab app "$(C CertifyQuality "$B" "$RP" evoo-test "$RV" "$(cat "$D/commitment.hex")" "$(cat "$D/report.sha256")" "$(cat "$D/proof.b64")")" "${PUB[@]}"
  T CreateBottledLot "$i" coop bottler app "$(C GetLot "$L")" "$L" -- bottler app "$(C CreateBottledLot "$L" "$B" 100 500 2026-12-01 2028-12-01)" "${PUB[@]}"
  T InitiateTransfer "$i" coop bottler app "$(C GetLot "$L")" "CU-$L-0001" -- bottler app "$(C InitiateTransfer "$L" DistributorMSP)" "${PUB[@]}"
  T AcceptTransfer "$i" coop distributor app "$(C GetLot "$L")" IN_DISTRIBUTION -- distributor app "$(C AcceptTransfer "CU-$L-0001")" "${PUB[@]}"
  T InitiateTransfer "$i" coop distributor app "$(C GetLot "$L")" "CU-$L-0002" -- distributor app "$(C InitiateTransfer "$L" RetailerMSP)" "${PUB[@]}"
  T AcceptTransfer "$i" coop retailer app "$(C GetLot "$L")" AT_RETAILER -- retailer app "$(C AcceptTransfer "CU-$L-0002")" "${PUB[@]}"
  echo "pipeline $i/$K done"
done

log "K3  invalid-proof rejection: $M tampered proofs against one prepared report, then the valid proof"
B="KPI-$RUN-INV"; RP="KR-$RUN-INV"; D="$OUT/tmp/inv"
txn mill app "$(C RegisterOilBatch "$B" 2026-11-20 100 true)" "${PUB[@]}" >/dev/null
"$SRC/bin/zkprove" -dir "$ZK" -batch "$B" -ruleversion "$RV" -max "$MAXV" -measures "55,95,181,14,4" -report-id "$RP" -sample S-INV -out "$D" >/dev/null 2>&1 || die "prover failed"
TRANSIENT='{"report":"'$(b64f "$D/report.json")'"}' txn lab app "$(C SubmitLabReport "$B" "$RP" evoo-test "$RV")" lab authority >/dev/null; sleep 4
P=$(cat "$D/proof.b64"); H0=$(height coop); rej=0; other=0; echo "attempt,ms,rejected,reason" >"$OUT/invalid_proofs.csv"
for j in $(seq 1 "$M"); do
  t0=$(now); out=$(txn lab app "$(C CertifyQuality "$B" "$RP" evoo-test "$RV" "$(cat "$D/commitment.hex")" "$(cat "$D/report.sha256")" "$(tamper "$P" $((j*7)))")" "${PUB[@]}"); rc=$?; ms=$(( $(now)-t0 ))
  if [ $rc -ne 0 ] && echo "$out" | grep -Eqi 'proof rejected|cannot decode'; then rej=$((rej+1)); echo "$j,$ms,1,proof" >>"$OUT/invalid_proofs.csv"
  else other=$((other+1)); echo "$j,$ms,0,rc=$rc" >>"$OUT/invalid_proofs.csv"; fi
done
H1=$(height coop)
echo "{\"attempts\": $M, \"rejected\": $rej, \"otherOutcome\": $other, \"blocksAddedByRejections\": $((H1-H0))}" >"$OUT/invalid_summary.json"
[ "$rej" -eq "$M" ] && ok "$rej/$M tampered proofs rejected by the chaincode" || bad "only $rej/$M rejected ($other other)"
[ "$H1" -eq "$H0" ] && ok "rejections never reached the ledger (height unchanged: $H0)" || bad "ledger grew during rejections ($H0 -> $H1)"
T CertifyQuality_afterRejections inv coop mill app "$(C GetOilBatch "$B")" TESTED -- lab app "$(C CertifyQuality "$B" "$RP" evoo-test "$RV" "$(cat "$D/commitment.hex")" "$(cat "$D/report.sha256")" "$P")" "${PUB[@]}" \
  && ok "the valid proof is still accepted afterwards" || bad "valid proof refused after the rejections"
echo "batch:$B" >>"$OUT/ids.txt"

log "K4  throughput (RegisterOilBatch, distinct keys, N=$N per level, CLI clients in parallel)"
echo "concurrency,n,wall_ms,committed" >"$OUT/throughput.csv"
for c in 1 2 4 8; do
  ids=$(for i in $(seq 1 "$N"); do echo "TP-$RUN-c$c-$i"; done)
  t0=$(now); res=$(echo "$ids" | xargs -P "$c" -I{} "$(dirname "$0")/120-kpi-worker.sh" {}); wall=$(( $(now)-t0 ))
  sleep 4; okc=0; for id in $ids; do qry coop mill app "$(C GetOilBatch "$id")" 2>&1 | grep -Fq "$id" && okc=$((okc+1)); done
  echo "$c,$N,$wall,$okc" >>"$OUT/throughput.csv"; echo "  c=$c: $okc/$N committed in ${wall} ms"
done

if [ "$KPI_OUTAGE" = 1 ]; then
  log "K5  one orderer down (f=1): the network must keep committing"
  docker stop "orderer.$(dom authority)" >/dev/null
  for i in 1 2 3 4 5; do
    B="OUT-$RUN-$i"; T RegisterOilBatch_1orderer_down "$i" coop mill app "$(C GetOilBatch "$B")" "$B" -- mill app "$(C RegisterOilBatch "$B" 2026-11-20 10 true)" "${PUB[@]}"
  done
  docker start "orderer.$(dom authority)" >/dev/null; sleep 15
  B="OUT-$RUN-after"; T RegisterOilBatch_after_orderer_restart 1 coop mill app "$(C GetOilBatch "$B")" "$B" -- mill app "$(C RegisterOilBatch "$B" 2026-11-20 10 true)" "${PUB[@]}" \
    && ok "commits resumed after the orderer restarted" || bad "no commit after orderer restart (known SmartBFT stall pattern: restart all orderers)"
fi

log "K6  peer ledger consistency"
for t in $(seq 1 15); do
  : >"$OUT/consistency.txt"
  for o in "${PEER_ORGS[@]}"; do use "$o" admin; echo "$o $(peer channel getinfo -c "$CHANNEL" 2>&1 | sed -n 's/.*"height":\([0-9]*\),"currentBlockHash":"\([^"]*\)".*/\1 \2/p')" >>"$OUT/consistency.txt"; done
  [ "$(awk '{print $2" "$3}' "$OUT/consistency.txt" | sort -u | wc -l)" = 1 ] && break; sleep 2
done
cat "$OUT/consistency.txt"
[ "$(awk '{print $2" "$3}' "$OUT/consistency.txt" | sort -u | wc -l)" = 1 ] && ok "all peers have the same height and current block hash" || bad "peers differ"

log "K7  report"
python3 "$R/kpi/report.py" "$OUT" "${SCENARIO_LOG:-$R/docs/evidence/M4-70-scenario-final.log}" "${INDEXER_LOG:-$R/docs/evidence/M6-110-indexer.log}" && echo "wrote $OUT/REPORT.md"
echo "$OUT" >"$BUILD/last-kpi-dir"
[ "$FAILS" -eq 0 ] && echo "KPI run finished without failed checks" || { echo "$FAILS check(s) failed"; exit 1; }
