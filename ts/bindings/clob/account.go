// 翻译自 packages/bindings/src/clob/account.ts
package clob

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// CursorPage is a generic cursor-paginated CLOB account response page.
type CursorPage[T any] struct {
	Count      int    `json:"count"`
	Data       []T    `json:"data"`
	Limit      int    `json:"limit"`
	NextCursor string `json:"nextCursor"`
}

func parseCursorPage[T any](data []byte, parseItem func([]byte) (T, error)) (CursorPage[T], error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return CursorPage[T]{}, fmt.Errorf("cursor page: %w", err)
	}
	if raw == nil {
		return CursorPage[T]{}, errors.New("cursor page: expected JSON object")
	}

	countRaw, ok := raw["count"]
	if !ok {
		return CursorPage[T]{}, errors.New("cursor page: missing required field count")
	}
	var countFloat float64
	if err := json.Unmarshal(countRaw, &countFloat); err != nil {
		return CursorPage[T]{}, fmt.Errorf("cursor page: count: %w", err)
	}

	limitRaw, ok := raw["limit"]
	if !ok {
		return CursorPage[T]{}, errors.New("cursor page: missing required field limit")
	}
	var limitFloat float64
	if err := json.Unmarshal(limitRaw, &limitFloat); err != nil {
		return CursorPage[T]{}, fmt.Errorf("cursor page: limit: %w", err)
	}

	nextCursor, err := decodeRequiredString(raw, "next_cursor")
	if err != nil {
		return CursorPage[T]{}, fmt.Errorf("cursor page: %w", err)
	}

	dataRaw, ok := raw["data"]
	if !ok {
		return CursorPage[T]{}, errors.New("cursor page: missing required field data")
	}
	var rawItems []json.RawMessage
	if err := json.Unmarshal(dataRaw, &rawItems); err != nil {
		return CursorPage[T]{}, fmt.Errorf("cursor page: data: %w", err)
	}
	if rawItems == nil {
		return CursorPage[T]{}, errors.New("cursor page: data must be array")
	}
	items := make([]T, len(rawItems))
	for i, rawItem := range rawItems {
		item, err := parseItem(rawItem)
		if err != nil {
			return CursorPage[T]{}, fmt.Errorf("cursor page: data[%d]: %w", i, err)
		}
		items[i] = item
	}

	return CursorPage[T]{
		Count:      int(countFloat),
		Data:       items,
		Limit:      int(limitFloat),
		NextCursor: nextCursor,
	}, nil
}

// ClosedOnlyMode represents the account closed-only mode flag.
type ClosedOnlyMode struct {
	ClosedOnly bool `json:"closedOnly"`
}

// ParseClosedOnlyMode decodes {"closed_only": bool}.
func ParseClosedOnlyMode(data []byte) (ClosedOnlyMode, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return ClosedOnlyMode{}, fmt.Errorf("closed only mode: %w", err)
	}
	if raw == nil {
		return ClosedOnlyMode{}, errors.New("closed only mode: expected JSON object")
	}
	valRaw, ok := raw["closed_only"]
	if !ok {
		return ClosedOnlyMode{}, errors.New("closed only mode: missing required field closed_only")
	}
	var closedOnly bool
	if err := json.Unmarshal(valRaw, &closedOnly); err != nil {
		return ClosedOnlyMode{}, fmt.Errorf("closed only mode: closed_only: %w", err)
	}
	return ClosedOnlyMode{ClosedOnly: closedOnly}, nil
}

// UnmarshalJSON decodes wire JSON into ClosedOnlyMode.
func (c *ClosedOnlyMode) UnmarshalJSON(data []byte) error {
	parsed, err := ParseClosedOnlyMode(data)
	if err != nil {
		return err
	}
	*c = parsed
	return nil
}

// OpenOrder represents an open order belonging to the authenticated account.
type OpenOrder struct {
	Id string `json:"id"`
	// AssetId is the exchange asset identifier for a CTF token or Polymarket V2 position.
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId bindings.ClobAssetId `json:"tokenId"`
	// ConditionId is the condition ID for the market associated with this order.
	ConditionId  bindings.ConditionId   `json:"conditionId"`
	Owner        string                 `json:"owner"`
	MakerAddress string                 `json:"makerAddress"`
	Side         string                 `json:"side"`
	Price        bindings.DecimalString `json:"price"`
	OriginalSize bindings.DecimalString `json:"originalSize"`
	SizeMatched  bindings.DecimalString `json:"sizeMatched"`
	Outcome      string                 `json:"outcome"`
	OrderType    string                 `json:"orderType"`
	Status       string                 `json:"status"`
	// AssociateTrades is deprecated; may be empty when omitted by the API.
	AssociateTrades []string                    `json:"associateTrades"`
	CreatedAt       bindings.IsoDateTimeString  `json:"createdAt"`
	ExpiresAt       *bindings.IsoDateTimeString `json:"expiresAt,omitempty"`
}

