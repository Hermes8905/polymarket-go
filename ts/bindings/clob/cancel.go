// 翻译自 packages/bindings/src/clob/cancel.ts
package clob

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// CancelOrdersResponse is the response returned by CLOB cancel endpoints.
type CancelOrdersResponse struct {
	Canceled    []bindings.OrderId          `json:"canceled"`
	NotCanceled map[bindings.OrderId]string `json:"notCanceled"`
}

// ParseCancelOrdersResponse decodes a cancel orders JSON payload.
// Missing or null `canceled` / `not_canceled` fields are tolerated and normalized
// to empty slice / empty map; non-matching JSON types still return an error.
func ParseCancelOrdersResponse(data []byte) (CancelOrdersResponse, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return CancelOrdersResponse{}, fmt.Errorf("cancel orders response: %w", err)
	}
	if raw == nil {
		return CancelOrdersResponse{}, errors.New("cancel orders response: expected JSON object")
	}

	canceled := []bindings.OrderId{}
	if canceledRaw, ok := raw["canceled"]; ok {
		trimmed := bytes.TrimSpace(canceledRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			var list []string
			if err := json.Unmarshal(trimmed, &list); err != nil {
				return CancelOrdersResponse{}, fmt.Errorf("cancel orders response: invalid canceled array: %w", err)
			}
			canceled = make([]bindings.OrderId, len(list))
			for i, id := range list {
				canceled[i] = bindings.ToOrderId(id)
			}
		}
	}

	notCanceled := map[bindings.OrderId]string{}
	if ncRaw, ok := raw["not_canceled"]; ok {
		trimmed := bytes.TrimSpace(ncRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			var m map[string]string
			if err := json.Unmarshal(trimmed, &m); err != nil {
				return CancelOrdersResponse{}, fmt.Errorf("cancel orders response: invalid not_canceled map: %w", err)
			}
			for id, reason := range m {
				notCanceled[bindings.ToOrderId(id)] = reason
			}
		}
	}

	return CancelOrdersResponse{
		Canceled:    canceled,
		NotCanceled: notCanceled,
	}, nil
}

// UnmarshalJSON decodes wire JSON into CancelOrdersResponse.
func (r *CancelOrdersResponse) UnmarshalJSON(data []byte) error {
	parsed, err := ParseCancelOrdersResponse(data)
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}
