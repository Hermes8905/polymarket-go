// 非 TS SDK 翻译接口：独立 net/http 公开免鉴权 CLOB 扩展客户端（仅封装
// GET /sampling-markets 与 GET /markets/{condition_id}）。
package clob

import (
	"net/http"
	"strings"
	"time"
)

const (
	// DefaultHost is the production Polymarket CLOB REST host.
	DefaultHost = "https://clob.polymarket.com"

	defaultHTTPTimeout = 30 * time.Second
)

// Config holds explicit HTTP settings for a CLOB extension Client.
type Config struct {
	Host       string
	HTTPClient *http.Client
}

// Client calls public, unauthenticated Polymarket CLOB REST endpoints omitted
// from the official TypeScript SDK.
type Client struct {
	host string
	http *http.Client
}

// NewClient constructs a Client targeting DefaultHost with a 30-second timeout.
func NewClient() *Client {
	return NewClientWithConfig(Config{})
}

// NewClientWithConfig constructs a Client with explicit host and HTTP client settings.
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
func (c *Client) Close() {
	if c != nil && c.http != nil {
		c.http.CloseIdleConnections()
	}
}

func (c *Client) resolvedHost() string {
	host := strings.TrimRight(strings.TrimSpace(c.host), "/")
	if host == "" {
		return DefaultHost
	}
	return host
}

func (c *Client) httpClient() *http.Client {
	if c.http != nil {
		return c.http
	}
	return &http.Client{Timeout: defaultHTTPTimeout}
}
