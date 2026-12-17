// 翻译自 packages/client/src/websockets/clob/user.ts
package clob

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"sync"
	"time"

	bindingclob "github.com/Hermes8905/polymarket-go/bindings/clob"
	"github.com/Hermes8905/polymarket-go/bindings/subscriptions"
	"github.com/Hermes8905/polymarket-go/client/websockets"
	"github.com/gorilla/websocket"
)

// ClobUserWebSocketManagerOptions configures NewClobUserWebSocketManager (user.ts:31-35).
// Credentials are passed by value.
type ClobUserWebSocketManagerOptions struct {
	Credentials bindingclob.ApiKeyCreds
	Headers     map[string]string
	URL         string

	// Optional overrides for deterministic offline tests and client error wrapping.
	Heartbeat            websockets.WebSocketHeartbeat
	WatchdogInterval     time.Duration
	ConnectTimeout       time.Duration
	CloseTimeout         time.Duration
	Now                  func() time.Time
	Dialer               *websocket.Dialer
	ReconnectDelayPolicy func(attempt int) time.Duration
	WrapTransportError   func(message string, cause error) error
}

// ClobUserWebSocketManager owns the shared authenticated CLOB /ws/user WebSocket connection (user.ts:37-174).
type ClobUserWebSocketManager struct {
	credentials          bindingclob.ApiKeyCreds
	headers              map[string]string
	url                  string
	reconnectDelayPolicy func(attempt int) time.Duration

	closeMu    sync.Mutex
	closingCh  chan struct{}
	closingErr error

	connection         *websockets.WebSocketConnection
	reconnectScheduler *websockets.ReconnectScheduler
	subscriptions      *websockets.SubscriptionRegistry[websockets.UserSubscription, subscriptions.UserEvent, UserServerSubscription]
}

// Compile-time check that ClobUserWebSocketManager implements WebSocketSubscriptionManager.
var _ websockets.WebSocketSubscriptionManager[websockets.UserSubscription, subscriptions.UserEvent] = (*ClobUserWebSocketManager)(nil)

// NewClobUserWebSocketManager constructs a ClobUserWebSocketManager (user.ts:54-58).
func NewClobUserWebSocketManager(options ClobUserWebSocketManagerOptions) *ClobUserWebSocketManager {
	hb := options.Heartbeat
	if hb == nil {
		hb = websockets.NewClobWebSocketHeartbeat()
	}
	var headers map[string]string
	if len(options.Headers) > 0 {
		headers = make(map[string]string, len(options.Headers))
		maps.Copy(headers, options.Headers)
	}
	return &ClobUserWebSocketManager{
		credentials:          options.Credentials,
		headers:              headers,
		url:                  options.URL,
		reconnectDelayPolicy: options.ReconnectDelayPolicy,
		connection: websockets.NewWebSocketConnection(websockets.WebSocketConnectionConstructorOptions{
			Heartbeat:          hb,
			ConnectTimeout:     options.ConnectTimeout,
			CloseTimeout:       options.CloseTimeout,
			WatchdogInterval:   options.WatchdogInterval,
			Now:                options.Now,
			Dialer:             options.Dialer,
			WrapTransportError: options.WrapTransportError,
		}),
		reconnectScheduler: websockets.NewReconnectScheduler(),
		subscriptions: websockets.NewSubscriptionRegistry(
			websockets.SubscriptionRegistryOptions[websockets.UserSubscription, subscriptions.UserEvent, UserServerSubscription]{
				DeriveServerState: DeriveUserServerSubscription,
			},
		),
	}
}

// Subscribe opens or reuses the shared /ws/user socket and returns an event handle (user.ts:60-71).
func (m *ClobUserWebSocketManager) Subscribe(
	ctx context.Context,
	subscription websockets.UserSubscription,
) (websockets.SubscriptionHandle[subscriptions.UserEvent], error) {
	subCopy := websockets.UserSubscription{
		Topic:   subscription.Topic,
		Markets: append([]string(nil), subscription.Markets...),
	}
	res := m.subscriptions.Add(subCopy, websockets.SubscriptionRegistryAddOptions[subscriptions.UserEvent]{
		Matches: UserMatcherFor(subCopy),
	})

	if err := m.registerSubscriber(ctx, res.Entry, res.Change); err != nil {
		return nil, err
	}
	return websockets.CreateSubscriptionHandle(res.Entry.Subscriber.Queue, func() error {
		return m.closeSubscriber(res.Entry)
	}), nil
}

