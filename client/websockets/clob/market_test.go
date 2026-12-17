package clob

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/bindings/subscriptions"
	"github.com/Hermes8905/polymarket-go/client/websockets"
)

func TestClobMarketWebSocketManager_SubscribeDiffsCustomFeaturesAndReconnect(t *testing.T) {
	t.Parallel()

	srv := startLocalWSServer(t, true)
	mgr := NewClobMarketWebSocketManager(ClobMarketWebSocketManagerOptions{
		URL:                  srv.url,
		ReconnectDelayPolicy: func(int) time.Duration { return 15 * time.Millisecond },
	})
	defer func() { _ = mgr.Close() }()

	// 1. First subscription using deprecated TokenIds compatibility field.
	hA, err := mgr.Subscribe(context.Background(), websockets.MarketSubscription{
		Topic:    websockets.TopicMarket,
		TokenIds: []string{"token-a"},
	})
	if err != nil {
		t.Fatalf("Subscribe token-a: %v", err)
	}
	conn1 := <-srv.connsCh
	f1 := waitFrameJSON(t, srv.framesCh)
	if f1["type"] != "market" || f1["custom_feature_enabled"] != false || !slices.Equal(anySliceStrings(f1["assets_ids"]), []string{"token-a"}) {
		t.Fatalf("unexpected initial market frame: %+v", f1)
	}

	// 2. Add token-b -> incremental subscribe.
	hB, err := mgr.Subscribe(context.Background(), websockets.MarketSubscription{
		Topic:    websockets.TopicMarket,
		AssetIds: []string{"token-b"},
	})
	if err != nil {
		t.Fatalf("Subscribe token-b: %v", err)
	}
	f2 := waitFrameJSON(t, srv.framesCh)
	if f2["operation"] != "subscribe" || !slices.Equal(anySliceStrings(f2["assets_ids"]), []string{"token-b"}) {
		t.Fatalf("unexpected subscribe token-b frame: %+v", f2)
	}

	// 3. Enable custom_feature_enabled on already-subscribed token-a -> toggles in place.
	hCustom, err := mgr.Subscribe(context.Background(), websockets.MarketSubscription{
		Topic:                websockets.TopicMarket,
		AssetIds:             []string{"token-a"},
		CustomFeatureEnabled: true,
	})
	if err != nil {
		t.Fatalf("Subscribe custom: %v", err)
	}
	f3 := waitFrameJSON(t, srv.framesCh)
	if f3["operation"] != "subscribe" || f3["custom_feature_enabled"] != true || !slices.Equal(anySliceStrings(f3["assets_ids"]), []string{"token-a"}) {
		t.Fatalf("unexpected custom toggle on frame: %+v", f3)
	}

	// 4. Send unknown frame + custom best_bid_ask + standard book in array ->
	//    custom event goes ONLY to hCustom; book goes to both hA and hCustom (not hB).
	conn1.sendJSON(t, []any{
		map[string]any{"event_type": "future_market_event"},
		map[string]any{
			"event_type": "best_bid_ask",
			"market":     testMarketA,
			"asset_id":   "token-a",
			"best_bid":   "0.49",
			"best_ask":   "0.51",
		},
		map[string]any{
			"event_type": "book",
			"market":     testMarketA,
			"asset_id":   "token-a",
			"bids":       []any{},
			"asks":       []any{},
		},
	})

	customEv1 := waitEvent(t, hCustom.Events())
	bba, ok := customEv1.(subscriptions.MarketBestBidAskEvent)
	if !ok || bba.Payload.AssetId != "token-a" || bba.Payload.BestBid == nil || *bba.Payload.BestBid != "0.49" {
		t.Fatalf("expected best_bid_ask on hCustom, got %#v", customEv1)
	}
	customEv2 := waitEvent(t, hCustom.Events())
	if _, ok := customEv2.(subscriptions.MarketBookEvent); !ok {
		t.Fatalf("expected book on hCustom, got %#v", customEv2)
	}

	stdEv := waitEvent(t, hA.Events())
	book, ok := stdEv.(subscriptions.MarketBookEvent)
	if !ok || book.Payload.AssetId != "token-a" {
		t.Fatalf("expected only standard book event on hA (no best_bid_ask), got %#v", stdEv)
	}

	// 5. Close hCustom -> toggles custom_feature_enabled back to false in place.
	if err := hCustom.Close(); err != nil {
		t.Fatalf("close hCustom: %v", err)
	}
	f4 := waitFrameJSON(t, srv.framesCh)
	if f4["operation"] != "subscribe" || f4["custom_feature_enabled"] != false {
		t.Fatalf("expected custom toggle off frame, got %+v", f4)
	}

	// 6. Close hA -> unsubscribes token-a.
	if err := hA.Close(); err != nil {
		t.Fatalf("close hA: %v", err)
	}
	f5 := waitFrameJSON(t, srv.framesCh)
	if f5["operation"] != "unsubscribe" || !slices.Equal(anySliceStrings(f5["assets_ids"]), []string{"token-a"}) {
		t.Fatalf("expected unsubscribe token-a, got %+v", f5)
	}

	// 7. Unexpected disconnect -> reconnects and resends initial subscribe for remaining token-b.
	conn1.close()
	select {
	case <-srv.connsCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for market reconnect")
	}
	f6 := waitFrameJSON(t, srv.framesCh)
	if f6["type"] != "market" || !slices.Equal(anySliceStrings(f6["assets_ids"]), []string{"token-b"}) {
		t.Fatalf("expected resent initial subscribe for token-b, got %+v", f6)
	}

	if err := hB.Close(); err != nil {
		t.Fatalf("close hB: %v", err)
	}
}
