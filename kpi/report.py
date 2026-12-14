#!/usr/bin/env python3
"""Builds REPORT.md from the raw measurement files. Usage: report.py <outdir> [scenario-log] [indexer-log]"""
import csv, json, math, re, sys, pathlib

out = pathlib.Path(sys.argv[1])
scen = pathlib.Path(sys.argv[2]) if len(sys.argv) > 2 and sys.argv[2] else None
idxlog = pathlib.Path(sys.argv[3]) if len(sys.argv) > 3 and sys.argv[3] else None
targets = json.loads((pathlib.Path(__file__).parent / "targets.json").read_text())
meta = json.loads((out / "meta.json").read_text())


def med(x): s = sorted(x); n = len(s); return s[n // 2] if n % 2 else (s[n // 2 - 1] + s[n // 2]) / 2
def p95(x): s = sorted(x); return s[max(0, math.ceil(0.95 * len(s)) - 1)]
def f(v): return f"{v:,.0f}" if v >= 100 else f"{v:,.1f}"


rows = list(csv.DictReader((out / "latency.csv").open()))
ops = {}
for r in rows:
    ops.setdefault(r["op"], []).append(r)

L = ["# Trace Olive – M6 measurement report", "",
     "Measured on one laptop (WSL2, Docker), 4 SmartBFT orderers and 4 peers on one host. These are prototype figures, not production performance.", "",
     "## Test setup", "", "```json", json.dumps(meta, indent=1), "```", ""]
status = {}

# --- latency
L += ["## End-to-end transaction latency (CLI client: process start + endorsement + ordering + commit wait)", "",
      "| operation | n | ok | median ms | p95 ms | min ms | max ms | visible on return |", "|---|---|---|---|---|---|---|---|"]
tot = okn = 0
p95s = []
for op, rs in ops.items():
    good = [r for r in rs if r["rc"] == "0"]
    ms = [float(r["ms"]) for r in good]
    vis = sum(r["visible_on_return"] == "1" for r in good)
    if op not in ("prove_cli",) and "afterRejections" not in op:
        tot += len(rs); okn += len(good)
    if ms:
        if op != "prove_cli" and "orderer" not in op: p95s.append(p95(ms))
        L.append(f"| {op} | {len(rs)} | {len(good)} | {f(med(ms))} | {f(p95(ms))} | {f(min(ms))} | {f(max(ms))} | {vis}/{len(good)} |")
    else:
        L.append(f"| {op} | {len(rs)} | 0 | - | - | - | - | - |")
L += ["", "`visible on return`: the new state could already be queried when the CLI returned, i.e. the CLI waited for the commit. "
      "`prove_cli` includes circuit compilation and key loading in a fresh process, so it is higher than the proving time below.", ""]
valid = [r for op, rs in ops.items() if op in ("RegisterOilBatch", "SubmitLabReport", "CertifyQuality", "CreateBottledLot", "InitiateTransfer", "AcceptTransfer") for r in rs]
vrate = 100 * sum(r["rc"] == "0" for r in valid) / len(valid) if valid else 0
status["validPipelineSuccessRatePct"] = (f"{vrate:.1f}%", vrate >= targets["validPipelineSuccessRatePct"])
if p95s:
    status["endToEndLatencyP95Ms"] = (f"worst p95 {f(max(p95s))} ms", max(p95s) <= targets["endToEndLatencyP95Ms"])
c = [float(r["ms"]) for r in ops.get("CertifyQuality", []) if r["rc"] == "0"]
b = [float(r["ms"]) for r in ops.get("CreateBottledLot", []) if r["rc"] == "0"]
if c and b:
    L += [f"Estimate of the cost of proof verification inside the transaction: median CertifyQuality {f(med(c))} ms minus median CreateBottledLot {f(med(b))} ms "
          f"(a public transaction of similar size) = {f(med(c) - med(b))} ms. This is a difference of two noisy medians, not a direct measurement.", ""]

# --- zk
zb = json.loads((out / "zkbench.json").read_text())
L += ["## Zero-knowledge proof (zkbench, in-process)", "", "| metric | value |", "|---|---|",
      f"| circuit constraints | {zb['constraints']} |", f"| proof size | {zb['proofBytes']} bytes |",
      f"| verifying key / proving key | {zb['vkBytes']} / {zb['pkBytes']} bytes |", f"| circuit compile | {f(zb['compileMs'])} ms |",
      f"| proving key load | {f(zb['loadProvingKeyMs'])} ms |",
      f"| proof generation (n={zb['iterations']}) | median {f(med(zb['proveMs']))} ms, p95 {f(p95(zb['proveMs']))} ms |",
      f"| proof verification, chaincode code path (n={zb['iterations']}) | median {f(med(zb['verifyMs']))} ms, p95 {f(p95(zb['verifyMs']))} ms |", ""]
status["proofGenerationMedianMs"] = (f"{f(med(zb['proveMs']))} ms", med(zb["proveMs"]) <= targets["proofGenerationMedianMs"])
status["onChainVerificationMedianMs"] = (f"{f(med(zb['verifyMs']))} ms (in-process proxy)", med(zb["verifyMs"]) <= targets["onChainVerificationMedianMs"])

# --- invalid proofs
inv = json.loads((out / "invalid_summary.json").read_text())
rate = 100 * inv["rejected"] / inv["attempts"]
L += ["## Invalid-proof rejection", "", f"{inv['rejected']} of {inv['attempts']} tampered proofs were rejected by the chaincode "
      f"({rate:.0f}%); other outcomes: {inv['otherOutcome']}; blocks added by the rejected attempts: {inv['blocksAddedByRejections']}.", ""]
status["invalidProofRejectionRatePct"] = (f"{rate:.0f}% ({inv['rejected']}/{inv['attempts']})", rate >= targets["invalidProofRejectionRatePct"])

# --- throughput
L += ["## Throughput (RegisterOilBatch, parallel CLI clients)", "", "| concurrency | tx | committed | wall s | committed tx/s |", "|---|---|---|---|---|"]
for r in csv.DictReader((out / "throughput.csv").open()):
    w = float(r["wall_ms"]) / 1000
    L.append(f"| {r['concurrency']} | {r['n']} | {r['committed']} | {w:.1f} | {int(r['committed']) / w:.2f} |")
L += ["", "Each client is a separate CLI process (about 0.3 s start-up), so these numbers measure this client setup on one machine and are not the maximum throughput of Fabric.", ""]

# --- consistency
lines = [l.split() for l in (out / "consistency.txt").read_text().splitlines() if l.strip()]
same = len({(l[1], l[2]) for l in lines if len(l) >= 3}) == 1 and len(lines) == 4
L += ["## Peer ledger consistency", "", "| peer org | height | current block hash |", "|---|---|---|"] + [f"| {l[0]} | {l[1]} | {l[2][:16]}… |" for l in lines if len(l) >= 3] + [""]
status["peerLedgerConsistency"] = ("identical" if same else "DIFFERENT", same)

# --- unauthorized access (from the M4 scenario log)
if scen and scen.exists():
    t = re.sub(r"\x1b\[[0-9;]*m", "", scen.read_text())
    neg = [l for l in t.splitlines() if re.search(r"\[(rejected|refused)", l)]
    failed_neg = [l for l in t.splitlines() if l.startswith("FAIL")]
    p = 100 * len(neg) / (len(neg) + len(failed_neg)) if neg or failed_neg else 0
    L += ["## Unauthorized and invalid requests (from the M4 scenario log)", "",
          f"{len(neg)} negative checks passed (request refused for the intended reason); {len(failed_neg)} failed. Source: `{scen.name}`.", ""]
    status["unauthorizedAccessRefusedPct"] = (f"{len(neg)} refused, {len(failed_neg)} failed", len(failed_neg) == 0 and len(neg) > 0)
else:
    status["unauthorizedAccessRefusedPct"] = ("scenario log not found", None)

# --- indexer
if idxlog and idxlog.exists():
    ok = "M6 INDEXER CHECKS PASSED" in re.sub(r"\x1b\[[0-9;]*m", "", idxlog.read_text())
    status["indexerRebuildDigestEqual"] = ("yes" if ok else "no", ok)
else:
    status["indexerRebuildDigestEqual"] = ("not measured in this run (see 110-indexer-check.sh)", None)

L += ["## Targets versus measured results", "",
      "Targets are PROPOSED prototype acceptance values (`kpi/targets.json`), to be confirmed by the team; they are not from the project documents.", "",
      "| KPI | target | measured | result |", "|---|---|---|---|"]
for k, (m, okk) in status.items():
    L.append(f"| {k} | {targets[k]} | {m} | {'MET' if okk else 'NOT MET' if okk is False else 'not evaluated'} |")
L += ["", "## Limits of this study", "",
      "- One laptop, one run of K pipelines; no confidence intervals beyond the reported median and p95.",
      "- Latency includes CLI process start-up; Fabric Gateway clients would be faster.",
      "- Proof verification time on-chain is shown as an in-process proxy plus a difference estimate.",
      "- Orderer outage covers one orderer down (f=1); loss of quorum was not tested.",
      "- Single-party Groth16 setup and TEST-ONLY thresholds (see M4 design)."]
(out / "REPORT.md").write_text("\n".join(L) + "\n")
