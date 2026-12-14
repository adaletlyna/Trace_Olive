#!/usr/bin/env bash
# M5 acceptance: 90-check-qr.sh <LOT-ID>   (lot created by 70-scenario.sh; gateway and app running)
set -uo pipefail
source "$(dirname "$0")/env.sh"
LOT="${1:-}"; [ -n "$LOT" ] || die "usage: $0 <lot id, e.g. LOT-1213...>"
export CCN=traceolive
GW=http://127.0.0.1:8081; APP=http://127.0.0.1:5000; R="${TRACE_ROOT:-$HOME/TraceOlive}"
code() { curl -s -m 20 -o /dev/null -w '%{http_code}' "$@"; }
FORBID='salt|commitment|measure|acidity|peroxide|k232|k270|deltak|reportId|proof'

log "G  gateway is read-only"
[ "$(code $GW/healthz)" = 200 ] && ok "healthz" || bad "gateway not reachable (run 85-m5-run.sh start)"
[ "$(code -X POST $GW/v1/lots/$LOT/public)" = 405 ] && ok "POST refused (405)" || bad "POST not refused"
[ "$(code "$GW/v1/lots/bad%20id/public")" = 400 ] && ok "invalid lot id -> 400" || bad "invalid id not refused"
[ "$(code $GW/v1/lots/NO-SUCH-LOT/public)" = 404 ] && ok "unknown lot -> 404" || bad "unknown lot not 404"
grep -Eq 'SubmitTransaction|Submit\(|NewProposal|\.Endorse' "$R/gateway/main.go" && bad "gateway source contains a submit path" || ok "gateway source has no transaction-submit call"

log "F  QR page and API"
J=$(curl -s -m 20 $APP/api/lot/$LOT)
[ "$(code $APP/api/lot/$LOT)" = 200 ] && ok "API 200" || bad "API not 200"
ST=$(echo "$J" | python3 -c 'import sys,json; d=json.load(sys.stdin); print(d["state"],d["custodian"],d["quality"]["zkpVerified"])' 2>/dev/null)
LEDGER=$(qry authority authority reader "{\"function\":\"GetPublicView\",\"Args\":[\"$LOT\"]}" | python3 -c 'import sys,json; d=json.load(sys.stdin); print(d["state"],d["custodian"],str(d["quality"]["zkpVerified"]).lower())' 2>/dev/null)
ST=$(echo "$ST" | sed 's/True/true/;s/False/false/')
[ -n "$ST" ] && [ "$ST" = "$LEDGER" ] && ok "page data equals the committed ledger ($ST)" || bad "page '$ST' differs from ledger '$LEDGER'"
echo "$J" | grep -Eqi "$FORBID" && bad "API leaks report details" || ok "API has no measurements, salt, commitment, proof or report id"
H=$(curl -s -m 20 $APP/lot/$LOT)
echo "$H" | grep -Fq "$LOT" && echo "$H" | grep -q Verified && ok "HTML page shows the lot and 'Verified'" || bad "HTML page incomplete"
echo "$H" | grep -Eqi "$FORBID" && bad "HTML leaks report details" || ok "HTML has no private details"
[ "$(code $APP/lot/NO-SUCH-LOT)" = 404 ] && ok "unknown lot -> 404 page" || bad "unknown lot not 404"
[ "$(code "$APP/lot/x*y")" = 400 ] && ok "invalid code -> 400" || bad "invalid code accepted"
[ "$(code -X POST $APP/api/lot/$LOT)" = 405 ] && ok "Flask exposes no write endpoint (POST 405)" || bad "POST not 405"
[ "$(code $APP/qr/$LOT.svg)" = 200 ] && ok "QR image generated" || bad "QR image not generated"

log "R  restart behaviour (the ledger, not the app, holds the state)"
"$(dirname "$0")/85-m5-run.sh" stop-gw; sleep 1
[ "$(code $APP/api/lot/$LOT)" = 502 ] && ok "gateway down -> clear 502, no stale or invented data" || bad "no 502 while gateway is down"
"$(dirname "$0")/85-m5-run.sh" start-gw
[ "$(code $APP/api/lot/$LOT)" = 200 ] && ok "gateway restarted -> same lot served again" || bad "not recovered after gateway restart"

echo; [ "$FAILS" -eq 0 ] && printf '\033[1;32mM5 CHECKS PASSED\033[0m\n' || { printf '\033[1;31mM5: %s FAILED\033[0m\n' "$FAILS"; exit 1; }
