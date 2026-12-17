// 非 TS 翻译 / 过渡区，后续 Keyset 改动完成后删除。
package gammaext

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// FeeSchedule represents a Polymarket market's dynamic taker fee parameters
// used to compute: C * rate * (p * (1 - p))^exponent.
type FeeSchedule struct {
	Rate     decimal.Decimal `json:"rate"`
	Exponent int             `json:"exponent"`
}

type EventsRequest struct {
	Limit        *int32   `json:"limit,omitempty"`
	Offset       *int32   `json:"offset,omitempty"`
	Active       *bool    `json:"active,omitempty"`
	Archived     *bool    `json:"archived,omitempty"`
	Featured     *bool    `json:"featured,omitempty"`
	Closed       *bool    `json:"closed,omitempty"`
	TagID        *string  `json:"tag_id,omitempty"`
	TagSlug      *string  `json:"tag_slug,omitempty"`
	Order        *string  `json:"order,omitempty"`
	Ascending    *bool    `json:"ascending,omitempty"`
	EndDateMin   *string  `json:"end_date_min,omitempty"`
	EndDateMax   *string  `json:"end_date_max,omitempty"`
	StartDateMin *string  `json:"start_date_min,omitempty"`
	StartDateMax *string  `json:"start_date_max,omitempty"`
	ID           []string `json:"id,omitempty"`
	Slug         []string `json:"slug,omitempty"`
}

type MarketsRequest struct {
	Limit  *int32   `json:"limit,omitempty"`
	Closed *bool    `json:"closed,omitempty"`
	ID     []string `json:"id,omitempty"`
	Slug   []string `json:"slug,omitempty"`
}

type Tag struct {
	Slug string `json:"slug,omitempty"`
}

type Event struct {
	ID               string   `json:"id"`
	Title            string   `json:"title,omitempty"`
	Slug             string   `json:"slug,omitempty"`
	EndDate          string   `json:"endDate,omitempty"`
	ResolutionSource string   `json:"resolutionSource,omitempty"`
	Description      string   `json:"description,omitempty"`
	Active           bool     `json:"active"`
	Closed           bool     `json:"closed"`
	Volume           string   `json:"volume,omitempty"`
	Tags             []Tag    `json:"tags,omitempty"`
	Markets          []Market `json:"markets,omitempty"`
}

type Market struct {
	ID             string          `json:"id"`
	ConditionID    string          `json:"conditionId,omitempty"`
	Question       string          `json:"question,omitempty"`
	EndDate        string          `json:"endDate,omitempty"`
	Active         bool            `json:"active"`
	Closed         bool            `json:"closed"`
	Outcomes       []string        `json:"outcomes,omitempty"`
	OutcomePrices  []string        `json:"outcomePrices,omitempty"`
	ClobTokenIDs   []string        `json:"clobTokenIds,omitempty"`
	ResolvedBy     string          `json:"resolvedBy,omitempty"`
	CreatedAt      string          `json:"createdAt,omitempty"`
	Volume24hrClob decimal.Decimal `json:"volume24hrClob,omitempty"`
	LiquidityClob  decimal.Decimal `json:"liquidityClob,omitempty"`
	FeeSchedule    *FeeSchedule    `json:"feeSchedule,omitempty"`
}

// wireEvent and wireMarket mirror Event and Market at the Gamma REST JSON
// boundary so string-encoded arrays and flexible numeric fields decode cleanly.
type wireEvent struct {
	ID               string          `json:"id"`
	Title            string          `json:"title,omitempty"`
	Slug             string          `json:"slug,omitempty"`
	EndDate          string          `json:"endDate,omitempty"`
	ResolutionSource string          `json:"resolutionSource,omitempty"`
	Description      string          `json:"description,omitempty"`
	Active           bool            `json:"active"`
	Closed           bool            `json:"closed"`
	Volume           json.RawMessage `json:"volume,omitempty"`
	Tags             []Tag           `json:"tags,omitempty"`
	Markets          []wireMarket    `json:"markets,omitempty"`
}

type wireMarket struct {
	ID             string          `json:"id"`
	ConditionID    string          `json:"conditionId,omitempty"`
	Question       string          `json:"question,omitempty"`
	EndDate        string          `json:"endDate,omitempty"`
	Active         bool            `json:"active"`
	Closed         bool            `json:"closed"`
	Outcomes       json.RawMessage `json:"outcomes,omitempty"`
	OutcomePrices  json.RawMessage `json:"outcomePrices,omitempty"`
	ClobTokenIDs   json.RawMessage `json:"clobTokenIds,omitempty"`
	ResolvedBy     string          `json:"resolvedBy,omitempty"`
	CreatedAt      string          `json:"createdAt,omitempty"`
	Volume24hrClob json.RawMessage `json:"volume24hrClob,omitempty"`
	LiquidityClob  json.RawMessage `json:"liquidityClob,omitempty"`
	FeeSchedule    *FeeSchedule    `json:"feeSchedule,omitempty"`
}

