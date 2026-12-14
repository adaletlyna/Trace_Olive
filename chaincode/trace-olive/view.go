package main

import (
	"fmt"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// PublicQuality is the consumer-visible quality status: the outcome, never the measurements.
type PublicQuality struct {
	Status      string `json:"status"`
	RuleID      string `json:"ruleId,omitempty"`
	RuleVersion uint64 `json:"ruleVersion,omitempty"`
	Laboratory  string `json:"laboratory,omitempty"`
	CertifiedAt string `json:"certifiedAt,omitempty"`
	ZKPVerified bool   `json:"zkpVerified"`
}

// PublicView is the limited subset behind the QR page.
type PublicView struct {
	LotID        string         `json:"lotId"`
	OilBatchID   string         `json:"oilBatchId"`
	Bottler      string         `json:"bottler"`
	BottlingDate string         `json:"bottlingDate"`
	BestBefore   string         `json:"bestBefore"`
	State        string         `json:"state"`
	Custodian    string         `json:"custodian"`
	Quality      PublicQuality  `json:"quality"`
	Custody      []CustodyEvent `json:"custodyHistory"`
}

// GetPublicView returns what a consumer may see. Measurements, salt, commitment and report ids are excluded.
func (t *TraceOlive) GetPublicView(ctx contractapi.TransactionContextInterface, lotID string) (*PublicView, error) {
	lot, err := t.GetLot(ctx, lotID)
	if err != nil {
		return nil, err
	}
	b, err := t.GetOilBatch(ctx, lot.OilBatchID)
	if err != nil {
		return nil, fmt.Errorf("batch of lot %s: %w", lotID, err)
	}
	q := PublicQuality{Status: "NOT_TESTED"}
	if b.Cert != nil && b.Cert.ZKPVerified {
		q = PublicQuality{Status: "TESTED", RuleID: b.Cert.RuleID, RuleVersion: b.Cert.RuleVersion,
			Laboratory: b.Cert.Laboratory, CertifiedAt: b.Cert.CertifiedAt, ZKPVerified: b.Cert.ZKPVerified}
	}
	return &PublicView{
		LotID: lot.LotID, OilBatchID: lot.OilBatchID, Bottler: lot.Bottler,
		BottlingDate: lot.BottlingDate, BestBefore: lot.BestBefore, State: lot.State,
		Custodian: lot.Custodian, Quality: q, Custody: lot.History,
	}, nil
}
