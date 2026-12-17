package data

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultHost      = "https://data-api.polymarket.com"
	defaultTimeout   = 30 * time.Second
	defaultPageLimit = 500
)

// Client calls the Polymarket Data API v2 over HTTPS.
type Client struct {
	host      string
	http      *http.Client
	pageLimit int
}

// NewClient creates a Data API v2 client with the default host and timeout.
func NewClient() (*Client, error) {
	return &Client{
		host:      defaultHost,
		http:      &http.Client{Timeout: defaultTimeout},
		pageLimit: defaultPageLimit,
	}, nil
}

// Close releases idle HTTP connections held by the client.
func (c *Client) Close() {
	if c != nil && c.http != nil {
		c.http.CloseIdleConnections()
	}
}

type v2ErrorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code"`
	TraceID string `json:"trace_id"`
}

func (c *Client) get(path string, query url.Values, out any) error {
	endpoint := strings.TrimRight(c.host, "/") + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("data: build GET %s request: %w", path, err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("data: GET %s: %w", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("data: read GET %s response (status %d): %w", path, resp.StatusCode, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errResp v2ErrorResponse
		if json.Unmarshal(body, &errResp) == nil && errResp.Error != "" {
			if errResp.Code != "" || errResp.TraceID != "" {
				return fmt.Errorf("data: GET %s status %d (%s, trace_id=%s): %s",
					path, resp.StatusCode, errResp.Code, errResp.TraceID, errResp.Error)
			}
			return fmt.Errorf("data: GET %s status %d: %s", path, resp.StatusCode, errResp.Error)
		}
		raw := strings.TrimSpace(string(body))
		if raw != "" {
			if len(raw) > 512 {
				raw = raw[:512] + "..."
			}
			return fmt.Errorf("data: GET %s status %d: %s", path, resp.StatusCode, raw)
		}
		return fmt.Errorf("data: GET %s status %d", path, resp.StatusCode)
	}

	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("data: decode GET %s response: %w", path, err)
	}
	return nil
}
