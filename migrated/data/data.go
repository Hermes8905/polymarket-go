package data

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

const positionsPath = "/v2/positions"

type v2PositionsPage struct {
	Data       []v2Position `json:"data"`
	Pagination v2Pagination `json:"pagination"`
}

type v2Pagination struct {
	HasMore    bool    `json:"has_more"`
	NextCursor *string `json:"next_cursor"`
}

// v2Position matches the Polymarket Data API v2 Position schema
// (https://data-api.polymarket.com/v2/openapi.json). Numeric fields decode via
// json.Number to preserve exact base-10 precision without float64 rounding.
type v2Position struct {
	TokenID       string      `json:"token_id"`
	ConditionID   string      `json:"condition_id"`
	CurrentSize   json.Number `json:"current_size"`
	AvgPrice      json.Number `json:"avg_price"`
	CurrentValue  json.Number `json:"current_value"`
	UnrealizedPnl json.Number `json:"unrealized_pnl"`
	CurrentPrice  json.Number `json:"current_price"`
	Redeemable    bool        `json:"redeemable"`
	Title         string      `json:"title"`
	Outcome       string      `json:"outcome"`
	OutcomeIndex  int32       `json:"outcome_index"`
	EndDate       string      `json:"end_date"`
	NegativeRisk  bool        `json:"negative_risk"`
}

func parseDecimal(s string) (decimal.Decimal, error) {
	return decimal.NewFromString(strings.TrimSpace(s))
}

func normalizeAddress(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 42 || (!strings.HasPrefix(s, "0x") && !strings.HasPrefix(s, "0X")) {
		return "", fmt.Errorf("data: invalid address %q: expected 0x followed by 40 hex characters", raw)
	}
	decoded, err := hex.DecodeString(s[2:])
	if err != nil || len(decoded) != 20 {
		return "", fmt.Errorf("data: invalid address %q: %w", raw, err)
	}
	return "0x" + strings.ToLower(s[2:]), nil
}

func validateSizeThreshold(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	v, err := parseDecimal(s)
	if err != nil {
		return "", fmt.Errorf("data: invalid sizeThreshold %q: %w", raw, err)
	}
	if v.IsNegative() {
		return "", fmt.Errorf("data: invalid sizeThreshold %q: must be non-negative", raw)
	}
	return s, nil
}

// Positions fetches all positions for req.User by walking Data API v2 cursor
// pagination until pagination.has_more is false.
func (c *Client) Positions(req *PositionsRequest) ([]Position, error) {
	if c == nil || c.http == nil {
		return nil, fmt.Errorf("data: client is not initialized")
	}
	if req == nil {
		return nil, fmt.Errorf("data: positions request is nil")
	}

	user, err := normalizeAddress(req.User)
	if err != nil {
		return nil, err
	}

	var threshold string
	if req.SizeThreshold != nil {
		threshold, err = validateSizeThreshold(*req.SizeThreshold)
		if err != nil {
			return nil, err
		}
	}

	limit := c.pageLimit
	if limit <= 0 {
		limit = defaultPageLimit
	}

	var positions []Position
	var cursor string

	for {
		q := url.Values{}
		q.Set("user", user)
		if threshold != "" {
			q.Set("filter_type", "TOKENS")
			q.Set("filter_amount", threshold)
		}
		if cursor == "" {
			q.Set("limit", strconv.Itoa(limit))
		} else {
			q.Set("cursor", cursor)
		}

		var page v2PositionsPage
		if err := c.get(positionsPath, q, &page); err != nil {
			return nil, err
		}

		for _, row := range page.Data {
			positions = append(positions, Position{
				TokenID:      row.TokenID,
				ConditionID:  row.ConditionID,
				Size:         row.CurrentSize.String(),
				AvgPrice:     row.AvgPrice.String(),
				CurrentValue: row.CurrentValue.String(),
				CashPnl:      row.UnrealizedPnl.String(),
				CurPrice:     row.CurrentPrice.String(),
				Redeemable:   row.Redeemable,
				Title:        row.Title,
				Outcome:      row.Outcome,
				OutcomeIndex: row.OutcomeIndex,
				EndDate:      row.EndDate,
				NegativeRisk: row.NegativeRisk,
			})
		}

		if !page.Pagination.HasMore {
			return positions, nil
		}
		if page.Pagination.NextCursor == nil || *page.Pagination.NextCursor == "" {
			return nil, fmt.Errorf("data: GET %s returned has_more=true without next_cursor", positionsPath)
		}
		next := *page.Pagination.NextCursor
		if next == cursor {
			return nil, fmt.Errorf("data: GET %s repeated next_cursor %q", positionsPath, next)
		}
		cursor = next
	}
}
