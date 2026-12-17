// 翻译自 packages/bindings/src/clob/market-data.ts
package clob

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// Midpoint represents the midpoint price response for a single asset.
type Midpoint struct {
	Mid bindings.DecimalString `json:"mid"`
}

// ParseMidpoint decodes a Midpoint payload.
func ParseMidpoint(data []byte) (Midpoint, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return Midpoint{}, fmt.Errorf("midpoint: %w", err)
	}
	if raw == nil {
		return Midpoint{}, errors.New("midpoint: expected JSON object")
	}
	mid, err := decodeRequiredString(raw, "mid")
	if err != nil {
		return Midpoint{}, fmt.Errorf("midpoint: %w", err)
	}
	return Midpoint{Mid: bindings.ToDecimalString(mid)}, nil
}

// UnmarshalJSON decodes wire JSON into Midpoint.
func (m *Midpoint) UnmarshalJSON(data []byte) error {
	parsed, err := ParseMidpoint(data)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// Midpoints maps CLOB asset IDs to midpoint decimal strings.
type Midpoints map[bindings.ClobAssetId]bindings.DecimalString

// ParseMidpoints decodes a Midpoints JSON object.
func ParseMidpoints(data []byte) (Midpoints, error) {
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("midpoints: %w", err)
	}
	if raw == nil {
		return nil, errors.New("midpoints: expected JSON object")
	}
	out := make(Midpoints, len(raw))
	for k, v := range raw {
		out[bindings.ClobAssetId(k)] = bindings.ToDecimalString(v)
	}
	return out, nil
}

// Price represents a single-side price response.
type Price struct {
	Price bindings.DecimalString `json:"price"`
}

// ParsePrice decodes a Price payload.
func ParsePrice(data []byte) (Price, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return Price{}, fmt.Errorf("price: %w", err)
	}
	if raw == nil {
		return Price{}, errors.New("price: expected JSON object")
	}
	price, err := decodeRequiredString(raw, "price")
	if err != nil {
		return Price{}, fmt.Errorf("price: %w", err)
	}
	return Price{Price: bindings.ToDecimalString(price)}, nil
}

// UnmarshalJSON decodes wire JSON into Price.
func (p *Price) UnmarshalJSON(data []byte) error {
	parsed, err := ParsePrice(data)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}

// PricesBySide maps OrderSide (BUY/SELL) to decimal price strings.
type PricesBySide map[bindings.OrderSide]bindings.DecimalString

// ParsePricesBySide decodes a partial record keyed strictly by valid OrderSide values.
func ParsePricesBySide(data []byte) (PricesBySide, error) {
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("prices by side: %w", err)
	}
	if raw == nil {
		return nil, errors.New("prices by side: expected JSON object")
	}
	out := make(PricesBySide, len(raw))
	for k, v := range raw {
		side, err := bindings.ParseOrderSide(k)
		if err != nil {
			return nil, fmt.Errorf("prices by side: unknown side %q: %w", k, err)
		}
		out[side] = bindings.ToDecimalString(v)
	}
	return out, nil
}

// UnmarshalJSON decodes wire JSON into PricesBySide.
func (p *PricesBySide) UnmarshalJSON(data []byte) error {
	parsed, err := ParsePricesBySide(data)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}

// Prices maps CLOB asset IDs to per-side prices.
type Prices map[bindings.ClobAssetId]PricesBySide

// ParsePrices decodes a Prices JSON map.
func ParsePrices(data []byte) (Prices, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("prices: %w", err)
	}
	if raw == nil {
		return nil, errors.New("prices: expected JSON object")
	}
	out := make(Prices, len(raw))
	for k, v := range raw {
		bySide, err := ParsePricesBySide(v)
		if err != nil {
			return nil, fmt.Errorf("prices[%s]: %w", k, err)
		}
		out[bindings.ClobAssetId(k)] = bySide
	}
	return out, nil
}

// UnmarshalJSON decodes wire JSON into Prices.
func (p *Prices) UnmarshalJSON(data []byte) error {
	parsed, err := ParsePrices(data)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}

// Spread represents a bid-ask spread response.
type Spread struct {
	Spread bindings.DecimalString `json:"spread"`
}

