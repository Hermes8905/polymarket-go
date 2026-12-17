// 翻译自 packages/bindings/src/clob/builder.ts
package clob

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// BuilderFeesBps is the basis-point denominator (10,000) used to normalize builder fee rates.
const BuilderFeesBps = 10_000

// BuilderTrade represents a trade attributed to a builder.
type BuilderTrade struct {
	Id string `json:"id"`
	// AssetId is the exchange asset identifier for a CTF token or Polymarket V2 position.
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId        bindings.ClobAssetId `json:"tokenId"`
	TradeType      string               `json:"tradeType"`
	TakerOrderHash string               `json:"takerOrderHash"`
	Builder        string               `json:"builder"`
	// ConditionId is the condition ID for the market associated with this trade.
	ConditionId     bindings.ConditionId        `json:"conditionId"`
	Side            bindings.OrderSide          `json:"side"`
	Size            bindings.DecimalString      `json:"size"`
	SizeUsdc        bindings.DecimalString      `json:"sizeUsdc"`
	Price           bindings.DecimalString      `json:"price"`
	Status          string                      `json:"status"`
	Outcome         string                      `json:"outcome"`
	OutcomeIndex    int                         `json:"outcomeIndex"`
	Owner           string                      `json:"owner"`
	Maker           string                      `json:"maker"`
	TransactionHash string                      `json:"transactionHash"`
	MatchedAt       bindings.IsoDateTimeString  `json:"matchedAt"`
	BucketIndex     int                         `json:"bucketIndex"`
	Fee             bindings.DecimalString      `json:"fee"`
	FeeUsdc         bindings.DecimalString      `json:"feeUsdc"`
	ErrMsg          *string                     `json:"errMsg,omitempty"`
	CreatedAt       *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	UpdatedAt       *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
}

