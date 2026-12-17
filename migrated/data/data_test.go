package data

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPositionsDecodesRealV2PayloadAndPaginatesByCursor(t *testing.T) {
	t.Parallel()

	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/positions" {
			t.Errorf("unexpected path %q", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Has("offset") {
			t.Errorf("v2 rejects offset parameter, got query %q", r.URL.RawQuery)
		}
		requests = append(requests, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Query().Get("cursor") {
		case "":
			_, _ = w.Write([]byte(`{
				"data": [
					{
						"proxy_wallet": "0xabcdef0123456789abcdef0123456789abcdef01",
						"token_id": "609787495421744004022769909749023025876284945735121575694184863414286811137",
						"condition_id": "0x015920a3494b5b64dc00288ffc598a7fa8000000000000000000000000000000",
						"current_size": 32254.36,
						"avg_price": 0.57,
						"entry_cost_usdc": 18384.9852,
						"entry_fees_usdc": 0.0,
						"total_cost_usdc": 18384.9852,
						"current_price": 0.595,
						"current_value": 19191.3442,
						"total_size": 32254.36,
						"realized_pnl": 0.0,
						"unrealized_pnl": 806.359,
						"total_pnl": 806.359,
						"percent_pnl": 4.3859,
						"percent_realized_pnl": 4.3859,
						"status": "OPEN",
						"redeemable": false,
						"mergeable": false,
						"negative_risk": false,
						"archived": false,
						"title": "Stoke City FC vs. West Bromwich Albion FC: O/U 2.5",
						"slug": "elc-sto-wba-2026-12-12-total-2pt5",
						"outcome": "Under",
						"outcome_index": 1,
						"end_date": "2026-12-12"
					}
				],
				"pagination": {
					"limit": 2,
					"offset": 0,
					"has_more": true,
					"next_cursor": "cur-page-2"
				}
			}`))
		case "cur-page-2":
			// Short / empty intermediate page with has_more=true must keep walking.
			_, _ = w.Write([]byte(`{
				"data": [],
				"pagination": {
					"limit": 2,
					"offset": 1,
					"has_more": true,
					"next_cursor": "cur-page-3"
				}
			}`))
		case "cur-page-3":
			_, _ = w.Write([]byte(`{
				"data": [
					{
						"proxy_wallet": "0xabcdef0123456789abcdef0123456789abcdef02",
						"token_id": "106777711314668536375213333774224943218460456889313536158654065973760832135255",
						"condition_id": "0x69aeb202063d522a2138eea4af2b246ded0b5f0a369e3533844d3c3a91126b7a",
						"current_size": 2552736.1733,
						"avg_price": 0.079,
						"current_price": 0.0,
						"current_value": 0.0,
						"unrealized_pnl": -201868.9335,
						"status": "REDEEMABLE",
						"redeemable": true,
						"negative_risk": true,
						"title": "Will AEK win on 2026-11-04?",
						"outcome": "Yes",
						"outcome_index": 0,
						"end_date": "2026-11-04"
					}
				],
				"pagination": {
					"limit": 2,
					"offset": 1,
					"has_more": false,
					"next_cursor": null
				}
			}`))
		default:
			t.Fatalf("unexpected cursor %q", r.URL.Query().Get("cursor"))
		}
	}))
	defer srv.Close()

	client := &Client{host: srv.URL, http: srv.Client(), pageLimit: 2}
	zero := "0"
	positions, err := client.Positions(&PositionsRequest{
		User:          "0xABCDEF0123456789ABCDEF0123456789ABCDEF01",
		SizeThreshold: &zero,
	})
	if err != nil {
		t.Fatalf("Positions() unexpected error: %v", err)
	}
	if len(positions) != 2 {
		t.Fatalf("expected 2 positions across 3 pages, got %d", len(positions))
	}

	p0 := positions[0]
	if p0.TokenID != "609787495421744004022769909749023025876284945735121575694184863414286811137" ||
		p0.ConditionID != "0x015920a3494b5b64dc00288ffc598a7fa8000000000000000000000000000000" ||
		p0.Size != "32254.36" ||
		p0.AvgPrice != "0.57" ||
		p0.CurrentValue != "19191.3442" ||
		p0.CashPnl != "806.359" ||
		p0.CurPrice != "0.595" ||
		p0.Redeemable ||
		p0.Title != "Stoke City FC vs. West Bromwich Albion FC: O/U 2.5" ||
		p0.Outcome != "Under" ||
		p0.OutcomeIndex != 1 ||
		p0.EndDate != "2026-12-12" ||
		p0.NegativeRisk {
		t.Fatalf("unexpected first position: %+v", p0)
	}

	p1 := positions[1]
	if p1.TokenID != "106777711314668536375213333774224943218460456889313536158654065973760832135255" ||
		p1.ConditionID != "0x69aeb202063d522a2138eea4af2b246ded0b5f0a369e3533844d3c3a91126b7a" ||
		p1.Size != "2552736.1733" ||
		p1.AvgPrice != "0.079" ||
		p1.CurrentValue != "0.0" ||
		p1.CashPnl != "-201868.9335" ||
		p1.CurPrice != "0.0" ||
		!p1.Redeemable ||
		p1.Title != "Will AEK win on 2026-11-04?" ||
		p1.Outcome != "Yes" ||
		p1.OutcomeIndex != 0 ||
		p1.EndDate != "2026-11-04" ||
		!p1.NegativeRisk {
		t.Fatalf("unexpected second position: %+v", p1)
	}

	if len(requests) != 3 {
		t.Fatalf("expected 3 HTTP requests, got %d", len(requests))
	}
	wantQueries := []string{
		"filter_amount=0&filter_type=TOKENS&limit=2&user=0xabcdef0123456789abcdef0123456789abcdef01",
		"cursor=cur-page-2&filter_amount=0&filter_type=TOKENS&user=0xabcdef0123456789abcdef0123456789abcdef01",
		"cursor=cur-page-3&filter_amount=0&filter_type=TOKENS&user=0xabcdef0123456789abcdef0123456789abcdef01",
	}
	for i, want := range wantQueries {
		if requests[i] != want {
			t.Errorf("request[%d] query = %q, want %q", i, requests[i], want)
		}
	}
}

