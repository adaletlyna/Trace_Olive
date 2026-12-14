// Package zkcircuit holds everything the chaincode (verifier) and the laboratory tools (prover) must
// share byte for byte: the circuit, the public-witness builder and the commitment function.
// Align circuit, public-input schema, verification key and quality-rule version (handoff section 10).
package zkcircuit

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark-crypto/ecc/bn254/fr"
	mimcgc "github.com/consensys/gnark-crypto/ecc/bn254/fr/mimc"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/backend/witness"
	"github.com/consensys/gnark/frontend"
	mimcstd "github.com/consensys/gnark/std/hash/mimc"
)

// NParams is the number of measured quality parameters, in this fixed order:
//
//	0 free acidity   (% oleic acid x 100)
//	1 peroxide value (meq O2/kg x 10)
//	2 K232           (x 100)
//	3 K270           (x 100)
//	4 delta K        (x 1000)
//
// Sensory assessment stays outside the circuit (decision of 2026-12-12).
const NParams = 5

// QualityCircuit proves: every private measurement is <= the public maximum of the active rule, and
// the public commitment opens to (batch, rule version, measurements, salt).
// The commitment binds the proof to ONE oil batch and ONE rule version.
type QualityCircuit struct {
	Measure [NParams]frontend.Variable `gnark:",secret"`
	Salt    frontend.Variable          `gnark:",secret"`

	BatchField  frontend.Variable          `gnark:",public"`
	RuleVersion frontend.Variable          `gnark:",public"`
	Max         [NParams]frontend.Variable `gnark:",public"`
	Commitment  frontend.Variable          `gnark:",public"`
}

// Define declares the constraints.
func (c *QualityCircuit) Define(api frontend.API) error {
	for i := 0; i < NParams; i++ {
		api.AssertIsLessOrEqual(c.Measure[i], c.Max[i])
	}
	h, err := mimcstd.NewMiMC(api)
	if err != nil {
		return err
	}
	h.Write(c.BatchField, c.RuleVersion)
	h.Write(c.Measure[:]...)
	h.Write(c.Salt)
	api.AssertIsEqual(h.Sum(), c.Commitment)
	return nil
}

// BatchField maps an oil batch id to a field element (first 31 bytes of a domain-separated SHA-256).
func BatchField(batchID string) *big.Int {
	d := sha256.Sum256([]byte("traceolive:oil-batch:" + batchID))
	return new(big.Int).SetBytes(d[:31])
}

func block(x *big.Int) []byte { return x.FillBytes(make([]byte, 32)) }

// Commitment computes MiMC(batchField, ruleVersion, m0..m4, salt) outside the circuit. It must equal
// what the circuit computes; the chaincode recomputes it when the lab report is stored privately.
func Commitment(batchID string, ruleVersion uint64, m [NParams]uint64, salt []byte) ([]byte, error) {
	if len(salt) == 0 || len(salt) > 31 {
		return nil, errors.New("salt must be 1 to 31 bytes")
	}
	h := mimcgc.NewMiMC()
	w := func(x *big.Int) error { _, err := h.Write(block(x)); return err }
	if err := w(BatchField(batchID)); err != nil {
		return nil, err
	}
	if err := w(new(big.Int).SetUint64(ruleVersion)); err != nil {
		return nil, err
	}
	for _, v := range m {
		if err := w(new(big.Int).SetUint64(v)); err != nil {
			return nil, err
		}
	}
	if err := w(new(big.Int).SetBytes(salt)); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// PublicWitness builds the public inputs from ledger data. The chaincode never accepts a caller-supplied
// witness: batch, rule version and thresholds come from the ledger, the commitment from the private
// data hash check.
func PublicWitness(batchID string, ruleVersion uint64, max [NParams]uint64, commitment []byte) (witness.Witness, error) {
	if len(commitment) != 32 {
		return nil, errors.New("commitment must be 32 bytes")
	}
	c := new(big.Int).SetBytes(commitment)
	if c.Cmp(fr.Modulus()) >= 0 {
		return nil, errors.New("commitment is not a field element")
	}
	var a QualityCircuit
	a.BatchField = BatchField(batchID)
	a.RuleVersion = new(big.Int).SetUint64(ruleVersion)
	for i := range max {
		a.Max[i] = new(big.Int).SetUint64(max[i])
	}
	a.Commitment = c
	return frontend.NewWitness(&a, ecc.BN254.ScalarField(), frontend.PublicOnly())
}

// CheckVerifyingKey only checks that the bytes decode to a BN254 Groth16 verifying key.
func CheckVerifyingKey(vkBytes []byte) error {
	vk := groth16.NewVerifyingKey(ecc.BN254)
	if _, err := vk.ReadFrom(bytes.NewReader(vkBytes)); err != nil {
		return fmt.Errorf("not a valid Groth16/BN254 verifying key: %w", err)
	}
	return nil
}

// Verify checks a Groth16 proof against the verifying key and the public witness.
func Verify(vkBytes, proofBytes []byte, pub witness.Witness) error {
	vk := groth16.NewVerifyingKey(ecc.BN254)
	if _, err := vk.ReadFrom(bytes.NewReader(vkBytes)); err != nil {
		return fmt.Errorf("cannot decode verifying key: %w", err)
	}
	proof := groth16.NewProof(ecc.BN254)
	if _, err := proof.ReadFrom(bytes.NewReader(proofBytes)); err != nil {
		return fmt.Errorf("cannot decode: %w", err)
	}
	return groth16.Verify(proof, vk, pub)
}
