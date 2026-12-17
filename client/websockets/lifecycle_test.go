package websockets

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestWebSocketConnection_PassesConfiguredHeaders(t *testing.T) {
	t.Parallel()

	gotHeaderCh := make(chan string, 1)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaderCh <- r.Header.Get("X-Preprod-Access")
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	conn := NewWebSocketConnection()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	res, err := conn.Connect(context.Background(), WebSocketConnectionOptions{
		Headers: map[string]string{"x-preprod-access": "token-123"},
		URL:     wsURL,
	})
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if res.ReusedOpenSocket {
		t.Fatal("expected ReusedOpenSocket=false on first connect")
	}

	select {
	case got := <-gotHeaderCh:
		if got != "token-123" {
			t.Fatalf("header X-Preprod-Access = %q, want token-123", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for upgrade header")
	}

	res2, err := conn.Connect(context.Background(), WebSocketConnectionOptions{URL: wsURL})
	if err != nil {
		t.Fatalf("second Connect: %v", err)
	}
	if !res2.ReusedOpenSocket {
		t.Fatal("expected ReusedOpenSocket=true on second connect")
	}

	if err := conn.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestWebSocketConnection_HeartbeatStaleTriggersConnectionLost(t *testing.T) {
	t.Parallel()

	pingCh := make(chan string, 8)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		// Deliberately never answer PING with PONG so the watchdog detects staleness.
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			select {
			case pingCh <- string(msg):
			default:
			}
		}
	}))
	defer srv.Close()

	hb := NewClobWebSocketHeartbeat(ClobWebSocketHeartbeatOptions{
		Interval: 20 * time.Millisecond,
		Stale:    50 * time.Millisecond,
	})
	conn := NewWebSocketConnection(WebSocketConnectionConstructorOptions{
		Heartbeat:        hb,
		WatchdogInterval: 15 * time.Millisecond,
	})
	defer func() { _ = conn.Close() }()

	lostCh := make(chan WebSocketCloseInfo, 1)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	if _, err := conn.Connect(context.Background(), WebSocketConnectionOptions{
		URL:              wsURL,
		OnConnectionLost: func(info WebSocketCloseInfo) { lostCh <- info },
		OnMessage:        func(json.RawMessage) {},
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	select {
	case msg := <-pingCh:
		if msg != "PING" {
			t.Fatalf("heartbeat frame = %q, want PING", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for PING heartbeat")
	}

	select {
	case <-lostCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for stale heartbeat OnConnectionLost")
	}
}

func TestReconnectScheduler_RetriesAndResetsBackoff(t *testing.T) {
	t.Parallel()

	sched := NewReconnectScheduler()
	defer sched.Stop()

	var attempts atomic.Int32
	doneCh := make(chan struct{})

	sched.Schedule(ScheduleReconnectOptions{
		DelayPolicy:     func(int) time.Duration { return 10 * time.Millisecond },
		ShouldReconnect: func() bool { return true },
		Reconnect: func() error {
			if attempts.Add(1) < 3 {
				return errors.New("temporary failure")
			}
			close(doneCh)
			return nil
		},
	})

	select {
	case <-doneCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for reconnect attempts, got %d", attempts.Load())
	}

	sched.ResetBackoff()
	if sched.IsScheduled() {
		t.Fatal("expected IsScheduled=false after ResetBackoff")
	}
}