// ParseOpenOrder decodes and validates a CLOB OpenOrder JSON payload.
func ParseOpenOrder(data []byte) (OpenOrder, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}
	if raw == nil {
		return OpenOrder{}, errors.New("open order: expected JSON object")
	}

	assetIDStr, err := decodeRequiredString(raw, "asset_id")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}
	assetID := bindings.ClobAssetId(assetIDStr)

	associateTrades, err := decodeDefaultStringSlice(raw, "associate_trades")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}

	createdAtRaw, ok := raw["created_at"]
	if !ok {
		return OpenOrder{}, errors.New("open order: missing required field created_at")
	}
	createdAt, err := bindings.ParseEpochLikeToIsoDateTimeStringJSON(createdAtRaw)
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: created_at: %w", err)
	}

	expRaw, ok := raw["expiration"]
	if !ok {
		return OpenOrder{}, errors.New("open order: missing required field expiration")
	}
	expiresAt, err := bindings.ParseOptionalEpochLikeToIsoDateTimeStringJSON(expRaw)
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: expiration: %w", err)
	}

	id, err := decodeRequiredString(raw, "id")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}
	makerAddress, err := decodeRequiredString(raw, "maker_address")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}
	marketStr, err := decodeRequiredString(raw, "market")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}
	conditionID, err := bindings.ParseConditionId(marketStr)
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: market: %w", err)
	}
	orderType, err := decodeRequiredString(raw, "order_type")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}
	originalSize, err := decodeRequiredString(raw, "original_size")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}
	outcome, err := decodeRequiredString(raw, "outcome")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}
	owner, err := decodeRequiredString(raw, "owner")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}
	price, err := decodeRequiredString(raw, "price")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}
	side, err := decodeRequiredString(raw, "side")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}
	sizeMatched, err := decodeRequiredString(raw, "size_matched")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}
	status, err := decodeRequiredString(raw, "status")
	if err != nil {
		return OpenOrder{}, fmt.Errorf("open order: %w", err)
	}

	return OpenOrder{
		Id:              id,
		AssetId:         assetID,
		TokenId:         assetID,
		ConditionId:     conditionID,
		Owner:           owner,
		MakerAddress:    makerAddress,
		Side:            side,
		Price:           bindings.ToDecimalString(price),
		OriginalSize:    bindings.ToDecimalString(originalSize),
		SizeMatched:     bindings.ToDecimalString(sizeMatched),
		Outcome:         outcome,
		OrderType:       orderType,
		Status:          status,
		AssociateTrades: associateTrades,
		CreatedAt:       createdAt,
		ExpiresAt:       expiresAt,
	}, nil
}

// UnmarshalJSON decodes wire JSON into OpenOrder.
func (o *OpenOrder) UnmarshalJSON(data []byte) error {
	parsed, err := ParseOpenOrder(data)
	if err != nil {
		return err
	}
	*o = parsed
	return nil
}

// ParseFetchOrderResponse decodes GET /data/order/{id}; returns (nil, nil) when the API answers JSON null.
func ParseFetchOrderResponse(data []byte) (*OpenOrder, error) {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return nil, nil
	}
	order, err := ParseOpenOrder(data)
	if err != nil {
		return nil, err
	}
	return &order, nil
}

// OpenOrdersPage is a cursor-paginated page of OpenOrder items.
type OpenOrdersPage = CursorPage[OpenOrder]

// ParseOpenOrdersPage decodes an OpenOrdersPage payload.
func ParseOpenOrdersPage(data []byte) (OpenOrdersPage, error) {
	return parseCursorPage(data, ParseOpenOrder)
}

// WalletOpenOrder represents an open order placed by any signer of a Deposit Wallet.
type WalletOpenOrder struct {
	Id            string                      `json:"id"`
	AssetId       bindings.ClobAssetId        `json:"assetId"`
	ConditionId   bindings.ConditionId        `json:"conditionId"`
	Owner         *string                     `json:"owner"`
	MakerAddress  bindings.EvmAddress         `json:"makerAddress"`
	SignerAddress bindings.EvmAddress         `json:"signerAddress"`
	Side          string                      `json:"side"`
	Price         bindings.DecimalString      `json:"price"`
	OriginalSize  bindings.DecimalString      `json:"originalSize"`
	SizeMatched   bindings.DecimalString      `json:"sizeMatched"`
	Outcome       string                      `json:"outcome"`
	OrderType     string                      `json:"orderType"`
	Status        string                      `json:"status"`
	CreatedAt     bindings.IsoDateTimeString  `json:"createdAt"`
	ExpiresAt     *bindings.IsoDateTimeString `json:"expiresAt,omitempty"`
}

// ParseWalletOpenOrder decodes a WalletOpenOrder payload.
func ParseWalletOpenOrder(data []byte) (WalletOpenOrder, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}
	if raw == nil {
		return WalletOpenOrder{}, errors.New("wallet open order: expected JSON object")
	}

	assetIDStr, err := decodeRequiredString(raw, "asset_id")
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}
	createdAtRaw, ok := raw["created_at"]
	if !ok {
		return WalletOpenOrder{}, errors.New("wallet open order: missing required field created_at")
	}
	createdAt, err := bindings.ParseEpochLikeToIsoDateTimeStringJSON(createdAtRaw)
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: created_at: %w", err)
	}
	expRaw, ok := raw["expiration"]
	if !ok {
		return WalletOpenOrder{}, errors.New("wallet open order: missing required field expiration")
	}
	expiresAt, err := bindings.ParseOptionalEpochLikeToIsoDateTimeStringJSON(expRaw)
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: expiration: %w", err)
	}

	id, err := decodeRequiredString(raw, "id")
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}
	makerStr, err := decodeRequiredString(raw, "maker_address")
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}
	makerAddress, err := bindings.ParseEvmAddress(makerStr)
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: maker_address: %w", err)
	}
	marketStr, err := decodeRequiredString(raw, "market")
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}
	conditionID, err := bindings.ParseConditionId(marketStr)
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: market: %w", err)
	}
	orderType, err := decodeRequiredString(raw, "order_type")
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}
	originalSize, err := decodeRequiredString(raw, "original_size")
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}
	outcome, err := decodeRequiredString(raw, "outcome")
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}

	var owner *string
	if ownerRaw, hasOwner := raw["owner"]; hasOwner {
		trimmed := bytes.TrimSpace(ownerRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			var s string
			if err := json.Unmarshal(trimmed, &s); err != nil {
				return WalletOpenOrder{}, fmt.Errorf("wallet open order: owner: %w", err)
			}
			if s != "" {
				owner = &s
			}
		}
	}

	price, err := decodeRequiredString(raw, "price")
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}
	side, err := decodeRequiredString(raw, "side")
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}
	signerStr, err := decodeRequiredString(raw, "signer_address")
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}
	signerAddress, err := bindings.ParseEvmAddress(signerStr)
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: signer_address: %w", err)
	}
	sizeMatched, err := decodeRequiredString(raw, "size_matched")
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}
	status, err := decodeRequiredString(raw, "status")
	if err != nil {
		return WalletOpenOrder{}, fmt.Errorf("wallet open order: %w", err)
	}

	return WalletOpenOrder{
		Id:            id,
		AssetId:       bindings.ClobAssetId(assetIDStr),
		ConditionId:   conditionID,
		Owner:         owner,
		MakerAddress:  makerAddress,
		SignerAddress: signerAddress,
		Side:          side,
		Price:         bindings.ToDecimalString(price),
		OriginalSize:  bindings.ToDecimalString(originalSize),
		SizeMatched:   bindings.ToDecimalString(sizeMatched),
		Outcome:       outcome,
		OrderType:     orderType,
		Status:        status,
		CreatedAt:     createdAt,
		ExpiresAt:     expiresAt,
	}, nil
}