// ParseSpread decodes a Spread payload.
func ParseSpread(data []byte) (Spread, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return Spread{}, fmt.Errorf("spread: %w", err)
	}
	if raw == nil {
		return Spread{}, errors.New("spread: expected JSON object")
	}
	spread, err := decodeRequiredString(raw, "spread")
	if err != nil {
		return Spread{}, fmt.Errorf("spread: %w", err)
	}
	return Spread{Spread: bindings.ToDecimalString(spread)}, nil
}

// UnmarshalJSON decodes wire JSON into Spread.
func (s *Spread) UnmarshalJSON(data []byte) error {
	parsed, err := ParseSpread(data)
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}

// Spreads maps CLOB asset IDs to spread decimal strings.
type Spreads map[bindings.ClobAssetId]bindings.DecimalString

// ParseSpreads decodes a Spreads JSON object.
func ParseSpreads(data []byte) (Spreads, error) {
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("spreads: %w", err)
	}
	if raw == nil {
		return nil, errors.New("spreads: expected JSON object")
	}
	out := make(Spreads, len(raw))
	for k, v := range raw {
		out[bindings.ClobAssetId(k)] = bindings.ToDecimalString(v)
	}
	return out, nil
}

// LastTradePrice holds the last trade price and side.
type LastTradePrice struct {
	Price bindings.DecimalString `json:"price"`
	Side  bindings.OrderSide     `json:"side"`
}

// ParseLastTradePrice decodes a LastTradePrice payload.
// When the venue returns an empty side ("") for a token without trades, it returns (nil, nil).
func ParseLastTradePrice(data []byte) (*LastTradePrice, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("last trade price: %w", err)
	}
	if raw == nil {
		return nil, errors.New("last trade price: expected JSON object")
	}
	price, err := decodeRequiredString(raw, "price")
	if err != nil {
		return nil, fmt.Errorf("last trade price: %w", err)
	}
	sideStr, err := decodeRequiredString(raw, "side")
	if err != nil {
		return nil, fmt.Errorf("last trade price: %w", err)
	}
	if sideStr == "" {
		return nil, nil
	}
	side, err := bindings.ParseOrderSide(sideStr)
	if err != nil {
		return nil, fmt.Errorf("last trade price: %w", err)
	}
	return &LastTradePrice{
		Price: bindings.ToDecimalString(price),
		Side:  side,
	}, nil
}

// LastTradePriceForAssetResponse holds last trade price data for an asset.
type LastTradePriceForAssetResponse struct {
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId bindings.ClobAssetId   `json:"tokenId"`
	Price   bindings.DecimalString `json:"price"`
	Side    bindings.OrderSide     `json:"side"`
}

// LastTradePriceForTokenResponse is a deprecated alias for LastTradePriceForAssetResponse.
type LastTradePriceForTokenResponse = LastTradePriceForAssetResponse

// LastTradePriceForAsset is an alias for LastTradePriceForAssetResponse.
type LastTradePriceForAsset = LastTradePriceForAssetResponse

// LastTradePriceForToken is a deprecated alias for LastTradePriceForAsset.
type LastTradePriceForToken = LastTradePriceForAsset

// LastTradePrices is a list of per-asset last trade prices.
type LastTradePrices []LastTradePriceForAssetResponse

// ParseLastTradePriceForAssetResponse decodes wire JSON ({price, side, token_id}).
func ParseLastTradePriceForAssetResponse(data []byte) (LastTradePriceForAssetResponse, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return LastTradePriceForAssetResponse{}, fmt.Errorf("last trade price for asset: %w", err)
	}
	if raw == nil {
		return LastTradePriceForAssetResponse{}, errors.New("last trade price for asset: expected JSON object")
	}
	price, err := decodeRequiredString(raw, "price")
	if err != nil {
		return LastTradePriceForAssetResponse{}, fmt.Errorf("last trade price for asset: %w", err)
	}
	sideStr, err := decodeRequiredString(raw, "side")
	if err != nil {
		return LastTradePriceForAssetResponse{}, fmt.Errorf("last trade price for asset: %w", err)
	}
	side, err := bindings.ParseOrderSide(sideStr)
	if err != nil {
		return LastTradePriceForAssetResponse{}, fmt.Errorf("last trade price for asset: %w", err)
	}
	tokenIDStr, err := decodeRequiredString(raw, "token_id")
	if err != nil {
		return LastTradePriceForAssetResponse{}, fmt.Errorf("last trade price for asset: %w", err)
	}
	assetID := bindings.ClobAssetId(tokenIDStr)
	return LastTradePriceForAssetResponse{
		AssetId: assetID,
		TokenId: assetID,
		Price:   bindings.ToDecimalString(price),
		Side:    side,
	}, nil
}

