# M6 – indexer, KPI measurement and evaluation study

## What M6 contains
1. **Indexer + PostgreSQL** (`indexer/`). Consumes committed chaincode events with the read-only `reader` identity and builds searchable tables (batches, lots, custody history, transfers, rules). It is derived data: `-mode rebuild` empties the tables and replays from block 0; `-mode verify` compares the view with the chaincode's own state; `-mode digest` hashes all tables so two rebuilds can be compared. Re-delivered events are ignored (txid is the key), so a restart cannot double-apply. Only valid transactions emit events, so rejected transactions never appear.
2. **KPI harness** (`120-kpi.sh`, `zkbench`, `kpi/report.py`). Produces raw CSV/JSON and a `REPORT.md` with measured values next to proposed targets.

## Mapping to Handoff section 12 (candidate KPIs and tests)
| Handoff item | How it is measured |
|---|---|
| proof-generation time | `zkbench`: n proofs in one process (compile and key load reported separately) |
| on-chain proof-verification time | `zkbench` runs the chaincode's verification function in-process (proxy); plus the difference CertifyQuality minus a similar public transaction (estimate) |
| end-to-end transaction latency | K full pipelines; per transaction type median, p95, min, max |
| success / rejection rate | valid pipeline success rate; M tampered proofs |
| invalid-proof rejection rate | M tampered proofs (bit flips at different positions) must all be rejected and add no block |
| throughput | parallel clients (1, 2, 4, 8), distinct keys, committed tx per second |
| peer ledger consistency | height and current block hash on all four peers |
| indexer rebuild correctness | drop-and-rebuild digest equal, view equals chaincode state |
| unauthorized-access outcomes | counted from the M4 scenario log (negative checks) |
| peer/orderer outage | one orderer stopped (f=1): commits continue, then resume after restart |
| app restart | M5 check (gateway restart); indexer restart in `110-indexer-check.sh` |

## Targets are proposals
`kpi/targets.json` holds acceptance values I propose for a laptop prototype. They do not come from the project documents and are not results; the team should confirm or change them before the report is written. The report states MET / NOT MET only against those values.

## Not done in M6 (and why)
- **Auditor peer.** An independent auditor organization is a new MSP, CA and peer, which means a channel configuration update (add the organization to the Application group, signed according to the channel admin policy) plus chaincode approval and a new membership of the `auditEvidence` collection. That changes the running network, so it is delivered separately as M6b after this evidence is committed.
- **Loss of orderer quorum** (two orderers down) and **peer outage** are not in the automated run. The SmartBFT stall pattern seen earlier makes an unattended quorum-loss test risky.
- Multi-party Groth16 ceremony, certificate revocation, encrypted off-chain storage for commercial documents.
