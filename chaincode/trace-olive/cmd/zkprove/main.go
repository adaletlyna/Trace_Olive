// Command zkprove is the laboratory's prover. It takes the private measurements and produces:
//
//	report.json     the private record (sent to the chaincode only as transient data)
//	commitment.hex  public commitment
//	proof.b64       Groth16 proof
//	report.sha256   SHA-256 of the exact bytes of report.json
//
// It refuses to prove when a measurement is above its threshold.
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"

	"traceolive/zkcircuit"
)

func list(s, name string) [zkcircuit.NParams]uint64 {
	var out [zkcircuit.NParams]uint64
	parts := strings.Split(s, ",")
	if len(parts) != zkcircuit.NParams {
		fatal(fmt.Errorf("%s needs %d comma-separated integers", name, zkcircuit.NParams))
	}
	for i, p := range parts {
		v, err := strconv.ParseUint(strings.TrimSpace(p), 10, 64)
		if err != nil {
			fatal(fmt.Errorf("%s[%d]: %w", name, i, err))
		}
		out[i] = v
	}
	return out
}

func main() {
	dir := flag.String("dir", "zk-artifacts", "directory with pk.bin")
	batch := flag.String("batch", "", "oil batch id")
	ver := flag.Uint64("ruleversion", 1, "rule version")
	maxS := flag.String("max", "", "thresholds of the active rule (5 integers)")
	measS := flag.String("measures", "", "measurements (5 integers, same scaling as the thresholds)")
	rid := flag.String("report-id", "", "report id")
	sample := flag.String("sample", "", "laboratory sample id")
	out := flag.String("out", "out", "output directory")
	flag.Parse()
	if *batch == "" || *rid == "" || *maxS == "" || *measS == "" {
		fatal(fmt.Errorf("-batch, -report-id, -max and -measures are required"))
	}
	max, meas := list(*maxS, "max"), list(*measS, "measures")
	for i := range meas {
		if meas[i] > max[i] {
			fatal(fmt.Errorf("cannot prove: measure %d (%d) is above its threshold (%d)", i, meas[i], max[i]))
		}
	}
	salt := make([]byte, 31)
	if _, err := rand.Read(salt); err != nil {
		fatal(err)
	}
	com, err := zkcircuit.Commitment(*batch, *ver, meas, salt)
	if err != nil {
		fatal(err)
	}

	var c zkcircuit.QualityCircuit
	ccs, err := frontend.Compile(ecc.BN254.ScalarField(), r1cs.NewBuilder, &c)
	if err != nil {
		fatal(err)
	}
	pk := groth16.NewProvingKey(ecc.BN254)
	f, err := os.Open(filepath.Join(*dir, "pk.bin"))
	if err != nil {
		fatal(err)
	}
	if _, err := pk.ReadFrom(f); err != nil {
		fatal(err)
	}
	f.Close()

	var a zkcircuit.QualityCircuit
	for i := range meas {
		a.Measure[i] = new(big.Int).SetUint64(meas[i])
		a.Max[i] = new(big.Int).SetUint64(max[i])
	}
	a.Salt = new(big.Int).SetBytes(salt)
	a.BatchField = zkcircuit.BatchField(*batch)
	a.RuleVersion = new(big.Int).SetUint64(*ver)
	a.Commitment = new(big.Int).SetBytes(com)
	w, err := frontend.NewWitness(&a, ecc.BN254.ScalarField())
	if err != nil {
		fatal(err)
	}
	proof, err := groth16.Prove(ccs, pk, w)
	if err != nil {
		fatal(err)
	}
	var pb bytes.Buffer
	if _, err := proof.WriteTo(&pb); err != nil {
		fatal(err)
	}

	rep := zkcircuit.Report{ReportID: *rid, SampleID: *sample, Measures: meas, SaltHex: hex.EncodeToString(salt), Commitment: hex.EncodeToString(com)}
	rb, err := json.Marshal(rep)
	if err != nil {
		fatal(err)
	}
	sum := sha256.Sum256(rb)
	if err := os.MkdirAll(*out, 0o700); err != nil {
		fatal(err)
	}
	wr := func(n string, b []byte) {
		if err := os.WriteFile(filepath.Join(*out, n), b, 0o600); err != nil {
			fatal(err)
		}
	}
	wr("report.json", rb)
	wr("commitment.hex", []byte(rep.Commitment))
	wr("proof.b64", []byte(base64.StdEncoding.EncodeToString(pb.Bytes())))
	wr("report.sha256", []byte(hex.EncodeToString(sum[:])))
	fmt.Printf("proved: commitment %s\nwrote %s/{report.json,commitment.hex,proof.b64,report.sha256}\n", rep.Commitment, *out)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "zkprove:", err)
	os.Exit(1)
}
