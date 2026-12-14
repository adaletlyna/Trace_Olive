#!/usr/bin/env bash
# M6 indexer acceptance: replay from block 0, verify against the ledger, drop-and-rebuild, restart safety, search API.
# Needs: 100-pg.sh start, 105-m6-build.sh, and some M4 data on the ledger (run 70-scenario.sh first).
set -uo pipefail
source "$(dirname "$0")/env.sh"
R="${TRACE_ROOT:-$HOME/TraceOlive}"; IDX="$R/indexer/indexer"; IDS="${1:-}"
[ -x "$IDX" ] || die "run 105-m6-build.sh first"
idsarg=(); [ -n "$IDS" ] && idsarg=(-ids "$IDS")

log "I1  rebuild from block 0 (PostgreSQL emptied first)"
out=$("$IDX" -mode rebuild 2>&1); echo "$out" | tail -2
n=$(echo "$out" | sed -n 's/.*indexed \([0-9]*\) new events.*/\1/p')
[ "${n:-0}" -gt 0 ] && ok "indexed $n committed events" || bad "no events indexed"
D1=$("$IDX" -mode digest)

log "I2  view equals the chaincode state"
"$IDX" -mode verify "${idsarg[@]}" && ok "every lot and batch in the view matches the ledger" || bad "view differs from the ledger"

log "I3  a second rebuild gives the identical view (deterministic, rebuildable)"
"$IDX" -mode rebuild >/dev/null 2>&1; D2=$("$IDX" -mode digest)
[ "$D1" = "$D2" ] && ok "digest identical after rebuild ($D2)" || bad "digest changed: $D1 vs $D2"

log "I4  restart safety: catching up again changes nothing"
"$IDX" -mode catchup >/dev/null 2>&1; D3=$("$IDX" -mode digest)
[ "$D1" = "$D3" ] && ok "re-delivered events are not applied twice" || bad "digest changed after catch-up"

log "I5  new transaction is picked up after restart"
B="IDX-$(date +%m%d%H%M%S)"; CCN=traceolive
if txn mill app "{\"function\":\"RegisterOilBatch\",\"Args\":[\"$B\",\"2026-11-20\",\"10\",\"true\"]}" coop mill lab >/dev/null; then
  sleep 15
  "$IDX" -mode catchup >/dev/null 2>&1
  c=$(docker exec trace_pg psql -U postgres -tAc "SELECT count(*) FROM batches WHERE id='$B'")
  [ "$c" = 1 ] && ok "batch $B appeared in the view after catch-up" || bad "batch $B not indexed"
else bad "could not submit the test transaction"; fi

log "I6  search API (PostgreSQL view)"
( "$IDX" -mode run >"$BUILD/indexer.log" 2>&1 & echo $! >"$BUILD/indexer.pid" ); sleep 6
r=$(curl -s -m 10 "http://127.0.0.1:8082/v1/lots?state=AT_RETAILER")
echo "$r" | grep -q lotId && ok "search by state returns lots" || bad "search returned: $r"
r=$(curl -s -m 10 "http://127.0.0.1:8082/v1/lots?custodian=%27%3B%20DROP%20TABLE%20lots%3B--")
[ "$r" = "[]" ] && ok "injection-style parameter is treated as data (empty result)" || bad "unexpected result for injection probe: $r"
kill "$(cat "$BUILD/indexer.pid")" 2>/dev/null; rm -f "$BUILD/indexer.pid"

echo; [ "$FAILS" -eq 0 ] && printf '\033[1;32mM6 INDEXER CHECKS PASSED\033[0m\n' || { printf '\033[1;31mM6 INDEXER: %s FAILED\033[0m\n' "$FAILS"; exit 1; }
