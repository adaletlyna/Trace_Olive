package main

import (
	"fmt"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// Oil batch states.
const (
	batchProcessed = "PROCESSED"
	batchTested    = "TESTED"
)

// Certification is the public outcome of a verified zero-knowledge quality report.
// It contains no measurements, salt or commitment.
type Certification struct {
	ReportID    string `json:"reportId"`
	RuleID      string `json:"ruleId"`
	RuleVersion uint64 `json:"ruleVersion"`
	Laboratory  string `json:"laboratory"`
	CertifiedAt string `json:"certifiedAt"`
	ZKPVerified bool   `json:"zkpVerified"`
}

// OilBatch is a batch of oil pressed by a mill.
type OilBatch struct {
	OilBatchID  string         `json:"oilBatchId"`
	Mill        string         `json:"mill"`
	ProcessDate string         `json:"processDate"`
	VolumeMl    uint64         `json:"volumeMl"`
	RemainingMl uint64         `json:"remainingMl"`
	TestFixture bool           `json:"testFixture"`
	State       string         `json:"state"`
	Cert        *Certification `json:"certification"`
	CreatedAt   string         `json:"createdAt"`
}

func batchKey(id string) string { return "batch:" + id }

// RegisterOilBatch registers a pressed oil batch. In the prototype the batch is a registered test batch.
func (t *TraceOlive) RegisterOilBatch(ctx contractapi.TransactionContextInterface, oilBatchID string, processDate string, volumeL int, testFixture bool) error {
	c, err := need(ctx, "RegisterOilBatch", roleMill)
	if err != nil {
		return err
	}
	if err := checkID("oil batch id", oilBatchID); err != nil {
		return err
	}
	if err := parseDate("processDate", processDate); err != nil {
		return err
	}
	if volumeL <= 0 {
		return fmt.Errorf("invalid volume: must be positive litres")
	}
	var existing OilBatch
	ok, err := getJSON(ctx, batchKey(oilBatchID), &existing)
	if err != nil {
		return err
	}
	if ok {
		return fmt.Errorf("oil batch %s already exists", oilBatchID)
	}
	ts, err := txTime(ctx)
	if err != nil {
		return err
	}
	b := OilBatch{
		OilBatchID: oilBatchID, Mill: c.MSP, ProcessDate: processDate,
		VolumeMl: uint64(volumeL) * 1000, RemainingMl: uint64(volumeL) * 1000,
		TestFixture: testFixture, State: batchProcessed, CreatedAt: ts,
		Cert: &Certification{},
	}
	if err := putJSON(ctx, batchKey(oilBatchID), b); err != nil {
		return err
	}
	return emit(ctx, "OilBatchRegistered", map[string]any{"oilBatchId": oilBatchID, "mill": c.MSP})
}

// GetOilBatch returns a batch.
func (t *TraceOlive) GetOilBatch(ctx contractapi.TransactionContextInterface, oilBatchID string) (*OilBatch, error) {
	var b OilBatch
	ok, err := getJSON(ctx, batchKey(oilBatchID), &b)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("oil batch %s does not exist", oilBatchID)
	}
	return &b, nil
}
