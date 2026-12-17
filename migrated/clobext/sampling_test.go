package clobext

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shopspring/decimal"
)

func TestAllSamplingMarketsPaginatesAndDecodesV1AndV2(t *testing.T) {
	t.Parallel()

	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sampling-markets" {
			http.NotFound(w, r)
			return
		}
		calls++
		cursor := r.URL.Query().Get("next_cursor")
		switch cursor {
		case "":
			_, _ = w.Write([]byte(`{
				"data": [{
					"condition_id": "0xeae757a623cf6a8e4d63ab5ebca6739519f87f3506accbfdd75ae514a72bf461",
					"market_slug": "slug-v1",
					"question": "V1 market?",
					"active": true,
					"closed": false,
					"archived": false,
					"accepting_orders": true,
					"enable_order_book": true,
					"neg_risk": false,
					"version": "v1",
					"minimum_tick_size": 0.001,
					"minimum_order_size": 5,
					"end_date_iso": "2028-11-08T00:00:00Z",
					"game_start_time": "2026-12-24T18:30:00Z",
					"tags": ["Politics", "Elections"],
					"rewards": {
						"rates": [
							{"asset_address": "0x2791", "rewards_daily_rate": 20},
							{"asset_address": "0xC011", "rewards_daily_rate": 5.5}
						],
						"min_size": 50,
						"max_spread": 4.5
					},
					"tokens": [
						{"token_id": "111", "outcome": "Yes", "price": 0.45},
						{"token_id": "222", "outcome": "No", "price": 0.55}
					]
				}],
				"next_cursor": "c2"
			}`))
		case "c2":
			_, _ = w.Write([]byte(`{
				"data": [{
					"condition_id": "0x0238a13baf855836f3ae76c777362583fa000c00000000000000000000000500",
					"market_slug": "slug-v2",
					"question": "V2 market?",
					"active": true,
					"closed": false,
					"archived": false,
					"accepting_orders": true,
					"enable_order_book": true,
					"neg_risk": true,
					"version": "v2",
					"minimum_tick_size": 0.01,
					"minimum_order_size": 5,
					"end_date_iso": null,
					"game_start_time": null,
					"rewards": {
						"rates": [{"asset_address": "0x2791", "rewards_daily_rate": 60}],
						"min_size": 20,
						"max_spread": 3.5
					},
					"tokens": [
						{"token_id": "333", "outcome": "Yes", "price": 0.5},
						{"token_id": "444", "outcome": "No", "price": 0.5}
					]
				}],
				"next_cursor": "LTE="
			}`))
		default:
			t.Errorf("unexpected cursor %q", cursor)
			http.Error(w, "bad cursor", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	c := NewClientWithConfig(Config{Host: srv.URL, HTTPClient: srv.Client()})
	markets, err := c.AllSamplingMarkets()
	if err != nil {
		t.Fatalf("AllSamplingMarkets: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	if len(markets) != 2 {
		t.Fatalf("len(markets) = %d, want 2", len(markets))
	}

	m0 := markets[0]
	if m0.Version != "v1" || m0.NegRisk || m0.MarketSlug != "slug-v1" {
		t.Errorf("m0 metadata mismatch: %+v", m0)
	}
	if m0.EndDateISO != "2028-11-08T00:00:00Z" || m0.GameStartTime != "2026-12-24T18:30:00Z" {
		t.Errorf("m0 timestamps = (end=%q, game=%q), want (2028-11-08T00:00:00Z, 2026-12-24T18:30:00Z)",
			m0.EndDateISO, m0.GameStartTime)
	}
	if !m0.MinimumTickSize.Equal(decimal.RequireFromString("0.001")) {
		t.Errorf("m0 tick = %s, want 0.001", m0.MinimumTickSize)
	}
	if !m0.Rewards.DailyRate().Equal(decimal.RequireFromString("25.5")) {
		t.Errorf("m0 daily rate = %s, want 25.5", m0.Rewards.DailyRate())
	}
	if !m0.Rewards.MinSize.Equal(decimal.NewFromInt(50)) || !m0.Rewards.MaxSpread.Equal(decimal.RequireFromString("4.5")) {
		t.Errorf("m0 rewards = %+v", m0.Rewards)
	}

	m1 := markets[1]
	if m1.Version != "v2" || !m1.NegRisk || len(m1.Tokens) != 2 {
		t.Errorf("m1 metadata mismatch: %+v", m1)
	}
	if m1.EndDateISO != "" || m1.GameStartTime != "" {
		t.Errorf("m1 null timestamps = (end=%q, game=%q), want empty strings", m1.EndDateISO, m1.GameStartTime)
	}
	if !m1.Rewards.DailyRate().Equal(decimal.NewFromInt(60)) {
		t.Errorf("m1 daily rate = %s, want 60", m1.Rewards.DailyRate())
	}
}

func TestAllSamplingMarketsRejectsRepeatedCursorAndHTTPError(t *testing.T) {
	t.Parallel()

	t.Run("nil_client", func(t *testing.T) {
		t.Parallel()
		var c *Client
		if _, err := c.AllSamplingMarkets(); err == nil {
			t.Fatal("expected error for nil client")
		}
	})

	t.Run("repeated_cursor", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"data":[],"next_cursor":"loop"}`))
		}))
		defer srv.Close()

		c := NewClientWithConfig(Config{Host: srv.URL, HTTPClient: srv.Client()})
		if _, err := c.AllSamplingMarkets(); err == nil {
			t.Fatal("expected error on repeated cursor")
		}
	})

	t.Run("http_500", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "boom", http.StatusInternalServerError)
		}))
		defer srv.Close()

		c := NewClientWithConfig(Config{Host: srv.URL, HTTPClient: srv.Client()})
		if _, err := c.AllSamplingMarkets(); err == nil {
			t.Fatal("expected error on HTTP 500")
		}
	})
}
