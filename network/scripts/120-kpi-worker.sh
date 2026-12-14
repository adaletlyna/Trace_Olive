#!/usr/bin/env bash
# One RegisterOilBatch (used by 120-kpi.sh for the concurrency runs). Prints ok|fail.
set -uo pipefail
source "$(dirname "$0")/env.sh"
CCN=traceolive
txn mill app "{\"function\":\"RegisterOilBatch\",\"Args\":[\"$1\",\"2026-11-20\",\"10\",\"true\"]}" coop mill lab >/dev/null 2>&1 && echo ok || echo fail
