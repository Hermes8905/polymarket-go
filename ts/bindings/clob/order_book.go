// 翻译自 packages/bindings/src/clob/order-book.ts
package clob

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// OrderBookLevel represents a single price/size level in an order book.
type OrderBookLevel struct {
	Price bindings.DecimalString `json:"price"`
	Size  bindings.DecimalString `json:"size"`
}

// OrderBookHash is the SHA-1 hash of the serialized order book summary, encoded as 40 lowercase hex chars.
type OrderBookHash string

var orderBookHashPattern = regexp.MustCompile(`^[a-f0-9]{40}$`)

// ParseOrderBookHash validates a 40-character lowercase hex order book hash.
func ParseOrderBookHash(value string) (OrderBookHash, error) {
	if !orderBookHashPattern.MatchString(value) {
		return "", fmt.Errorf("invalid order book hash: %q", value)
	}
	return OrderBookHash(value), nil
}

// ParseOptionalOrderBookHashJSON parses a legacy order book hash tolerantly.
// Missing, empty, null, non-string, or unrecognized values resolve to nil rather than failing.
func ParseOptionalOrderBookHashJSON(raw json.RawMessage) *OrderBookHash {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return nil
	}
	h, err := ParseOrderBookHash(s)
	if err != nil {
		return nil
	}
	return &h
}

// OrderBook represents a CLOB order book snapshot.
type OrderBook struct {
	// AssetId is the exchange asset identifier for a CTF token or Polymarket V2 position.
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId bindings.ClobAssetId `json:"tokenId"`
	// ConditionId is the condition ID for the market this book belongs to.
	ConditionId bindings.ConditionId        `json:"conditionId"`
	Timestamp   *bindings.EpochMilliseconds `json:"timestamp,omitempty"`

	// Bids in ascending price order, lowest bid first.
	Bids []OrderBookLevel `json:"bids"`
	// Asks in descending price order, highest ask first.
	Asks []OrderBookLevel `json:"asks"`

	MinOrderSize   bindings.DecimalString  `json:"minOrderSize"`
	TickSize       bindings.TickSizeValue  `json:"tickSize"`
	NegRisk        bool                    `json:"negRisk"`
	LastTradePrice *bindings.DecimalString `json:"lastTradePrice,omitempty"`
	// Hash is the optional legacy book hash; nil when omitted or unrecognized.
	Hash *OrderBookHash `json:"hash,omitempty"`
}

// OrderBooks is a list of OrderBook snapshots.
type OrderBooks = []OrderBook

// FetchOrderBookResponse is an alias for OrderBook.
type FetchOrderBookResponse = OrderBook

// ParseOrderBookLevel decodes and validates an OrderBookLevel.
func ParseOrderBookLevel(data []byte) (OrderBookLevel, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return OrderBookLevel{}, fmt.Errorf("order book level: %w", err)
	}
	if raw == nil {
		return OrderBookLevel{}, errors.New("order book level: expected JSON object")
	}
	price, err := decodeRequiredString(raw, "price")
	if err != nil {
		return OrderBookLevel{}, fmt.Errorf("order book level: %w", err)
	}
	size, err := decodeRequiredString(raw, "size")
	if err != nil {
		return OrderBookLevel{}, fmt.Errorf("order book level: %w", err)
	}
	return OrderBookLevel{
		Price: bindings.ToDecimalString(price),
		Size:  bindings.ToDecimalString(size),
	}, nil
}

// UnmarshalJSON decodes wire JSON into OrderBookLevel.
func (l *OrderBookLevel) UnmarshalJSON(data []byte) error {
	parsed, err := ParseOrderBookLevel(data)
	if err != nil {
		return err
	}
	*l = parsed
	return nil
}

