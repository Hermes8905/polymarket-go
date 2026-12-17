package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestParseMarketMessages(t *testing.T) {
	t.Parallel()

	t.Run("best_bid_ask_normalizes_hex_asset", func(t *testing.T) {
		t.Parallel()
		raw := []byte(`{
			"event_type": "best_bid_ask",
			"market": "0xcond1",
			"asset_id": "0x10",
			"best_bid": "0.48",
			"best_ask": "0.52",
			"spread": "0.04",
			"timestamp": "1735689600000"
		}`)
		evs, err := parseMarketMessages(raw)
		if err != nil {
			t.Fatalf("parseMarketMessages: %v", err)
		}
		if len(evs) != 1 {
			t.Fatalf("len(evs) = %d, want 1", len(evs))
		}
		want := MarketEvent{
			Kind:        MarketEventBestBidAsk,
			Market:      "0xcond1",
			AssetID:     "16",
			BestBid:     "0.48",
			BestAsk:     "0.52",
			TimestampMS: 1735689600000,
		}
		if !reflect.DeepEqual(evs[0], want) {
			t.Fatalf("ev = %+v, want %+v", evs[0], want)
		}
	})

	t.Run("last_trade_price_numeric_fields", func(t *testing.T) {
		t.Parallel()
		raw := []byte(`{
			"event_type": "last_trade_price",
			"market": "0xcond1",
			"asset_id": "822244",
			"price": 0.91,
			"timestamp": 1735689601234
		}`)
		evs, err := parseMarketMessages(raw)
		if err != nil {
			t.Fatalf("parseMarketMessages: %v", err)
		}
		if len(evs) != 1 {
			t.Fatalf("len(evs) = %d, want 1", len(evs))
		}
		want := MarketEvent{
			Kind:        MarketEventLastTrade,
			Market:      "0xcond1",
			AssetID:     "822244",
			LastPrice:   "0.91",
			TimestampMS: 1735689601234,
		}
		if !reflect.DeepEqual(evs[0], want) {
			t.Fatalf("ev = %+v, want %+v", evs[0], want)
		}
	})

	t.Run("tick_size_change_new_and_fallback", func(t *testing.T) {
		t.Parallel()
		raw := []byte(`[
			{"event_type":"tick_size_change","market":"0xm1","asset_id":"100","old_tick_size":"0.01","new_tick_size":"0.001","timestamp":"10"},
			{"event_type":"tick_size_change","market":"0xm2","asset_id":"200","tick_size":"0.01"}
		]`)
		evs, err := parseMarketMessages(raw)
		if err != nil {
			t.Fatalf("parseMarketMessages: %v", err)
		}
		if len(evs) != 2 {
			t.Fatalf("len(evs) = %d, want 2", len(evs))
		}
		if evs[0].Kind != MarketEventTickSizeChange || evs[0].TickSize != "0.001" || evs[0].AssetID != "100" {
			t.Errorf("evs[0] = %+v", evs[0])
		}
		if evs[1].Kind != MarketEventTickSizeChange || evs[1].TickSize != "0.01" || evs[1].AssetID != "200" {
			t.Errorf("evs[1] = %+v", evs[1])
		}
	})

	t.Run("market_resolved_winning_and_assets_fallback", func(t *testing.T) {
		t.Parallel()
		raw := []byte(`[
			{"event_type":"market_resolved","id":"m-1","market":"0xcond1","assets_ids":["111","222"],"winning_asset_id":"0x6f","winning_outcome":"Yes","timestamp":"1735689600000"},
			{"event_type":"market_resolved","id":"m-2","assets_ids":["333","444"]}
		]`)
		evs, err := parseMarketMessages(raw)
		if err != nil {
			t.Fatalf("parseMarketMessages: %v", err)
		}
		if len(evs) != 2 {
			t.Fatalf("len(evs) = %d, want 2", len(evs))
		}
		if evs[0].Kind != MarketEventResolved || evs[0].Market != "0xcond1" || evs[0].AssetID != "111" {
			t.Errorf("evs[0] = %+v", evs[0])
		}
		if evs[1].Kind != MarketEventResolved || evs[1].Market != "m-2" || evs[1].AssetID != "333" {
			t.Errorf("evs[1] = %+v", evs[1])
		}
	})

	t.Run("batch_ignores_book_price_change_and_unknown_events", func(t *testing.T) {
		t.Parallel()
		raw := []byte(`[
			{"event_type":"book","market":"0xcond1","asset_id":"100","bids":[{"price":"0.50","size":"10"}],"asks":[{"price":"0.52","size":"10"}]},
			{"event_type":"price_change","market":"0xcond1","price_changes":[{"asset_id":"100","price":"0.51","size":"5"}]},
			{"event_type":"new_market","id":"999"},
			{"event_type":"best_bid_ask","market":"0xcond1","asset_id":"100","best_bid":"0.90","best_ask":"0.92"}
		]`)
		evs, err := parseMarketMessages(raw)
		if err != nil {
			t.Fatalf("parseMarketMessages: %v", err)
		}
		if len(evs) != 1 || evs[0].Kind != MarketEventBestBidAsk || evs[0].BestBid != "0.90" {
			t.Fatalf("evs = %+v, want single best_bid_ask", evs)
		}
	})

	t.Run("primitives_and_empty_objects_ignored", func(t *testing.T) {
		t.Parallel()
		for _, raw := range []string{`{}`, `[]`, `null`, `42`, `"ok"`, `true`} {
			evs, err := parseMarketMessages([]byte(raw))
			if err != nil {
				t.Errorf("parseMarketMessages(%s) unexpected error: %v", raw, err)
			}
			if len(evs) != 0 {
				t.Errorf("parseMarketMessages(%s) = %+v, want empty", raw, evs)
			}
		}
	})

	t.Run("invalid_json_errors", func(t *testing.T) {
		t.Parallel()
		if _, err := parseMarketMessages([]byte(`{not-json`)); err == nil {
			t.Fatal("expected error for malformed JSON")
		}
	})
}

