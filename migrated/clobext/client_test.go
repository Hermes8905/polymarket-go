package clobext

import (
	"net/http"
	"testing"
	"time"
)

func TestNewClientAndConfig(t *testing.T) {
	t.Parallel()

	c := NewClient()
	if c.resolvedHost() != DefaultHost {
		t.Fatalf("default host = %q, want %q", c.resolvedHost(), DefaultHost)
	}
	c.Close()
	(*Client)(nil).Close()

	customHTTP := &http.Client{Timeout: 5 * time.Second}
	c2 := NewClientWithConfig(Config{
		Host:       " https://clob.example.invalid/ ",
		HTTPClient: customHTTP,
	})
	if c2.resolvedHost() != "https://clob.example.invalid" {
		t.Fatalf("trimmed host = %q, want https://clob.example.invalid", c2.resolvedHost())
	}
	if c2.httpClient() != customHTTP {
		t.Fatal("expected custom HTTP client to be retained")
	}
}