// UnmarshalJSON decodes wire JSON into WalletOpenOrder.
func (o *WalletOpenOrder) UnmarshalJSON(data []byte) error {
	parsed, err := ParseWalletOpenOrder(data)
	if err != nil {
		return err
	}
	*o = parsed
	return nil
}

// WalletOpenOrdersPage is a cursor-paginated page of WalletOpenOrder items.
type WalletOpenOrdersPage struct {
	Data       []WalletOpenOrder `json:"data"`
	NextCursor string            `json:"nextCursor"`
}

// ParseWalletOpenOrdersPage decodes wire JSON into WalletOpenOrdersPage.
func ParseWalletOpenOrdersPage(data []byte) (WalletOpenOrdersPage, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return WalletOpenOrdersPage{}, fmt.Errorf("wallet open orders page: %w", err)
	}
	if raw == nil {
		return WalletOpenOrdersPage{}, errors.New("wallet open orders page: expected JSON object")
	}
	nextCursor, err := decodeRequiredString(raw, "next_cursor")
	if err != nil {
		return WalletOpenOrdersPage{}, fmt.Errorf("wallet open orders page: %w", err)
	}
	dataRaw, ok := raw["data"]
	if !ok {
		return WalletOpenOrdersPage{}, errors.New("wallet open orders page: missing required field data")
	}
	var rawItems []json.RawMessage
	if err := json.Unmarshal(dataRaw, &rawItems); err != nil {
		return WalletOpenOrdersPage{}, fmt.Errorf("wallet open orders page: data: %w", err)
	}
	if rawItems == nil {
		return WalletOpenOrdersPage{}, errors.New("wallet open orders page: data must be array")
	}
	items := make([]WalletOpenOrder, len(rawItems))
	for i, item := range rawItems {
		order, err := ParseWalletOpenOrder(item)
		if err != nil {
			return WalletOpenOrdersPage{}, fmt.Errorf("wallet open orders page: data[%d]: %w", i, err)
		}
		items[i] = order
	}
	return WalletOpenOrdersPage{
		Data:       items,
		NextCursor: nextCursor,
	}, nil
}

// UnmarshalJSON decodes wire JSON into WalletOpenOrdersPage.
func (p *WalletOpenOrdersPage) UnmarshalJSON(data []byte) error {
	parsed, err := ParseWalletOpenOrdersPage(data)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}

// MakerOrder represents a maker order fill inside a ClobTrade.
type MakerOrder struct {
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId       bindings.ClobAssetId    `json:"tokenId"`
	FeeRateBps    *bindings.DecimalString `json:"feeRateBps"`
	MakerAddress  string                  `json:"makerAddress"`
	MatchedAmount bindings.DecimalString  `json:"matchedAmount"`
	OrderId       string                  `json:"orderId"`
	Outcome       string                  `json:"outcome"`
	Owner         string                  `json:"owner"`
	Price         bindings.DecimalString  `json:"price"`
	Side          string                  `json:"side"`
}

// ParseMakerOrder decodes a MakerOrder payload, normalizing empty fee_rate_bps ("") to nil.
func ParseMakerOrder(data []byte) (MakerOrder, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return MakerOrder{}, fmt.Errorf("maker order: %w", err)
	}
	if raw == nil {
		return MakerOrder{}, errors.New("maker order: expected JSON object")
	}

	assetIDStr, err := decodeRequiredString(raw, "asset_id")
	if err != nil {
		return MakerOrder{}, fmt.Errorf("maker order: %w", err)
	}
	assetID := bindings.ClobAssetId(assetIDStr)

	feeRaw, ok := raw["fee_rate_bps"]
	if !ok {
		return MakerOrder{}, errors.New("maker order: missing required field fee_rate_bps")
	}
	feeRateBps, err := bindings.ParseOptionalDecimalStringJSON(feeRaw)
	if err != nil {
		return MakerOrder{}, fmt.Errorf("maker order: fee_rate_bps: %w", err)
	}

	makerAddress, err := decodeRequiredString(raw, "maker_address")
	if err != nil {
		return MakerOrder{}, fmt.Errorf("maker order: %w", err)
	}
	matchedAmount, err := decodeRequiredString(raw, "matched_amount")
	if err != nil {
		return MakerOrder{}, fmt.Errorf("maker order: %w", err)
	}
	orderID, err := decodeRequiredString(raw, "order_id")
	if err != nil {
		return MakerOrder{}, fmt.Errorf("maker order: %w", err)
	}
	outcome, err := decodeRequiredString(raw, "outcome")
	if err != nil {
		return MakerOrder{}, fmt.Errorf("maker order: %w", err)
	}
	owner, err := decodeRequiredString(raw, "owner")
	if err != nil {
		return MakerOrder{}, fmt.Errorf("maker order: %w", err)
	}
	price, err := decodeRequiredString(raw, "price")
	if err != nil {
		return MakerOrder{}, fmt.Errorf("maker order: %w", err)
	}
	side, err := decodeRequiredString(raw, "side")
	if err != nil {
		return MakerOrder{}, fmt.Errorf("maker order: %w", err)
	}

	return MakerOrder{
		AssetId:       assetID,
		TokenId:       assetID,
		FeeRateBps:    feeRateBps,
		MakerAddress:  makerAddress,
		MatchedAmount: bindings.ToDecimalString(matchedAmount),
		OrderId:       orderID,
		Outcome:       outcome,
		Owner:         owner,
		Price:         bindings.ToDecimalString(price),
		Side:          side,
	}, nil
}

