package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"traceolive/zkcircuit"
)

// TraceOlive is the single contract of the prototype.
type TraceOlive struct {
	contractapi.Contract
}

// Rule states.
const (
	ruleProposed   = "PROPOSED"
	ruleActive     = "ACTIVE"
	ruleSuperseded = "SUPERSEDED"
)

// councilQuorum is the number of distinct council organizations that must approve a rule.
// The council is simulated with identities carrying council=approver in the four consortium orgs
// (no Platform MSP, the platform operator has no authority over rules).
const councilQuorum = 3

var councilMSPs = map[string]bool{"CoopMSP": true, "MillMSP": true, "LabMSP": true, "AuthorityMSP": true}

// QualityRule is a versioned set of thresholds plus the hash of the verifying key.
type QualityRule struct {
	RuleID      string                    `json:"ruleId"`
	Version     uint64                    `json:"version"`
	Max         [zkcircuit.NParams]uint64 `json:"max"`
	TestOnly    bool                      `json:"testOnly"`
	VKHash      string                    `json:"vkHash"`
	ContentHash string                    `json:"contentHash"`
	Status      string                    `json:"status"`
	ProposedBy  string                    `json:"proposedBy"`
	ProposedAt  string                    `json:"proposedAt"`
	Approvals   []string                  `json:"approvals"`
	ActivatedAt string                    `json:"activatedAt"`
}

// RuleInput is the JSON accepted by ProposeRule.
type RuleInput struct {
	FreeAcidityMax uint64 `json:"freeAcidityMax"` // x100
	PeroxideMax    uint64 `json:"peroxideMax"`    // x10
	K232Max        uint64 `json:"k232Max"`        // x100
	K270Max        uint64 `json:"k270Max"`        // x100
	DeltaKMax      uint64 `json:"deltaKMax"`      // x1000
	TestOnly       bool   `json:"testOnly"`
}

func ruleKey(id string, v uint64) string   { return fmt.Sprintf("rule:%s:%04d", id, v) }
func ruleVKKey(id string, v uint64) string { return fmt.Sprintf("rulevk:%s:%04d", id, v) }
func ruleLatestKey(id string) string       { return "rulelatest:" + id }
func ruleActiveKey(id string) string       { return "ruleactive:" + id }

func ruleHash(id string, v uint64, max [zkcircuit.NParams]uint64, vkHash string) string {
	return sha256Hex([]byte(fmt.Sprintf("%s|%d|%d|%d|%d|%d|%d|%s", id, v, max[0], max[1], max[2], max[3], max[4], vkHash)))
}

// ProposeRule registers a new rule version and its verifying key. It is not usable until the council approves it.
func (t *TraceOlive) ProposeRule(ctx contractapi.TransactionContextInterface, ruleID string, version uint64, inputJSON string, vkB64 string) error {
	c, err := need(ctx, "ProposeRule", roleFarmer, roleMill, roleLab, roleAuthority)
	if err != nil {
		return err
	}
	if err := checkID("rule id", ruleID); err != nil {
		return err
	}
	var in RuleInput
	if err := json.Unmarshal([]byte(inputJSON), &in); err != nil {
		return fmt.Errorf("invalid rule input: %w", err)
	}
	if !in.TestOnly {
		return fmt.Errorf("only TEST-ONLY rules are accepted in the prototype (testOnly must be true)")
	}
	var latest uint64
	if _, err := getJSON(ctx, ruleLatestKey(ruleID), &latest); err != nil {
		return err
	}
	if version != latest+1 {
		return fmt.Errorf("version must be %d (versions are consecutive), got %d", latest+1, version)
	}
	vk, err := base64.StdEncoding.DecodeString(vkB64)
	if err != nil {
		return fmt.Errorf("verifying key is not valid base64: %w", err)
	}
	if err := zkcircuit.CheckVerifyingKey(vk); err != nil {
		return err
	}
	ts, err := txTime(ctx)
	if err != nil {
		return err
	}
	max := [zkcircuit.NParams]uint64{in.FreeAcidityMax, in.PeroxideMax, in.K232Max, in.K270Max, in.DeltaKMax}
	vkHash := sha256Hex(vk)
	r := QualityRule{
		RuleID: ruleID, Version: version, Max: max, TestOnly: true, VKHash: vkHash,
		ContentHash: ruleHash(ruleID, version, max, vkHash), Status: ruleProposed,
		ProposedBy: c.MSP, ProposedAt: ts, Approvals: []string{},
		ActivatedAt: "",
	}
	if err := putJSON(ctx, ruleKey(ruleID, version), r); err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(ruleVKKey(ruleID, version), vk); err != nil {
		return err
	}
	if err := putJSON(ctx, ruleLatestKey(ruleID), version); err != nil {
		return err
	}
	return emit(ctx, "RuleProposed", map[string]any{"ruleId": ruleID, "version": version, "contentHash": r.ContentHash, "by": c.MSP})
}

