package main

import (
	"bytes"
	"log"
	"os"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"
)

type Cubic struct {
	X frontend.Variable `gnark:"x"`
	Y frontend.Variable `gnark:",public"`
}

func (c *Cubic) Define(api frontend.API) error {
	api.AssertIsEqual(c.Y, api.Add(api.Mul(c.X, c.X, c.X), c.X, 5))
	return nil
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func write(name string, b []byte) {
	check(os.WriteFile("artifacts/"+name, b, 0o644))
	log.Printf("wrote artifacts/%s (%d bytes)", name, len(b))
}

func main() {
	field := ecc.BN254.ScalarField()
	var circuit Cubic
	ccs, err := frontend.Compile(field, r1cs.NewBuilder, &circuit)
	check(err)
	pk, vk, err := groth16.Setup(ccs)
	check(err)

	w, err := frontend.NewWitness(&Cubic{X: 3, Y: 35}, field)
	check(err)
	pub, err := w.Public()
	check(err)
	proof, err := groth16.Prove(ccs, pk, w)
	check(err)

	var vb, pb bytes.Buffer
	_, err = vk.WriteTo(&vb)
	check(err)
	_, err = proof.WriteTo(&pb)
	check(err)
	pubBytes, err := pub.MarshalBinary()
	check(err)

	badPub, err := frontend.NewWitness(&Cubic{Y: 36}, field, frontend.PublicOnly())
	check(err)
	badBytes, err := badPub.MarshalBinary()
	check(err)

	tampered := append([]byte(nil), pb.Bytes()...)
	tampered[len(tampered)/2] ^= 0x01

	write("vk.bin", vb.Bytes())
	write("proof_good.bin", pb.Bytes())
	write("public_good.bin", pubBytes)
	write("public_bad.bin", badBytes)
	write("proof_tampered.bin", tampered)
}