// TraderSide identifies whether the authenticated account was TAKER or MAKER on a trade.
type TraderSide string

const (
	TraderSideTaker TraderSide = "TAKER"
	TraderSideMaker TraderSide = "MAKER"
)

// ParseTraderSide validates a TraderSide value.
func ParseTraderSide(value string) (TraderSide, error) {
	switch TraderSide(value) {
	case TraderSideTaker, TraderSideMaker:
		return TraderSide(value), nil
	default:
		return "", fmt.Errorf("invalid TraderSide: %q", value)
	}
}

// ClobTrade represents an account trade returned by CLOB account endpoints.
type ClobTrade struct {
	Id string `json:"id"`
	// AssetId is the exchange asset identifier for a CTF token or Polymarket V2 position.
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId         bindings.ClobAssetId       `json:"tokenId"`
	ConditionId     bindings.ConditionId       `json:"conditionId"`
	Owner           string                     `json:"owner"`
	MakerAddress    string                     `json:"makerAddress"`
	TakerOrderId    string                     `json:"takerOrderId"`
	Side            string                     `json:"side"`
	TraderSide      TraderSide                 `json:"traderSide"`
	Price           bindings.DecimalString     `json:"price"`
	Size            bindings.DecimalString     `json:"size"`
	Outcome         string                     `json:"outcome"`
	Status          bindings.TradeStatus       `json:"status"`
	FeeRateBps      bindings.DecimalString     `json:"feeRateBps"`
	BucketIndex     int                        `json:"bucketIndex"`
	TransactionHash *string                    `json:"transactionHash,omitempty"`
	MakerOrders     []MakerOrder               `json:"makerOrders"`
	MatchedAt       bindings.IsoDateTimeString `json:"matchedAt"`
	UpdatedAt       bindings.IsoDateTimeString `json:"updatedAt"`
}

// Trade is an alias for ClobTrade.
type Trade = ClobTrade

var isoTrailingFractionRegex = regexp.MustCompile(`(?:\.(\d{1,6}))?Z$`)

func toMicrosecondIsoDateTimeString(value bindings.IsoDateTimeString) bindings.IsoDateTimeString {
	s := string(value)
	loc := isoTrailingFractionRegex.FindStringSubmatchIndex(s)
	if loc == nil {
		return value
	}
	frac := ""
	if loc[2] >= 0 && loc[3] >= 0 {
		frac = s[loc[2]:loc[3]]
	}
	if len(frac) < 6 {
		frac += strings.Repeat("0", 6-len(frac))
	}
	return bindings.ToIsoDateTimeString(s[:loc[0]] + "." + frac + "Z")
}