// ApproveRule records one council approval. The approver states the content hash it reviewed,
// so approving a rule that differs from what was reviewed is impossible.
func (t *TraceOlive) ApproveRule(ctx contractapi.TransactionContextInterface, ruleID string, version uint64, contentHash string) error {
	c, err := who(ctx)
	if err != nil {
		return err
	}
	attr, _, err := ctx.GetClientIdentity().GetAttributeValue("council")
	if err != nil {
		return err
	}
	if !councilMSPs[c.MSP] || attr != "approver" {
		return fmt.Errorf("only a council approver identity may approve rules (organization %s, council attribute %q)", c.MSP, attr)
	}
	var r QualityRule
	ok, err := getJSON(ctx, ruleKey(ruleID, version), &r)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("rule %s version %d does not exist", ruleID, version)
	}
	if r.Status != ruleProposed {
		return fmt.Errorf("rule %s version %d is %s, not PROPOSED", ruleID, version, r.Status)
	}
	if contentHash != r.ContentHash {
		return fmt.Errorf("content hash does not match the proposed rule")
	}
	for _, a := range r.Approvals {
		if a == c.MSP {
			return fmt.Errorf("organization %s has already approved this rule", c.MSP)
		}
	}
	r.Approvals = append(r.Approvals, c.MSP)
	sort.Strings(r.Approvals)
	if err := emit(ctx, "RuleApproved", map[string]any{"ruleId": ruleID, "version": version, "by": c.MSP}); err != nil {
		return err
	}
	if len(r.Approvals) >= councilQuorum {
		ts, err := txTime(ctx)
		if err != nil {
			return err
		}
		var prev uint64
		hasPrev, err := getJSON(ctx, ruleActiveKey(ruleID), &prev)
		if err != nil {
			return err
		}
		if hasPrev {
			var old QualityRule
			if _, err := getJSON(ctx, ruleKey(ruleID, prev), &old); err != nil {
				return err
			}
			old.Status = ruleSuperseded
			if err := putJSON(ctx, ruleKey(ruleID, prev), old); err != nil {
				return err
			}
		}
		r.Status = ruleActive
		r.ActivatedAt = ts
		if err := putJSON(ctx, ruleActiveKey(ruleID), version); err != nil {
			return err
		}
		if err := emit(ctx, "RuleActivated", map[string]any{"ruleId": ruleID, "version": version, "approvals": r.Approvals}); err != nil {
			return err
		}
	}
	return putJSON(ctx, ruleKey(ruleID, version), r)
}

// GetRule returns one rule version.
func (t *TraceOlive) GetRule(ctx contractapi.TransactionContextInterface, ruleID string, version uint64) (*QualityRule, error) {
	var r QualityRule
	ok, err := getJSON(ctx, ruleKey(ruleID, version), &r)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("rule %s version %d does not exist", ruleID, version)
	}
	return &r, nil
}

// GetActiveRule returns the currently active version of a rule.
func (t *TraceOlive) GetActiveRule(ctx contractapi.TransactionContextInterface, ruleID string) (*QualityRule, error) {
	var v uint64
	ok, err := getJSON(ctx, ruleActiveKey(ruleID), &v)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("rule %s has no active version", ruleID)
	}
	return t.GetRule(ctx, ruleID, v)
}
