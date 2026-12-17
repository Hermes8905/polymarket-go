package subscriptions

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/bindings"
)

var testConditionID = "0x" + strings.Repeat("ab", 32)

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return b
}

func TestParseUserEvent_OrderCancellationsAndStatuses(t *testing.T) {
	t.Parallel()

	orderWithStatus := func(status string) []byte {
		return mustJSON(t, map[string]any{
			"asset_id":      "1",
			"event_type":    "order",
			"id":            "0x01",
			"market":        testConditionID,
			"original_size": "5",
			"owner":         "owner-1",
			"price":         "0.5",
			"side":          "buy", // verifies case-insensitive side normalization
			"size_matched":  "0",
			"status":        status,
			"timestamp":     "1710000000000",
			"type":          "CANCELLATION",
			"created_at":    "1710000000",
			"expiration":    "0",
			"order_type":    "GTC",
		})
	}

	for _, status := range []string{
		"LIVE",
		"MATCHED",
		"DELAYED",
		"UNMATCHED",
		"CANCELED",
		"INVALID",
		"CANCELED_MARKET_RESOLVED",
		"CANCELED_order couldn't be fully filled. FOK orders are fully filled or killed.",
	} {
		t.Run("accept_"+status, func(t *testing.T) {
			t.Parallel()
			ev, err := ParseUserEvent(orderWithStatus(status))
			if err != nil {
				t.Fatalf("ParseUserEvent(%q) unexpected error: %v", status, err)
			}
			order, ok := ev.(UserOrderEvent)
			if !ok {
				t.Fatalf("expected UserOrderEvent, got %T", ev)
			}
			if order.Topic != TopicUser || order.Type != UserEventTypeOrder {
				t.Fatalf("envelope = (%q,%q), want (%q,%q)", order.Topic, order.Type, TopicUser, UserEventTypeOrder)
			}
			if order.Payload.Status == nil || string(*order.Payload.Status) != status {
				t.Fatalf("status = %v, want %q", order.Payload.Status, status)
			}
			if order.Payload.Side != bindings.OrderSideBuy {
				t.Fatalf("side = %q, want BUY", order.Payload.Side)
			}
			if order.Payload.AssetId != "1" || order.Payload.TokenId != "1" {
				t.Fatalf("assetId/tokenId = %q/%q, want 1/1", order.Payload.AssetId, order.Payload.TokenId)
			}
			if string(order.Payload.ConditionId) != testConditionID || string(order.Payload.Market) != testConditionID {
				t.Fatalf("conditionId/market mismatch: %q / %q", order.Payload.ConditionId, order.Payload.Market)
			}
			if order.Payload.CreatedAt == nil || string(*order.Payload.CreatedAt) != "2024-03-09T16:00:00.000Z" {
				t.Fatalf("createdAt = %v, want 2024-03-09T16:00:00.000Z", order.Payload.CreatedAt)
			}
			if order.Payload.ExpiresAt != nil {
				t.Fatalf("expiration=0 must decode to nil, got %q", *order.Payload.ExpiresAt)
			}
			if order.Payload.OrderType == nil || *order.Payload.OrderType != bindings.OrderTypeGTC {
				t.Fatalf("orderType = %v, want GTC", order.Payload.OrderType)
			}
		})
	}

	t.Run("reject_unknown_status", func(t *testing.T) {
		t.Parallel()
		if _, err := ParseUserEvent(orderWithStatus("NOT_A_STATUS")); err == nil {
			t.Fatal("expected error for unknown order status")
		}
	})

	t.Run("non_zero_expiration_formats_iso", func(t *testing.T) {
		t.Parallel()
		raw := mustJSON(t, map[string]any{
			"asset_id":      "1",
			"event_type":    "order",
			"id":            "0x02",
			"market":        testConditionID,
			"original_size": "5",
			"owner":         "owner-1",
			"price":         "0.5",
			"side":          "SELL",
			"size_matched":  "1",
			"timestamp":     "1710000000000",
			"type":          "UPDATE",
			"expiration":    "1710000060",
		})
		ev, err := ParseUserOrderEvent(raw)
		if err != nil {
			t.Fatalf("ParseUserOrderEvent: %v", err)
		}
		if ev.Payload.ExpiresAt == nil || string(*ev.Payload.ExpiresAt) != "2024-03-09T16:01:00.000Z" {
			t.Fatalf("expiresAt = %v, want 2024-03-09T16:01:00.000Z", ev.Payload.ExpiresAt)
		}
	})

	t.Run("reject_missing_required_fields", func(t *testing.T) {
		t.Parallel()
		raw := mustJSON(t, map[string]any{
			"event_type": "order",
			"id":         "0x03",
			"market":     testConditionID,
		})
		if _, err := ParseUserEvent(raw); err == nil {
			t.Fatal("expected error for missing required order fields")
		}
	})
}