// ParseBuilderTrade decodes and validates a BuilderTrade wire JSON payload.
func ParseBuilderTrade(data []byte) (BuilderTrade, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	if raw == nil {
		return BuilderTrade{}, errors.New("builder trade: expected JSON object")
	}

	id, err := decodeRequiredString(raw, "id")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	tradeType, err := decodeRequiredString(raw, "tradeType")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	takerOrderHash, err := decodeRequiredString(raw, "takerOrderHash")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	builder, err := decodeRequiredString(raw, "builder")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	marketStr, err := decodeRequiredString(raw, "market")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	conditionID, err := bindings.ParseConditionId(marketStr)
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: market: %w", err)
	}
	assetIDStr, err := decodeRequiredString(raw, "assetId")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	assetID := bindings.ClobAssetId(assetIDStr)

	sideStr, err := decodeRequiredString(raw, "side")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	side, err := bindings.ParseOrderSide(sideStr)
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: side: %w", err)
	}

	size, err := decodeRequiredString(raw, "size")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	sizeUsdc, err := decodeRequiredString(raw, "sizeUsdc")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	price, err := decodeRequiredString(raw, "price")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	status, err := decodeRequiredString(raw, "status")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	outcome, err := decodeRequiredString(raw, "outcome")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}

	outcomeIndexRaw, ok := raw["outcomeIndex"]
	if !ok {
		return BuilderTrade{}, errors.New("builder trade: missing required field outcomeIndex")
	}
	outcomeIndex64, err := bindings.ParseJSONInt64(outcomeIndexRaw)
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: outcomeIndex: %w", err)
	}

	owner, err := decodeRequiredString(raw, "owner")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	maker, err := decodeRequiredString(raw, "maker")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	txHash, err := decodeRequiredString(raw, "transactionHash")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}

	matchTimeRaw, ok := raw["matchTime"]
	if !ok {
		return BuilderTrade{}, errors.New("builder trade: missing required field matchTime")
	}
	matchedAt, err := bindings.ParseEpochLikeToIsoDateTimeStringJSON(matchTimeRaw)
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: matchTime: %w", err)
	}

	bucketIndexRaw, ok := raw["bucketIndex"]
	if !ok {
		return BuilderTrade{}, errors.New("builder trade: missing required field bucketIndex")
	}
	bucketIndex64, err := bindings.ParseJSONInt64(bucketIndexRaw)
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: bucketIndex: %w", err)
	}

	fee, err := decodeRequiredString(raw, "fee")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}
	feeUsdc, err := decodeRequiredString(raw, "feeUsdc")
	if err != nil {
		return BuilderTrade{}, fmt.Errorf("builder trade: %w", err)
	}

	var errMsg *string
	if emRaw, ok := raw["err_msg"]; ok {
		trimmed := bytes.TrimSpace(emRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			var s string
			if err := json.Unmarshal(trimmed, &s); err != nil {
				return BuilderTrade{}, fmt.Errorf("builder trade: err_msg: %w", err)
			}
			errMsg = &s
		}
	}

	var createdAt *bindings.IsoDateTimeString
	if caRaw, ok := raw["createdAt"]; ok {
		ts, err := bindings.ParseDateLikeToIsoDateTimeStringJSON(caRaw)
		if err != nil {
			return BuilderTrade{}, fmt.Errorf("builder trade: createdAt: %w", err)
		}
		createdAt = &ts
	}

	var updatedAt *bindings.IsoDateTimeString
	if uaRaw, ok := raw["updatedAt"]; ok {
		ts, err := bindings.ParseDateLikeToIsoDateTimeStringJSON(uaRaw)
		if err != nil {
			return BuilderTrade{}, fmt.Errorf("builder trade: updatedAt: %w", err)
		}
		updatedAt = &ts
	}

	return BuilderTrade{
		Id:              id,
		AssetId:         assetID,
		TokenId:         assetID,
		TradeType:       tradeType,
		TakerOrderHash:  takerOrderHash,
		Builder:         builder,
		ConditionId:     conditionID,
		Side:            side,
		Size:            bindings.ToDecimalString(size),
		SizeUsdc:        bindings.ToDecimalString(sizeUsdc),
		Price:           bindings.ToDecimalString(price),
		Status:          status,
		Outcome:         outcome,
		OutcomeIndex:    int(outcomeIndex64),
		Owner:           owner,
		Maker:           maker,
		TransactionHash: txHash,
		MatchedAt:       matchedAt,
		BucketIndex:     int(bucketIndex64),
		Fee:             bindings.ToDecimalString(fee),
		FeeUsdc:         bindings.ToDecimalString(feeUsdc),
		ErrMsg:          errMsg,
		CreatedAt:       createdAt,
		UpdatedAt:       updatedAt,
	}, nil
}

