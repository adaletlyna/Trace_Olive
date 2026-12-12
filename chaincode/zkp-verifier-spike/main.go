package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log"
	"os"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/backend/witness"
	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

type VerifierContract struct {
	contractapi.Contract
}

// RegisterVK stores a Groth16 verifying key (base64) under a rule name.
func (c *VerifierContract) RegisterVK(ctx contractapi.TransactionContextInterface, ruleID string, vkB64 string) error {
	vkBytes, err := base64.StdEncoding.DecodeString(vkB64)
	if err != nil {
		return fmt.Errorf("vk is not valid base64: %w", err)
	}
	vk := groth16.NewVerifyingKey(ecc.BN254)
	if _, err := vk.ReadFrom(bytes.NewReader(vkBytes)); err != nil {
		return fmt.Errorf("invalid verifying key: %w", err)
	}
	existing, err := ctx.GetStub().GetState("vk:" + ruleID)
	if err != nil {
		return err
	}
	if existing != nil {
		return fmt.Errorf("rule %s already registered", ruleID)
	}
	return ctx.GetStub().PutState("vk:"+ruleID, vkBytes)
}

// VerifyProof checks a proof + public witness against the registered key.
// Valid: records a marker on the ledger. Invalid: returns an error (no block).
func (c *VerifierContract) VerifyProof(ctx contractapi.TransactionContextInterface, ruleID string, proofB64 string, publicB64 string) (string, error) {
	vkBytes, err := ctx.GetStub().GetState("vk:" + ruleID)
	if err != nil {
		return "", err
	}
	if vkBytes == nil {
		return "", fmt.Errorf("rule %s is not registered", ruleID)
	}
	vk := groth16.NewVerifyingKey(ecc.BN254)
	if _, err := vk.ReadFrom(bytes.NewReader(vkBytes)); err != nil {
		return "", fmt.Errorf("stored verifying key unreadable: %w", err)
	}

	proofBytes, err := base64.StdEncoding.DecodeString(proofB64)
	if err != nil {
		return "", fmt.Errorf("proof is not valid base64: %w", err)
	}
	proof := groth16.NewProof(ecc.BN254)
	if _, err := proof.ReadFrom(bytes.NewReader(proofBytes)); err != nil {
		return "", fmt.Errorf("proof rejected (cannot decode): %w", err)
	}

	pubBytes, err := base64.StdEncoding.DecodeString(publicB64)
	if err != nil {
		return "", fmt.Errorf("public witness is not valid base64: %w", err)
	}
	pub, err := witness.New(ecc.BN254.ScalarField())
	if err != nil {
		return "", err
	}
	if err := pub.UnmarshalBinary(pubBytes); err != nil {
		return "", fmt.Errorf("public witness rejected (cannot decode): %w", err)
	}

	if err := groth16.Verify(proof, vk, pub); err != nil {
		return "", fmt.Errorf("proof rejected: %w", err)
	}

	h := sha256.New()
	h.Write(proofBytes)
	h.Write(pubBytes)
	key := "verified:" + ruleID + ":" + hex.EncodeToString(h.Sum(nil))
	if err := ctx.GetStub().PutState(key, []byte("OK")); err != nil {
		return "", err
	}
	return key, nil
}

func main() {
	cc, err := contractapi.NewChaincode(&VerifierContract{})
	if err != nil {
		log.Panicf("error creating chaincode: %v", err)
	}
	ccid := os.Getenv("CHAINCODE_ID")
	addr := os.Getenv("CHAINCODE_SERVER_ADDRESS")
	if ccid == "" || addr == "" {
		log.Fatal("CHAINCODE_ID and CHAINCODE_SERVER_ADDRESS must be set")
	}
	server := &shim.ChaincodeServer{
		CCID:     ccid,
		Address:  addr,
		CC:       cc,
		TLSProps: shim.TLSProperties{Disabled: true},
	}
	if err := server.Start(); err != nil {
		log.Panicf("error starting chaincode server: %v", err)
	}
}
