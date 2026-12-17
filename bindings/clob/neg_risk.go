// 翻译自 packages/bindings/src/clob/neg-risk.ts
package clob

import (
	"encoding/json"
	"errors"
	"fmt"
)

// NegRisk is the decoded response from /neg-risk.
type NegRisk struct {
	NegRisk bool `json:"negRisk"`
}

// FetchNegRiskResponse is an alias for NegRisk.
type FetchNegRiskResponse = NegRisk

// ParseNegRisk decodes and validates a /neg-risk JSON payload.
func ParseNegRisk(data []byte) (NegRisk, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return NegRisk{}, fmt.Errorf("neg-risk response: %w", err)
	}
	if raw == nil {
		return NegRisk{}, errors.New("neg-risk response: expected JSON object")
	}
	valRaw, ok := raw["neg_risk"]
	if !ok {
		return NegRisk{}, errors.New("neg-risk response: missing required field neg_risk")
	}
	var negRisk bool
	if err := json.Unmarshal(valRaw, &negRisk); err != nil {
		return NegRisk{}, fmt.Errorf("neg-risk response: neg_risk must be boolean: %w", err)
	}
	return NegRisk{NegRisk: negRisk}, nil
}

// UnmarshalJSON decodes wire JSON ({"neg_risk": bool}) into NegRisk.
func (n *NegRisk) UnmarshalJSON(data []byte) error {
	parsed, err := ParseNegRisk(data)
	if err != nil {
		return err
	}
	*n = parsed
	return nil
}
