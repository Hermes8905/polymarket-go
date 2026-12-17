package clob

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/bindings"
	bindingclob "github.com/Hermes8905/polymarket-go/bindings/clob"
	"github.com/Hermes8905/polymarket-go/bindings/subscriptions"
	"github.com/Hermes8905/polymarket-go/client/websockets"
	"github.com/gorilla/websocket"
)

var (
	testMarketA = "0x" + strings.Repeat("aa", 32)
	testMarketB = "0x" + strings.Repeat("bb", 32)
	testMarketC = "0x" + strings.Repeat("cc", 32)
)

func testCreds() bindingclob.ApiKeyCreds {
	return bindingclob.ApiKeyCreds{
		Key:        bindings.ToApiKey("test-key"),
		Passphrase: "test-passphrase",
		Secret:     "test-secret",
	}
}

type wsTestConn struct {
	mu   sync.Mutex
	conn *websocket.Conn
}

func (c *wsTestConn) sendText(t *testing.T, msg string) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.conn.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
		t.Fatalf("server WriteMessage: %v", err)
	}
}

func (c *wsTestConn) sendJSON(t *testing.T, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	c.sendText(t, string(b))
}

func (c *wsTestConn) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.Close()
}

type wsTestServer struct {
	srv         *httptest.Server
	url         string
	connsCh     chan *wsTestConn
	framesCh    chan string
	connFramesM sync.Mutex
	connFrames  [][]string
}

func startLocalWSServer(t *testing.T, autoPong bool) *wsTestServer {
	t.Helper()
	ts := &wsTestServer{
		connsCh:  make(chan *wsTestConn, 8),
		framesCh: make(chan string, 64),
	}
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	ts.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		tc := &wsTestConn{conn: conn}
		ts.connFramesM.Lock()
		connIdx := len(ts.connFrames)
		ts.connFrames = append(ts.connFrames, nil)
		ts.connFramesM.Unlock()

		ts.connsCh <- tc
		defer conn.Close()
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			msg := string(raw)
			if msg == "PING" && autoPong {
				tc.mu.Lock()
				_ = conn.WriteMessage(websocket.TextMessage, []byte("PONG"))
				tc.mu.Unlock()
			}
			ts.connFramesM.Lock()
			ts.connFrames[connIdx] = append(ts.connFrames[connIdx], msg)
			ts.connFramesM.Unlock()
			select {
			case ts.framesCh <- msg:
			default:
			}
		}
	}))
	t.Cleanup(ts.srv.Close)
	ts.url = "ws" + strings.TrimPrefix(ts.srv.URL, "http")
	return ts
}

func waitFrameJSON(t *testing.T, ch <-chan string) map[string]any {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case msg := <-ch:
			if msg == "PING" {
				continue
			}
			var out map[string]any
			if err := json.Unmarshal([]byte(msg), &out); err != nil {
				t.Fatalf("unmarshal frame %q: %v", msg, err)
			}
			return out
		case <-deadline:
			t.Fatal("timed out waiting for JSON frame")
		}
	}
}

func TestClobUserWebSocketManager_InitialFramesAndValuePassedCredentials(t *testing.T) {
	t.Parallel()

	t.Run("specific_market_and_credentials_passed_by_value", func(t *testing.T) {
		t.Parallel()
		srv := startLocalWSServer(t, true)
		creds := testCreds()
		mgr := NewClobUserWebSocketManager(ClobUserWebSocketManagerOptions{
			Credentials: creds,
			URL:         srv.url,
		})
		defer func() { _ = mgr.Close() }()

		// Mutate caller's local copy after manager construction to confirm value semantics.
		creds.Secret = "mutated-secret"
		creds.Passphrase = "mutated-passphrase"

		handle, err := mgr.Subscribe(context.Background(), websockets.UserSubscription{
			Topic:   websockets.TopicUser,
			Markets: []string{testMarketA},
		})
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		defer func() { _ = handle.Close() }()

		frame := waitFrameJSON(t, srv.framesCh)
		if frame["type"] != "user" {
			t.Fatalf("type = %v, want user", frame["type"])
		}
		auth := frame["auth"].(map[string]any)
		if auth["apiKey"] != "test-key" || auth["secret"] != "test-secret" || auth["passphrase"] != "test-passphrase" {
			t.Fatalf("unexpected auth payload: %+v", auth)
		}
		markets := frame["markets"].([]any)
		if len(markets) != 1 || markets[0] != testMarketA {
			t.Fatalf("markets = %+v, want [%s]", markets, testMarketA)
		}
	})

	t.Run("all_markets_omits_markets_field", func(t *testing.T) {
		t.Parallel()
		srv := startLocalWSServer(t, true)
		mgr := NewClobUserWebSocketManager(ClobUserWebSocketManagerOptions{
			Credentials: testCreds(),
			URL:         srv.url,
		})
		defer func() { _ = mgr.Close() }()

		handle, err := mgr.Subscribe(context.Background(), websockets.UserSubscription{
			Topic: websockets.TopicUser,
		})
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		defer func() { _ = handle.Close() }()

		frame := waitFrameJSON(t, srv.framesCh)
		if _, hasMarkets := frame["markets"]; hasMarkets {
			t.Fatalf("expected markets field omitted for all-markets subscription, got %+v", frame)
		}
		if frame["type"] != "user" {
			t.Fatalf("type = %v, want user", frame["type"])
		}
	})
}

