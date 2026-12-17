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

func TestParseUserMessages(t *testing.T) {
	t.Parallel()

	t.Run("order_update_single_object", func(t *testing.T) {
		t.Parallel()
		raw := []byte(`{
			"event_type": "order",
			"type": "UPDATE",
			"id": "ord-yes-1",
			"market": "0xcond1",
			"asset_id": "123456789",
			"side": "BUY",
			"price": "0.46",
			"original_size": "20",
			"size_matched": "12.5",
			"status": "LIVE"
		}`)
		evs, err := parseUserMessages(raw)
		if err != nil {
			t.Fatalf("parseUserMessages: %v", err)
		}
		if len(evs) != 1 {
			t.Fatalf("len(evs) = %d, want 1", len(evs))
		}
		want := UserEvent{
			Kind:         UserEventOrder,
			Market:       "0xcond1",
			AssetID:      "123456789",
			OrderID:      "ord-yes-1",
			OrderAction:  "UPDATE",
			Status:       "LIVE",
			Price:        "0.46",
			OriginalSize: "20",
			SizeMatched:  "12.5",
		}
		if !reflect.DeepEqual(evs[0], want) {
			t.Fatalf("ev = %+v, want %+v", evs[0], want)
		}
	})

	t.Run("trade_matched_with_maker_orders", func(t *testing.T) {
		t.Parallel()
		raw := []byte(`{
			"event_type": "trade",
			"type": "TRADE",
			"id": "trd-1",
			"market": "0xcond1",
			"asset_id": "987654321",
			"side": "BUY",
			"size": "20",
			"price": 0.46,
			"status": "MATCHED",
			"trader_side": "MAKER",
			"maker_orders": [
				{"order_id": "ord-yes-1", "asset_id": "987654321", "matched_amount": "20", "price": "0.46"},
				{"order_id": "ord-other", "asset_id": "987654321", "matched_amount": "5", "price": "0.46"}
			]
		}`)
		evs, err := parseUserMessages(raw)
		if err != nil {
			t.Fatalf("parseUserMessages: %v", err)
		}
		if len(evs) != 1 {
			t.Fatalf("len(evs) = %d, want 1", len(evs))
		}
		want := UserEvent{
			Kind:          UserEventTrade,
			Market:        "0xcond1",
			AssetID:       "987654321",
			Status:        "MATCHED",
			Price:         "0.46",
			TraderSide:    "MAKER",
			MakerOrderIDs: []string{"ord-yes-1", "ord-other"},
		}
		if !reflect.DeepEqual(evs[0], want) {
			t.Fatalf("ev = %+v, want %+v", evs[0], want)
		}
	})

	t.Run("batch_with_mixed_known_and_unknown_events", func(t *testing.T) {
		t.Parallel()
		raw := []byte(`[
			{"event_type":"unknown_future","foo":"bar"},
			{"event_type":"order","type":"CANCELLATION","id":"ord-2","market":"0xcond2","price":"0.53","size_matched":"0","status":"CANCELED"},
			{"type":"trade","market":"0xcond3","asset_id":"111","price":"0.30","status":"MATCHED","trader_side":"MAKER","maker_orders":[{"order_id":"ord-3"}]}
		]`)
		evs, err := parseUserMessages(raw)
		if err != nil {
			t.Fatalf("parseUserMessages: %v", err)
		}
		if len(evs) != 2 {
			t.Fatalf("len(evs) = %d, want 2 (%+v)", len(evs), evs)
		}
		if evs[0].Kind != UserEventOrder || evs[0].OrderID != "ord-2" || evs[0].OrderAction != "CANCELLATION" {
			t.Errorf("evs[0] = %+v", evs[0])
		}
		if evs[1].Kind != UserEventTrade || evs[1].Market != "0xcond3" || !reflect.DeepEqual(evs[1].MakerOrderIDs, []string{"ord-3"}) {
			t.Errorf("evs[1] = %+v", evs[1])
		}
	})

	t.Run("primitives_and_empty_objects_ignored", func(t *testing.T) {
		t.Parallel()
		for _, raw := range []string{`{}`, `[]`, `null`, `42`, `"ok"`, `true`} {
			evs, err := parseUserMessages([]byte(raw))
			if err != nil {
				t.Errorf("parseUserMessages(%s) unexpected error: %v", raw, err)
			}
			if len(evs) != 0 {
				t.Errorf("parseUserMessages(%s) = %+v, want empty", raw, evs)
			}
		}
	})

	t.Run("invalid_json_errors", func(t *testing.T) {
		t.Parallel()
		if _, err := parseUserMessages([]byte(`{not-json`)); err == nil {
			t.Fatal("expected error for malformed JSON")
		}
	})
}

