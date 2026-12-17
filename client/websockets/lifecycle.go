// 翻译自 packages/client/src/websockets/lifecycle.ts
//
// 说明：
//   - 传输层采用 github.com/gorilla/websocket 对应浏览器/Node WebSocket API
//   - WebSocketKnownCloseCode / WebSocketCloseCode 置于本包定义，并由 client/errors.go 以类型别名复导出以保持零循环依赖
package websockets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Hermes8905/polymarket-go/types"
	"github.com/gorilla/websocket"
)

const (
	// DefaultHeartbeatWatchdogInterval is the default heartbeat staleness check interval (5s, lifecycle.ts:18).
	DefaultHeartbeatWatchdogInterval = 5 * time.Second
	// DefaultReconnectBaseDelay is the default base delay for exponential reconnect backoff (250ms, lifecycle.ts:19).
	DefaultReconnectBaseDelay = 250 * time.Millisecond
	// DefaultReconnectMaxDelay is the default maximum reconnect backoff delay (30s, lifecycle.ts:20).
	DefaultReconnectMaxDelay = 30 * time.Second

	defaultWriteTimeout = 10 * time.Second
	defaultCloseTimeout = 2 * time.Second
)

// WebSocketKnownCloseCode enumerates RFC 6455 / IANA WebSocket close codes (errors.ts:120-135).
type WebSocketKnownCloseCode int

const (
	WebSocketCloseNormalClosure       WebSocketKnownCloseCode = 1000
	WebSocketCloseGoingAway           WebSocketKnownCloseCode = 1001
	WebSocketCloseProtocolError       WebSocketKnownCloseCode = 1002
	WebSocketCloseUnsupportedData     WebSocketKnownCloseCode = 1003
	WebSocketCloseNoStatusReceived    WebSocketKnownCloseCode = 1005
	WebSocketCloseAbnormalClosure     WebSocketKnownCloseCode = 1006
	WebSocketCloseInvalidFramePayload WebSocketKnownCloseCode = 1007
	WebSocketClosePolicyViolation     WebSocketKnownCloseCode = 1008
	WebSocketCloseMessageTooBig       WebSocketKnownCloseCode = 1009
	WebSocketCloseInternalError       WebSocketKnownCloseCode = 1011
	WebSocketCloseServiceRestart      WebSocketKnownCloseCode = 1012
	WebSocketCloseTryAgainLater       WebSocketKnownCloseCode = 1013
)

// WebSocketCloseCode represents a standard or application-defined WebSocket close code (errors.ts:142).
type WebSocketCloseCode = WebSocketKnownCloseCode

// WebSocketHeartbeat drives keepalive frames and staleness detection on an open socket (lifecycle.ts:11-16).
type WebSocketHeartbeat interface {
	HandleMessage(message string) bool
	IsStale(now time.Time) bool
	Start(send func(message string))
	Stop()
}

// ScheduleReconnectOptions configures ReconnectScheduler.Schedule (lifecycle.ts:22-26).
type ScheduleReconnectOptions struct {
	DelayPolicy     func(attempt int) time.Duration
	ShouldReconnect func() bool
	Reconnect       func() error
}

// WebSocketCloseInfo describes why a WebSocket connection closed (lifecycle.ts:28-31).
type WebSocketCloseInfo struct {
	Code   WebSocketCloseCode
	Reason string
}

// WebSocketConnectionOptions configures WebSocketConnection.Connect (lifecycle.ts:33-41).
type WebSocketConnectionOptions struct {
	Headers          map[string]string
	OnConnectionLost func(info WebSocketCloseInfo)
	OnError          func()
	OnMessage        func(message json.RawMessage)
	OnOpen           func(prepared any)
	Prepare          func() (any, error)
	URL              string
}

// WebSocketConnectionResult reports whether Connect reused an already-open socket (lifecycle.ts:43-45).
type WebSocketConnectionResult struct {
	ReusedOpenSocket bool
}

// WebSocketConnectionConstructorOptions configures NewWebSocketConnection (lifecycle.ts:47-51).
type WebSocketConnectionConstructorOptions struct {
	Heartbeat          WebSocketHeartbeat
	ConnectTimeout     time.Duration
	CloseTimeout       time.Duration
	WatchdogInterval   time.Duration
	Now                func() time.Time
	Dialer             *websocket.Dialer
	WrapTransportError func(message string, cause error) error
}