func (m *ClobUserWebSocketManager) registerSubscriber(
	ctx context.Context,
	entry *UserSubscriptionEntry,
	change websockets.SubscriptionRegistryChange[UserServerSubscription],
) error {
	connRes, err := m.connect(ctx)
	if err != nil {
		_ = m.closeSubscriber(entry)
		return err
	}
	if connRes.ReusedOpenSocket {
		SyncUserSubscription(
			func(message any) { m.connection.Send(message) },
			change.Before,
			change.After,
		)
	}
	return nil
}

func (m *ClobUserWebSocketManager) closeSubscriber(entry *UserSubscriptionEntry) error {
	change := m.subscriptions.Remove(entry)

	if !m.subscriptions.HasActiveSubscriptions() {
		return m.Close()
	}

	SyncUserSubscription(
		func(message any) { m.connection.Send(message) },
		change.Before,
		change.After,
	)
	return nil
}

// Close shuts down the reconnect scheduler, ends all active subscriber handles, and closes the socket (user.ts:109-123).
func (m *ClobUserWebSocketManager) Close() error {
	m.closeMu.Lock()
	if m.closingCh != nil {
		ch := m.closingCh
		m.closeMu.Unlock()
		<-ch
		m.closeMu.Lock()
		err := m.closingErr
		m.closeMu.Unlock()
		return err
	}
	ch := make(chan struct{})
	m.closingCh = ch
	m.closeMu.Unlock()

	err := m.shutdown()

	m.closeMu.Lock()
	m.closingErr = err
	m.closingCh = nil
	close(ch)
	m.closeMu.Unlock()
	return err
}

func (m *ClobUserWebSocketManager) shutdown() error {
	m.reconnectScheduler.Stop()
	m.subscriptions.EndAll(nil)
	return m.connection.Close()
}

func (m *ClobUserWebSocketManager) connect(ctx context.Context) (websockets.WebSocketConnectionResult, error) {
	return m.connection.Connect(ctx, websockets.WebSocketConnectionOptions{
		OnConnectionLost: func(websockets.WebSocketCloseInfo) { m.onConnectionLost() },
		OnError:          func() { m.onConnectionError() },
		OnMessage:        func(message json.RawMessage) { m.onConnectionMessage(message) },
		OnOpen: func(prepared any) {
			creds, _ := prepared.(bindingclob.ApiKeyCreds)
			m.onConnectionOpen(creds)
		},
		Prepare: func() (any, error) { return m.credentials, nil },
		Headers: m.headers,
		URL:     m.url,
	})
}

func (m *ClobUserWebSocketManager) onConnectionOpen(credentials bindingclob.ApiKeyCreds) {
	m.reconnectScheduler.ResetBackoff()
	m.sendInitialSubscription(credentials)
}

func (m *ClobUserWebSocketManager) onConnectionMessage(message json.RawMessage) {
	trimmed := bytes.TrimSpace(message)
	if len(trimmed) == 0 {
		return
	}
	if trimmed[0] == '[' {
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return
		}
		for _, item := range items {
			ev, err := subscriptions.ParseUserEvent(item)
			if err != nil {
				continue
			}
			m.subscriptions.Dispatch(ev)
		}
		return
	}
	ev, err := subscriptions.ParseUserEvent(trimmed)
	if err != nil {
		return
	}
	m.subscriptions.Dispatch(ev)
}

func (m *ClobUserWebSocketManager) onConnectionLost() {
	if m.subscriptions.HasActiveSubscriptions() {
		m.scheduleReconnect()
	}
}

func (m *ClobUserWebSocketManager) onConnectionError() {
	// Keep subscriber queues open on transport errors so the close path reconnects active handles.
}

func (m *ClobUserWebSocketManager) sendInitialSubscription(credentials bindingclob.ApiKeyCreds) {
	m.connection.Send(BuildUserSubscribeMessage(m.subscriptions.ServerState(), credentials))
}

func (m *ClobUserWebSocketManager) scheduleReconnect() {
	m.reconnectScheduler.Schedule(websockets.ScheduleReconnectOptions{
		DelayPolicy: m.reconnectDelayPolicy,
		Reconnect: func() error {
			_, err := m.connect(context.Background())
			return err
		},
		ShouldReconnect: func() bool {
			return m.subscriptions.HasActiveSubscriptions()
		},
	})
}
