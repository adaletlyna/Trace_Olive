// Command zkbench measures proof generation and verification time of the quality circuit on this machine.
// Verification uses exactly the chaincode code path (zkcircuit.Verify: decode vk + proof, Groth16 verify).
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"

	"traceolive/zkcircuit"
)

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func main() {
	dir := flag.String("dir", "zk-artifacts", "directory with pk.bin and vk.bin")
	n := flag.Int("n", 20, "iterations")
	out := flag.String("out", "", "write JSON here")
	flag.Parse()

	var c zkcircuit.QualityCircuit
	t0 := time.Now()
	ccs, err := frontend.Compile(ecc.BN254.ScalarField(), r1cs.NewBuilder, &c)
	check(err)
	compile := time.Since(t0)

	pkBytes, err := os.ReadFile(filepath.Join(*dir, "pk.bin"))
	check(err)
	vkBytes, err := os.ReadFile(filepath.Join(*dir, "vk.bin"))
	check(err)
	pk := groth16.NewProvingKey(ecc.BN254)
	t0 = time.Now()
	_, err = pk.ReadFrom(bytes.NewReader(pkBytes))
	check(err)
	loadPK := time.Since(t0)

	max := [zkcircuit.NParams]uint64{80, 200, 250, 22, 10}
	var prove, verify []float64
	var proofSize int
	for i := 0; i < *n; i++ {
		meas := [zkcircuit.NParams]uint64{52 + uint64(i%5), 95, 181, 14, 4}
		salt := []byte{byte(i + 1), 7, 7, 7}
		batch := fmt.Sprintf("BENCH-%d", i)
		com, err := zkcircuit.Commitment(batch, 1, meas, salt)
		check(err)
		var a zkcircuit.QualityCircuit
		for j := range meas {
			a.Measure[j], a.Max[j] = new(big.Int).SetUint64(meas[j]), new(big.Int).SetUint64(max[j])
		}
		a.Salt, a.BatchField, a.RuleVersion = new(big.Int).SetBytes(salt), zkcircuit.BatchField(batch), 1
		a.Commitment = new(big.Int).SetBytes(com)
		w, err := frontend.NewWitness(&a, ecc.BN254.ScalarField())
		check(err)

		t := time.Now()
		proof, err := groth16.Prove(ccs, pk, w)
		check(err)
		prove = append(prove, ms(time.Since(t)))

		var pb bytes.Buffer
		_, err = proof.WriteTo(&pb)
		check(err)
		proofSize = pb.Len()
		pub, err := zkcircuit.PublicWitness(batch, 1, max, com)
		check(err)
		t = time.Now()
		check(zkcircuit.Verify(vkBytes, pb.Bytes(), pub))
		verify = append(verify, ms(time.Since(t)))
	}
	res := map[string]any{
		"goVersion": runtime.Version(), "cpus": runtime.NumCPU(), "iterations": *n,
		"constraints": ccs.GetNbConstraints(), "compileMs": ms(compile), "loadProvingKeyMs": ms(loadPK),
		"pkBytes": len(pkBytes), "vkBytes": len(vkBytes), "proofBytes": proofSize,
		"proveMs": prove, "verifyMs": verify,
	}
	b, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(b))
	if *out != "" {
		check(os.WriteFile(*out, b, 0o644))
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "zkbench:", err)
		os.Exit(1)
	}
}