func TestNormalizeMarketWSURLAndAssetDiff(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		want string
	}{
		{"", DefaultWSURL + "/ws/market"},
		{"   ", DefaultWSURL + "/ws/market"},
		{DefaultWSURL, "wss://ws-subscriptions-clob.polymarket.com/ws/market"},
		{"wss://ws-subscriptions-clob.polymarket.com/", "wss://ws-subscriptions-clob.polymarket.com/ws/market"},
		{"wss://ws-subscriptions-clob.polymarket.com/ws", "wss://ws-subscriptions-clob.polymarket.com/ws/market"},
		{"wss://ws-subscriptions-clob.polymarket.com/ws/user", "wss://ws-subscriptions-clob.polymarket.com/ws/market"},
		{"wss://ws-subscriptions-clob.polymarket.com/ws/market/", "wss://ws-subscriptions-clob.polymarket.com/ws/market"},
	}
	for _, tc := range cases {
		if got := normalizeMarketWSURL(tc.in); got != tc.want {
			t.Errorf("normalizeMarketWSURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	norm := normalizeAssetIDs([]string{"0x10", " 16 ", "", "20", "0x0a"})
	if !reflect.DeepEqual(norm, []string{"10", "16", "20"}) {
		t.Fatalf("normalizeAssetIDs = %v, want [10 16 20]", norm)
	}

	added, removed := diffAssetSets([]string{"10", "16"}, []string{"16", "20"})
	if !reflect.DeepEqual(added, []string{"20"}) || !reflect.DeepEqual(removed, []string{"10"}) {
		t.Errorf("diffAssetSets = added:%v removed:%v, want [20]/[10]", added, removed)
	}
}

func TestMarketStream_SubscribeEventsDynamicDiffAndCleanStop(t *testing.T) {
	t.Parallel()

	type subMsg struct {
		Type                 string   `json:"type"`
		Operation            string   `json:"operation"`
		AssetsIDs            []string `json:"assets_ids"`
		CustomFeatureEnabled *bool    `json:"custom_feature_enabled"`
	}

	gotSubs := make(chan subMsg, 8)
	gotPath := make(chan string, 1)
	gotPong := make(chan struct{}, 2)
	sendFromServer := make(chan string, 8)

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case gotPath <- r.URL.Path:
		default:
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				_, data, err := conn.ReadMessage()
				if err != nil {
					return
				}
				switch string(data) {
				case "PING":
					_ = conn.WriteMessage(websocket.TextMessage, []byte("PONG"))
					continue
				case "PONG":
					select {
					case gotPong <- struct{}{}:
					default:
					}
					continue
				}
				var m subMsg
				if err := json.Unmarshal(data, &m); err == nil {
					gotSubs <- m
				}
			}
		}()

		for {
			select {
			case <-done:
				return
			case msg := <-sendFromServer:
				if err := conn.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
					return
				}
			}
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	stream := NewMarketStream(wsURL)
	stream.heartbeatInterval = time.Hour
	stream.waitBackoff = func(ctx context.Context, _ time.Duration) bool { return ctx.Err() == nil }
	stream.SetAssets([]string{"0x10"})

	runDone := make(chan error, 1)
	go func() { runDone <- stream.Run() }()

	if path := waitCh(t, gotPath); path != "/ws/market" {
		t.Fatalf("ws path = %q, want /ws/market", path)
	}

	// 1. Verify initial subscribe frame: type=market, custom_feature_enabled=true, normalized assets_ids.
	sub1 := waitCh(t, gotSubs)
	if sub1.Type != "market" || sub1.Operation != "" || !reflect.DeepEqual(sub1.AssetsIDs, []string{"16"}) {
		t.Fatalf("initial sub = %+v", sub1)
	}
	if sub1.CustomFeatureEnabled == nil || !*sub1.CustomFeatureEnabled {
		t.Fatalf("initial sub custom_feature_enabled = %v, want true", sub1.CustomFeatureEnabled)
	}

	// 2. Push server PING and verify client replies PONG.
	sendFromServer <- "PING"
	waitCh(t, gotPong)

	// 3. Push ignored book frame + real best_bid_ask, last_trade_price, tick_size_change, market_resolved.
	sendFromServer <- `{"event_type":"book","market":"0xcond1","asset_id":"16","bids":[],"asks":[]}`
	sendFromServer <- `{"event_type":"best_bid_ask","market":"0xcond1","asset_id":"0x10","best_bid":"0.91","best_ask":"0.93","timestamp":"1700000001000"}`
	ev1 := waitCh(t, stream.Events())
	if ev1.Kind != MarketEventBestBidAsk || ev1.AssetID != "16" || ev1.BestBid != "0.91" || ev1.BestAsk != "0.93" {
		t.Fatalf("ev1 = %+v", ev1)
	}

	sendFromServer <- `[
		{"event_type":"last_trade_price","market":"0xcond1","asset_id":"16","price":"0.92"},
		{"event_type":"tick_size_change","market":"0xcond1","asset_id":"16","new_tick_size":"0.001"},
		{"event_type":"market_resolved","market":"0xcond1","winning_asset_id":"16"}
	]`
	ev2 := waitCh(t, stream.Events())
	if ev2.Kind != MarketEventLastTrade || ev2.LastPrice != "0.92" {
		t.Fatalf("ev2 = %+v", ev2)
	}
	ev3 := waitCh(t, stream.Events())
	if ev3.Kind != MarketEventTickSizeChange || ev3.TickSize != "0.001" {
		t.Fatalf("ev3 = %+v", ev3)
	}
	ev4 := waitCh(t, stream.Events())
	if ev4.Kind != MarketEventResolved || ev4.AssetID != "16" || ev4.Market != "0xcond1" {
		t.Fatalf("ev4 = %+v", ev4)
	}

	// 4. Dynamic SetAssets adds asset 32, then removes asset 16.
	stream.SetAssets([]string{"16", "0x20"})
	sub2 := waitCh(t, gotSubs)
	if sub2.Operation != "subscribe" || !reflect.DeepEqual(sub2.AssetsIDs, []string{"32"}) {
		t.Fatalf("incremental subscribe = %+v, want subscribe [32]", sub2)
	}
	if sub2.CustomFeatureEnabled == nil || !*sub2.CustomFeatureEnabled {
		t.Errorf("incremental subscribe should include custom_feature_enabled=true, got %+v", sub2.CustomFeatureEnabled)
	}

	stream.SetAssets([]string{"32"})
	unsub := waitCh(t, gotSubs)
	if unsub.Operation != "unsubscribe" || !reflect.DeepEqual(unsub.AssetsIDs, []string{"16"}) {
		t.Fatalf("unsubscribe = %+v, want unsubscribe [16]", unsub)
	}
	if unsub.CustomFeatureEnabled != nil {
		t.Errorf("unsubscribe should omit custom_feature_enabled, got %v", *unsub.CustomFeatureEnabled)
	}

	// 5. Clean Stop exits Run promptly.
	stream.Stop()
	if err := waitCh(t, runDone); err != nil {
		t.Fatalf("Run returned error after Stop: %v", err)
	}
}