// ParseClobTrade decodes and validates a ClobTrade payload.
func ParseClobTrade(data []byte) (ClobTrade, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}
	if raw == nil {
		return ClobTrade{}, errors.New("clob trade: expected JSON object")
	}

	assetIDStr, err := decodeRequiredString(raw, "asset_id")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}
	assetID := bindings.ClobAssetId(assetIDStr)

	bucketRaw, ok := raw["bucket_index"]
	if !ok {
		return ClobTrade{}, errors.New("clob trade: missing required field bucket_index")
	}
	var bucketFloat float64
	if err := json.Unmarshal(bucketRaw, &bucketFloat); err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: bucket_index: %w", err)
	}

	feeRateBps, err := decodeRequiredString(raw, "fee_rate_bps")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}
	id, err := decodeRequiredString(raw, "id")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}

	lastUpdateRaw, ok := raw["last_update"]
	if !ok {
		return ClobTrade{}, errors.New("clob trade: missing required field last_update")
	}
	updatedAt, err := bindings.ParseEpochLikeToIsoDateTimeStringJSON(lastUpdateRaw)
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: last_update: %w", err)
	}

	makerAddress, err := decodeRequiredString(raw, "maker_address")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}

	moRaw, ok := raw["maker_orders"]
	if !ok {
		return ClobTrade{}, errors.New("clob trade: missing required field maker_orders")
	}
	var rawMakerOrders []json.RawMessage
	if err := json.Unmarshal(moRaw, &rawMakerOrders); err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: maker_orders: %w", err)
	}
	if rawMakerOrders == nil {
		return ClobTrade{}, errors.New("clob trade: maker_orders must be array")
	}
	makerOrders := make([]MakerOrder, len(rawMakerOrders))
	for i, item := range rawMakerOrders {
		mo, err := ParseMakerOrder(item)
		if err != nil {
			return ClobTrade{}, fmt.Errorf("clob trade: maker_orders[%d]: %w", i, err)
		}
		makerOrders[i] = mo
	}

	marketStr, err := decodeRequiredString(raw, "market")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}
	conditionID, err := bindings.ParseConditionId(marketStr)
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: market: %w", err)
	}

	matchTimeRaw, ok := raw["match_time"]
	if !ok {
		return ClobTrade{}, errors.New("clob trade: missing required field match_time")
	}
	matchTime, err := bindings.ParseEpochLikeToIsoDateTimeStringJSON(matchTimeRaw)
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: match_time: %w", err)
	}

	matchedAt := toMicrosecondIsoDateTimeString(matchTime)
	if microRaw, hasMicro := raw["match_time_micro"]; hasMicro {
		trimmed := bytes.TrimSpace(microRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			micro, err := bindings.ParseEpochLikeToIsoDateTimeStringJSON(trimmed)
			if err != nil {
				return ClobTrade{}, fmt.Errorf("clob trade: match_time_micro: %w", err)
			}
			matchedAt = micro
		}
	}

	outcome, err := decodeRequiredString(raw, "outcome")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}
	owner, err := decodeRequiredString(raw, "owner")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}
	price, err := decodeRequiredString(raw, "price")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}
	side, err := decodeRequiredString(raw, "side")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}
	size, err := decodeRequiredString(raw, "size")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}
	statusStr, err := decodeRequiredString(raw, "status")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}
	status, err := bindings.ParseTradeStatus(statusStr)
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: status: %w", err)
	}
	takerOrderID, err := decodeRequiredString(raw, "taker_order_id")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}
	traderSideStr, err := decodeRequiredString(raw, "trader_side")
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: %w", err)
	}
	traderSide, err := ParseTraderSide(traderSideStr)
	if err != nil {
		return ClobTrade{}, fmt.Errorf("clob trade: trader_side: %w", err)
	}

	var txHash *string
	if txRaw, hasTx := raw["transaction_hash"]; hasTx {
		trimmed := bytes.TrimSpace(txRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			var s string
			if err := json.Unmarshal(trimmed, &s); err != nil {
				return ClobTrade{}, fmt.Errorf("clob trade: transaction_hash: %w", err)
			}
			if s != "" {
				txHash = &s
			}
		}
	}

	return ClobTrade{
		Id:              id,
		AssetId:         assetID,
		TokenId:         assetID,
		ConditionId:     conditionID,
		Owner:           owner,
		MakerAddress:    makerAddress,
		TakerOrderId:    takerOrderID,
		Side:            side,
		TraderSide:      traderSide,
		Price:           bindings.ToDecimalString(price),
		Size:            bindings.ToDecimalString(size),
		Outcome:         outcome,
		Status:          status,
		FeeRateBps:      bindings.ToDecimalString(feeRateBps),
		BucketIndex:     int(bucketFloat),
		TransactionHash: txHash,
		MakerOrders:     makerOrders,
		MatchedAt:       matchedAt,
		UpdatedAt:       updatedAt,
	}, nil
}

// UnmarshalJSON decodes wire JSON into ClobTrade.
func (t *ClobTrade) UnmarshalJSON(data []byte) error {
	parsed, err := ParseClobTrade(data)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

// ClobTradesPage is a cursor-paginated page of ClobTrade records.
type ClobTradesPage = CursorPage[ClobTrade]

// ParseClobTradesPage decodes a ClobTradesPage payload.
func ParseClobTradesPage(data []byte) (ClobTradesPage, error) {
	return parseCursorPage(data, ParseClobTrade)
}

// AssetType identifies the asset class for balance/allowance queries and updates.
type AssetType string

const (
	AssetTypeCollateral    AssetType = "COLLATERAL"
	AssetTypeConditional   AssetType = "CONDITIONAL"
	AssetTypeConditionalV2 AssetType = "CONDITIONAL-V2"
)

// ParseAssetType validates an AssetType string.
func ParseAssetType(value string) (AssetType, error) {
	switch AssetType(value) {
	case AssetTypeCollateral, AssetTypeConditional, AssetTypeConditionalV2:
		return AssetType(value), nil
	default:
		return "", fmt.Errorf("invalid AssetType: %q", value)
	}
}

// Validate checks that a is a defined AssetType.
func (a AssetType) Validate() error {
	_, err := ParseAssetType(string(a))
	return err
}

// BalanceAllowanceResponse holds token balance (in base units) and per-spender allowances.
type BalanceAllowanceResponse struct {
	Allowances map[bindings.EvmAddress]*big.Int `json:"allowances"`
	Balance    bindings.BaseUnits               `json:"balance"`
}

// ParseBalanceAllowanceResponse decodes wire JSON into BalanceAllowanceResponse.
func ParseBalanceAllowanceResponse(data []byte) (BalanceAllowanceResponse, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return BalanceAllowanceResponse{}, fmt.Errorf("balance allowance response: %w", err)
	}
	if raw == nil {
		return BalanceAllowanceResponse{}, errors.New("balance allowance response: expected JSON object")
	}

	allowancesRaw, ok := raw["allowances"]
	if !ok {
		return BalanceAllowanceResponse{}, errors.New("balance allowance response: missing required field allowances")
	}
	var rawMap map[string]string
	if err := json.Unmarshal(allowancesRaw, &rawMap); err != nil {
		return BalanceAllowanceResponse{}, fmt.Errorf("balance allowance response: allowances: %w", err)
	}
	if rawMap == nil {
		return BalanceAllowanceResponse{}, errors.New("balance allowance response: allowances must be object")
	}
	allowances := make(map[bindings.EvmAddress]*big.Int, len(rawMap))
	for k, v := range rawMap {
		addr, err := bindings.ParseEvmAddress(k)
		if err != nil {
			return BalanceAllowanceResponse{}, fmt.Errorf("balance allowance response: allowance key %q: %w", k, err)
		}
		amount, ok := new(big.Int).SetString(strings.TrimSpace(v), 0)
		if !ok {
			return BalanceAllowanceResponse{}, fmt.Errorf("balance allowance response: allowance value %q is not a valid integer", v)
		}
		allowances[addr] = amount
	}

	balanceStr, err := decodeRequiredString(raw, "balance")
	if err != nil {
		return BalanceAllowanceResponse{}, fmt.Errorf("balance allowance response: %w", err)
	}

	return BalanceAllowanceResponse{
		Allowances: allowances,
		Balance:    bindings.ToBaseUnits(balanceStr),
	}, nil
}

