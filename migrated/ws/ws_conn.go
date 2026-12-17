package ws

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// DefaultWSURL is the production base WebSocket URL for Polymarket CLOB streams.
	DefaultWSURL = "wss://ws-subscriptions-clob.polymarket.com"

	defaultWSHeartbeatInterval = 5 * time.Second
	defaultWSHeartbeatTimeout  = 15 * time.Second
	defaultWSInitialBackoff    = 1 * time.Second
	defaultWSMaxBackoff        = 30 * time.Second
	defaultWSWriteTimeout      = 5 * time.Second
	defaultWSEventBuffer       = 256
	defaultMarketWSEventBuffer = 1024
)

type wsStreamHooks struct {
	label             string
	url               string
	dialer            *websocket.Dialer
	heartbeatInterval time.Duration
	heartbeatTimeout  time.Duration
	writeTimeout      time.Duration
	initialBackoff    time.Duration
	maxBackoff        time.Duration
	waitBackoff       func(ctx context.Context, d time.Duration) bool
	subCh             <-chan struct{}

	initialSubscribe func(conn *websocket.Conn) ([]string, error)
	updateSubscribe  func(conn *websocket.Conn, subscribed []string) ([]string, error)
	onReconnected    func()
	onMessage        func(payload []byte)
}

func runWSStream(ctx context.Context, h wsStreamHooks) error {
	backoff := h.initialBackoff
	needsReconnectEvent := false

	for {
		if ctx.Err() != nil {
			return nil
		}

		conn, _, err := h.dialer.DialContext(ctx, h.url, nil)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			needsReconnectEvent = true
			log.Printf("%s connect error (%s): %v (retry in %s)", h.label, h.url, err, backoff)
			if !h.waitBackoff(ctx, backoff) {
				return nil
			}
			backoff = nextWSBackoff(backoff, h.maxBackoff)
			continue
		}

		backoff = h.initialBackoff
		err = serveWSConn(ctx, conn, h, needsReconnectEvent)
		needsReconnectEvent = true
		if ctx.Err() != nil {
			return nil
		}

		log.Printf("%s disconnected (%s): %v (reconnecting in %s)", h.label, h.url, err, backoff)
		if !h.waitBackoff(ctx, backoff) {
			return nil
		}
		backoff = nextWSBackoff(backoff, h.maxBackoff)
	}
}

func serveWSConn(ctx context.Context, conn *websocket.Conn, h wsStreamHooks, emitReconnected bool) error {
	subscribed, err := h.initialSubscribe(conn)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("initial subscribe: %w", err)
	}
	if emitReconnected && h.onReconnected != nil {
		h.onReconnected()
	}

	readErrCh := make(chan error, 1)
	pongCh := make(chan struct{}, 1)
	serverPingCh := make(chan struct{}, 1)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		readWSLoop(conn, pongCh, serverPingCh, readErrCh, h.onMessage)
	}()
	defer func() {
		_ = conn.Close()
		<-readerDone
	}()

	heartbeatTicker := time.NewTicker(h.heartbeatInterval)
	defer heartbeatTicker.Stop()

	var pongTimer *time.Timer
	var pongTimeoutCh <-chan time.Time
	stopPongTimer := func() {
		if pongTimer != nil {
			if !pongTimer.Stop() {
				select {
				case <-pongTimer.C:
				default:
				}
			}
			pongTimer = nil
			pongTimeoutCh = nil
		}
	}
	defer stopPongTimer()

	for {
		select {
		case <-ctx.Done():
			_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
			_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
			return nil

		case err := <-readErrCh:
			return err

		case <-pongCh:
			stopPongTimer()

		case <-serverPingCh:
			if err := writeWSText(conn, h.writeTimeout, []byte("PONG")); err != nil {
				return fmt.Errorf("send PONG: %w", err)
			}

		case <-heartbeatTicker.C:
			if err := writeWSText(conn, h.writeTimeout, []byte("PING")); err != nil {
				return fmt.Errorf("send PING: %w", err)
			}
			if pongTimer == nil {
				pongTimer = time.NewTimer(h.heartbeatTimeout)
				pongTimeoutCh = pongTimer.C
			}

		case <-pongTimeoutCh:
			return fmt.Errorf("heartbeat PONG timeout after %s", h.heartbeatTimeout)

		case <-h.subCh:
			nextSubscribed, err := h.updateSubscribe(conn, subscribed)
			if err != nil {
				return err
			}
			subscribed = nextSubscribed
		}
	}
}

func readWSLoop(
	conn *websocket.Conn,
	pongCh chan<- struct{},
	serverPingCh chan<- struct{},
	readErrCh chan<- error,
	onMessage func([]byte),
) {
	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			select {
			case readErrCh <- err:
			default:
			}
			return
		}
		if msgType != websocket.TextMessage {
			continue
		}
		trimmed := bytes.TrimSpace(data)
		if bytes.Equal(trimmed, []byte("PONG")) {
			select {
			case pongCh <- struct{}{}:
			default:
			}
			continue
		}
		if bytes.Equal(trimmed, []byte("PING")) {
			select {
			case serverPingCh <- struct{}{}:
			default:
			}
			continue
		}
		onMessage(trimmed)
	}
}

func writeWSText(conn *websocket.Conn, writeTimeout time.Duration, payload []byte) error {
	_ = conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	return conn.WriteMessage(websocket.TextMessage, payload)
}

func normalizeWSBaseURL(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if u == "" {
		u = DefaultWSURL
	}
	for _, suffix := range []string{"/ws/user", "/ws/market", "/ws"} {
		if strings.HasSuffix(u, suffix) {
			u = strings.TrimSuffix(u, suffix)
			break
		}
	}
	return u
}

func nextWSBackoff(current, maxBackoff time.Duration) time.Duration {
	if current <= 0 {
		return defaultWSInitialBackoff
	}
	next := current * 2
	if next > maxBackoff {
		return maxBackoff
	}
	return next
}

func contextSleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func decodeFlexibleJSONString(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", err
		}
		return s, nil
	}
	if trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9') {
		var n json.Number
		if err := json.Unmarshal(trimmed, &n); err == nil {
			return n.String(), nil
		}
	}
	return "", fmt.Errorf("unsupported JSON value %s", string(trimmed))
}

// NormalizeTokenID converts either a 0x-hex or base-10 U256 token ID into its
// canonical base-10 string. Non-numeric values are returned trimmed.
func NormalizeTokenID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	n, ok := new(big.Int).SetString(trimmed, 0)
	if !ok {
		return trimmed
	}
	return n.String()
}
