#!/usr/bin/env bash
# 100-pg.sh start|stop|reset   PostgreSQL for the indexer (localhost only, prototype credentials).
set -uo pipefail
case "${1:-start}" in
  start) docker start trace_pg >/dev/null 2>&1 || docker run -d --name trace_pg --restart unless-stopped \
           -p 127.0.0.1:5432:5432 -e POSTGRES_PASSWORD=traceolive postgres:17 >/dev/null
         for i in $(seq 1 30); do docker exec trace_pg pg_isready -U postgres >/dev/null 2>&1 && { echo "postgres ready"; exit 0; }; sleep 1; done
         echo "postgres did not become ready"; exit 1 ;;
  stop)  docker stop trace_pg ;;
  reset) docker rm -f trace_pg ;;
  *) echo "usage: $0 start|stop|reset"; exit 2 ;;
esac