// UnmarshalJSON decodes wire JSON into BalanceAllowanceResponse.
func (b *BalanceAllowanceResponse) UnmarshalJSON(data []byte) error {
	parsed, err := ParseBalanceAllowanceResponse(data)
	if err != nil {
		return err
	}
	*b = parsed
	return nil
}

// OrderScoringResponse indicates whether an order is scoring for liquidity rewards.
type OrderScoringResponse struct {
	Scoring bool `json:"scoring"`
}

// OrdersScoringResponse maps order IDs to scoring booleans.
type OrdersScoringResponse map[string]bool

// UserEarning represents a single user reward earning entry.
type UserEarning struct {
	Date         bindings.IsoDateTimeString `json:"date"`
	AssetAddress string                     `json:"assetAddress"`
	AssetRate    bindings.DecimalString     `json:"assetRate"`
	ConditionId  bindings.ConditionId       `json:"conditionId"`
	Earnings     bindings.DecimalString     `json:"earnings"`
	MakerAddress string                     `json:"makerAddress"`
}

// ParseUserEarning decodes wire JSON into UserEarning.
func ParseUserEarning(data []byte) (UserEarning, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return UserEarning{}, fmt.Errorf("user earning: %w", err)
	}
	if raw == nil {
		return UserEarning{}, errors.New("user earning: expected JSON object")
	}

	assetAddress, err := decodeRequiredString(raw, "asset_address")
	if err != nil {
		return UserEarning{}, fmt.Errorf("user earning: %w", err)
	}
	assetRate, err := decodeRequiredDecimalish(raw, "asset_rate")
	if err != nil {
		return UserEarning{}, fmt.Errorf("user earning: %w", err)
	}
	cidStr, err := decodeRequiredString(raw, "condition_id")
	if err != nil {
		return UserEarning{}, fmt.Errorf("user earning: %w", err)
	}
	conditionID, err := bindings.ParseConditionId(cidStr)
	if err != nil {
		return UserEarning{}, fmt.Errorf("user earning: condition_id: %w", err)
	}
	dateRaw, ok := raw["date"]
	if !ok {
		return UserEarning{}, errors.New("user earning: missing required field date")
	}
	date, err := bindings.ParseDateLikeToIsoDateTimeStringJSON(dateRaw)
	if err != nil {
		return UserEarning{}, fmt.Errorf("user earning: date: %w", err)
	}
	earnings, err := decodeRequiredDecimalish(raw, "earnings")
	if err != nil {
		return UserEarning{}, fmt.Errorf("user earning: %w", err)
	}
	makerAddress, err := decodeRequiredString(raw, "maker_address")
	if err != nil {
		return UserEarning{}, fmt.Errorf("user earning: %w", err)
	}

	return UserEarning{
		Date:         date,
		AssetAddress: assetAddress,
		AssetRate:    assetRate,
		ConditionId:  conditionID,
		Earnings:     earnings,
		MakerAddress: makerAddress,
	}, nil
}

// UserEarningsPage is a cursor-paginated page of UserEarning records.
type UserEarningsPage = CursorPage[UserEarning]

// ParseUserEarningsPage decodes a UserEarningsPage payload.
func ParseUserEarningsPage(data []byte) (UserEarningsPage, error) {
	return parseCursorPage(data, ParseUserEarning)
}

// TotalUserEarning represents aggregated daily earnings with optional native/sponsored split.
type TotalUserEarning struct {
	Date              bindings.IsoDateTimeString `json:"date"`
	AssetAddress      string                     `json:"assetAddress"`
	AssetRate         bindings.DecimalString     `json:"assetRate"`
	Earnings          bindings.DecimalString     `json:"earnings"`
	MakerAddress      string                     `json:"makerAddress"`
	NativeEarnings    *bindings.DecimalString    `json:"nativeEarnings,omitempty"`
	SponsoredEarnings *bindings.DecimalString    `json:"sponsoredEarnings,omitempty"`
}

// ParseTotalUserEarning decodes wire JSON into TotalUserEarning.
func ParseTotalUserEarning(data []byte) (TotalUserEarning, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return TotalUserEarning{}, fmt.Errorf("total user earning: %w", err)
	}
	if raw == nil {
		return TotalUserEarning{}, errors.New("total user earning: expected JSON object")
	}

	assetAddress, err := decodeRequiredString(raw, "asset_address")
	if err != nil {
		return TotalUserEarning{}, fmt.Errorf("total user earning: %w", err)
	}
	assetRate, err := decodeRequiredDecimalish(raw, "asset_rate")
	if err != nil {
		return TotalUserEarning{}, fmt.Errorf("total user earning: %w", err)
	}
	dateRaw, ok := raw["date"]
	if !ok {
		return TotalUserEarning{}, errors.New("total user earning: missing required field date")
	}
	date, err := bindings.ParseDateLikeToIsoDateTimeStringJSON(dateRaw)
	if err != nil {
		return TotalUserEarning{}, fmt.Errorf("total user earning: date: %w", err)
	}
	earnings, err := decodeRequiredDecimalish(raw, "earnings")
	if err != nil {
		return TotalUserEarning{}, fmt.Errorf("total user earning: %w", err)
	}
	makerAddress, err := decodeRequiredString(raw, "maker_address")
	if err != nil {
		return TotalUserEarning{}, fmt.Errorf("total user earning: %w", err)
	}

	var nativeEarnings *bindings.DecimalString
	if neRaw, hasNE := raw["native_earnings"]; hasNE {
		ds, err := bindings.ParseDecimalishJSON(neRaw)
		if err != nil {
			return TotalUserEarning{}, fmt.Errorf("total user earning: native_earnings: %w", err)
		}
		nativeEarnings = &ds
	}

	var sponsoredEarnings *bindings.DecimalString
	if seRaw, hasSE := raw["sponsored_earnings"]; hasSE {
		ds, err := bindings.ParseDecimalishJSON(seRaw)
		if err != nil {
			return TotalUserEarning{}, fmt.Errorf("total user earning: sponsored_earnings: %w", err)
		}
		sponsoredEarnings = &ds
	}

	return TotalUserEarning{
		Date:              date,
		AssetAddress:      assetAddress,
		AssetRate:         assetRate,
		Earnings:          earnings,
		MakerAddress:      makerAddress,
		NativeEarnings:    nativeEarnings,
		SponsoredEarnings: sponsoredEarnings,
	}, nil
}

