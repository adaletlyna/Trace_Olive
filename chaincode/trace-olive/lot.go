package main

import (
	"fmt"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// Lot states.
const (
	lotBottled        = "BOTTLED"
	lotInDistribution = "IN_DISTRIBUTION"
	lotAtRetailer     = "AT_RETAILER"
)

// CustodyEvent is one entry of the custody history.
type CustodyEvent struct {
	Custodian string `json:"custodian"`
	Since     string `json:"since"`
	Via       string `json:"via"` // BOTTLING or the transfer id
}

// BottledLot is a lot of bottles drawn from one tested oil batch.
type BottledLot struct {
	LotID        string         `json:"lotId"`
	OilBatchID   string         `json:"oilBatchId"`
	Bottler      string         `json:"bottler"`
	BottleCount  uint64         `json:"bottleCount"`
	BottleSizeMl uint64         `json:"bottleSizeMl"`
	BottlingDate string         `json:"bottlingDate"`
	BestBefore   string         `json:"bestBefore"`
	State        string         `json:"state"`
	Custodian    string         `json:"custodian"`
	PendingXfer  string         `json:"pendingTransfer"`
	XferSeq      uint64         `json:"transferSeq"`
	History      []CustodyEvent `json:"history"`
}

// Transfer states.
const (
	xferPending  = "PENDING"
	xferAccepted = "ACCEPTED"
)

// Transfer is a two-step custody transfer: initiated by the current custodian, accepted by the recipient.
type Transfer struct {
	TransferID  string `json:"transferId"`
	LotID       string `json:"lotId"`
	From        string `json:"from"`
	To          string `json:"to"`
	State       string `json:"state"`
	InitiatedAt string `json:"initiatedAt"`
	AcceptedAt  string `json:"acceptedAt,omitempty"`
}

// nextHop defines the permitted custody chain of the scenario.
var nextHop = map[string]string{"BottlerMSP": "DistributorMSP", "DistributorMSP": "RetailerMSP"}

func lotKey(id string) string      { return "lot:" + id }
func transferKey(id string) string { return "transfer:" + id }

// CreateBottledLot creates a lot from a TESTED batch. The chaincode itself checks the verified certification:
// nobody can create a lot by claiming that verification succeeded.
func (t *TraceOlive) CreateBottledLot(ctx contractapi.TransactionContextInterface, lotID string, oilBatchID string, bottleCount int, bottleSizeMl int, bottlingDate string, bestBefore string) error {
	c, err := need(ctx, "CreateBottledLot", roleBottler)
	if err != nil {
		return err
	}
	if err := checkID("lot id", lotID); err != nil {
		return err
	}
	if err := parseDate("bottlingDate", bottlingDate); err != nil {
		return err
	}
	if err := parseDate("bestBefore", bestBefore); err != nil {
		return err
	}
	if bottleCount <= 0 || bottleSizeMl <= 0 {
		return fmt.Errorf("invalid bottle count or size: must be positive")
	}
	var dup BottledLot
	if ok, err := getJSON(ctx, lotKey(lotID), &dup); err != nil {
		return err
	} else if ok {
		return fmt.Errorf("lot %s already exists", lotID)
	}
	b, err := t.GetOilBatch(ctx, oilBatchID)
	if err != nil {
		return err
	}
	if b.State != batchTested || b.Cert == nil || !b.Cert.ZKPVerified {
		return fmt.Errorf("oil batch %s is %s, not TESTED with a verified quality report", oilBatchID, b.State)
	}
	volMl := uint64(bottleCount) * uint64(bottleSizeMl)
	if volMl > b.RemainingMl {
		return fmt.Errorf("bottled volume %d ml exceeds the remaining %d ml of batch %s", volMl, b.RemainingMl, oilBatchID)
	}
	b.RemainingMl -= volMl
	ts, err := txTime(ctx)
	if err != nil {
		return err
	}
	lot := BottledLot{
		LotID: lotID, OilBatchID: oilBatchID, Bottler: c.MSP,
		BottleCount: uint64(bottleCount), BottleSizeMl: uint64(bottleSizeMl),
		BottlingDate: bottlingDate, BestBefore: bestBefore,
		State: lotBottled, Custodian: c.MSP,
		PendingXfer: "",
		History:     []CustodyEvent{{Custodian: c.MSP, Since: ts, Via: "BOTTLING"}},
	}
	if err := putJSON(ctx, batchKey(oilBatchID), b); err != nil {
		return err
	}
	if err := putJSON(ctx, lotKey(lotID), lot); err != nil {
		return err
	}
	return emit(ctx, "LotBottled", map[string]any{"lotId": lotID, "oilBatchId": oilBatchID, "bottler": c.MSP})
}

func (t *TraceOlive) GetLot(ctx contractapi.TransactionContextInterface, lotID string) (*BottledLot, error) {
	var l BottledLot
	ok, err := getJSON(ctx, lotKey(lotID), &l)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("lot %s does not exist", lotID)
	}
	return &l, nil
}

