// Command zksetup compiles the quality circuit and runs a single-party Groth16 setup.
// PROTOTYPE ONLY: a single-party setup leaves "toxic waste" with whoever ran it. A production system
// needs a multi-party ceremony.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"

	"traceolive/zkcircuit"
)

func main() {
	out := flag.String("out", "zk-artifacts", "output directory")
	flag.Parse()
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fatal(err)
	}
	var c zkcircuit.QualityCircuit
	ccs, err := frontend.Compile(ecc.BN254.ScalarField(), r1cs.NewBuilder, &c)
	if err != nil {
		fatal(err)
	}
	pk, vk, err := groth16.Setup(ccs)
	if err != nil {
		fatal(err)
	}
	pf, err := os.Create(filepath.Join(*out, "pk.bin"))
	if err != nil {
		fatal(err)
	}
	if _, err := pk.WriteTo(pf); err != nil {
		fatal(err)
	}
	pf.Close()
	vf, err := os.Create(filepath.Join(*out, "vk.bin"))
	if err != nil {
		fatal(err)
	}
	if _, err := vk.WriteTo(vf); err != nil {
		fatal(err)
	}
	vf.Close()
	fmt.Printf("constraints: %d\nwrote %s/pk.bin and %s/vk.bin\n", ccs.GetNbConstraints(), *out, *out)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "zksetup:", err)
	os.Exit(1)
}