// ReconnectScheduler schedules jittered exponential-backoff reconnection attempts (lifecycle.ts:53-99).
type ReconnectScheduler struct {
	mu      sync.Mutex
	timer   *time.Timer
	attempt int
	gen     uint64
}

// NewReconnectScheduler constructs a ReconnectScheduler.
func NewReconnectScheduler() *ReconnectScheduler {
	return &ReconnectScheduler{}
}

// IsScheduled reports whether a reconnect timer is currently pending (lifecycle.ts:57-59).
func (s *ReconnectScheduler) IsScheduled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.timer != nil
}

// Schedule arms a single reconnect timer when none is scheduled and ShouldReconnect returns true (lifecycle.ts:61-77).
func (s *ReconnectScheduler) Schedule(options ScheduleReconnectOptions) {
	if options.ShouldReconnect == nil || options.Reconnect == nil {
		return
	}

	s.mu.Lock()
	if s.timer != nil || !options.ShouldReconnect() {
		s.mu.Unlock()
		return
	}

	var delay time.Duration
	if options.DelayPolicy != nil {
		delay = options.DelayPolicy(s.attempt)
	} else {
		delay = reconnectDelay(s.attempt, DefaultReconnectBaseDelay, DefaultReconnectMaxDelay)
	}
	if delay < 0 {
		delay = 0
	}
	s.attempt++
	s.gen++
	gen := s.gen
	s.timer = time.AfterFunc(delay, func() {
		s.mu.Lock()
		if s.gen != gen {
			s.mu.Unlock()
			return
		}
		s.timer = nil
		s.mu.Unlock()
		s.reconnect(options)
	})
	s.mu.Unlock()
}

// Stop cancels any pending reconnect timer (lifecycle.ts:79-84).
func (s *ReconnectScheduler) Stop() {
	s.mu.Lock()
	s.gen++
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.mu.Unlock()
}

// ResetBackoff resets the attempt counter and cancels any pending reconnect timer (lifecycle.ts:86-89).
func (s *ReconnectScheduler) ResetBackoff() {
	s.mu.Lock()
	s.attempt = 0
	s.gen++
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.mu.Unlock()
}

func (s *ReconnectScheduler) reconnect(options ScheduleReconnectOptions) {
	if !options.ShouldReconnect() {
		return
	}
	if err := options.Reconnect(); err != nil {
		s.Schedule(options)
	}
}

func reconnectDelay(attempt int, base, maxDelay time.Duration) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	exp := base
	for i := 0; i < attempt && exp < maxDelay; i++ {
		if exp > maxDelay/2 {
			exp = maxDelay
			break
		}
		exp *= 2
	}
	if exp > maxDelay {
		exp = maxDelay
	}
	return time.Duration(rand.Float64() * float64(exp))
}

type activeSocket struct {
	raw      *websocket.Conn
	writeMu  sync.Mutex
	closed   atomic.Bool
	readDone chan struct{}
}

func (a *activeSocket) writeText(msg string) bool {
	if a.closed.Load() {
		return false
	}
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	if a.closed.Load() {
		return false
	}
	_ = a.raw.SetWriteDeadline(time.Now().Add(defaultWriteTimeout))
	return a.raw.WriteMessage(websocket.TextMessage, []byte(msg)) == nil
}

func (a *activeSocket) closeSocket() {
	a.closed.Store(true)
	a.writeMu.Lock()
	_ = a.raw.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
		time.Now().Add(500*time.Millisecond),
	)
	a.writeMu.Unlock()
	_ = a.raw.Close()
}

type dialAttempt struct {
	done   chan struct{}
	cancel context.CancelFunc
	err    error
}

// WebSocketConnection manages a single WebSocket lifecycle with heartbeat monitoring,
// shared in-flight dialing, JSON decoding, and clean shutdown (lifecycle.ts:101-289).
type WebSocketConnection struct {
	heartbeat          WebSocketHeartbeat
	connectTimeout     time.Duration
	closeTimeout       time.Duration
	watchdogInterval   time.Duration
	now                func() time.Time
	dialer             *websocket.Dialer
	wrapTransportError func(message string, cause error) error

	stateMu      sync.Mutex
	socket       *activeSocket
	connecting   *dialAttempt
	watchdogStop chan struct{}
}

