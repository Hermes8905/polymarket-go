package relayer

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestHTTPErrorParsingAndHeaders(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		status     int
		body       string
		wantSubstr string
	}{
		{
			name:       "json_error_field",
			status:     http.StatusBadRequest,
			body:       `{"error":"invalid signature"}`,
			wantSubstr: "invalid signature",
		},
		{
			name:       "plain_text_error",
			status:     http.StatusBadGateway,
			body:       "upstream unavailable",
			wantSubstr: "status 502: upstream unavailable",
		},
		{
			name:       "empty_error_body",
			status:     http.StatusServiceUnavailable,
			body:       "   ",
			wantSubstr: "status 503",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var gotKey, gotOwner string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotKey = r.Header.Get("RELAYER_API_KEY")
				gotOwner = r.Header.Get("RELAYER_API_KEY_ADDRESS")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			c := &Client{
				host:     srv.URL,
				apiKey:   "api-key-1",
				apiOwner: "0xowner",
				http:     srv.Client(),
			}
			var out map[string]any
			err := c.doGet("/nonce", url.Values{"type": {"SAFE"}}, &out)
			if err == nil {
				t.Fatal("expected HTTP error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Errorf("err = %q, want substring %q", err.Error(), tc.wantSubstr)
			}
			if gotKey != "api-key-1" || gotOwner != "0xowner" {
				t.Errorf("headers = (%q, %q), want (api-key-1, 0xowner)", gotKey, gotOwner)
			}
		})
	}

	t.Run("nil_out_succeeds_without_decode", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
		defer srv.Close()

		c := &Client{host: srv.URL, http: srv.Client()}
		if err := c.doPost("/noop", map[string]string{"a": "b"}, nil); err != nil {
			t.Fatalf("doPost with nil out: %v", err)
		}
	})

	t.Run("invalid_json_body_returns_error", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{not-json`))
		}))
		defer srv.Close()

		c := &Client{host: srv.URL, http: srv.Client()}
		var out SubmitResponse
		if err := c.doGet("/submit", nil, &out); err == nil {
			t.Fatal("expected JSON decode error, got nil")
		}
	})
}