func TestClobUserWebSocketManager_IncrementalUpdatesDynamicReplacementAndBroadMode(t *testing.T) {
	t.Parallel()

	srv := startLocalWSServer(t, true)
	mgr := NewClobUserWebSocketManager(ClobUserWebSocketManagerOptions{
		Credentials: testCreds(),
		URL:         srv.url,
	})
	defer func() { _ = mgr.Close() }()

	// 1. Subscribe [A] -> initial subscribe frame.
	h1, err := mgr.Subscribe(context.Background(), websockets.UserSubscription{
		Topic:   websockets.TopicUser,
		Markets: []string{testMarketA},
	})
	if err != nil {
		t.Fatalf("Subscribe A: %v", err)
	}
	initial := waitFrameJSON(t, srv.framesCh)
	if initial["type"] != "user" {
		t.Fatalf("expected initial frame, got %+v", initial)
	}

	// 2. Replace [A] -> [A, B] by subscribing new handle then closing old handle -> incremental subscribe [B].
	h2, err := mgr.Subscribe(context.Background(), websockets.UserSubscription{
		Topic:   websockets.TopicUser,
		Markets: []string{testMarketA, testMarketB},
	})
	if err != nil {
		t.Fatalf("Subscribe A,B: %v", err)
	}
	subB := waitFrameJSON(t, srv.framesCh)
	if subB["operation"] != "subscribe" || !slices.Equal(anySliceStrings(subB["markets"]), []string{testMarketB}) {
		t.Fatalf("expected incremental subscribe [B], got %+v", subB)
	}
	if err := h1.Close(); err != nil {
		t.Fatalf("close h1: %v", err)
	}

	// 3. Replace [A, B] -> [B, C] -> subscribe [C], then closing h2 unsubscribes [A].
	h3, err := mgr.Subscribe(context.Background(), websockets.UserSubscription{
		Topic:   websockets.TopicUser,
		Markets: []string{testMarketB, testMarketC},
	})
	if err != nil {
		t.Fatalf("Subscribe B,C: %v", err)
	}
	subC := waitFrameJSON(t, srv.framesCh)
	if subC["operation"] != "subscribe" || !slices.Equal(anySliceStrings(subC["markets"]), []string{testMarketC}) {
		t.Fatalf("expected incremental subscribe [C], got %+v", subC)
	}
	if err := h2.Close(); err != nil {
		t.Fatalf("close h2: %v", err)
	}
	unsubA := waitFrameJSON(t, srv.framesCh)
	if unsubA["operation"] != "unsubscribe" || !slices.Equal(anySliceStrings(unsubA["markets"]), []string{testMarketA}) {
		t.Fatalf("expected incremental unsubscribe [A], got %+v", unsubA)
	}

	// 4. Add broad all-markets handle -> unsubscribes [B, C]; closing broad re-subscribes [B, C].
	broad, err := mgr.Subscribe(context.Background(), websockets.UserSubscription{
		Topic: websockets.TopicUser,
	})
	if err != nil {
		t.Fatalf("Subscribe broad: %v", err)
	}
	unsubBC := waitFrameJSON(t, srv.framesCh)
	if unsubBC["operation"] != "unsubscribe" || !slices.Equal(anySliceStrings(unsubBC["markets"]), []string{testMarketB, testMarketC}) {
		t.Fatalf("expected unsubscribe [B,C] on broad join, got %+v", unsubBC)
	}
	if err := broad.Close(); err != nil {
		t.Fatalf("close broad: %v", err)
	}
	resubBC := waitFrameJSON(t, srv.framesCh)
	if resubBC["operation"] != "subscribe" || !slices.Equal(anySliceStrings(resubBC["markets"]), []string{testMarketB, testMarketC}) {
		t.Fatalf("expected subscribe [B,C] after closing broad, got %+v", resubBC)
	}

	// 5. Closing last handle closes handle and produces no further events.
	if err := h3.Close(); err != nil {
		t.Fatalf("close h3: %v", err)
	}
	select {
	case _, ok := <-h3.Events():
		if ok {
			t.Fatal("expected h3.Events() closed after Close()")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out verifying closed h3 channel")
	}
}

func TestClobUserWebSocketManager_FilteringArrayFramesAndDroppingInvalidMessages(t *testing.T) {
	t.Parallel()

	srv := startLocalWSServer(t, true)
	mgr := NewClobUserWebSocketManager(ClobUserWebSocketManagerOptions{
		Credentials: testCreds(),
		URL:         srv.url,
	})
	defer func() { _ = mgr.Close() }()

	// Subscribe with uppercase condition ID to verify case-insensitive matching.
	hA, err := mgr.Subscribe(context.Background(), websockets.UserSubscription{
		Topic:   websockets.TopicUser,
		Markets: []string{strings.ToUpper(testMarketA)},
	})
	if err != nil {
		t.Fatalf("Subscribe A: %v", err)
	}
	defer func() { _ = hA.Close() }()
	hB, err := mgr.Subscribe(context.Background(), websockets.UserSubscription{
		Topic:   websockets.TopicUser,
		Markets: []string{testMarketB},
	})
	if err != nil {
		t.Fatalf("Subscribe B: %v", err)
	}
	defer func() { _ = hB.Close() }()

	conn := <-srv.connsCh
	_ = waitFrameJSON(t, srv.framesCh) // initial
	_ = waitFrameJSON(t, srv.framesCh) // subscribe B

	// Send non-JSON garbage + array containing unknown event, missing fields, bad trade status, plus valid order & trade.
	conn.sendText(t, "not-valid-json")
	conn.sendJSON(t, []any{
		map[string]any{"event_type": "future_event", "payload": "ignored"},
		map[string]any{"event_type": "order", "id": "missing-required"},
		map[string]any{
			"asset_id": "tok-a", "event_type": "trade", "id": "tr-bad",
			"market": testMarketA, "owner": "o1", "price": "0.5", "side": "BUY",
			"size": "1", "status": "TRADE_STATUS_FUTURE_STATUS",
			"taker_order_id": "ord-1", "timestamp": "1710000000000", "type": "TRADE",
		},
		map[string]any{
			"asset_id": "tok-a", "event_type": "order", "id": "ord-a",
			"market": testMarketA, "original_size": "20", "owner": "o1",
			"price": "0.46", "side": "BUY", "size_matched": "12",
			"status": "MATCHED", "timestamp": "1710000000001", "type": "UPDATE",
		},
		map[string]any{
			"asset_id": "tok-a", "event_type": "trade", "id": "tr-ok",
			"market": testMarketA, "owner": "o1", "price": "0.46", "side": "BUY",
			"size": "12", "status": "CONFIRMED", "trader_side": "MAKER",
			"maker_orders": []map[string]any{{
				"order_id": "ord-a", "owner": "o1", "asset_id": "tok-a",
				"matched_amount": "12", "price": "0.46", "side": "BUY",
			}},
			"taker_order_id": "taker-1", "timestamp": "1710000000002", "type": "TRADE",
		},
	})

	ev1 := waitEvent(t, hA.Events())
	ord, ok := ev1.(subscriptions.UserOrderEvent)
	if !ok || ord.Payload.Id != "ord-a" || ord.Payload.SizeMatched != "12" {
		t.Fatalf("unexpected first event: %#v", ev1)
	}

	ev2 := waitEvent(t, hA.Events())
	tr, ok := ev2.(subscriptions.UserTradeEvent)
	if !ok || tr.Payload.Id != "tr-ok" || tr.Payload.Status != subscriptions.TradeStatusConfirmed ||
		len(tr.Payload.MakerOrders) != 1 || tr.Payload.MakerOrders[0].OrderId != "ord-a" {
		t.Fatalf("unexpected second event: %#v", ev2)
	}

	// Handle B must NOT have received Market A's events.
	if err := hB.Close(); err != nil {
		t.Fatalf("close hB: %v", err)
	}
	if ev, ok := <-hB.Events(); ok {
		t.Fatalf("handle B unexpectedly received event: %#v", ev)
	}
}

func TestClobUserWebSocketManager_HeartbeatTimeoutAndUnexpectedCloseReconnect(t *testing.T) {
	t.Parallel()

	// autoPong=false causes the first socket to go stale and trigger heartbeat-timeout reconnect!
	srv := startLocalWSServer(t, false)
	hb := websockets.NewClobWebSocketHeartbeat(websockets.ClobWebSocketHeartbeatOptions{
		Interval: 20 * time.Millisecond,
		Stale:    60 * time.Millisecond,
	})
	mgr := NewClobUserWebSocketManager(ClobUserWebSocketManagerOptions{
		Credentials:          testCreds(),
		URL:                  srv.url,
		Heartbeat:            hb,
		WatchdogInterval:     15 * time.Millisecond,
		ReconnectDelayPolicy: func(int) time.Duration { return 15 * time.Millisecond },
	})
	defer func() { _ = mgr.Close() }()

	handle, err := mgr.Subscribe(context.Background(), websockets.UserSubscription{
		Topic:   websockets.TopicUser,
		Markets: []string{testMarketA},
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer func() { _ = handle.Close() }()

	// Connection 1 receives initial subscribe frame.
	conn1 := <-srv.connsCh
	f1 := waitFrameJSON(t, srv.framesCh)
	if f1["type"] != "user" {
		t.Fatalf("conn1 initial frame = %+v", f1)
	}

	// Wait for heartbeat timeout to close conn1 and automatically open conn2 with resent initial subscribe!
	var conn2 *wsTestConn
	select {
	case conn2 = <-srv.connsCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for heartbeat-timeout reconnect")
	}
	_ = conn1
	f2 := waitFrameJSON(t, srv.framesCh)
	if f2["type"] != "user" || !slices.Equal(anySliceStrings(f2["markets"]), []string{testMarketA}) {
		t.Fatalf("conn2 resent subscribe frame = %+v", f2)
	}

	// Now force an unexpected server close on conn2 -> must reconnect on conn3 and continue delivering events!
	conn2.close()
	var conn3 *wsTestConn
	select {
	case conn3 = <-srv.connsCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for unexpected-close reconnect")
	}
	f3 := waitFrameJSON(t, srv.framesCh)
	if f3["type"] != "user" || !slices.Equal(anySliceStrings(f3["markets"]), []string{testMarketA}) {
		t.Fatalf("conn3 resent subscribe frame = %+v", f3)
	}

	conn3.sendJSON(t, map[string]any{
		"asset_id": "tok-a", "event_type": "order", "id": "ord-after-reconnect",
		"market": testMarketA, "original_size": "5", "owner": "o1",
		"price": "0.5", "side": "BUY", "size_matched": "5",
		"status": "MATCHED", "timestamp": "1710000009999", "type": "UPDATE",
	})
	ev := waitEvent(t, handle.Events())
	ord, ok := ev.(subscriptions.UserOrderEvent)
	if !ok || ord.Payload.Id != "ord-after-reconnect" {
		t.Fatalf("event after reconnect = %#v", ev)
	}
}

func waitEvent[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case ev, ok := <-ch:
		if !ok {
			t.Fatal("events channel closed unexpectedly")
		}
		return ev
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for event")
		var zero T
		return zero
	}
}

func anySliceStrings(v any) []string {
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, len(raw))
	for i, item := range raw {
		out[i], _ = item.(string)
	}
	return out
}
