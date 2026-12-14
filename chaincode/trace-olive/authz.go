package main

import (
	"fmt"
	"strings"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// Roles come from the "role" attribute that the organization's CA writes into the certificate
// (Part 2 section 2.2: the credential carries the role; the contract decides which functions it may call).
const (
	roleFarmer      = "farmer"
	roleMill        = "mill"
	roleLab         = "laboratory"
	roleAuthority   = "authority"
	roleReader      = "reader" // read-only service identity for Flask, the indexer and the QR page
	roleBottler     = "bottler"
	roleDistributor = "distributor"
	roleRetailer    = "retailer"
)

// roleMSP binds each role to the only organization that may hold it.
var roleMSP = map[string]string{
	roleFarmer:      "CoopMSP",
	roleMill:        "MillMSP",
	roleLab:         "LabMSP",
	roleAuthority:   "AuthorityMSP",
	roleReader:      "AuthorityMSP",
	roleBottler:     "BottlerMSP",
	roleDistributor: "DistributorMSP",
	roleRetailer:    "RetailerMSP",
}

type caller struct {
	MSP  string
	Role string
}

func who(ctx contractapi.TransactionContextInterface) (caller, error) {
	id := ctx.GetClientIdentity()
	msp, err := id.GetMSPID()
	if err != nil {
		return caller{}, fmt.Errorf("cannot read the caller's MSP: %w", err)
	}
	role, found, err := id.GetAttributeValue("role")
	if err != nil {
		return caller{}, fmt.Errorf("cannot read the caller's role: %w", err)
	}
	if !found {
		return caller{}, fmt.Errorf("the caller's certificate carries no role attribute")
	}
	want, ok := roleMSP[role]
	if !ok || want != msp {
		return caller{}, fmt.Errorf("role %q is not valid for organization %s", role, msp)
	}
	return caller{MSP: msp, Role: role}, nil
}

// need returns the caller if its role is one of roles.
func need(ctx contractapi.TransactionContextInterface, fn string, roles ...string) (caller, error) {
	c, err := who(ctx)
	if err != nil {
		return c, err
	}
	for _, r := range roles {
		if c.Role == r {
			return c, nil
		}
	}
	return c, fmt.Errorf("role %q (%s) may not call %s (requires: %s)", c.Role, c.MSP, fn, strings.Join(roles, " or "))
}

// collectionFor is the laboratory's private data collection (one per laboratory organization).
func collectionFor(labMSP string) string { return "labReports_" + labMSP }