// NewWebSocketConnection constructs a WebSocketConnection (lifecycle.ts:110-114).
func NewWebSocketConnection(options ...WebSocketConnectionConstructorOptions) *WebSocketConnection {
	var opts WebSocketConnectionConstructorOptions
	if len(options) > 0 {
		opts = options[0]
	}
	watchdogInterval := opts.WatchdogInterval
	if watchdogInterval <= 0 {
		watchdogInterval = DefaultHeartbeatWatchdogInterval
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	dialer := opts.Dialer
	if dialer == nil {
		dialer = websocket.DefaultDialer
	}
	wrapErr := opts.WrapTransportError
	if wrapErr == nil {
		wrapErr = defaultWrapTransportError
	}
	return &WebSocketConnection{
		heartbeat:          opts.Heartbeat,
		connectTimeout:     opts.ConnectTimeout,
		closeTimeout:       opts.CloseTimeout,
		watchdogInterval:   watchdogInterval,
		now:                nowFn,
		dialer:             dialer,
		wrapTransportError: wrapErr,
	}
}

func defaultWrapTransportError(message string, cause error) error {
	return &types.BasePolymarketError{
		Name:    "TransportError",
		Message: message,
		Cause:   cause,
	}
}

// Connect opens a WebSocket or reuses an already-open socket / shared in-flight dial (lifecycle.ts:116-136).
func (c *WebSocketConnection) Connect(
	ctx context.Context,
	options WebSocketConnectionOptions,
) (WebSocketConnectionResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	c.stateMu.Lock()
	if c.connecting != nil {
		attempt := c.connecting
		c.stateMu.Unlock()
		select {
		case <-attempt.done:
			if attempt.err != nil {
				return WebSocketConnectionResult{}, attempt.err
			}
			return WebSocketConnectionResult{ReusedOpenSocket: false}, nil
		case <-ctx.Done():
			return WebSocketConnectionResult{}, c.wrapTransportError("WebSocket connection did not open.", ctx.Err())
		}
	}
	if c.socket != nil && !c.socket.closed.Load() {
		c.stateMu.Unlock()
		return WebSocketConnectionResult{ReusedOpenSocket: true}, nil
	}
	if c.socket != nil {
		c.clearCurrentSocketLocked(c.socket)
	}

	dialCtx, dialCancel := context.WithCancel(ctx)
	if c.connectTimeout > 0 {
		var timeoutCancel context.CancelFunc
		dialCtx, timeoutCancel = context.WithTimeout(dialCtx, c.connectTimeout)
		origCancel := dialCancel
		dialCancel = func() {
			timeoutCancel()
			origCancel()
		}
	}
	attempt := &dialAttempt{
		done:   make(chan struct{}),
		cancel: dialCancel,
	}
	c.connecting = attempt
	c.stateMu.Unlock()

	err := c.open(dialCtx, attempt, options)
	dialCancel()

	c.stateMu.Lock()
	if c.connecting == attempt {
		c.connecting = nil
	}
	attempt.err = err
	close(attempt.done)
	c.stateMu.Unlock()

	if err != nil {
		return WebSocketConnectionResult{}, err
	}
	return WebSocketConnectionResult{ReusedOpenSocket: false}, nil
}

// Send marshals message to JSON and transmits it as a WebSocket text frame (lifecycle.ts:138-140).
func (c *WebSocketConnection) Send(message any) bool {
	payload, err := json.Marshal(message)
	if err != nil {
		return false
	}
	return c.sendRaw(string(payload))
}

func (c *WebSocketConnection) sendRaw(message string) bool {
	c.stateMu.Lock()
	sock := c.socket
	c.stateMu.Unlock()
	if sock == nil {
		return false
	}
	return sock.writeText(message)
}

// Close cancels any in-flight dial, stops heartbeats, closes the open socket, and waits for its reader to exit (lifecycle.ts:150-173).
func (c *WebSocketConnection) Close() error {
	c.stateMu.Lock()
	inFlight := c.connecting
	sock := c.socket
	c.connecting = nil
	c.socket = nil
	c.stopHeartbeatLocked()
	c.stateMu.Unlock()

	if inFlight != nil {
		inFlight.cancel()
		waitChWithTimeout(inFlight.done, c.effectiveCloseTimeout())
	}

	if sock != nil {
		sock.closeSocket()
		waitChWithTimeout(sock.readDone, c.effectiveCloseTimeout())
	}
	return nil
}

func (c *WebSocketConnection) effectiveCloseTimeout() time.Duration {
	if c.closeTimeout > 0 {
		return c.closeTimeout
	}
	return defaultCloseTimeout
}

func waitChWithTimeout(ch <-chan struct{}, timeout time.Duration) {
	select {
	case <-ch:
		return
	default:
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ch:
	case <-timer.C:
	}
}

func (c *WebSocketConnection) open(
	dialCtx context.Context,
	attempt *dialAttempt,
	options WebSocketConnectionOptions,
) error {
	var prepared any
	if options.Prepare != nil {
		var err error
		prepared, err = options.Prepare()
		if err != nil {
			return err
		}
	}

	var reqHeaders http.Header
	if len(options.Headers) > 0 {
		reqHeaders = make(http.Header, len(options.Headers))
		for k, v := range options.Headers {
			reqHeaders.Set(k, v)
		}
	}

	rawConn, resp, err := c.dialer.DialContext(dialCtx, options.URL, reqHeaders)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return c.wrapTransportError("WebSocket connection did not open.", err)
		}
		return c.wrapTransportError(fmt.Sprintf("WebSocket connection failed: %s", options.URL), err)
	}

	sock := &activeSocket{
		raw:      rawConn,
		readDone: make(chan struct{}),
	}

	c.stateMu.Lock()
	// Close() may have raced with DialContext completing; abort cleanly if detached.
	if c.connecting != attempt {
		c.stateMu.Unlock()
		_ = rawConn.Close()
		close(sock.readDone)
		return c.wrapTransportError("WebSocket connection did not open.", context.Canceled)
	}
	c.socket = sock
	c.startHeartbeatLocked(sock)
	c.stateMu.Unlock()

	if options.OnOpen != nil {
		options.OnOpen(prepared)
	}

	go c.readLoop(sock, options)
	return nil
}