// ParseOrderBook decodes and validates a CLOB order book JSON payload.
func ParseOrderBook(data []byte) (OrderBook, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return OrderBook{}, fmt.Errorf("order book: %w", err)
	}
	if raw == nil {
		return OrderBook{}, errors.New("order book: expected JSON object")
	}

	marketStr, err := decodeRequiredString(raw, "market")
	if err != nil {
		return OrderBook{}, fmt.Errorf("order book: %w", err)
	}
	conditionID, err := bindings.ParseConditionId(marketStr)
	if err != nil {
		return OrderBook{}, fmt.Errorf("order book: market: %w", err)
	}

	assetIDStr, err := decodeRequiredString(raw, "asset_id")
	if err != nil {
		return OrderBook{}, fmt.Errorf("order book: %w", err)
	}
	assetID := bindings.ClobAssetId(assetIDStr)

	var timestamp *bindings.EpochMilliseconds
	if tsRaw, ok := raw["timestamp"]; ok {
		trimmed := bytes.TrimSpace(tsRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			var tsStr string
			if err := json.Unmarshal(trimmed, &tsStr); err != nil {
				return OrderBook{}, fmt.Errorf("order book: timestamp must be string: %w", err)
			}
			ms, err := bindings.ParseEpochMillisecondsString(tsStr)
			if err != nil {
				return OrderBook{}, fmt.Errorf("order book: timestamp: %w", err)
			}
			timestamp = &ms
		}
	}

	bids, err := decodeOrderBookLevels(raw, "bids")
	if err != nil {
		return OrderBook{}, err
	}
	asks, err := decodeOrderBookLevels(raw, "asks")
	if err != nil {
		return OrderBook{}, err
	}

	minOrderSize, err := decodeRequiredString(raw, "min_order_size")
	if err != nil {
		return OrderBook{}, fmt.Errorf("order book: %w", err)
	}

	tickSizeStr, err := decodeRequiredString(raw, "tick_size")
	if err != nil {
		return OrderBook{}, fmt.Errorf("order book: %w", err)
	}
	tickSize, err := bindings.ParseTickSizeValueFromString(tickSizeStr)
	if err != nil {
		return OrderBook{}, fmt.Errorf("order book: tick_size: %w", err)
	}

	negRiskRaw, ok := raw["neg_risk"]
	if !ok {
		return OrderBook{}, errors.New("order book: missing required field neg_risk")
	}
	var negRisk bool
	if err := json.Unmarshal(negRiskRaw, &negRisk); err != nil {
		return OrderBook{}, fmt.Errorf("order book: neg_risk must be boolean: %w", err)
	}

	var lastTradePrice *bindings.DecimalString
	if ltpRaw, ok := raw["last_trade_price"]; ok {
		trimmed := bytes.TrimSpace(ltpRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			var ltpStr string
			if err := json.Unmarshal(trimmed, &ltpStr); err != nil {
				return OrderBook{}, fmt.Errorf("order book: last_trade_price must be string: %w", err)
			}
			ds := bindings.ToDecimalString(ltpStr)
			lastTradePrice = &ds
		}
	}

	hash := ParseOptionalOrderBookHashJSON(raw["hash"])

	return OrderBook{
		AssetId:        assetID,
		TokenId:        assetID,
		ConditionId:    conditionID,
		Timestamp:      timestamp,
		Bids:           bids,
		Asks:           asks,
		MinOrderSize:   bindings.ToDecimalString(minOrderSize),
		TickSize:       tickSize,
		NegRisk:        negRisk,
		LastTradePrice: lastTradePrice,
		Hash:           hash,
	}, nil
}

func decodeOrderBookLevels(raw map[string]json.RawMessage, field string) ([]OrderBookLevel, error) {
	arrRaw, ok := raw[field]
	if !ok {
		return nil, fmt.Errorf("order book: missing required field %s", field)
	}
	var rawLevels []json.RawMessage
	if err := json.Unmarshal(arrRaw, &rawLevels); err != nil {
		return nil, fmt.Errorf("order book: %s must be array: %w", field, err)
	}
	if rawLevels == nil {
		return nil, fmt.Errorf("order book: %s must be array, got null", field)
	}
	levels := make([]OrderBookLevel, len(rawLevels))
	for i, item := range rawLevels {
		lvl, err := ParseOrderBookLevel(item)
		if err != nil {
			return nil, fmt.Errorf("order book: %s[%d]: %w", field, i, err)
		}
		levels[i] = lvl
	}
	return levels, nil
}

// UnmarshalJSON decodes wire JSON into OrderBook.
func (b *OrderBook) UnmarshalJSON(data []byte) error {
	parsed, err := ParseOrderBook(data)
	if err != nil {
		return err
	}
	*b = parsed
	return nil
}

// ParseOrderBooks decodes a JSON array of OrderBook payloads.
func ParseOrderBooks(data []byte) (OrderBooks, error) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil {
		return nil, fmt.Errorf("order books: %w", err)
	}
	if rawItems == nil {
		return nil, errors.New("order books: expected JSON array")
	}
	books := make(OrderBooks, len(rawItems))
	for i, item := range rawItems {
		book, err := ParseOrderBook(item)
		if err != nil {
			return nil, fmt.Errorf("order books[%d]: %w", i, err)
		}
		books[i] = book
	}
	return books, nil
}
