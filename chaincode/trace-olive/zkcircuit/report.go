package zkcircuit

// Report is the laboratory's private record. It is sent to the peers as transient data, stored in the
// private data collection, and never written to the channel. Its SHA-256 (over the exact bytes) is the
// "report hash"; the commitment is stored under a second private key so that peers outside the
// collection can check both through GetPrivateDataHash.
type Report struct {
	ReportID   string          `json:"reportId"`
	SampleID   string          `json:"sampleId"`
	Measures   [NParams]uint64 `json:"measures"`
	SaltHex    string          `json:"salt"`
	Commitment string          `json:"commitment"`
}
