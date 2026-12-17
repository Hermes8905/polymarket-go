package data

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestActivityDecodesRealV2PayloadAndSinglePage(t *testing.T) {
	t.Parallel()

	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/activity" {
			t.Errorf("unexpected path %q", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		requests = append(requests, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": [
				{
					"proxy_wallet": "0x1111111111111111111111111111111111111111",
					"timestamp": 1765700000,
					"condition_id": "0x015920a3494b5b64dc00288ffc598a7fa8000000000000000000000000000000",
					"type": "TRADE",
					"size": 400.5,
					"usdc_size": 208.26,
					"transaction_hash": "0xabc123",
					"price": 0.52,
					"token_id": "609787495421744004022769909749023025876284945735121575694184863414286811137",
					"side": "BUY",
					"outcome_index": 1,
					"title": "Team A vs. Team B",
					"slug": "team-a-vs-team-b",
					"event_slug": "esports-event-1",
					"outcome": "Team B",
					"name": "ExampleTrader"
				}
			],
			"pagination": {
				"limit": 50,
				"offset": 0,
				"has_more": true,
				"next_cursor": "cur-page-2"
			}
		}`))
	}))
	defer srv.Close()

	client := &Client{host: srv.URL, http: srv.Client(), pageLimit: 500}
	items, err := client.Activity(&ActivityRequest{
		User:  "0x1111111111111111111111111111111111111111",
		Type:  "TRADE",
		Limit: 50,
	})
	if err != nil {
		t.Fatalf("Activity() unexpected error: %v", err)
	}
	if len(requests) != 1 {
		t.Fatalf("expected exactly 1 HTTP request (first page only), got %d", len(requests))
	}
	wantQuery := "limit=50&type=TRADE&user=0x1111111111111111111111111111111111111111"
	if requests[0] != wantQuery {
		t.Fatalf("query = %q, want %q", requests[0], wantQuery)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 activity, got %d", len(items))
	}

	got := items[0]
	if got.ProxyWallet != "0x1111111111111111111111111111111111111111" ||
		got.Timestamp != 1765700000 ||
		got.ConditionID != "0x015920a3494b5b64dc00288ffc598a7fa8000000000000000000000000000000" ||
		got.Type != "TRADE" ||
		got.Size.String() != "400.5" ||
		got.UsdcSize.String() != "208.26" ||
		got.TransactionHash != "0xabc123" ||
		got.Price.String() != "0.52" ||
		got.TokenID != "609787495421744004022769909749023025876284945735121575694184863414286811137" ||
		got.Side != "BUY" ||
		got.OutcomeIndex != 1 ||
		got.Title != "Team A vs. Team B" ||
		got.Slug != "team-a-vs-team-b" ||
		got.EventSlug != "esports-event-1" ||
		got.Outcome != "Team B" ||
		got.Name != "ExampleTrader" {
		t.Fatalf("unexpected activity: %+v", got)
	}
}

func TestActivityOptionalParamsAndEmptyData(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		req       *ActivityRequest
		body      string
		wantQuery string
	}{
		{
			name: "omits_empty_type_and_zero_limit",
			req: &ActivityRequest{
				User: "0x2222222222222222222222222222222222222222",
			},
			body:      `{"data":[],"pagination":{"has_more":false,"next_cursor":null}}`,
			wantQuery: "user=0x2222222222222222222222222222222222222222",
		},
		{
			name: "null_data_with_limit",
			req: &ActivityRequest{
				User:  "0x2222222222222222222222222222222222222222",
				Limit: 25,
			},
			body:      `{"data":null,"pagination":{"has_more":false,"next_cursor":null}}`,
			wantQuery: "limit=25&user=0x2222222222222222222222222222222222222222",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var gotQuery string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotQuery = r.URL.RawQuery
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			client := &Client{host: srv.URL, http: srv.Client(), pageLimit: 500}
			items, err := client.Activity(tc.req)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotQuery != tc.wantQuery {
				t.Fatalf("query = %q, want %q", gotQuery, tc.wantQuery)
			}
			if len(items) != 0 {
				t.Fatalf("expected 0 items, got %d", len(items))
			}
		})
	}
}

func TestActivityValidationAndErrorCases(t *testing.T) {
	t.Parallel()

	t.Run("nil_request", func(t *testing.T) {
		t.Parallel()
		c, err := NewClient()
		if err != nil {
			t.Fatalf("NewClient() error: %v", err)
		}
		defer c.Close()
		if _, err := c.Activity(nil); err == nil {
			t.Fatal("expected error for nil request")
		}
	})

	t.Run("uninitialized_client", func(t *testing.T) {
		t.Parallel()
		var c *Client
		if _, err := c.Activity(&ActivityRequest{User: "0x1111111111111111111111111111111111111111"}); err == nil {
			t.Fatal("expected error for nil client")
		}
	})

	t.Run("invalid_address", func(t *testing.T) {
		t.Parallel()
		called := false
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		}))
		defer srv.Close()

		client := &Client{host: srv.URL, http: srv.Client(), pageLimit: 500}
		if _, err := client.Activity(&ActivityRequest{User: "not-an-address"}); err == nil {
			t.Fatal("expected error for invalid address")
		}
		if called {
			t.Fatal("invalid address should fail locally without HTTP request")
		}
	})

	t.Run("negative_limit", func(t *testing.T) {
		t.Parallel()
		called := false
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		}))
		defer srv.Close()

		client := &Client{host: srv.URL, http: srv.Client(), pageLimit: 500}
		if _, err := client.Activity(&ActivityRequest{
			User:  "0x1111111111111111111111111111111111111111",
			Limit: -5,
		}); err == nil {
			t.Fatal("expected error for negative limit")
		}
		if called {
			t.Fatal("negative limit should fail locally without HTTP request")
		}
	})

	t.Run("http_error", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limited","code":"rate_limit","trace_id":"tr-42"}`))
		}))
		defer srv.Close()

		client := &Client{host: srv.URL, http: srv.Client(), pageLimit: 500}
		_, err := client.Activity(&ActivityRequest{
			User:  "0x1111111111111111111111111111111111111111",
			Type:  "TRADE",
			Limit: 50,
		})
		if err == nil {
			t.Fatal("expected error for HTTP 429")
		}
		for _, want := range []string{"429", "rate_limit", "tr-42", "rate limited"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q missing %q", err.Error(), want)
			}
		}
	})

	t.Run("http_timeout", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(120 * time.Millisecond)
			_, _ = w.Write([]byte(`{"data":[]}`))
		}))
		defer srv.Close()

		client := &Client{host: srv.URL, http: &http.Client{Timeout: 20 * time.Millisecond}, pageLimit: 500}
		if _, err := client.Activity(&ActivityRequest{
			User:  "0x1111111111111111111111111111111111111111",
			Limit: 10,
		}); err == nil {
			t.Fatal("expected timeout error")
		}
	})
}
