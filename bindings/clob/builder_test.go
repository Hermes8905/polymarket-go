package clob

import (
	"math"
	"strings"
	"testing"
)

func baseBuilderTradeMap() map[string]any {
	return map[string]any{
		"id":              "trade-1",
		"tradeType":       "TAKER",
		"takerOrderHash":  "0x" + strings.Repeat("aa", 32),
		"builder":         "builder-code",
		"market":          "0x" + strings.Repeat("bb", 32),
		"assetId":         "1",
		"side":            "BUY",
		"size":            "1.5",
		"sizeUsdc":        "0.75",
		"price":           "0.5",
		"status":          "TRADE_STATUS_CONFIRMED",
		"outcome":         "Yes",
		"outcomeIndex":    0,
		"owner":           "owner-1",
		"maker":           "0x" + strings.Repeat("cc", 20),
		"transactionHash": "0x" + strings.Repeat("dd", 32),
		"bucketIndex":     7,
		"fee":             "0",
		"feeUsdc":         "0.01",
	}
}

func TestBuilderTrade(t *testing.T) {
	t.Run("normalizes_legacy_matchTime_epoch_seconds_strings", func(t *testing.T) {
		m := baseBuilderTradeMap()
		m["matchTime"] = "1777996829"
		m["createdAt"] = "2026-05-05T16:00:30.00756Z"
		m["updatedAt"] = "2026-05-05T16:00:40.877478Z"

		trade, err := ParseBuilderTrade(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseBuilderTrade error: %v", err)
		}
		if string(trade.ConditionId) != m["market"].(string) {
			t.Fatalf("ConditionId = %q", trade.ConditionId)
		}
		if trade.AssetId != "1" || trade.TokenId != trade.AssetId {
			t.Fatalf("AssetId/TokenId mismatch")
		}
		if trade.MatchedAt != "2026-05-05T16:00:29.000Z" {
			t.Fatalf("MatchedAt = %q", trade.MatchedAt)
		}
		if trade.CreatedAt == nil || *trade.CreatedAt != "2026-05-05T16:00:30.00756Z" {
			t.Fatalf("CreatedAt = %v", trade.CreatedAt)
		}
		if trade.UpdatedAt == nil || *trade.UpdatedAt != "2026-05-05T16:00:40.877478Z" {
			t.Fatalf("UpdatedAt = %v", trade.UpdatedAt)
		}
	})

	t.Run("accepts_matchTime_epoch_milliseconds", func(t *testing.T) {
		m := baseBuilderTradeMap()
		m["matchTime"] = "1777996829000"

		trade, err := ParseBuilderTrade(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseBuilderTrade error: %v", err)
		}
		if trade.MatchedAt != "2026-05-05T16:00:29.000Z" {
			t.Fatalf("MatchedAt = %q", trade.MatchedAt)
		}
	})

	t.Run("accepts_ISO_matchTime_strings", func(t *testing.T) {
		m := baseBuilderTradeMap()
		m["matchTime"] = "2026-05-05T16:00:29Z"

		trade, err := ParseBuilderTrade(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseBuilderTrade error: %v", err)
		}
		if trade.MatchedAt != "2026-05-05T16:00:29Z" {
			t.Fatalf("MatchedAt = %q", trade.MatchedAt)
		}
	})
}

func TestBuilderFeeRates(t *testing.T) {
	rates, err := ParseBuilderFeeRates([]byte(`{"builder_maker_fee_rate_bps":50,"builder_taker_fee_rate_bps":125}`))
	if err != nil {
		t.Fatalf("ParseBuilderFeeRates error: %v", err)
	}
	if math.Abs(rates.Maker-0.005) > 1e-12 || math.Abs(rates.Taker-0.0125) > 1e-12 {
		t.Fatalf("rates = %+v, want maker=0.005 taker=0.0125", rates)
	}
}
