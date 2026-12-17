// 翻译自 packages/bindings/src/data/envelope.ts
package data

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Hermes8905/polymarket-go/bindings"
)

// DataPage is the normalized paginated list shape produced by dataPageSchema
// (matching packages/bindings/src/data/envelope.ts:17-51).
// Wire `limit` and `offset` echoes are validated as integers and then dropped.
type DataPage[T any] struct {
	Items      []T                        `json:"items"`
	HasMore    bool                       `json:"hasMore"`
	NextCursor *bindings.PaginationCursor `json:"nextCursor,omitempty"`
}

// ParseDataPage parses the data-service paginated list envelope
// `{data: [...], pagination: {limit, offset, has_more, next_cursor}}` into DataPage[T],
// enforcing the invariant `has_more == (next_cursor != null)`.
func ParseDataPage[T any](rawBytes []byte, parseItem func([]byte) (T, error)) (DataPage[T], error) {
	if parseItem == nil {
		return DataPage[T]{}, errors.New("data page: item parser is required")
	}
	raw, err := decodeObject(rawBytes, "data page")
	if err != nil {
		return DataPage[T]{}, err
	}

	dataRaw, ok := raw["data"]
	if !ok {
		return DataPage[T]{}, errors.New("data page: missing required field data")
	}
	if isNullOrEmpty(dataRaw) {
		return DataPage[T]{}, errors.New("data page: field data must be array")
	}
	var itemPayloads []json.RawMessage
	if err := json.Unmarshal(dataRaw, &itemPayloads); err != nil {
		return DataPage[T]{}, fmt.Errorf("data page: field data must be array: %w", err)
	}

	pagRaw, ok := raw["pagination"]
	if !ok {
		return DataPage[T]{}, errors.New("data page: missing required field pagination")
	}
	pagObj, err := decodeObject(pagRaw, "data page pagination")
	if err != nil {
		return DataPage[T]{}, err
	}

	if _, err := reqInt64(pagObj, "limit"); err != nil {
		return DataPage[T]{}, fmt.Errorf("data page pagination: %w", err)
	}
	if _, err := reqInt64(pagObj, "offset"); err != nil {
		return DataPage[T]{}, fmt.Errorf("data page pagination: %w", err)
	}
	hasMore, err := reqBool(pagObj, "has_more")
	if err != nil {
		return DataPage[T]{}, fmt.Errorf("data page pagination: %w", err)
	}

	ncRaw, ok := pagObj["next_cursor"]
	if !ok {
		return DataPage[T]{}, errors.New("data page pagination: missing required field next_cursor")
	}
	var nextCursor *bindings.PaginationCursor
	trimmedNC := bytes.TrimSpace(ncRaw)
	if !bytes.Equal(trimmedNC, []byte("null")) {
		var ncStr string
		if err := json.Unmarshal(trimmedNC, &ncStr); err != nil {
			return DataPage[T]{}, fmt.Errorf("data page pagination: field next_cursor must be string or null: %w", err)
		}
		if len(ncStr) == 0 {
			return DataPage[T]{}, errors.New("data page pagination: field next_cursor must be non-empty")
		}
		c := bindings.ToPaginationCursor(ncStr)
		nextCursor = &c
	}

	if hasMore != (nextCursor != nil) {
		return DataPage[T]{}, errors.New("data page pagination.next_cursor: has_more and next_cursor must agree")
	}

	items := make([]T, len(itemPayloads))
	for i, payload := range itemPayloads {
		item, err := parseItem(payload)
		if err != nil {
			return DataPage[T]{}, fmt.Errorf("data page: data[%d]: %w", i, err)
		}
		items[i] = item
	}

	return DataPage[T]{
		Items:      items,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}, nil
}

// ParseDataEnvelope parses the data-service single-object envelope `{data: payload}`
// and unwraps it via parsePayload (matching dataEnvelopeSchema in envelope.ts:61-70).
func ParseDataEnvelope[T any](rawBytes []byte, parsePayload func([]byte) (T, error)) (T, error) {
	var zero T
	if parsePayload == nil {
		return zero, errors.New("data envelope: payload parser is required")
	}
	raw, err := decodeObject(rawBytes, "data envelope")
	if err != nil {
		return zero, err
	}
	payloadRaw, ok := raw["data"]
	if !ok {
		return zero, errors.New("data envelope: missing required field data")
	}
	return parsePayload(payloadRaw)
}