// UnmarshalJSON decodes wire JSON into BuilderTrade.
func (t *BuilderTrade) UnmarshalJSON(data []byte) error {
	parsed, err := ParseBuilderTrade(data)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

// PaginatedBuilderTrades is a cursor-paginated page of BuilderTrade records.
type PaginatedBuilderTrades struct {
	Limit      int            `json:"limit"`
	Count      int            `json:"count"`
	NextCursor string         `json:"nextCursor"`
	Data       []BuilderTrade `json:"data"`
}

// ParsePaginatedBuilderTrades decodes wire JSON for paginated builder trades.
func ParsePaginatedBuilderTrades(data []byte) (PaginatedBuilderTrades, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return PaginatedBuilderTrades{}, fmt.Errorf("paginated builder trades: %w", err)
	}
	if raw == nil {
		return PaginatedBuilderTrades{}, errors.New("paginated builder trades: expected JSON object")
	}

	limitRaw, ok := raw["limit"]
	if !ok {
		return PaginatedBuilderTrades{}, errors.New("paginated builder trades: missing required field limit")
	}
	limit, err := bindings.ParseJSONInt64(limitRaw)
	if err != nil {
		return PaginatedBuilderTrades{}, fmt.Errorf("paginated builder trades: limit: %w", err)
	}

	countRaw, ok := raw["count"]
	if !ok {
		return PaginatedBuilderTrades{}, errors.New("paginated builder trades: missing required field count")
	}
	count, err := bindings.ParseJSONInt64(countRaw)
	if err != nil {
		return PaginatedBuilderTrades{}, fmt.Errorf("paginated builder trades: count: %w", err)
	}

	nextCursor, err := decodeRequiredString(raw, "next_cursor")
	if err != nil {
		return PaginatedBuilderTrades{}, fmt.Errorf("paginated builder trades: %w", err)
	}

	dataRaw, ok := raw["data"]
	if !ok {
		return PaginatedBuilderTrades{}, errors.New("paginated builder trades: missing required field data")
	}
	var rawItems []json.RawMessage
	if err := json.Unmarshal(dataRaw, &rawItems); err != nil {
		return PaginatedBuilderTrades{}, fmt.Errorf("paginated builder trades: data: %w", err)
	}
	if rawItems == nil {
		return PaginatedBuilderTrades{}, errors.New("paginated builder trades: data must be array")
	}
	trades := make([]BuilderTrade, len(rawItems))
	for i, item := range rawItems {
		tr, err := ParseBuilderTrade(item)
		if err != nil {
			return PaginatedBuilderTrades{}, fmt.Errorf("paginated builder trades: data[%d]: %w", i, err)
		}
		trades[i] = tr
	}

	return PaginatedBuilderTrades{
		Limit:      int(limit),
		Count:      int(count),
		NextCursor: nextCursor,
		Data:       trades,
	}, nil
}

// UnmarshalJSON decodes wire JSON into PaginatedBuilderTrades.
func (p *PaginatedBuilderTrades) UnmarshalJSON(data []byte) error {
	parsed, err := ParsePaginatedBuilderTrades(data)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}

// BuilderFeeRates holds normalized maker/taker builder fee rates (bps / 10_000).
type BuilderFeeRates struct {
	Maker float64 `json:"maker"`
	Taker float64 `json:"taker"`
}

// FetchBuilderFeeRatesResponse is an alias for BuilderFeeRates.
type FetchBuilderFeeRatesResponse = BuilderFeeRates

// ParseBuilderFeeRates decodes builder fee rate bps and divides by BuilderFeesBps (10,000).
func ParseBuilderFeeRates(data []byte) (BuilderFeeRates, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return BuilderFeeRates{}, fmt.Errorf("builder fee rates: %w", err)
	}
	if raw == nil {
		return BuilderFeeRates{}, errors.New("builder fee rates: expected JSON object")
	}
	makerRaw, ok := raw["builder_maker_fee_rate_bps"]
	if !ok {
		return BuilderFeeRates{}, errors.New("builder fee rates: missing required field builder_maker_fee_rate_bps")
	}
	var makerBps float64
	if err := json.Unmarshal(makerRaw, &makerBps); err != nil {
		return BuilderFeeRates{}, fmt.Errorf("builder fee rates: builder_maker_fee_rate_bps: %w", err)
	}

	takerRaw, ok := raw["builder_taker_fee_rate_bps"]
	if !ok {
		return BuilderFeeRates{}, errors.New("builder fee rates: missing required field builder_taker_fee_rate_bps")
	}
	var takerBps float64
	if err := json.Unmarshal(takerRaw, &takerBps); err != nil {
		return BuilderFeeRates{}, fmt.Errorf("builder fee rates: builder_taker_fee_rate_bps: %w", err)
	}

	return BuilderFeeRates{
		Maker: makerBps / BuilderFeesBps,
		Taker: takerBps / BuilderFeesBps,
	}, nil
}

// UnmarshalJSON decodes wire JSON into BuilderFeeRates.
func (r *BuilderFeeRates) UnmarshalJSON(data []byte) error {
	parsed, err := ParseBuilderFeeRates(data)
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}
