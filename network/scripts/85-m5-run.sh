#!/usr/bin/env bash
# 85-m5-run.sh start|stop|status   (gateway on 127.0.0.1:8081, QR page on 127.0.0.1:5000)
set -uo pipefail
R="${TRACE_ROOT:-$HOME/TraceOlive}"; RUN="$R/network/build/m5"; mkdir -p "$RUN"
start_gw()  { if curl -s -m 2 http://127.0.0.1:8081/healthz >/dev/null 2>&1; then return; fi
  (cd "$R/gateway" && nohup ./gateway >"$RUN/gateway.log" 2>&1 & echo $! >"$RUN/gw.pid"); }
start_app() { curl -s -m 2 http://127.0.0.1:5000/ >/dev/null 2>&1 && return
  (cd "$R/app" && nohup .venv/bin/python app.py >"$RUN/app.log" 2>&1 & echo $! >"$RUN/app.pid"); }
stop_gw()   { pkill -x gateway 2>/dev/null || true; rm -f "$RUN/gw.pid"; }
stop_app()  { pkill -f '/app.py' 2>/dev/null || true; rm -f "$RUN/app.pid"; }
stop_one()  { [ "$1" = gw ] && stop_gw || stop_app; }
case "${1:-}" in
  start) start_gw; start_app; sleep 3 ;;
  stop)  stop_one gw; stop_one app; exit 0 ;;
  stop-gw) stop_one gw; exit 0 ;;
  start-gw) start_gw; sleep 2; exit 0 ;;
  status) ;;
  *) echo "usage: $0 start|stop|status|stop-gw|start-gw"; exit 2 ;;
esac
curl -s -m 5 http://127.0.0.1:8081/healthz; echo
curl -s -m 5 -o /dev/null -w 'app http %{http_code}\n' http://127.0.0.1:5000/