func TestPositionsEmptyAndNullData(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		body string
	}{
		{
			name: "empty_array",
			body: `{"data":[],"pagination":{"limit":500,"offset":0,"has_more":false,"next_cursor":null}}`,
		},
		{
			name: "null_data",
			body: `{"data":null,"pagination":{"limit":500,"offset":0,"has_more":false,"next_cursor":null}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			client := &Client{host: srv.URL, http: srv.Client(), pageLimit: 500}
			positions, err := client.Positions(&PositionsRequest{
				User: "0x3333333333333333333333333333333333333333",
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(positions) != 0 {
				t.Fatalf("expected 0 positions, got %d", len(positions))
			}
		})
	}
}

func TestPositionsAddressCasingAndValidation(t *testing.T) {
	t.Parallel()

	var gotUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser = r.URL.Query().Get("user")
		_, _ = w.Write([]byte(`{"data":[],"pagination":{"limit":500,"offset":0,"has_more":false,"next_cursor":null}}`))
	}))
	defer srv.Close()

	client := &Client{host: srv.URL, http: srv.Client(), pageLimit: 500}

	validAddresses := []string{
		"0xabcdef0123456789abcdef0123456789abcdef01",     // all lowercase
		"0xABCDEF0123456789AbCdEf0123456789ABCDEF01",     // arbitrary non-EIP55 mixed case
		"0XABCDEF0123456789ABCDEF0123456789ABCDEF01",     // uppercase prefix + uppercase hex
		"  0xAbCdEf0123456789aBcDeF0123456789AbCdEf01  ", // trimmed mixed case
	}
	for _, addr := range validAddresses {
		gotUser = ""
		if _, err := client.Positions(&PositionsRequest{User: addr}); err != nil {
			t.Fatalf("address %q should succeed, got error: %v", addr, err)
		}
		if gotUser != "0xabcdef0123456789abcdef0123456789abcdef01" {
			t.Fatalf("address %q sent as %q", addr, gotUser)
		}
	}

	invalidAddresses := []string{
		"",
		"abcdef0123456789abcdef0123456789abcdef01", // missing 0x
		"0xabcdef01", // too short
		"0xabcdef0123456789abcdef0123456789abcdef0100", // too long
		"0xabcdef0123456789abcdef0123456789abcdef0g",   // non-hex
	}
	for _, addr := range invalidAddresses {
		gotUser = ""
		if _, err := client.Positions(&PositionsRequest{User: addr}); err == nil {
			t.Fatalf("invalid address %q unexpectedly succeeded", addr)
		}
		if gotUser != "" {
			t.Fatalf("invalid address %q should fail locally without HTTP request", addr)
		}
	}
}

func TestPositionsErrorCases(t *testing.T) {
	t.Parallel()

	t.Run("nil_request", func(t *testing.T) {
		t.Parallel()
		c, err := NewClient()
		if err != nil {
			t.Fatalf("NewClient() error: %v", err)
		}
		defer c.Close()
		if _, err := c.Positions(nil); err == nil {
			t.Fatal("expected error for nil request")
		}
	})

	t.Run("negative_size_threshold", func(t *testing.T) {
		t.Parallel()
		c, err := NewClient()
		if err != nil {
			t.Fatalf("NewClient() error: %v", err)
		}
		defer c.Close()
		neg := "-1"
		if _, err := c.Positions(&PositionsRequest{
			User:          "0x3333333333333333333333333333333333333333",
			SizeThreshold: &neg,
		}); err == nil {
			t.Fatal("expected error for negative sizeThreshold")
		}
	})

	t.Run("v2_http_400_error_response", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"bad cursor","code":"invalid_request","retryable":false,"trace_id":"abc123"}`))
		}))
		defer srv.Close()

		client := &Client{host: srv.URL, http: srv.Client(), pageLimit: 500}
		_, err := client.Positions(&PositionsRequest{User: "0x3333333333333333333333333333333333333333"})
		if err == nil {
			t.Fatal("expected error for HTTP 400")
		}
		for _, want := range []string{"400", "invalid_request", "abc123", "bad cursor"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q missing %q", err.Error(), want)
			}
		}
	})

	t.Run("has_more_without_cursor", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"data":[],"pagination":{"limit":500,"offset":0,"has_more":true,"next_cursor":null}}`))
		}))
		defer srv.Close()

		client := &Client{host: srv.URL, http: srv.Client(), pageLimit: 500}
		if _, err := client.Positions(&PositionsRequest{User: "0x3333333333333333333333333333333333333333"}); err == nil {
			t.Fatal("expected error when has_more=true without next_cursor")
		}
	})

	t.Run("repeated_cursor", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"data":[],"pagination":{"limit":500,"offset":0,"has_more":true,"next_cursor":"same-cursor"}}`))
		}))
		defer srv.Close()

		client := &Client{host: srv.URL, http: srv.Client(), pageLimit: 500}
		if _, err := client.Positions(&PositionsRequest{User: "0x3333333333333333333333333333333333333333"}); err == nil {
			t.Fatal("expected error when server repeats next_cursor")
		}
	})

	t.Run("http_timeout", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(150 * time.Millisecond)
			_, _ = w.Write([]byte(`{"data":[],"pagination":{"has_more":false,"next_cursor":null}}`))
		}))
		defer srv.Close()

		client := &Client{host: srv.URL, http: &http.Client{Timeout: 20 * time.Millisecond}, pageLimit: 500}
		if _, err := client.Positions(&PositionsRequest{User: "0x3333333333333333333333333333333333333333"}); err == nil {
			t.Fatal("expected timeout error")
		}
	})
}
