// 非 TS SDK 翻译接口：CLOB GET /sampling-markets 公开免鉴权分页端点。
package clobext

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/shopspring/decimal"
)

const (
	samplingTerminalCursor  = "LTE="
	samplingMaxResponseSize = 32 << 20
)

// RewardRate represents a single liquidity-reward rate entry on a CLOB sampling market.
type RewardRate struct {
	RewardsDailyRate decimal.Decimal `json:"rewards_daily_rate"`
}

// SamplingRewards holds the liquidity-reward parameters returned by /sampling-markets.
type SamplingRewards struct {
	Rates     []RewardRate    `json:"rates"`
	MinSize   decimal.Decimal `json:"min_size"`
	MaxSpread decimal.Decimal `json:"max_spread"`
}

// DailyRate sums all configured reward rates (USD/day) for the market.
func (r SamplingRewards) DailyRate() decimal.Decimal {
	total := decimal.Zero
	for _, rate := range r.Rates {
		total = total.Add(rate.RewardsDailyRate)
	}
	return total
}

// SamplingToken represents one outcome token inside a CLOB sampling market.
type SamplingToken struct {
	TokenID string          `json:"token_id"`
	Outcome string          `json:"outcome"`
	Price   decimal.Decimal `json:"price"`
}

// SamplingMarket mirrors the raw JSON market entry from CLOB GET /sampling-markets,
// preserving the "version" ("v1"/"v2") field.
type SamplingMarket struct {
	ConditionID      string          `json:"condition_id"`
	MarketSlug       string          `json:"market_slug"`
	Question         string          `json:"question"`
	Active           bool            `json:"active"`
	Closed           bool            `json:"closed"`
	Archived         bool            `json:"archived"`
	AcceptingOrders  bool            `json:"accepting_orders"`
	EnableOrderBook  bool            `json:"enable_order_book"`
	NegRisk          bool            `json:"neg_risk"`
	Version          string          `json:"version"`
	EndDateISO       string          `json:"end_date_iso"`
	GameStartTime    string          `json:"game_start_time"`
	MinimumTickSize  decimal.Decimal `json:"minimum_tick_size"`
	MinimumOrderSize decimal.Decimal `json:"minimum_order_size"`
	Rewards          SamplingRewards `json:"rewards"`
	Tokens           []SamplingToken `json:"tokens"`
}

type samplingMarketsPage struct {
	Data       []SamplingMarket `json:"data"`
	NextCursor string           `json:"next_cursor"`
}

// AllSamplingMarkets paginates through CLOB GET /sampling-markets until the terminal
// cursor ("LTE=") or an empty cursor is returned.
func (c *Client) AllSamplingMarkets() ([]SamplingMarket, error) {
	if c == nil {
		return nil, fmt.Errorf("clobext: client is nil")
	}

	var all []SamplingMarket
	cursor := ""
	seen := make(map[string]struct{})

	for {
		page, err := c.fetchSamplingMarketsPage(cursor)
		if err != nil {
			return nil, err
		}
		all = append(all, page.Data...)

		next := strings.TrimSpace(page.NextCursor)
		if next == "" || next == samplingTerminalCursor {
			break
		}
		if _, dup := seen[next]; dup {
			return nil, fmt.Errorf("clob sampling-markets: repeated cursor %q", next)
		}
		seen[next] = struct{}{}
		cursor = next
	}

	return all, nil
}

func (c *Client) fetchSamplingMarketsPage(nextCursor string) (samplingMarketsPage, error) {
	endpoint := c.resolvedHost() + "/sampling-markets"
	if nextCursor != "" {
		q := url.Values{}
		q.Set("next_cursor", nextCursor)
		endpoint += "?" + q.Encode()
	}

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return samplingMarketsPage{}, fmt.Errorf("clob sampling-markets: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return samplingMarketsPage{}, fmt.Errorf("clob sampling-markets: request cursor=%q: %w", nextCursor, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, samplingMaxResponseSize))
	if err != nil {
		return samplingMarketsPage{}, fmt.Errorf("clob sampling-markets: read cursor=%q: %w", nextCursor, err)
	}
	if resp.StatusCode != http.StatusOK {
		return samplingMarketsPage{}, fmt.Errorf("clob sampling-markets: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var page samplingMarketsPage
	if err := json.Unmarshal(body, &page); err != nil {
		return samplingMarketsPage{}, fmt.Errorf("clob sampling-markets: decode cursor=%q: %w", nextCursor, err)
	}
	return page, nil
}