func TestNormalizeUserWSURLAndDiffMarketSets(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		want string
	}{
		{"", DefaultWSURL + "/ws/user"},
		{"   ", DefaultWSURL + "/ws/user"},
		{DefaultWSURL, "wss://ws-subscriptions-clob.polymarket.com/ws/user"},
		{"wss://ws-subscriptions-clob.polymarket.com/", "wss://ws-subscriptions-clob.polymarket.com/ws/user"},
		{"wss://ws-subscriptions-clob.polymarket.com/ws", "wss://ws-subscriptions-clob.polymarket.com/ws/user"},
		{"wss://ws-subscriptions-clob.polymarket.com/ws/user", "wss://ws-subscriptions-clob.polymarket.com/ws/user"},
		{"wss://ws-subscriptions-clob.polymarket.com/ws/market/", "wss://ws-subscriptions-clob.polymarket.com/ws/user"},
	}
	for _, tc := range cases {
		if got := normalizeUserWSURL(tc.in); got != tc.want {
			t.Errorf("normalizeUserWSURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	added, removed := diffMarketSets([]string{"0xA", "0xB"}, []string{"0xb", "0xC"})
	if !reflect.DeepEqual(added, []string{"0xC"}) || !reflect.DeepEqual(removed, []string{"0xA"}) {
		t.Errorf("diffMarketSets = added:%v removed:%v, want [0xC]/[0xA]", added, removed)
	}
}

func TestUserStream_SubscribeEventsDynamicDiffAndCleanStop(t *testing.T) {
	t.Parallel()

	creds := Credentials{
		APIKey:     "00000000-0000-0000-0000-000000000001",
		Secret:     "secret-val",
		Passphrase: "pass-val",
	}

	type subMsg struct {
		Type        string       `json:"type"`
		Operation   string       `json:"operation"`
		Markets     []string     `json:"markets"`
		InitialDump *bool        `json:"initial_dump"`
		Auth        wireUserAuth `json:"auth"`
	}

	gotSubs := make(chan subMsg, 8)
	gotPath := make(chan string, 1)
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
				if string(data) == "PING" {
					_ = conn.WriteMessage(websocket.TextMessage, []byte("PONG"))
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
	stream := NewUserStream(wsURL, creds)
	stream.heartbeatInterval = time.Hour
	stream.waitBackoff = func(ctx context.Context, _ time.Duration) bool { return ctx.Err() == nil }
	stream.SetMarkets([]string{"0xcond1"})

	runDone := make(chan error, 1)
	go func() { runDone <- stream.Run() }()

	if path := waitCh(t, gotPath); path != "/ws/user" {
		t.Fatalf("ws path = %q, want /ws/user", path)
	}

	// 1. Verify initial authenticated subscribe.
	sub1 := waitCh(t, gotSubs)
	if sub1.Type != "user" || sub1.Operation != "subscribe" || !reflect.DeepEqual(sub1.Markets, []string{"0xcond1"}) {
		t.Fatalf("initial sub = %+v", sub1)
	}
	if sub1.InitialDump == nil || !*sub1.InitialDump {
		t.Errorf("expected initial_dump=true, got %+v", sub1.InitialDump)
	}
	if sub1.Auth.APIKey != creds.APIKey || sub1.Auth.Secret != creds.Secret || sub1.Auth.Passphrase != creds.Passphrase {
		t.Errorf("auth mismatch: %+v", sub1.Auth)
	}

	// 2. Push order update + trade batch from server and verify Events().
	sendFromServer <- `{"event_type":"order","type":"UPDATE","id":"ord-1","market":"0xcond1","price":"0.46","original_size":"20","size_matched":"20","status":"MATCHED"}`
	ev1 := waitCh(t, stream.Events())
	if ev1.Kind != UserEventOrder || ev1.OrderID != "ord-1" || ev1.SizeMatched != "20" || ev1.Status != "MATCHED" {
		t.Fatalf("ev1 = %+v", ev1)
	}

	sendFromServer <- `[{"event_type":"trade","market":"0xcond1","asset_id":"16","price":"0.46","status":"MATCHED","trader_side":"MAKER","maker_orders":[{"order_id":"ord-1"}]}]`
	ev2 := waitCh(t, stream.Events())
	if ev2.Kind != UserEventTrade || ev2.Market != "0xcond1" || !reflect.DeepEqual(ev2.MakerOrderIDs, []string{"ord-1"}) {
		t.Fatalf("ev2 = %+v", ev2)
	}

	// 3. Dynamic SetMarkets adds 0xcond2, then removes 0xcond1.
	stream.SetMarkets([]string{"0xcond1", "0xcond2"})
	sub2 := waitCh(t, gotSubs)
	if sub2.Operation != "subscribe" || !reflect.DeepEqual(sub2.Markets, []string{"0xcond2"}) {
		t.Fatalf("incremental subscribe = %+v, want subscribe [0xcond2]", sub2)
	}

	stream.SetMarkets([]string{"0xcond2"})
	unsub := waitCh(t, gotSubs)
	if unsub.Operation != "unsubscribe" || !reflect.DeepEqual(unsub.Markets, []string{"0xcond1"}) {
		t.Fatalf("unsubscribe = %+v, want unsubscribe [0xcond1]", unsub)
	}
	if unsub.InitialDump != nil {
		t.Errorf("unsubscribe should omit initial_dump, got %v", *unsub.InitialDump)
	}

	// 4. Clean Stop exits Run promptly.
	stream.Stop()
	if err := waitCh(t, runDone); err != nil {
		t.Fatalf("Run returned error after Stop: %v", err)
	}
}

func TestUserStream_ReconnectResubscribesAndEmitsReconnected(t *testing.T) {
	t.Parallel()

	creds := Credentials{APIKey: "k", Secret: "s", Passphrase: "p"}
	var connCount atomic.Int32
	conn2Sub := make(chan []string, 1)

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
		var req wireUserSubscribeReq
		if err := json.Unmarshal(data, &req); err == nil {
			conn2Sub <- req.Markets
		}
		_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"event_type":"order","type":"UPDATE","id":"ord-after-reconnect","market":"0xcondA","price":"0.50","size_matched":"10","status":"LIVE"}`))
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	stream := NewUserStream("ws"+strings.TrimPrefix(srv.URL, "http"), creds)
	stream.heartbeatInterval = time.Hour
	stream.waitBackoff = func(ctx context.Context, _ time.Duration) bool { return ctx.Err() == nil }
	stream.SetMarkets([]string{"0xcondB", "0xcondA"})

	runDone := make(chan error, 1)
	go func() { runDone <- stream.Run() }()

	// Second connection must re-subscribe all active markets.
	resub := waitCh(t, conn2Sub)
	if !reflect.DeepEqual(resub, []string{"0xcondA", "0xcondB"}) {
		t.Fatalf("reconnect resubscribed %v, want [0xcondA 0xcondB]", resub)
	}

	ev1 := waitCh(t, stream.Events())
	if ev1.Kind != UserEventReconnected {
		t.Fatalf("expected UserEventReconnected on reconnect, got %+v", ev1)
	}
	ev2 := waitCh(t, stream.Events())
	if ev2.Kind != UserEventOrder || ev2.OrderID != "ord-after-reconnect" {
		t.Fatalf("expected post-reconnect order event, got %+v", ev2)
	}

	stream.Stop()
	if err := waitCh(t, runDone); err != nil {
		t.Fatalf("Run error: %v", err)
	}
}

func TestUserStream_HeartbeatPingPongAndTimeoutReconnect(t *testing.T) {
	t.Parallel()

	creds := Credentials{APIKey: "k", Secret: "s", Passphrase: "p"}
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
				// Reply PONG once on conn 1, then go silent to trigger heartbeat timeout.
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

	stream := NewUserStream("ws"+strings.TrimPrefix(srv.URL, "http"), creds)
	stream.heartbeatInterval = 15 * time.Millisecond
	stream.heartbeatTimeout = 40 * time.Millisecond
	stream.waitBackoff = func(ctx context.Context, _ time.Duration) bool { return ctx.Err() == nil }

	runDone := make(chan error, 1)
	go func() { runDone <- stream.Run() }()

	// Wait for heartbeat timeout to force reconnect and emit UserEventReconnected.
	ev := waitCh(t, stream.Events())
	if ev.Kind != UserEventReconnected {
		t.Fatalf("expected UserEventReconnected after heartbeat timeout, got %+v", ev)
	}
	if pingCount.Load() < 2 {
		t.Errorf("expected at least 2 PINGs before heartbeat timeout, got %d", pingCount.Load())
	}

	stream.Stop()
	if err := waitCh(t, runDone); err != nil {
		t.Fatalf("Run error: %v", err)
	}
}

func waitCh[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting on channel")
		var zero T
		return zero
	}
}