// UnmarshalJSON decodes wire JSON into LastTradePriceForAssetResponse.
func (r *LastTradePriceForAssetResponse) UnmarshalJSON(data []byte) error {
	parsed, err := ParseLastTradePriceForAssetResponse(data)
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}

// ParseLastTradePrices decodes a JSON array of LastTradePriceForAssetResponse items.
func ParseLastTradePrices(data []byte) (LastTradePrices, error) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil {
		return nil, fmt.Errorf("last trade prices: %w", err)
	}
	if rawItems == nil {
		return nil, errors.New("last trade prices: expected JSON array")
	}
	out := make(LastTradePrices, len(rawItems))
	for i, item := range rawItems {
		parsed, err := ParseLastTradePriceForAssetResponse(item)
		if err != nil {
			return nil, fmt.Errorf("last trade prices[%d]: %w", i, err)
		}
		out[i] = parsed
	}
	return out, nil
}

// ConditionByToken is the resolved ConditionId for a token.
type ConditionByToken = bindings.ConditionId

// ResolveConditionByTokenResponse is an alias for ConditionByToken.
type ResolveConditionByTokenResponse = ConditionByToken

// ParseConditionByToken decodes {"condition_id": "..."} into ConditionByToken.
func ParseConditionByToken(data []byte) (ConditionByToken, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", fmt.Errorf("condition by token: %w", err)
	}
	if raw == nil {
		return "", errors.New("condition by token: expected JSON object")
	}
	cidStr, err := decodeRequiredString(raw, "condition_id")
	if err != nil {
		return "", fmt.Errorf("condition by token: %w", err)
	}
	cid, err := bindings.ParseConditionId(cidStr)
	if err != nil {
		return "", fmt.Errorf("condition by token: %w", err)
	}
	return cid, nil
}

// MarketFeeInfo holds the fee rate and exponent decoded from short-key `fd: {r, e}`.
type MarketFeeInfo struct {
	Rate     float64 `json:"rate"`
	Exponent float64 `json:"exponent"`
}

// ParseMarketFeeInfo decodes short-key fee info ({r, e}), defaulting omitted r/e to 0.
func ParseMarketFeeInfo(data []byte) (MarketFeeInfo, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return MarketFeeInfo{}, fmt.Errorf("market fee info: %w", err)
	}
	if raw == nil {
		return MarketFeeInfo{}, errors.New("market fee info: expected JSON object")
	}
	var rate, exponent float64
	if rRaw, ok := raw["r"]; ok {
		if err := json.Unmarshal(rRaw, &rate); err != nil {
			return MarketFeeInfo{}, fmt.Errorf("market fee info: r must be number: %w", err)
		}
	}
	if eRaw, ok := raw["e"]; ok {
		if err := json.Unmarshal(eRaw, &exponent); err != nil {
			return MarketFeeInfo{}, fmt.Errorf("market fee info: e must be number: %w", err)
		}
	}
	return MarketFeeInfo{
		Rate:     rate,
		Exponent: exponent,
	}, nil
}

// UnmarshalJSON decodes short-key wire JSON into MarketFeeInfo.
func (f *MarketFeeInfo) UnmarshalJSON(data []byte) error {
	parsed, err := ParseMarketFeeInfo(data)
	if err != nil {
		return err
	}
	*f = parsed
	return nil
}

// MarketToken represents a token entry decoded from short-key `{t, o}`.
type MarketToken struct {
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId bindings.ClobAssetId `json:"tokenId"`
	Outcome string               `json:"outcome"`
}