// InitiateTransfer starts a custody transfer. Custody does not change yet.
func (t *TraceOlive) InitiateTransfer(ctx contractapi.TransactionContextInterface, lotID string, toOrg string) error {
	c, err := need(ctx, "InitiateTransfer", roleBottler, roleDistributor)
	if err != nil {
		return err
	}
	lot, err := t.GetLot(ctx, lotID)
	if err != nil {
		return err
	}
	if lot.Custodian != c.MSP {
		return fmt.Errorf("%s is not the current custodian of lot %s (%s)", c.MSP, lotID, lot.Custodian)
	}
	if lot.PendingXfer != "" {
		return fmt.Errorf("lot %s already has a pending transfer %s", lotID, lot.PendingXfer)
	}
	if nextHop[c.MSP] != toOrg {
		return fmt.Errorf("%s is not an authorized recipient for a transfer from %s", toOrg, c.MSP)
	}
	ts, err := txTime(ctx)
	if err != nil {
		return err
	}
	lot.XferSeq++
	id := fmt.Sprintf("CU-%s-%04d", lotID, lot.XferSeq)
	x := Transfer{TransferID: id, LotID: lotID, From: c.MSP, To: toOrg, State: xferPending, InitiatedAt: ts, AcceptedAt: ts}
	lot.PendingXfer = id
	if err := putJSON(ctx, transferKey(id), x); err != nil {
		return err
	}
	if err := putJSON(ctx, lotKey(lotID), lot); err != nil {
		return err
	}
	return emit(ctx, "TransferInitiated", map[string]any{"transferId": id, "lotId": lotID, "from": c.MSP, "to": toOrg})
}

// AcceptTransfer is performed by the recipient. Custody changes only here.
func (t *TraceOlive) AcceptTransfer(ctx contractapi.TransactionContextInterface, transferID string) error {
	c, err := need(ctx, "AcceptTransfer", roleDistributor, roleRetailer)
	if err != nil {
		return err
	}
	var x Transfer
	ok, err := getJSON(ctx, transferKey(transferID), &x)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("transfer %s does not exist", transferID)
	}
	if x.State != xferPending {
		return fmt.Errorf("transfer %s is %s, not PENDING", transferID, x.State)
	}
	if x.To != c.MSP {
		return fmt.Errorf("only the recipient %s may accept transfer %s", x.To, transferID)
	}
	lot, err := t.GetLot(ctx, x.LotID)
	if err != nil {
		return err
	}
	if lot.PendingXfer != transferID || lot.Custodian != x.From {
		return fmt.Errorf("transfer %s is no longer valid for lot %s", transferID, x.LotID)
	}
	ts, err := txTime(ctx)
	if err != nil {
		return err
	}
	x.State, x.AcceptedAt = xferAccepted, ts
	lot.Custodian, lot.PendingXfer = c.MSP, ""
	if c.MSP == "RetailerMSP" {
		lot.State = lotAtRetailer
	} else {
		lot.State = lotInDistribution
	}
	lot.History = append(lot.History, CustodyEvent{Custodian: c.MSP, Since: ts, Via: transferID})
	if err := putJSON(ctx, transferKey(transferID), x); err != nil {
		return err
	}
	if err := putJSON(ctx, lotKey(x.LotID), lot); err != nil {
		return err
	}
	return emit(ctx, "CustodyChanged", map[string]any{"transferId": transferID, "lotId": x.LotID, "from": x.From, "to": c.MSP})
}

func (t *TraceOlive) GetTransfer(ctx contractapi.TransactionContextInterface, transferID string) (*Transfer, error) {
	var x Transfer
	ok, err := getJSON(ctx, transferKey(transferID), &x)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("transfer %s does not exist", transferID)
	}
	return &x, nil
}
