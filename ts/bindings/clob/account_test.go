package clob

import (
	"encoding/json"
	"math/big"
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

func baseTradeMap() map[string]any {
	return map[string]any{
		"asset_id":      "1",
		"bucket_index":  7,
		"fee_rate_bps":  "0",
		"id":            "trade-1",
		"maker_address": "0x" + strings.Repeat("aa", 20),
		"maker_orders": []map[string]any{
			{
				"asset_id":       "1",
				"fee_rate_bps":   "0",
				"maker_address":  "0x" + strings.Repeat("bb", 20),
				"matched_amount": "1.5",
				"order_id":       "order-1",
				"outcome":        "Yes",
				"owner":          "owner-1",
				"price":          "0.5",
				"side":           "BUY",
			},
		},
		"market":           "0x" + strings.Repeat("cc", 32),
		"outcome":          "Yes",
		"owner":            "owner-1",
		"price":            "0.5",
		"side":             "BUY",
		"size":             "1.5",
		"status":           "CONFIRMED",
		"taker_order_id":   "order-2",
		"trader_side":      "TAKER",
		"transaction_hash": "0x" + strings.Repeat("dd", 32),
	}
}

func baseOpenOrderMap() map[string]any {
	return map[string]any{
		"asset_id":         "8501497",
		"associate_trades": []string{},
		"created_at":       1700000000,
		"expiration":       "0",
		"id":               "order-1",
		"maker_address":    "0x" + strings.Repeat("1", 40),
		"market":           "0x" + strings.Repeat("1", 64),
		"order_type":       "GTC",
		"original_size":    "100",
		"outcome":          "Yes",
		"owner":            "0x" + strings.Repeat("1", 40),
		"price":            "0.5",
		"side":             "BUY",
		"size_matched":     "0",
		"status":           "LIVE",
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	return b
}

func TestWalletOpenOrdersPage(t *testing.T) {
	order := func(extra map[string]any) map[string]any {
		m := map[string]any{
			"id":             "order-1",
			"asset_id":       "1",
			"market":         "0x" + strings.Repeat("cc", 32),
			"maker_address":  "0x" + strings.Repeat("aa", 20),
			"signer_address": "0x" + strings.Repeat("bb", 20),
			"side":           "BUY",
			"price":          "0.05",
			"original_size":  "10",
			"size_matched":   "5",
			"outcome":        "Yes",
			"order_type":     "GTC",
			"status":         "LIVE",
			"created_at":     1735689600,
			"expiration":     "0",
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	raw := mustMarshal(t, map[string]any{
		"data": []any{
			order(nil),
			order(map[string]any{"owner": ""}),
			order(map[string]any{"owner": "key"}),
		},
		"next_cursor": "",
	})

	page, err := ParseWalletOpenOrdersPage(raw)
	if err != nil {
		t.Fatalf("ParseWalletOpenOrdersPage error: %v", err)
	}
	if len(page.Data) != 3 {
		t.Fatalf("len(Data) = %d, want 3", len(page.Data))
	}
	if page.Data[0].Owner != nil {
		t.Fatalf("item[0].Owner = %v, want nil", *page.Data[0].Owner)
	}
	if page.Data[1].Owner != nil {
		t.Fatalf("item[1].Owner = %v, want nil", *page.Data[1].Owner)
	}
	if page.Data[2].Owner == nil || *page.Data[2].Owner != "key" {
		t.Fatalf("item[2].Owner = %v, want \"key\"", page.Data[2].Owner)
	}
}

func TestClobTrade(t *testing.T) {
	for _, status := range []string{"FAILED", "MATCHED_NOT_BROADCASTED"} {
		t.Run("accepts_"+status+"_without_transaction_hash", func(t *testing.T) {
			m := baseTradeMap()
			delete(m, "transaction_hash")
			m["status"] = status
			m["match_time"] = "1777996829"
			m["last_update"] = "1777996840"

			trade, err := ParseClobTrade(mustMarshal(t, m))
			if err != nil {
				t.Fatalf("ParseClobTrade error: %v", err)
			}
			if trade.TransactionHash != nil {
				t.Fatalf("TransactionHash = %v, want nil", *trade.TransactionHash)
			}
		})
	}

	t.Run("normalizes_empty_transaction_hash_to_nil", func(t *testing.T) {
		m := baseTradeMap()
		m["status"] = "FAILED"
		m["transaction_hash"] = ""
		m["match_time"] = "1777996829"
		m["last_update"] = "1777996840"

		trade, err := ParseClobTrade(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseClobTrade error: %v", err)
		}
		if trade.TransactionHash != nil {
			t.Fatalf("TransactionHash = %v, want nil", *trade.TransactionHash)
		}
	})

	for _, status := range []string{"CONFIRMED", "FAILED"} {
		t.Run("preserves_populated_tx_hash_on_"+status, func(t *testing.T) {
			m := baseTradeMap()
			m["status"] = status
			m["match_time"] = "1777996829"
			m["last_update"] = "1777996840"
			wantHash := m["transaction_hash"].(string)

			trade, err := ParseClobTrade(mustMarshal(t, m))
			if err != nil {
				t.Fatalf("ParseClobTrade error: %v", err)
			}
			if trade.TransactionHash == nil || *trade.TransactionHash != wantHash {
				t.Fatalf("TransactionHash = %v, want %q", trade.TransactionHash, wantHash)
			}
		})
	}

	t.Run("normalizes_legacy_epoch_seconds", func(t *testing.T) {
		m := baseTradeMap()
		m["match_time"] = "1777996829"
		m["last_update"] = "1777996840"

		trade, err := ParseClobTrade(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseClobTrade error: %v", err)
		}
		if trade.AssetId != "1" || trade.TokenId != trade.AssetId {
			t.Fatalf("assetId/tokenId mismatch: %q / %q", trade.AssetId, trade.TokenId)
		}
		if trade.MakerOrders[0].AssetId != "1" || trade.MakerOrders[0].TokenId != "1" {
			t.Fatalf("maker order assetId/tokenId mismatch")
		}
		if string(trade.ConditionId) != m["market"].(string) {
			t.Fatalf("conditionId mismatch: %q", trade.ConditionId)
		}
		if trade.Status != bindings.TradeStatusConfirmed {
			t.Fatalf("status = %q, want %q", trade.Status, bindings.TradeStatusConfirmed)
		}
		if trade.MatchedAt != "2026-05-05T16:00:29.000000Z" {
			t.Fatalf("matchedAt = %q, want 2026-05-05T16:00:29.000000Z", trade.MatchedAt)
		}
		if trade.UpdatedAt != "2026-05-05T16:00:40.000Z" {
			t.Fatalf("updatedAt = %q, want 2026-05-05T16:00:40.000Z", trade.UpdatedAt)
		}
	})

	t.Run("prefers_match_time_micro", func(t *testing.T) {
		m := baseTradeMap()
		m["match_time"] = "1777996829"
		m["match_time_micro"] = "1777996829000042"
		m["last_update"] = "1777996840"

		trade, err := ParseClobTrade(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseClobTrade error: %v", err)
		}
		if trade.MatchedAt != "2026-05-05T16:00:29.000042Z" {
			t.Fatalf("matchedAt = %q, want 2026-05-05T16:00:29.000042Z", trade.MatchedAt)
		}
		if trade.UpdatedAt != "2026-05-05T16:00:40.000Z" {
			t.Fatalf("updatedAt = %q, want 2026-05-05T16:00:40.000Z", trade.UpdatedAt)
		}
	})

	t.Run("normalizes_empty_maker_fee_rate_bps_to_nil", func(t *testing.T) {
		m := baseTradeMap()
		mo := m["maker_orders"].([]map[string]any)[0]
		moEmpty := map[string]any{}
		moPop := map[string]any{}
		for k, v := range mo {
			moEmpty[k] = v
			moPop[k] = v
		}
		moEmpty["fee_rate_bps"] = ""
		moPop["fee_rate_bps"] = "25"
		m["maker_orders"] = []map[string]any{moEmpty, moPop}
		m["match_time"] = "1777996829"
		m["last_update"] = "1777996840"

		trade, err := ParseClobTrade(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseClobTrade error: %v", err)
		}
		if trade.MakerOrders[0].FeeRateBps != nil {
			t.Fatalf("makerOrders[0].FeeRateBps = %v, want nil", *trade.MakerOrders[0].FeeRateBps)
		}
		if trade.MakerOrders[1].FeeRateBps == nil || *trade.MakerOrders[1].FeeRateBps != "25" {
			t.Fatalf("makerOrders[1].FeeRateBps = %v, want 25", trade.MakerOrders[1].FeeRateBps)
		}
	})
}

func TestOpenOrder(t *testing.T) {
	t.Run("accepts_orders_without_associate_trades", func(t *testing.T) {
		m := baseOpenOrderMap()
		delete(m, "associate_trades")

		order, err := ParseOpenOrder(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseOpenOrder error: %v", err)
		}
		if len(order.AssociateTrades) != 0 {
			t.Fatalf("AssociateTrades = %v, want []", order.AssociateTrades)
		}
		if order.SizeMatched != "0" {
			t.Fatalf("SizeMatched = %q, want 0", order.SizeMatched)
		}
	})

	t.Run("preserves_associated_trades", func(t *testing.T) {
		m := baseOpenOrderMap()
		m["associate_trades"] = []string{"trade-1"}

		order, err := ParseOpenOrder(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseOpenOrder error: %v", err)
		}
		if len(order.AssociateTrades) != 1 || order.AssociateTrades[0] != "trade-1" {
			t.Fatalf("AssociateTrades = %v", order.AssociateTrades)
		}
	})

	t.Run("normalizes_epoch_seconds", func(t *testing.T) {
		m := baseOpenOrderMap()
		m["expiration"] = "1735689600"

		order, err := ParseOpenOrder(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseOpenOrder error: %v", err)
		}
		if order.CreatedAt != "2023-11-14T22:13:20.000Z" {
			t.Fatalf("CreatedAt = %q", order.CreatedAt)
		}
		if order.AssetId != "8501497" || order.TokenId != order.AssetId {
			t.Fatalf("AssetId/TokenId mismatch")
		}
		if order.ExpiresAt == nil || *order.ExpiresAt != "2025-01-01T00:00:00.000Z" {
			t.Fatalf("ExpiresAt = %v", order.ExpiresAt)
		}
	})

	t.Run("omits_expiresAt_for_zero_expiration", func(t *testing.T) {
		order, err := ParseOpenOrder(mustMarshal(t, baseOpenOrderMap()))
		if err != nil {
			t.Fatalf("ParseOpenOrder error: %v", err)
		}
		if order.ExpiresAt != nil {
			t.Fatalf("ExpiresAt = %v, want nil", *order.ExpiresAt)
		}
	})

	t.Run("normalizes_epoch_milliseconds", func(t *testing.T) {
		m := baseOpenOrderMap()
		m["created_at"] = 1735689600000
		m["expiration"] = "1735689600000"

		order, err := ParseOpenOrder(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseOpenOrder error: %v", err)
		}
		if order.CreatedAt != "2025-01-01T00:00:00.000Z" {
			t.Fatalf("CreatedAt = %q", order.CreatedAt)
		}
		if order.ExpiresAt == nil || *order.ExpiresAt != "2025-01-01T00:00:00.000Z" {
			t.Fatalf("ExpiresAt = %v", order.ExpiresAt)
		}
	})

	t.Run("fetch_order_null_returns_nil", func(t *testing.T) {
		got, err := ParseFetchOrderResponse([]byte("null"))
		if err != nil || got != nil {
			t.Fatalf("ParseFetchOrderResponse(null) = (%v, %v), want (nil, nil)", got, err)
		}
	})
}

func TestTotalUserEarningsResponse(t *testing.T) {
	base := func(extra map[string]any) map[string]any {
		m := map[string]any{
			"asset_address": "0xUSDC",
			"asset_rate":    0.0001,
			"date":          1700000000000,
			"earnings":      12.5,
			"maker_address": "0xMAKER",
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	raw := mustMarshal(t, []any{
		base(map[string]any{"native_earnings": 10.25, "sponsored_earnings": 2.25}),
		base(nil),
		base(map[string]any{"native_earnings": 0, "sponsored_earnings": 0}),
	})

	res, err := ParseTotalUserEarningsResponse(raw)
	if err != nil {
		t.Fatalf("ParseTotalUserEarningsResponse error: %v", err)
	}
	if len(res) != 3 {
		t.Fatalf("len = %d, want 3", len(res))
	}
	if res[0].Earnings != "12.5" || *res[0].NativeEarnings != "10.25" || *res[0].SponsoredEarnings != "2.25" {
		t.Fatalf("sponsored entry mismatch: %+v", res[0])
	}
	if res[1].NativeEarnings != nil || res[1].SponsoredEarnings != nil {
		t.Fatalf("legacy entry should have nil native/sponsored earnings: %+v", res[1])
	}
	if *res[2].NativeEarnings != "0" || *res[2].SponsoredEarnings != "0" {
		t.Fatalf("zero entry should preserve 0: %+v", res[2])
	}
}

func TestAssetTypeAndBalanceAllowance(t *testing.T) {
	for _, at := range []AssetType{AssetTypeCollateral, AssetTypeConditional, AssetTypeConditionalV2} {
		if err := at.Validate(); err != nil {
			t.Fatalf("valid AssetType %q failed: %v", at, err)
		}
	}
	if AssetTypeConditionalV2 != "CONDITIONAL-V2" {
		t.Fatalf("AssetTypeConditionalV2 = %q", AssetTypeConditionalV2)
	}
	if _, err := ParseAssetType("CONDITIONAL_V3"); err == nil {
		t.Fatal("expected invalid AssetType to fail")
	}

	spender := "0x" + strings.Repeat("a", 40)
	maxU256 := "115792089237316195423570985008687907853269984665640564039457584007913129639935"
	raw := mustMarshal(t, map[string]any{
		"allowances": map[string]string{spender: maxU256},
		"balance":    "5000000",
	})
	ba, err := ParseBalanceAllowanceResponse(raw)
	if err != nil {
		t.Fatalf("ParseBalanceAllowanceResponse error: %v", err)
	}
	wantAmt, _ := new(big.Int).SetString(maxU256, 10)
	if ba.Balance != "5000000" || ba.Allowances[bindings.EvmAddress(spender)].Cmp(wantAmt) != 0 {
		t.Fatalf("BalanceAllowanceResponse mismatch: %+v", ba)
	}
}
