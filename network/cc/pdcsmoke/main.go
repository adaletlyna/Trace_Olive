// pdcsmoke: M3 smoke chaincode for private data collections. Replaced by the scenario chaincode in M4.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

type Smoke struct{ contractapi.Contract }

// PutPrivate stores the transient field "value" in the collection. The payload never appears in the
// proposal or in the transaction on the channel; only its hash does.
func (s *Smoke) PutPrivate(ctx contractapi.TransactionContextInterface, collection, key string) error {
	tm, err := ctx.GetStub().GetTransient()
	if err != nil {
		return err
	}
	v, ok := tm["value"]
	if !ok {
		return fmt.Errorf("transient field 'value' is required")
	}
	return ctx.GetStub().PutPrivateData(collection, key, v)
}

// GetPrivate returns the payload. Fails for organizations that are not collection members.
func (s *Smoke) GetPrivate(ctx contractapi.TransactionContextInterface, collection, key string) (string, error) {
	b, err := ctx.GetStub().GetPrivateData(collection, key)
	if err != nil {
		return "", err
	}
	if b == nil {
		return "", fmt.Errorf("no private value for %s/%s on this peer", collection, key)
	}
	return string(b), nil
}

// GetPrivateHash returns SHA-256 of the payload. Any channel member can read the hash.
func (s *Smoke) GetPrivateHash(ctx contractapi.TransactionContextInterface, collection, key string) (string, error) {
	h, err := ctx.GetStub().GetPrivateDataHash(collection, key)
	if err != nil {
		return "", err
	}
	if h == nil {
		return "", fmt.Errorf("no private hash for %s/%s", collection, key)
	}
	return hex.EncodeToString(h), nil
}

// CertifyIfHashMatches is the public second step: it can be endorsed by peers that are NOT collection
// members, because it only needs the hash of the private record.
func (s *Smoke) CertifyIfHashMatches(ctx contractapi.TransactionContextInterface, collection, key, expectedSha256Hex string) error {
	h, err := ctx.GetStub().GetPrivateDataHash(collection, key)
	if err != nil {
		return err
	}
	if h == nil || hex.EncodeToString(h) != expectedSha256Hex {
		return fmt.Errorf("private record hash does not match the claimed report hash")
	}
	return ctx.GetStub().PutState("certified:"+key, []byte(expectedSha256Hex))
}

func (s *Smoke) GetPublic(ctx contractapi.TransactionContextInterface, key string) (string, error) {
	b, err := ctx.GetStub().GetState(key)
	if err != nil {
		return "", err
	}
	if b == nil {
		return "", fmt.Errorf("no public value for %s", key)
	}
	return string(b), nil
}

// Sha256Hex is a helper for tests.
func (s *Smoke) Sha256Hex(ctx contractapi.TransactionContextInterface, text string) string {
	h := sha256.Sum256([]byte(text))
	return hex.EncodeToString(h[:])
}

func main() {
	cc, err := contractapi.NewChaincode(&Smoke{})
	if err != nil {
		log.Panicf("create chaincode: %v", err)
	}
	server := &shim.ChaincodeServer{
		CCID:     os.Getenv("CHAINCODE_ID"),
		Address:  os.Getenv("CHAINCODE_SERVER_ADDRESS"),
		CC:       cc,
		TLSProps: shim.TLSProperties{Disabled: true},
	}
	if err := server.Start(); err != nil {
		log.Panicf("start chaincode server: %v", err)
	}
}
