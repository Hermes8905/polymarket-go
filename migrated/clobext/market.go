// 非 TS SDK 翻译接口：CLOB GET /markets/{condition_id} 公开免鉴权端点。
package clobext

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const marketMaxResponseSize = 4 << 20

// MarketSnapshot holds decoded metadata from CLOB GET /markets/{condition_id}.
type MarketSnapshot struct {
	Active          bool          `json:"active"`
	Closed          bool          `json:"closed"`
	AcceptingOrders bool          `json:"accepting_orders"`
	Version         string        `json:"version"`
	Tokens          []MarketToken `json:"tokens"`
}

// MarketToken represents an outcome token entry in MarketSnapshot.
type MarketToken struct {
	TokenID string `json:"token_id"`
	Outcome string `json:"outcome"`
	Price   string `json:"price"`
	Winner  bool   `json:"winner"`
}

// wireMarketSnapshot and wireMarketToken mirror MarketSnapshot and MarketToken at
// the CLOB REST JSON boundary. Live CLOB GET /markets/{id} returns tokens[].price
// as a JSON number while SDK/fixture payloads may serialize it as a JSON string.
type wireMarketSnapshot struct {
	Active          bool              `json:"active"`
	Closed          bool              `json:"closed"`
	AcceptingOrders bool              `json:"accepting_orders"`
	Version         string            `json:"version"`
	Tokens          []wireMarketToken `json:"tokens"`
}

type wireMarketToken struct {
	TokenID string          `json:"token_id"`
	Outcome string          `json:"outcome"`
	Price   json.RawMessage `json:"price"`
	Winner  bool            `json:"winner"`
}

func (w wireMarketSnapshot) toMarketSnapshot() (MarketSnapshot, error) {
	var tokens []MarketToken
	if w.Tokens != nil {
		tokens = make([]MarketToken, len(w.Tokens))
		for i, wt := range w.Tokens {
			price, err := decodeFlexibleJSONString(wt.Price)
			if err != nil {
				return MarketSnapshot{}, fmt.Errorf("token %d price: %w", i, err)
			}
			tokens[i] = MarketToken{
				TokenID: wt.TokenID,
				Outcome: wt.Outcome,
				Price:   price,
				Winner:  wt.Winner,
			}
		}
	}
	return MarketSnapshot{
		Active:          w.Active,
		Closed:          w.Closed,
		AcceptingOrders: w.AcceptingOrders,
		Version:         w.Version,
		Tokens:          tokens,
	}, nil
}

func decodeFlexibleJSONString(raw json.RawMessage) (string, error) {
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

// Market fetches raw JSON metadata for a market via CLOB REST GET /markets/{condition_id}.
func (c *Client) Market(conditionID string) (json.RawMessage, error) {
	if c == nil {
		return nil, fmt.Errorf("clobext: client is nil")
	}
	conditionID = strings.TrimSpace(conditionID)
	if conditionID == "" {
		return nil, fmt.Errorf("clob: condition_id is required")
	}

	endpoint := c.resolvedHost() + "/markets/" + url.PathEscape(conditionID)

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("clob market: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("clob market %s: request: %w", conditionID, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, marketMaxResponseSize))
	if err != nil {
		return nil, fmt.Errorf("clob market %s: read response: %w", conditionID, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("clob market %s: HTTP %d: %s", conditionID, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if !json.Valid(body) {
		return nil, fmt.Errorf("clob market %s: invalid JSON response", conditionID)
	}
	return json.RawMessage(body), nil
}

// MarketSnapshot fetches and decodes metadata for conditionID via CLOB REST GET /markets/{condition_id}.
func (c *Client) MarketSnapshot(conditionID string) (MarketSnapshot, error) {
	body, err := c.Market(conditionID)
	if err != nil {
		return MarketSnapshot{}, err
	}
	var raw wireMarketSnapshot
	if err := json.Unmarshal(body, &raw); err != nil {
		return MarketSnapshot{}, fmt.Errorf("clob market %s: unmarshal response: %w", conditionID, err)
	}
	return raw.toMarketSnapshot()
}