func TestParseUserEvent_TradesAndTimestamps(t *testing.T) {
	t.Parallel()

	t.Run("short_trade_status_normalized", func(t *testing.T) {
		t.Parallel()
		raw := mustJSON(t, map[string]any{
			"asset_id":       "1",
			"event_type":     "trade",
			"fee_rate_bps":   "0",
			"id":             "trade-1",
			"last_update":    "1710000000",
			"maker_address":  "0x0000000000000000000000000000000000000001",
			"market":         testConditionID,
			"match_time":     "1710000000",
			"owner":          "owner-1",
			"price":          "0.5",
			"side":           "BUY",
			"size":           "1",
			"status":         "CONFIRMED",
			"taker_order_id": "order-1",
			"timestamp":      "1710000000000",
			"trade_owner":    "owner-1",
			"trader_side":    "MAKER",
			"type":           "TRADE",
		})
		ev, err := ParseUserEvent(raw)
		if err != nil {
			t.Fatalf("ParseUserEvent: %v", err)
		}
		tr, ok := ev.(UserTradeEvent)
		if !ok {
			t.Fatalf("expected UserTradeEvent, got %T", ev)
		}
		if tr.Topic != TopicUser || tr.Type != UserEventTypeTrade {
			t.Fatalf("envelope = (%q,%q), want (user,trade)", tr.Topic, tr.Type)
		}
		if tr.Payload.Status != TradeStatusConfirmed {
			t.Fatalf("status = %q, want %q", tr.Payload.Status, TradeStatusConfirmed)
		}
		if tr.Payload.TraderSide == nil || *tr.Payload.TraderSide != TraderSideMaker {
			t.Fatalf("traderSide = %v, want MAKER", tr.Payload.TraderSide)
		}
		if tr.Payload.AssetId != "1" || tr.Payload.TokenId != "1" {
			t.Fatalf("assetId/tokenId = %q/%q", tr.Payload.AssetId, tr.Payload.TokenId)
		}
		if string(tr.Payload.ConditionId) != testConditionID {
			t.Fatalf("conditionId = %q, want %q", tr.Payload.ConditionId, testConditionID)
		}
	})

	t.Run("prefers_match_time_micro", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			wireStatus string
			want       TradeStatus
		}{
			{"MATCHED", TradeStatusMatched},
			{"CONFIRMED", TradeStatusConfirmed},
			{"TRADE_STATUS_MATCHED", TradeStatusMatched},
		} {
			raw := mustJSON(t, map[string]any{
				"asset_id":         "1",
				"event_type":       "trade",
				"fee_rate_bps":     "0",
				"id":               "trade-micro",
				"last_update":      "1710000001",
				"market":           testConditionID,
				"match_time":       "1710000000",
				"match_time_micro": "1710000000123456",
				"owner":            "owner-1",
				"price":            "0.5",
				"side":             "BUY",
				"size":             "1",
				"status":           tc.wireStatus,
				"taker_order_id":   "order-micro",
				"timestamp":        "1710000000000",
				"type":             "TRADE",
			})
			ev, err := ParseUserTradeEvent(raw)
			if err != nil {
				t.Fatalf("wireStatus=%s: %v", tc.wireStatus, err)
			}
			if ev.Payload.Status != tc.want {
				t.Fatalf("status = %q, want %q", ev.Payload.Status, tc.want)
			}
			if ev.Payload.MatchedAt == nil || string(*ev.Payload.MatchedAt) != "2024-03-09T16:00:00.123456Z" {
				t.Fatalf("matchedAt = %v, want 2024-03-09T16:00:00.123456Z", ev.Payload.MatchedAt)
			}
			if ev.Payload.UpdatedAt == nil || string(*ev.Payload.UpdatedAt) != "2024-03-09T16:00:01.000Z" {
				t.Fatalf("updatedAt = %v, want 2024-03-09T16:00:01.000Z", ev.Payload.UpdatedAt)
			}
		}
	})

	t.Run("zero_pads_matchtime_fallback_to_six_digits", func(t *testing.T) {
		t.Parallel()
		raw := mustJSON(t, map[string]any{
			"asset_id":       "1",
			"event_type":     "trade",
			"id":             "trade-seconds",
			"market":         testConditionID,
			"matchtime":      "1710000000",
			"owner":          "owner-1",
			"price":          "0.5",
			"side":           "BUY",
			"size":           "1",
			"status":         "MATCHED",
			"taker_order_id": "order-seconds",
			"timestamp":      "1710000000000",
			"type":           "TRADE",
		})
		ev, err := ParseUserTradeEvent(raw)
		if err != nil {
			t.Fatalf("ParseUserTradeEvent: %v", err)
		}
		if ev.Payload.MatchedAt == nil || string(*ev.Payload.MatchedAt) != "2024-03-09T16:00:00.000000Z" {
			t.Fatalf("matchedAt = %v, want 2024-03-09T16:00:00.000000Z", ev.Payload.MatchedAt)
		}
	})

	t.Run("empty_fee_rate_bps_normalizes_to_nil_on_trade_and_maker_orders", func(t *testing.T) {
		t.Parallel()
		raw := mustJSON(t, map[string]any{
			"asset_id":      "1",
			"event_type":    "trade",
			"fee_rate_bps":  "",
			"id":            "trade-3",
			"last_update":   "1710000000",
			"maker_address": "0x0000000000000000000000000000000000000001",
			"maker_orders": []map[string]any{
				{
					"asset_id":       "1",
					"fee_rate_bps":   "",
					"matched_amount": "10",
					"order_id":       "order-4",
					"owner":          "owner-2",
					"price":          "0.5",
					"side":           "sell",
					"outcome_index":  1,
				},
			},
			"market":         testConditionID,
			"match_time":     "1710000000",
			"owner":          "owner-1",
			"price":          "0.5",
			"side":           "BUY",
			"size":           "1",
			"status":         "CONFIRMED",
			"taker_order_id": "order-3",
			"timestamp":      "1710000000002",
			"trade_owner":    "owner-1",
			"type":           "TRADE",
		})
		ev, err := ParseUserTradeEvent(raw)
		if err != nil {
			t.Fatalf("ParseUserTradeEvent: %v", err)
		}
		if ev.Payload.FeeRateBps != nil {
			t.Fatalf("trade feeRateBps = %q, want nil", *ev.Payload.FeeRateBps)
		}
		if len(ev.Payload.MakerOrders) != 1 {
			t.Fatalf("makerOrders len = %d, want 1", len(ev.Payload.MakerOrders))
		}
		mo := ev.Payload.MakerOrders[0]
		if mo.OrderId != "order-4" || mo.FeeRateBps != nil || mo.Side != bindings.OrderSideSell || mo.OutcomeIndex == nil || *mo.OutcomeIndex != 1 {
			t.Fatalf("unexpected makerOrder: %+v", mo)
		}
	})

	t.Run("rejects_unknown_trade_status_and_event_type", func(t *testing.T) {
		t.Parallel()
		raw := mustJSON(t, map[string]any{
			"asset_id":       "1",
			"event_type":     "trade",
			"id":             "trade-bad",
			"market":         testConditionID,
			"owner":          "owner-1",
			"price":          "0.5",
			"side":           "BUY",
			"size":           "1",
			"status":         "TRADE_STATUS_FUTURE_STATUS",
			"taker_order_id": "order-1",
			"timestamp":      "1710000000000",
			"type":           "TRADE",
		})
		if _, err := ParseUserEvent(raw); err == nil {
			t.Fatal("expected error for unrecognized trade status")
		}
		if _, err := ParseUserEvent([]byte(`{"event_type":"future_event"}`)); err == nil {
			t.Fatal("expected error for unknown user event_type")
		}
	})
}