func TestMarketStream_ReconnectResubscribesAndEmitsReconnected(t *testing.T) {
	t.Parallel()

	var connCount atomic.Int32
	conn2Sub := make(chan wireMarketInitialSubReq, 1)

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		n := connCount.Add(1)
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if n == 1 {
			// Immediately drop the first connection after initial subscribe.
			return
		}
		var req wireMarketInitialSubReq
		if err := json.Unmarshal(data, &req); err == nil {
			conn2Sub <- req
		}
		_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"event_type":"best_bid_ask","market":"0xcondA","asset_id":"200","best_bid":"0.49","best_ask":"0.51"}`))
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	stream := NewMarketStream("ws" + strings.TrimPrefix(srv.URL, "http"))
	stream.heartbeatInterval = time.Hour
	stream.waitBackoff = func(ctx context.Context, _ time.Duration) bool { return ctx.Err() == nil }
	stream.SetAssets([]string{"200", "100"})

	runDone := make(chan error, 1)
	go func() { runDone <- stream.Run() }()

	resub := waitCh(t, conn2Sub)
	if resub.Type != "market" || !resub.CustomFeatureEnabled || !reflect.DeepEqual(resub.AssetsIDs, []string{"100", "200"}) {
		t.Fatalf("reconnect resub = %+v, want type=market custom_feature_enabled=true assets=[100 200]", resub)
	}

	ev1 := waitCh(t, stream.Events())
	if ev1.Kind != MarketEventReconnected {
		t.Fatalf("expected MarketEventReconnected on reconnect, got %+v", ev1)
	}
	ev2 := waitCh(t, stream.Events())
	if ev2.Kind != MarketEventBestBidAsk || ev2.AssetID != "200" || ev2.BestBid != "0.49" {
		t.Fatalf("expected post-reconnect best_bid_ask event, got %+v", ev2)
	}

	stream.Stop()
	if err := waitCh(t, runDone); err != nil {
		t.Fatalf("Run error: %v", err)
	}
}

func TestMarketStream_HeartbeatPingPongAndTimeoutReconnect(t *testing.T) {
	t.Parallel()

	var connCount atomic.Int32
	var pingCount atomic.Int32

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		n := connCount.Add(1)
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if string(data) == "PING" {
				p := pingCount.Add(1)
				if n == 1 && p == 1 {
					_ = conn.WriteMessage(websocket.TextMessage, []byte("PONG"))
				}
				if n >= 2 {
					_ = conn.WriteMessage(websocket.TextMessage, []byte("PONG"))
				}
			}
		}
	}))
	defer srv.Close()

	stream := NewMarketStream("ws" + strings.TrimPrefix(srv.URL, "http"))
	stream.heartbeatInterval = 15 * time.Millisecond
	stream.heartbeatTimeout = 40 * time.Millisecond
	stream.waitBackoff = func(ctx context.Context, _ time.Duration) bool { return ctx.Err() == nil }

	runDone := make(chan error, 1)
	go func() { runDone <- stream.Run() }()

	ev := waitCh(t, stream.Events())
	if ev.Kind != MarketEventReconnected {
		t.Fatalf("expected MarketEventReconnected after heartbeat timeout, got %+v", ev)
	}
	if pingCount.Load() < 2 {
		t.Errorf("expected at least 2 PINGs before heartbeat timeout, got %d", pingCount.Load())
	}

	stream.Stop()
	if err := waitCh(t, runDone); err != nil {
		t.Fatalf("Run error: %v", err)
	}
}