// TotalUserEarningsResponse is a list of TotalUserEarning entries.
type TotalUserEarningsResponse []TotalUserEarning

// ParseTotalUserEarningsResponse decodes a JSON array of TotalUserEarning items.
func ParseTotalUserEarningsResponse(data []byte) (TotalUserEarningsResponse, error) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil {
		return nil, fmt.Errorf("total user earnings response: %w", err)
	}
	if rawItems == nil {
		return nil, errors.New("total user earnings response: expected JSON array")
	}
	out := make(TotalUserEarningsResponse, len(rawItems))
	for i, item := range rawItems {
		entry, err := ParseTotalUserEarning(item)
		if err != nil {
			return nil, fmt.Errorf("total user earnings response[%d]: %w", i, err)
		}
		out[i] = entry
	}
	return out, nil
}

// RewardsPercentages maps ConditionId to reward percentage numbers.
type RewardsPercentages map[bindings.ConditionId]float64

// ParseRewardsPercentages decodes wire JSON into RewardsPercentages.
func ParseRewardsPercentages(data []byte) (RewardsPercentages, error) {
	var raw map[string]float64
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("rewards percentages: %w", err)
	}
	if raw == nil {
		return nil, errors.New("rewards percentages: expected JSON object")
	}
	out := make(RewardsPercentages, len(raw))
	for k, v := range raw {
		cid, err := bindings.ParseConditionId(k)
		if err != nil {
			return nil, fmt.Errorf("rewards percentages key %q: %w", k, err)
		}
		out[cid] = v
	}
	return out, nil
}

// RewardMarketToken represents a token entry in user reward earnings.
type RewardMarketToken struct {
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId bindings.ClobAssetId   `json:"tokenId"`
	Outcome string                 `json:"outcome"`
	Price   bindings.DecimalString `json:"price"`
}

// RewardsConfig represents a reward campaign config on a market.
type RewardsConfig struct {
	AssetAddress string                     `json:"assetAddress"`
	EndDate      bindings.IsoDateTimeString `json:"endDate"`
	RatePerDay   bindings.DecimalString     `json:"ratePerDay"`
	StartDate    bindings.IsoDateTimeString `json:"startDate"`
	TotalRewards bindings.DecimalString     `json:"totalRewards"`
}

// Earning represents a per-asset reward earning entry.
type Earning struct {
	AssetAddress string                 `json:"assetAddress"`
	AssetRate    bindings.DecimalString `json:"assetRate"`
	Earnings     bindings.DecimalString `json:"earnings"`
}

// UserRewardsEarning represents a market-level user rewards earning record.
type UserRewardsEarning struct {
	ConditionId           bindings.ConditionId   `json:"conditionId"`
	EarningPercentage     float64                `json:"earningPercentage"`
	Earnings              []Earning              `json:"earnings"`
	EventSlug             string                 `json:"eventSlug"`
	Image                 string                 `json:"image"`
	MakerAddress          string                 `json:"makerAddress"`
	MarketCompetitiveness float64                `json:"marketCompetitiveness"`
	MarketSlug            string                 `json:"marketSlug"`
	Question              string                 `json:"question"`
	RewardsConfig         []RewardsConfig        `json:"rewardsConfig"`
	RewardsMaxSpread      float64                `json:"rewardsMaxSpread"`
	RewardsMinSize        bindings.DecimalString `json:"rewardsMinSize"`
	Tokens                []RewardMarketToken    `json:"tokens"`
}