func TestParseMarketEvent_AllTypesAndTolerantFields(t *testing.T) {
	t.Parallel()

	t.Run("new_market_game_start_time_variants", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			raw  string
			want *string
		}{
			{"space_separated", "2026-10-17 23:30:00+00", strPtr("2026-10-17T23:30:00.000Z")},
			{"iso_unchanged", "2024-01-15T19:00:00Z", strPtr("2024-01-15T19:00:00Z")},
			{"empty_to_nil", "", nil},
		}
		for _, tc := range cases {
			raw := mustJSON(t, map[string]any{
				"event_type":      "new_market",
				"id":              "5290391",
				"market":          testConditionID,
				"assets_ids":      []string{"1", "2"},
				"outcomes":        []string{"Over", "Under"},
				"timestamp":       "1791133357388",
				"game_start_time": tc.raw,
			})
			ev, err := ParseCustomMarketEvent(raw)
			if err != nil {
				t.Fatalf("%s: ParseCustomMarketEvent: %v", tc.name, err)
			}
			nm, ok := ev.(NewMarketEvent)
			if !ok {
				t.Fatalf("%s: expected NewMarketEvent, got %T", tc.name, ev)
			}
			if tc.want == nil {
				if nm.Payload.GameStartTime != nil {
					t.Fatalf("%s: gameStartTime = %q, want nil", tc.name, *nm.Payload.GameStartTime)
				}
			} else if nm.Payload.GameStartTime == nil || string(*nm.Payload.GameStartTime) != *tc.want {
				t.Fatalf("%s: gameStartTime = %v, want %q", tc.name, nm.Payload.GameStartTime, *tc.want)
			}
		}
	})

	t.Run("price_change_empty_best_bid_ask_and_sequence", func(t *testing.T) {
		t.Parallel()
		hash := strings.Repeat("b", 40)
		raw := mustJSON(t, map[string]any{
			"event_type": "price_change",
			"market":     testConditionID,
			"price_changes": []map[string]any{
				{
					"asset_id": "1",
					"best_ask": "",
					"best_bid": "",
					"hash":     hash,
					"price":    "0.5",
					"side":     "BUY",
					"size":     "10",
					"epoch":    "epoch-1",
					"seq":      5,
				},
				{
					"asset_id": "2",
					"hash":     nil,
					"price":    "0.5",
					"side":     "SELL",
					"size":     "10",
					"epoch":    "epoch-1",
					"seq":      "8",
				},
			},
			"timestamp": "1710000000000",
		})
		ev, err := ParseStandardMarketEvent(raw)
		if err != nil {
			t.Fatalf("ParseStandardMarketEvent: %v", err)
		}
		pc, ok := ev.(MarketPriceChangeEvent)
		if !ok {
			t.Fatalf("expected MarketPriceChangeEvent, got %T", ev)
		}
		if len(pc.Payload.PriceChanges) != 2 {
			t.Fatalf("len = %d, want 2", len(pc.Payload.PriceChanges))
		}
		c0 := pc.Payload.PriceChanges[0]
		if c0.BestBid != nil || c0.BestAsk != nil || c0.Hash == nil || string(*c0.Hash) != hash {
			t.Fatalf("unexpected c0: %+v", c0)
		}
		if c0.Sequence == nil || c0.Sequence.Epoch != "epoch-1" || c0.Sequence.Value != 5 {
			t.Fatalf("unexpected c0.Sequence: %+v", c0.Sequence)
		}
		c1 := pc.Payload.PriceChanges[1]
		if c1.Hash != nil || c1.Sequence == nil || c1.Sequence.Value != 8 {
			t.Fatalf("unexpected c1: %+v", c1)
		}
	})

	t.Run("book_sequence_and_hash_tolerance", func(t *testing.T) {
		t.Parallel()
		epoch := "369c632d-0c9e-45a4-b01c-75126912b0cd"
		validBook := mustJSON(t, map[string]any{
			"asks":       []map[string]string{{"price": "0.52", "size": "10"}},
			"bids":       []map[string]string{{"price": "0.48", "size": "20"}},
			"asset_id":   "1",
			"event_type": "book",
			"seq":        4,
			"market":     testConditionID,
			"epoch":      epoch,
			"sequence":   8484659824, // ignored top-level frame counter
			"hash":       strings.Repeat("c", 40),
			"timestamp":  "1796200210185",
		})
		ev, err := ParseMarketBookEvent(validBook)
		if err != nil {
			t.Fatalf("ParseMarketBookEvent: %v", err)
		}
		if ev.Payload.Sequence == nil || ev.Payload.Sequence.Epoch != epoch || ev.Payload.Sequence.Value != 4 {
			t.Fatalf("sequence = %+v, want (%s, 4)", ev.Payload.Sequence, epoch)
		}
		if ev.Payload.Hash == nil || string(*ev.Payload.Hash) != strings.Repeat("c", 40) {
			t.Fatalf("hash = %v", ev.Payload.Hash)
		}

		badCases := []struct {
			name   string
			fields map[string]any
		}{
			{"empty_seq", map[string]any{"epoch": "epoch-1", "seq": ""}},
			{"negative_seq", map[string]any{"epoch": "epoch-1", "seq": -1}},
			{"fractional_seq", map[string]any{"epoch": "epoch-1", "seq": 1.5}},
			{"unsafe_seq", map[string]any{"epoch": "epoch-1", "seq": "18446744073709551615"}},
			{"numeric_epoch", map[string]any{"epoch": 1, "seq": 1}},
			{"empty_epoch", map[string]any{"epoch": "", "seq": "0"}},
			{"bad_hash", map[string]any{"hash": "hash-1"}},
		}
		for _, tc := range badCases {
			payload := map[string]any{
				"asks":       []any{},
				"bids":       []any{},
				"asset_id":   "1",
				"event_type": "book",
				"market":     testConditionID,
			}
			for k, v := range tc.fields {
				payload[k] = v
			}
			book, err := ParseMarketBookEvent(mustJSON(t, payload))
			if err != nil {
				t.Fatalf("%s: expected tolerant parse, got error: %v", tc.name, err)
			}
			if book.Payload.Sequence != nil || book.Payload.Hash != nil {
				t.Fatalf("%s: expected nil sequence and hash, got seq=%+v hash=%v", tc.name, book.Payload.Sequence, book.Payload.Hash)
			}
		}
	})

	t.Run("last_trade_price_tick_size_best_bid_ask_market_resolved", func(t *testing.T) {
		t.Parallel()
		ltpRaw := mustJSON(t, map[string]any{
			"event_type":       "last_trade_price",
			"market":           testConditionID,
			"asset_id":         "1",
			"price":            "0.55",
			"size":             "12",
			"fee_rate_bps":     "",
			"side":             "SELL",
			"timestamp":        "1710000000000",
			"transaction_hash": "0xtx1",
		})
		ev1, err := ParseMarketEvent(ltpRaw)
		if err != nil {
			t.Fatalf("last_trade_price: %v", err)
		}
		ltp := ev1.(MarketLastTradePriceEvent)
		if ltp.Payload.Price != "0.55" || ltp.Payload.FeeRateBps != nil {
			t.Fatalf("unexpected ltp: %+v", ltp)
		}

		tickRaw := mustJSON(t, map[string]any{
			"event_type":    "tick_size_change",
			"market":        testConditionID,
			"asset_id":      "1",
			"old_tick_size": "0.01",
			"new_tick_size": "0.001",
		})
		ev2, err := ParseMarketEvent(tickRaw)
		if err != nil {
			t.Fatalf("tick_size_change: %v", err)
		}
		tick := ev2.(MarketTickSizeChangeEvent)
		if tick.Payload.NewTickSize != "0.001" || tick.Payload.OldTickSize == nil || *tick.Payload.OldTickSize != "0.01" {
			t.Fatalf("unexpected tick: %+v", tick)
		}

		bbaRaw := mustJSON(t, map[string]any{
			"asset_id":   "1",
			"best_ask":   "0.51",
			"best_bid":   "0.49",
			"event_type": "best_bid_ask",
			"market":     testConditionID,
			"spread":     "",
			"timestamp":  "1710000000000",
		})
		ev3, err := ParseCustomMarketEvent(bbaRaw)
		if err != nil {
			t.Fatalf("best_bid_ask: %v", err)
		}
		bba := ev3.(MarketBestBidAskEvent)
		if bba.Payload.BestBid == nil || *bba.Payload.BestBid != "0.49" ||
			bba.Payload.BestAsk == nil || *bba.Payload.BestAsk != "0.51" ||
			bba.Payload.Spread != nil {
			t.Fatalf("unexpected bba: %+v", bba)
		}

		resRaw := mustJSON(t, map[string]any{
			"event_type":       "market_resolved",
			"id":               "m-1",
			"market":           testConditionID,
			"assets_ids":       []string{"1", "2"},
			"winning_asset_id": "1",
			"winning_outcome":  "Yes",
			"event_message":    map[string]any{"id": "ev-1", "title": "Title"},
		})
		ev4, err := ParseCustomMarketEvent(resRaw)
		if err != nil {
			t.Fatalf("market_resolved: %v", err)
		}
		mr := ev4.(MarketResolvedEvent)
		if mr.Payload.WinningAssetId == nil || *mr.Payload.WinningAssetId != "1" || mr.Payload.EventMessage == nil || mr.Payload.EventMessage.Id != "ev-1" {
			t.Fatalf("unexpected market_resolved: %+v", mr)
		}
	})

	t.Run("reject_unknown_market_event_and_mismatched_subset", func(t *testing.T) {
		t.Parallel()
		if _, err := ParseMarketEvent([]byte(`{"event_type":"future_event"}`)); err == nil {
			t.Fatal("expected error for unknown market event_type")
		}
		bbaRaw := mustJSON(t, map[string]any{
			"event_type": "best_bid_ask",
			"market":     testConditionID,
			"asset_id":   "1",
		})
		if _, err := ParseStandardMarketEvent(bbaRaw); err == nil {
			t.Fatal("expected error parsing custom event with ParseStandardMarketEvent")
		}
	})
}

func strPtr(s string) *string { return &s }
