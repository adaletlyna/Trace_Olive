package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"traceolive/zkcircuit"
)

// QualityReportPublic is the on-ledger record of a verified report: no measurements.
type QualityReportPublic struct {
	ReportID    string `json:"reportId"`
	OilBatchID  string `json:"oilBatchId"`
	RuleID      string `json:"ruleId"`
	RuleVersion uint64 `json:"ruleVersion"`
	Laboratory  string `json:"laboratory"`
	ReportHash  string `json:"reportHash"`
	Commitment  string `json:"commitment"`
	ProofHash   string `json:"proofHash"`
	CertifiedAt string `json:"certifiedAt"`
}

func qreportKey(id string) string { return "qreport:" + id }

// SubmitLabReport is step A. The laboratory sends its private report as transient data ("report").
// The chaincode checks that the commitment really opens to the measurements, then stores the report and
// the commitment in the laboratory's private data collection. Only LabMSP and AuthorityMSP peers endorse it,
// so the measurements never reach any other organization.
func (t *TraceOlive) SubmitLabReport(ctx contractapi.TransactionContextInterface, batchID string, reportID string, ruleID string, ruleVersion uint64) error {
	c, err := need(ctx, "SubmitLabReport", roleLab)
	if err != nil {
		return err
	}
	if err := checkID("report id", reportID); err != nil {
		return err
	}
	if _, err := t.GetOilBatch(ctx, batchID); err != nil {
		return err
	}
	tm, err := ctx.GetStub().GetTransient()
	if err != nil {
		return err
	}
	raw, ok := tm["report"]
	if !ok {
		return fmt.Errorf("transient field \"report\" is required")
	}
	var rep zkcircuit.Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		return fmt.Errorf("invalid report: %w", err)
	}
	if rep.ReportID != reportID {
		return fmt.Errorf("report id does not match the report")
	}
	salt, err := hex.DecodeString(rep.SaltHex)
	if err != nil {
		return fmt.Errorf("salt is not hex: %w", err)
	}
	want, err := zkcircuit.Commitment(batchID, ruleVersion, rep.Measures, salt)
	if err != nil {
		return err
	}
	if hex.EncodeToString(want) != rep.Commitment {
		return fmt.Errorf("commitment does not open to the report (batch, rule version, measures and salt)")
	}
	coll := collectionFor(c.MSP)
	if existing, err := ctx.GetStub().GetPrivateDataHash(coll, "report:"+reportID); err != nil {
		return err
	} else if existing != nil {
		return fmt.Errorf("report %s already exists", reportID)
	}
	if err := ctx.GetStub().PutPrivateData(coll, "report:"+reportID, raw); err != nil {
		return err
	}
	return ctx.GetStub().PutPrivateData(coll, "commit:"+reportID, []byte(rep.Commitment))
}

