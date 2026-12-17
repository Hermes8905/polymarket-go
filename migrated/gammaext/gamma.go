// 非 TS 翻译 / 过渡区，后续 Keyset 改动完成后删除。
package gammaext

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultHost is the production Polymarket Gamma REST host.
	DefaultHost = "https://gamma-api.polymarket.com"

	defaultHTTPTimeout     = 30 * time.Second
	marketsMaxResponseSize = 32 << 20
)

// Config holds explicit HTTP settings for a gammaext Client.
type Config struct {
	Host       string
	HTTPClient *http.Client
}

// Client queries Polymarket Gamma's legacy offset-based public REST endpoints
// (GET /events and GET /markets) directly over net/http.
type Client struct {
	host string
	http *http.Client
}

// NewClient constructs a Gamma REST client targeting DefaultHost with a 30-second timeout.
func NewClient() (*Client, error) {
	return NewClientWithConfig(Config{}), nil
}

// NewClientWithConfig constructs a Gamma REST client with explicit host and HTTP client settings.
func NewClientWithConfig(cfg Config) *Client {
	host := strings.TrimRight(strings.TrimSpace(cfg.Host), "/")
	if host == "" {
		host = DefaultHost
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	return &Client{
		host: host,
		http: httpClient,
	}
}

// Close releases idle HTTP connections held by the client.
func (gc *Client) Close() {
	if gc != nil && gc.http != nil {
		gc.http.CloseIdleConnections()
	}
}

// Events queries Gamma's public REST GET /events endpoint directly.
func (gc *Client) Events(req *EventsRequest) ([]Event, error) {
	if gc == nil {
		return nil, fmt.Errorf("gamma: client is nil")
	}
	host := strings.TrimRight(gc.host, "/")
	if host == "" {
		host = DefaultHost
	}
	endpoint := host + "/events"
	if req != nil {
		q := url.Values{}
		if req.Limit != nil {
			q.Set("limit", strconv.FormatInt(int64(*req.Limit), 10))
		}
		if req.Offset != nil {
			q.Set("offset", strconv.FormatInt(int64(*req.Offset), 10))
		}
		if req.Active != nil {
			q.Set("active", strconv.FormatBool(*req.Active))
		}
		if req.Archived != nil {
			q.Set("archived", strconv.FormatBool(*req.Archived))
		}
		if req.Featured != nil {
			q.Set("featured", strconv.FormatBool(*req.Featured))
		}
		if req.Closed != nil {
			q.Set("closed", strconv.FormatBool(*req.Closed))
		}
		setTrimmedQueryParam(q, "tag_id", req.TagID)
		setTrimmedQueryParam(q, "tag_slug", req.TagSlug)
		setTrimmedQueryParam(q, "order", req.Order)
		if req.Ascending != nil {
			q.Set("ascending", strconv.FormatBool(*req.Ascending))
		}
		setTrimmedQueryParam(q, "end_date_min", req.EndDateMin)
		setTrimmedQueryParam(q, "end_date_max", req.EndDateMax)
		setTrimmedQueryParam(q, "start_date_min", req.StartDateMin)
		setTrimmedQueryParam(q, "start_date_max", req.StartDateMax)
		for _, id := range req.ID {
			q.Add("id", id)
		}
		for _, slug := range req.Slug {
			q.Add("slug", slug)
		}
		if encoded := q.Encode(); encoded != "" {
			endpoint += "?" + encoded
		}
	}

	body, err := gc.getJSON("events", endpoint)
	if err != nil {
		return nil, err
	}
	return decodeEvents(body)
}

// Markets queries Gamma's public REST GET /markets endpoint directly so fields
// such as feeSchedule and volume24hrClob are preserved.
func (gc *Client) Markets(req *MarketsRequest) ([]Market, error) {
	if gc == nil {
		return nil, fmt.Errorf("gamma: client is nil")
	}
	host := strings.TrimRight(gc.host, "/")
	if host == "" {
		host = DefaultHost
	}
	endpoint := host + "/markets"
	if req != nil {
		q := url.Values{}
		if req.Limit != nil {
			q.Set("limit", strconv.FormatInt(int64(*req.Limit), 10))
		}
		if req.Closed != nil {
			q.Set("closed", strconv.FormatBool(*req.Closed))
		}
		for _, id := range req.ID {
			q.Add("id", id)
		}
		for _, slug := range req.Slug {
			q.Add("slug", slug)
		}
		if encoded := q.Encode(); encoded != "" {
			endpoint += "?" + encoded
		}
	}

	body, err := gc.getJSON("markets", endpoint)
	if err != nil {
		return nil, err
	}
	return decodeMarkets(body)
}

func setTrimmedQueryParam(q url.Values, key string, val *string) {
	if val == nil {
		return
	}
	if s := strings.TrimSpace(*val); s != "" {
		q.Set(key, s)
	}
}

func (gc *Client) getJSON(name, endpoint string) (json.RawMessage, error) {
	httpReq, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("gamma %s: build request: %w", name, err)
	}
	httpReq.Header.Set("Accept", "application/json")

	httpClient := gc.http
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("gamma %s: request: %w", name, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, marketsMaxResponseSize))
	if err != nil {
		return nil, fmt.Errorf("gamma %s: read response: %w", name, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gamma %s: HTTP %d: %s", name, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.RawMessage(body), nil
}

func decodeEvents(data json.RawMessage) ([]Event, error) {
	var raw []wireEvent
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("gamma: unmarshal events response: %w", err)
	}
	events := make([]Event, len(raw))
	for i, w := range raw {
		ev, err := w.toEvent()
		if err != nil {
			return nil, fmt.Errorf("gamma: decode event %q: %w", w.ID, err)
		}
		events[i] = ev
	}
	return events, nil
}

func decodeMarkets(data json.RawMessage) ([]Market, error) {
	var raw []wireMarket
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("gamma: unmarshal markets response: %w", err)
	}
	markets := make([]Market, len(raw))
	for i, w := range raw {
		m, err := w.toMarket()
		if err != nil {
			return nil, fmt.Errorf("gamma: decode market %q: %w", w.ID, err)
		}
		markets[i] = m
	}
	return markets, nil
}
