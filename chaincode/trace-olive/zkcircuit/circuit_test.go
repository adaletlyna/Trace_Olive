package zkcircuit

import (
	"math/big"
	"testing"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark/test"
)

func assignment(t *testing.T, meas, max [NParams]uint64, saltByte byte) *QualityCircuit {
	t.Helper()
	salt := []byte{saltByte, 2, 3, 4}
	com, err := Commitment("OB-1", 1, meas, salt)
	if err != nil {
		t.Fatal(err)
	}
	var a QualityCircuit
	for i := range meas {
		a.Measure[i] = new(big.Int).SetUint64(meas[i])
		a.Max[i] = new(big.Int).SetUint64(max[i])
	}
	a.Salt = new(big.Int).SetBytes(salt)
	a.BatchField = BatchField("OB-1")
	a.RuleVersion = 1
	a.Commitment = new(big.Int).SetBytes(com)
	return &a
}

var thr = [NParams]uint64{80, 200, 250, 22, 10}

// The circuit's MiMC and the out-of-circuit commitment must agree, and a threshold breach must be unsatisfiable.
func TestCircuitAgreesWithCommitment(t *testing.T) {
	var c QualityCircuit
	if err := test.IsSolved(&c, assignment(t, [NParams]uint64{52, 95, 181, 14, 4}, thr, 1), ecc.BN254.ScalarField()); err != nil {
		t.Fatalf("valid report not accepted: %v", err)
	}
}

func TestCircuitRejectsOverThreshold(t *testing.T) {
	var c QualityCircuit
	if err := test.IsSolved(&c, assignment(t, [NParams]uint64{81, 95, 181, 14, 4}, thr, 1), ecc.BN254.ScalarField()); err == nil {
		t.Fatal("over-threshold report was accepted")
	}
}

func TestCircuitRejectsWrongCommitment(t *testing.T) {
	var c QualityCircuit
	a := assignment(t, [NParams]uint64{52, 95, 181, 14, 4}, thr, 1)
	a.Commitment = big.NewInt(12345)
	if err := test.IsSolved(&c, a, ecc.BN254.ScalarField()); err == nil {
		t.Fatal("wrong commitment accepted")
	}
}