// ParseUserRewardsEarning decodes wire JSON into UserRewardsEarning.
func ParseUserRewardsEarning(data []byte) (UserRewardsEarning, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return UserRewardsEarning{}, fmt.Errorf("user rewards earning: %w", err)
	}
	if raw == nil {
		return UserRewardsEarning{}, errors.New("user rewards earning: expected JSON object")
	}

	cidStr, err := decodeRequiredString(raw, "condition_id")
	if err != nil {
		return UserRewardsEarning{}, fmt.Errorf("user rewards earning: %w", err)
	}
	conditionID, err := bindings.ParseConditionId(cidStr)
	if err != nil {
		return UserRewardsEarning{}, fmt.Errorf("user rewards earning: condition_id: %w", err)
	}

	earningPct, err := decodeRequiredFloat(raw, "earning_percentage")
	if err != nil {
		return UserRewardsEarning{}, fmt.Errorf("user rewards earning: %w", err)
	}

	var rawEarnings []json.RawMessage
	if err := json.Unmarshal(raw["earnings"], &rawEarnings); err != nil || rawEarnings == nil {
		return UserRewardsEarning{}, errors.New("user rewards earning: earnings must be array")
	}
	earnings := make([]Earning, len(rawEarnings))
	for i, item := range rawEarnings {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(item, &m); err != nil || m == nil {
			return UserRewardsEarning{}, fmt.Errorf("user rewards earning: earnings[%d]: expected object", i)
		}
		aa, err := decodeRequiredString(m, "asset_address")
		if err != nil {
			return UserRewardsEarning{}, err
		}
		ar, err := decodeRequiredDecimalish(m, "asset_rate")
		if err != nil {
			return UserRewardsEarning{}, err
		}
		ea, err := decodeRequiredDecimalish(m, "earnings")
		if err != nil {
			return UserRewardsEarning{}, err
		}
		earnings[i] = Earning{AssetAddress: aa, AssetRate: ar, Earnings: ea}
	}

	eventSlug, err := decodeRequiredString(raw, "event_slug")
	if err != nil {
		return UserRewardsEarning{}, err
	}
	image, err := decodeRequiredString(raw, "image")
	if err != nil {
		return UserRewardsEarning{}, err
	}
	makerAddress, err := decodeRequiredString(raw, "maker_address")
	if err != nil {
		return UserRewardsEarning{}, err
	}
	competitiveness, err := decodeRequiredFloat(raw, "market_competitiveness")
	if err != nil {
		return UserRewardsEarning{}, err
	}
	marketSlug, err := decodeRequiredString(raw, "market_slug")
	if err != nil {
		return UserRewardsEarning{}, err
	}
	question, err := decodeRequiredString(raw, "question")
	if err != nil {
		return UserRewardsEarning{}, err
	}

	var rawConfigs []json.RawMessage
	if err := json.Unmarshal(raw["rewards_config"], &rawConfigs); err != nil || rawConfigs == nil {
		return UserRewardsEarning{}, errors.New("user rewards earning: rewards_config must be array")
	}
	configs := make([]RewardsConfig, len(rawConfigs))
	for i, item := range rawConfigs {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(item, &m); err != nil || m == nil {
			return UserRewardsEarning{}, fmt.Errorf("user rewards earning: rewards_config[%d]: expected object", i)
		}
		aa, err := decodeRequiredString(m, "asset_address")
		if err != nil {
			return UserRewardsEarning{}, err
		}
		endDate, err := bindings.ParseDateLikeToIsoDateTimeStringJSON(m["end_date"])
		if err != nil {
			return UserRewardsEarning{}, err
		}
		ratePerDay, err := decodeRequiredDecimalish(m, "rate_per_day")
		if err != nil {
			return UserRewardsEarning{}, err
		}
		startDate, err := bindings.ParseDateLikeToIsoDateTimeStringJSON(m["start_date"])
		if err != nil {
			return UserRewardsEarning{}, err
		}
		totalRewards, err := decodeRequiredDecimalish(m, "total_rewards")
		if err != nil {
			return UserRewardsEarning{}, err
		}
		configs[i] = RewardsConfig{
			AssetAddress: aa,
			EndDate:      endDate,
			RatePerDay:   ratePerDay,
			StartDate:    startDate,
			TotalRewards: totalRewards,
		}
	}

	maxSpread, err := decodeRequiredFloat(raw, "rewards_max_spread")
	if err != nil {
		return UserRewardsEarning{}, err
	}
	minSize, err := decodeRequiredDecimalish(raw, "rewards_min_size")
	if err != nil {
		return UserRewardsEarning{}, err
	}

	var rawTokens []json.RawMessage
	if err := json.Unmarshal(raw["tokens"], &rawTokens); err != nil || rawTokens == nil {
		return UserRewardsEarning{}, errors.New("user rewards earning: tokens must be array")
	}
	tokens := make([]RewardMarketToken, len(rawTokens))
	for i, item := range rawTokens {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(item, &m); err != nil || m == nil {
			return UserRewardsEarning{}, fmt.Errorf("user rewards earning: tokens[%d]: expected object", i)
		}
		outcome, err := decodeRequiredString(m, "outcome")
		if err != nil {
			return UserRewardsEarning{}, err
		}
		price, err := decodeRequiredDecimalish(m, "price")
		if err != nil {
			return UserRewardsEarning{}, err
		}
		tidStr, err := decodeRequiredString(m, "token_id")
		if err != nil {
			return UserRewardsEarning{}, err
		}
		aid := bindings.ClobAssetId(tidStr)
		tokens[i] = RewardMarketToken{
			AssetId: aid,
			TokenId: aid,
			Outcome: outcome,
			Price:   price,
		}
	}

	return UserRewardsEarning{
		ConditionId:           conditionID,
		EarningPercentage:     earningPct,
		Earnings:              earnings,
		EventSlug:             eventSlug,
		Image:                 image,
		MakerAddress:          makerAddress,
		MarketCompetitiveness: competitiveness,
		MarketSlug:            marketSlug,
		Question:              question,
		RewardsConfig:         configs,
		RewardsMaxSpread:      maxSpread,
		RewardsMinSize:        minSize,
		Tokens:                tokens,
	}, nil
}

// UserRewardsEarningsPage is a cursor-paginated page of UserRewardsEarning records.
type UserRewardsEarningsPage = CursorPage[UserRewardsEarning]

// ParseUserRewardsEarningsPage decodes a UserRewardsEarningsPage payload.
func ParseUserRewardsEarningsPage(data []byte) (UserRewardsEarningsPage, error) {
	return parseCursorPage(data, ParseUserRewardsEarning)
}

func decodeRequiredDecimalish(raw map[string]json.RawMessage, field string) (bindings.DecimalString, error) {
	valRaw, ok := raw[field]
	if !ok {
		return "", fmt.Errorf("missing required field %s", field)
	}
	return bindings.ParseDecimalishJSON(valRaw)
}

func decodeRequiredFloat(raw map[string]json.RawMessage, field string) (float64, error) {
	valRaw, ok := raw[field]
	if !ok {
		return 0, fmt.Errorf("missing required field %s", field)
	}
	var f float64
	if err := json.Unmarshal(valRaw, &f); err != nil {
		return 0, fmt.Errorf("field %s must be number: %w", field, err)
	}
	return f, nil
}