// ParseMarketToken decodes short-key wire JSON ({t, o}) into MarketToken.
func ParseMarketToken(data []byte) (MarketToken, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return MarketToken{}, fmt.Errorf("market token: %w", err)
	}
	if raw == nil {
		return MarketToken{}, errors.New("market token: expected JSON object")
	}
	tStr, err := decodeRequiredString(raw, "t")
	if err != nil {
		return MarketToken{}, fmt.Errorf("market token: %w", err)
	}
	oStr, err := decodeRequiredString(raw, "o")
	if err != nil {
		return MarketToken{}, fmt.Errorf("market token: %w", err)
	}
	assetID := bindings.ClobAssetId(tStr)
	return MarketToken{
		AssetId: assetID,
		TokenId: assetID,
		Outcome: oStr,
	}, nil
}

// UnmarshalJSON decodes short-key wire JSON into MarketToken.
func (t *MarketToken) UnmarshalJSON(data []byte) error {
	parsed, err := ParseMarketToken(data)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

// MarketInfo represents /clob-markets/{cid} metadata decoded from short keys (fd, mts, nr, t).
type MarketInfo struct {
	FeeInfo  MarketFeeInfo          `json:"feeInfo"`
	NegRisk  bool                   `json:"negRisk"`
	TickSize bindings.TickSizeValue `json:"tickSize"`
	Tokens   []MarketToken          `json:"tokens"`
}

// FetchMarketInfoResponse is an alias for MarketInfo.
type FetchMarketInfoResponse = MarketInfo

// ParseMarketInfo decodes short-key /clob-markets/{cid} JSON into MarketInfo.
func ParseMarketInfo(data []byte) (MarketInfo, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return MarketInfo{}, fmt.Errorf("market info: %w", err)
	}
	if raw == nil {
		return MarketInfo{}, errors.New("market info: expected JSON object")
	}

	feeInfo := MarketFeeInfo{Rate: 0, Exponent: 0}
	if fdRaw, ok := raw["fd"]; ok {
		trimmed := bytes.TrimSpace(fdRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			parsedFee, err := ParseMarketFeeInfo(trimmed)
			if err != nil {
				return MarketInfo{}, fmt.Errorf("market info: fd: %w", err)
			}
			feeInfo = parsedFee
		}
	}

	mtsRaw, ok := raw["mts"]
	if !ok {
		return MarketInfo{}, errors.New("market info: missing required field mts")
	}
	var tickSize bindings.TickSizeValue
	if err := json.Unmarshal(mtsRaw, &tickSize); err != nil {
		return MarketInfo{}, fmt.Errorf("market info: invalid mts: %w", err)
	}

	negRisk := false
	if nrRaw, ok := raw["nr"]; ok {
		if err := json.Unmarshal(nrRaw, &negRisk); err != nil {
			return MarketInfo{}, fmt.Errorf("market info: nr must be boolean: %w", err)
		}
	}

	tokensRaw, ok := raw["t"]
	if !ok {
		return MarketInfo{}, errors.New("market info: missing required field t")
	}
	var rawTokens []json.RawMessage
	if err := json.Unmarshal(tokensRaw, &rawTokens); err != nil {
		return MarketInfo{}, fmt.Errorf("market info: t must be array: %w", err)
	}
	if rawTokens == nil {
		return MarketInfo{}, errors.New("market info: t must be array, got null")
	}
	tokens := make([]MarketToken, len(rawTokens))
	for i, rt := range rawTokens {
		tok, err := ParseMarketToken(rt)
		if err != nil {
			return MarketInfo{}, fmt.Errorf("market info: t[%d]: %w", i, err)
		}
		tokens[i] = tok
	}

	return MarketInfo{
		FeeInfo:  feeInfo,
		NegRisk:  negRisk,
		TickSize: tickSize,
		Tokens:   tokens,
	}, nil
}

// UnmarshalJSON decodes short-key wire JSON into MarketInfo.
func (m *MarketInfo) UnmarshalJSON(data []byte) error {
	parsed, err := ParseMarketInfo(data)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}