// CertifyQuality is step B. It verifies the Groth16 proof inside the chaincode. The public inputs are
// built from the ledger (batch, active rule thresholds) and from the private data hashes, never from
// anything the caller claims. Endorsement by 3 of 4 peers makes the verification independent of the caller.
func (t *TraceOlive) CertifyQuality(ctx contractapi.TransactionContextInterface, batchID string, reportID string, ruleID string, ruleVersion uint64, commitmentHex string, reportHashHex string, proofB64 string) error {
	c, err := need(ctx, "CertifyQuality", roleLab)
	if err != nil {
		return err
	}
	b, err := t.GetOilBatch(ctx, batchID)
	if err != nil {
		return err
	}
	if b.State != batchProcessed {
		return fmt.Errorf("oil batch %s is %s, only a PROCESSED batch can be certified", batchID, b.State)
	}
	active, err := t.GetActiveRule(ctx, ruleID)
	if err != nil {
		return err
	}
	if active.Version != ruleVersion {
		return fmt.Errorf("rule version %d is not the active version (%d)", ruleVersion, active.Version)
	}
	var dup QualityReportPublic
	if used, err := getJSON(ctx, qreportKey(reportID), &dup); err != nil {
		return err
	} else if used {
		return fmt.Errorf("report %s has already been used", reportID)
	}

	// Bind the proof inputs to the private report held by the laboratory.
	coll := collectionFor(c.MSP)
	h, err := ctx.GetStub().GetPrivateDataHash(coll, "report:"+reportID)
	if err != nil {
		return err
	}
	if h == nil {
		return fmt.Errorf("no private report %s in %s (run SubmitLabReport first)", reportID, coll)
	}
	if hex.EncodeToString(h) != reportHashHex {
		return fmt.Errorf("report hash does not match the private report")
	}
	ch, err := ctx.GetStub().GetPrivateDataHash(coll, "commit:"+reportID)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(commitmentHex))
	if ch == nil || hex.EncodeToString(ch) != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("commitment does not match the private report")
	}
	commitment, err := hex.DecodeString(commitmentHex)
	if err != nil {
		return fmt.Errorf("commitment is not hex: %w", err)
	}
	proof, err := base64.StdEncoding.DecodeString(proofB64)
	if err != nil {
		return fmt.Errorf("proof is not base64: %w", err)
	}
	vk, err := ctx.GetStub().GetState(ruleVKKey(ruleID, ruleVersion))
	if err != nil {
		return err
	}
	if vk == nil {
		return fmt.Errorf("no verifying key for rule %s version %d", ruleID, ruleVersion)
	}
	pub, err := zkcircuit.PublicWitness(batchID, ruleVersion, active.Max, commitment)
	if err != nil {
		return err
	}
	if err := zkcircuit.Verify(vk, proof, pub); err != nil {
		return fmt.Errorf("proof rejected: %v", err)
	}

	ts, err := txTime(ctx)
	if err != nil {
		return err
	}
	ph := sha256.Sum256(proof)
	rec := QualityReportPublic{
		ReportID: reportID, OilBatchID: batchID, RuleID: ruleID, RuleVersion: ruleVersion, Laboratory: c.MSP,
		ReportHash: reportHashHex, Commitment: commitmentHex, ProofHash: hex.EncodeToString(ph[:]), CertifiedAt: ts,
	}
	if err := putJSON(ctx, qreportKey(reportID), rec); err != nil {
		return err
	}
	b.State = batchTested
	b.Cert = &Certification{ReportID: reportID, RuleID: ruleID, RuleVersion: ruleVersion, Laboratory: c.MSP, CertifiedAt: ts, ZKPVerified: true}
	if err := putJSON(ctx, batchKey(batchID), b); err != nil {
		return err
	}
	return emit(ctx, "QualityCertified", map[string]any{"oilBatchId": batchID, "reportId": reportID, "ruleId": ruleID, "ruleVersion": ruleVersion, "laboratory": c.MSP})
}

// GetQualityReport returns the public record of a verified report.
func (t *TraceOlive) GetQualityReport(ctx contractapi.TransactionContextInterface, reportID string) (*QualityReportPublic, error) {
	var r QualityReportPublic
	ok, err := getJSON(ctx, qreportKey(reportID), &r)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("report %s does not exist", reportID)
	}
	return &r, nil
}

// GetLabReport returns the private report. Allowed: the laboratory of that collection and the authority role.
// The "reader" role (QR page, Flask, indexer) is refused even though its organization is a collection member.
func (t *TraceOlive) GetLabReport(ctx contractapi.TransactionContextInterface, labMSP string, reportID string) (string, error) {
	c, err := need(ctx, "GetLabReport", roleLab, roleAuthority)
	if err != nil {
		return "", err
	}
	if c.Role == roleLab && c.MSP != labMSP {
		return "", fmt.Errorf("role laboratory may only read its own reports")
	}
	b, err := ctx.GetStub().GetPrivateData(collectionFor(labMSP), "report:"+reportID)
	if err != nil {
		return "", err
	}
	if b == nil {
		return "", fmt.Errorf("report %s not found", reportID)
	}
	return string(b), nil
}