func (w wireEvent) toEvent() (Event, error) {
	vol, err := decodeOptionalString(w.Volume)
	if err != nil {
		return Event{}, fmt.Errorf("volume: %w", err)
	}
	var markets []Market
	if w.Markets != nil {
		markets = make([]Market, len(w.Markets))
		for i, wm := range w.Markets {
			m, err := wm.toMarket()
			if err != nil {
				return Event{}, fmt.Errorf("market %q: %w", wm.ID, err)
			}
			markets[i] = m
		}
	}
	return Event{
		ID:               w.ID,
		Title:            w.Title,
		Slug:             w.Slug,
		EndDate:          w.EndDate,
		ResolutionSource: w.ResolutionSource,
		Description:      w.Description,
		Active:           w.Active,
		Closed:           w.Closed,
		Volume:           vol,
		Tags:             w.Tags,
		Markets:          markets,
	}, nil
}

func (w wireMarket) toMarket() (Market, error) {
	outcomes, err := decodeStringList(w.Outcomes)
	if err != nil {
		return Market{}, fmt.Errorf("outcomes: %w", err)
	}
	outcomePrices, err := decodeStringList(w.OutcomePrices)
	if err != nil {
		return Market{}, fmt.Errorf("outcomePrices: %w", err)
	}
	clobTokenIDs, err := decodeStringList(w.ClobTokenIDs)
	if err != nil {
		return Market{}, fmt.Errorf("clobTokenIds: %w", err)
	}
	vol24, err := decodeOptionalDecimal(w.Volume24hrClob)
	if err != nil {
		return Market{}, fmt.Errorf("volume24hrClob: %w", err)
	}
	// Missing or null liquidityClob decodes to 0 so downstream liquidity gates
	// conservatively reject markets whose CLOB liquidity is not reported.
	liqClob, err := decodeOptionalDecimal(w.LiquidityClob)
	if err != nil {
		return Market{}, fmt.Errorf("liquidityClob: %w", err)
	}
	return Market{
		ID:             w.ID,
		ConditionID:    w.ConditionID,
		Question:       w.Question,
		EndDate:        w.EndDate,
		Active:         w.Active,
		Closed:         w.Closed,
		Outcomes:       outcomes,
		OutcomePrices:  outcomePrices,
		ClobTokenIDs:   clobTokenIDs,
		ResolvedBy:     w.ResolvedBy,
		CreatedAt:      w.CreatedAt,
		Volume24hrClob: vol24,
		LiquidityClob:  liqClob,
		FeeSchedule:    w.FeeSchedule,
	}, nil
}

// decodeOptionalString decodes an optional Gamma scalar field (such as Event.volume)
// that may arrive as absent, JSON null, a JSON string, or a JSON number.
func decodeOptionalString(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", err
		}
		return s, nil
	}
	if trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9') {
		var n json.Number
		if err := json.Unmarshal(trimmed, &n); err == nil {
			return n.String(), nil
		}
	}
	return "", fmt.Errorf("unsupported JSON value %s", string(trimmed))
}

// decodeOptionalDecimal parses an optional Gamma decimal field that may be
// absent, JSON null, an empty string, a JSON string, or a JSON number.
func decodeOptionalDecimal(raw json.RawMessage) (decimal.Decimal, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return decimal.Zero, nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return decimal.Zero, err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return decimal.Zero, nil
		}
		return decimal.NewFromString(s)
	}
	var n json.Number
	if err := json.Unmarshal(trimmed, &n); err != nil {
		return decimal.Zero, err
	}
	return decimal.NewFromString(n.String())
}

// decodeStringList decodes a Gamma list field that may arrive in any of three
// wire shapes:
//   - a JSON string containing a JSON array (e.g. "[\"Yes\",\"No\"]");
//   - a native JSON array (e.g. ["Yes","No"]);
//   - absent or JSON null (returns nil).
//
// Bare JSON numeric literals inside the array (for example numeric
// outcomePrices like [0.0035, 0.9965]) are also accepted and preserved as
// their raw decimal text.
func decodeStringList(raw json.RawMessage) ([]string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	if trimmed[0] == '"' {
		var inner string
		if err := json.Unmarshal(trimmed, &inner); err != nil {
			return nil, fmt.Errorf("unmarshal string-encoded array: %w", err)
		}
		trimmed = bytes.TrimSpace([]byte(inner))
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			return nil, nil
		}
	}
	var elems []json.RawMessage
	if err := json.Unmarshal(trimmed, &elems); err != nil {
		return nil, fmt.Errorf("unmarshal array: %w", err)
	}
	out := make([]string, len(elems))
	for i, elem := range elems {
		e := bytes.TrimSpace(elem)
		if len(e) > 0 && e[0] == '"' {
			var s string
			if err := json.Unmarshal(e, &s); err != nil {
				return nil, fmt.Errorf("element %d: %w", i, err)
			}
			out[i] = s
			continue
		}
		if len(e) > 0 && (e[0] == '-' || (e[0] >= '0' && e[0] <= '9')) {
			var n json.Number
			if err := json.Unmarshal(e, &n); err == nil {
				out[i] = n.String()
				continue
			}
		}
		return nil, fmt.Errorf("element %d: unsupported JSON value %s", i, string(e))
	}
	return out, nil
}