func (c *WebSocketConnection) readLoop(sock *activeSocket, options WebSocketConnectionOptions) {
	defer close(sock.readDone)

	for {
		msgType, payload, err := sock.raw.ReadMessage()
		if err != nil {
			c.stateMu.Lock()
			isCurrent := c.socket == sock
			if isCurrent {
				c.clearCurrentSocketLocked(sock)
			}
			c.stateMu.Unlock()

			if !isCurrent {
				return
			}

			if options.OnError != nil {
				options.OnError()
			}

			info := WebSocketCloseInfo{
				Code: WebSocketCloseNoStatusReceived,
			}
			var closeErr *websocket.CloseError
			if errors.As(err, &closeErr) {
				if closeErr.Code != 0 {
					info.Code = WebSocketCloseCode(closeErr.Code)
				}
				info.Reason = closeErr.Text
			} else {
				info.Code = WebSocketCloseAbnormalClosure
			}
			if options.OnConnectionLost != nil {
				options.OnConnectionLost(info)
			}
			return
		}

		c.stateMu.Lock()
		isCurrent := c.socket == sock
		c.stateMu.Unlock()
		if !isCurrent {
			return
		}

		if msgType != websocket.TextMessage && msgType != websocket.BinaryMessage {
			continue
		}

		if c.heartbeat != nil && c.heartbeat.HandleMessage(string(payload)) {
			continue
		}

		if !json.Valid(payload) {
			continue
		}

		if options.OnMessage != nil {
			cp := make(json.RawMessage, len(payload))
			copy(cp, payload)
			options.OnMessage(cp)
		}
	}
}

func (c *WebSocketConnection) clearCurrentSocketLocked(expected *activeSocket) {
	if c.socket != expected {
		return
	}
	c.stopHeartbeatLocked()
	c.socket = nil
}

func (c *WebSocketConnection) startHeartbeatLocked(sock *activeSocket) {
	c.stopHeartbeatLocked()
	hb := c.heartbeat
	if hb == nil {
		return
	}

	hb.Start(func(message string) {
		c.sendRaw(message)
	})

	stopCh := make(chan struct{})
	c.watchdogStop = stopCh
	interval := c.watchdogInterval
	nowFn := c.now

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				if !hb.IsStale(nowFn()) {
					continue
				}
				c.stateMu.Lock()
				cur := c.socket
				c.stateMu.Unlock()
				if cur == sock && !sock.closed.Load() {
					// Close the underlying connection while leaving c.socket attached so
					// readLoop observes the disconnect and triggers OnConnectionLost -> reconnect.
					sock.closeSocket()
					return
				}
			}
		}
	}()
}

func (c *WebSocketConnection) stopHeartbeatLocked() {
	if c.watchdogStop != nil {
		close(c.watchdogStop)
		c.watchdogStop = nil
	}
	if c.heartbeat != nil {
		c.heartbeat.Stop()
	}
}
