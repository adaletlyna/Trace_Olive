# Trace Olive – M6 measurement report

Measured on one laptop (WSL2, Docker), 4 SmartBFT orderers and 4 peers on one host. These are prototype figures, not production performance.

## Test setup

```json
{
 "date": "2026-12-14T03:31:23+01:00",
 "kernel": "6.6.87.2-microsoft-standard-WSL2",
 "cpus": 12,
 "memMB": 7755,
 "docker": "28.5.1",
 "go": "go1.26.12",
 "fabric": "v3.1.5",
 "chaincodeSequence": "5",
 "K": 1,
 "N": 24,
 "M": 20,
 "orderers": 4,
 "consensus": "SmartBFT",
 "run": "1214033123"
}
```

## End-to-end transaction latency (CLI client: process start + endorsement + ordering + commit wait)

| operation | n | ok | median ms | p95 ms | min ms | max ms | visible on return |
|---|---|---|---|---|---|---|---|
| RegisterOilBatch | 1 | 1 | 86.0 | 86.0 | 86.0 | 86.0 | 1/1 |
| prove_cli | 1 | 1 | 271 | 271 | 271 | 271 | 0/1 |
| SubmitLabReport | 1 | 1 | 104 | 104 | 104 | 104 | 1/1 |
| CertifyQuality | 1 | 1 | 107 | 107 | 107 | 107 | 0/1 |
| CreateBottledLot | 1 | 1 | 90.0 | 90.0 | 90.0 | 90.0 | 1/1 |
| InitiateTransfer | 2 | 2 | 102 | 123 | 80.0 | 123 | 0/2 |
| AcceptTransfer | 2 | 2 | 87.0 | 87.0 | 87.0 | 87.0 | 2/2 |
| CertifyQuality_afterRejections | 1 | 1 | 134 | 134 | 134 | 134 | 1/1 |

`visible on return`: the new state could already be queried when the CLI returned, i.e. the CLI waited for the commit. `prove_cli` includes circuit compilation and key loading in a fresh process, so it is higher than the proving time below.

Estimate of the cost of proof verification inside the transaction: median CertifyQuality 107 ms minus median CreateBottledLot 90.0 ms (a public transaction of similar size) = 17.0 ms. This is a difference of two noisy medians, not a direct measurement.

## Zero-knowledge proof (zkbench, in-process)

| metric | value |
|---|---|
| circuit constraints | 10256 |
| proof size | 164 bytes |
| verifying key / proving key | 588 / 1620765 bytes |
| circuit compile | 70.0 ms |
| proving key load | 97.8 ms |
| proof generation (n=20) | median 42.2 ms, p95 47.4 ms |
| proof verification, chaincode code path (n=20) | median 1.2 ms, p95 1.5 ms |

## Invalid-proof rejection

20 of 20 tampered proofs were rejected by the chaincode (100%); other outcomes: 0; blocks added by the rejected attempts: 0.

## Throughput (RegisterOilBatch, parallel CLI clients)

| concurrency | tx | committed | wall s | committed tx/s |
|---|---|---|---|---|
| 1 | 24 | 24 | 3.0 | 8.09 |
| 2 | 24 | 24 | 1.4 | 16.71 |
| 4 | 24 | 24 | 0.8 | 29.48 |
| 8 | 24 | 24 | 1.0 | 25.18 |

Each client is a separate CLI process (about 0.3 s start-up), so these numbers measure this client setup on one machine and are not the maximum throughput of Fabric.

## Peer ledger consistency

| peer org | height | current block hash |
|---|---|---|
| coop | 248 | gMB4i+74/3VlHVRh… |
| mill | 248 | gMB4i+74/3VlHVRh… |
| lab | 248 | gMB4i+74/3VlHVRh… |
| authority | 248 | gMB4i+74/3VlHVRh… |

## Unauthorized and invalid requests (from the M4 scenario log)

32 negative checks passed (request refused for the intended reason); 0 failed. Source: `M4-70-scenario-final.log`.

## Targets versus measured results

Targets are PROPOSED prototype acceptance values (`kpi/targets.json`), to be confirmed by the team; they are not from the project documents.

| KPI | target | measured | result |
|---|---|---|---|
| validPipelineSuccessRatePct | 100 | 100.0% | MET |
| endToEndLatencyP95Ms | 10000 | worst p95 134 ms | MET |
| proofGenerationMedianMs | 10000 | 42.2 ms | MET |
| onChainVerificationMedianMs | 500 | 1.2 ms (in-process proxy) | MET |
| invalidProofRejectionRatePct | 100 | 100% (20/20) | MET |
| peerLedgerConsistency | all peers identical | identical | MET |
| unauthorizedAccessRefusedPct | 100 | 32 refused, 0 failed | MET |
| indexerRebuildDigestEqual | yes | not measured in this run (see 110-indexer-check.sh) | not evaluated |

## Limits of this study

- One laptop, one run of K pipelines; no confidence intervals beyond the reported median and p95.
- Latency includes CLI process start-up; Fabric Gateway clients would be faster.
- Proof verification time on-chain is shown as an in-process proxy plus a difference estimate.
- Orderer outage covers one orderer down (f=1); loss of quorum was not tested.
- Single-party Groth16 setup and TEST-ONLY thresholds (see M4 design).
