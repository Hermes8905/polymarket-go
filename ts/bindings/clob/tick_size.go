// 翻译自 packages/bindings/src/clob/tick-size.ts
package clob

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// TickSize is the decoded response from /tick-size.
type TickSize struct {
	MinimumTickSize bindings.TickSizeValue `json:"minimumTickSize"`
}

// FetchTickSizeResponse is an alias for TickSize.
type FetchTickSizeResponse = TickSize

// ParseTickSize decodes and validates a /tick-size JSON payload.
func ParseTickSize(data []byte) (TickSize, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return TickSize{}, fmt.Errorf("tick-size response: %w", err)
	}
	if raw == nil {
		return TickSize{}, errors.New("tick-size response: expected JSON object")
	}
	valRaw, ok := raw["minimum_tick_size"]
	if !ok {
		return TickSize{}, errors.New("tick-size response: missing required field minimum_tick_size")
	}
	var ts bindings.TickSizeValue
	if err := json.Unmarshal(valRaw, &ts); err != nil {
		return TickSize{}, fmt.Errorf("tick-size response: invalid minimum_tick_size: %w", err)
	}
	return TickSize{MinimumTickSize: ts}, nil
}

// UnmarshalJSON decodes wire JSON ({"minimum_tick_size": number}) into TickSize.
func (t *TickSize) UnmarshalJSON(data []byte) error {
	parsed, err := ParseTickSize(data)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}
