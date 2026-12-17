// 翻译自 packages/client/src/websockets/clob/market.ts
package clob

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"sync"
	"time"

	"github.com/Hermes8905/polymarket-go/bindings/subscriptions"
	"github.com/Hermes8905/polymarket-go/client/websockets"
	"github.com/gorilla/websocket"
)

// ClobMarketWebSocketManagerOptions configures NewClobMarketWebSocketManager (market.ts:30-33).
type ClobMarketWebSocketManagerOptions struct {
	Headers map[string]string
	URL     string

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

// ClobMarketWebSocketManager owns the shared public CLOB /ws/market WebSocket connection (market.ts:41-175).
type ClobMarketWebSocketManager struct {
	headers              map[string]string
	url                  string
	reconnectDelayPolicy func(attempt int) time.Duration

	closeMu    sync.Mutex
	closingCh  chan struct{}
	closingErr error

	connection         *websockets.WebSocketConnection
	reconnectScheduler *websockets.ReconnectScheduler
	subscriptions      *websockets.SubscriptionRegistry[websockets.MarketSubscription, subscriptions.MarketEvent, MarketServerSubscription]
}

// Compile-time check that ClobMarketWebSocketManager implements WebSocketSubscriptionManager.
var _ websockets.WebSocketSubscriptionManager[websockets.MarketSubscription, subscriptions.MarketEvent] = (*ClobMarketWebSocketManager)(nil)

// NewClobMarketWebSocketManager constructs a ClobMarketWebSocketManager (market.ts:57-60).
func NewClobMarketWebSocketManager(options ClobMarketWebSocketManagerOptions) *ClobMarketWebSocketManager {
	hb := options.Heartbeat
	if hb == nil {
		hb = websockets.NewClobWebSocketHeartbeat()
	}
	var headers map[string]string
	if len(options.Headers) > 0 {
		headers = make(map[string]string, len(options.Headers))
		maps.Copy(headers, options.Headers)
	}
	return &ClobMarketWebSocketManager{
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
			websockets.SubscriptionRegistryOptions[websockets.MarketSubscription, subscriptions.MarketEvent, MarketServerSubscription]{
				DeriveServerState: DeriveMarketServerSubscription,
			},
		),
	}
}

// Subscribe opens or reuses the shared /ws/market socket and returns an event handle (market.ts:62-73).
func (m *ClobMarketWebSocketManager) Subscribe(
	ctx context.Context,
	subscription websockets.MarketSubscription,
) (websockets.SubscriptionHandle[subscriptions.MarketEvent], error) {
	subCopy := websockets.MarketSubscription{
		Topic:                subscription.Topic,
		CustomFeatureEnabled: subscription.CustomFeatureEnabled,
	}
	if subscription.AssetIds != nil {
		subCopy.AssetIds = append([]string{}, subscription.AssetIds...)
	}
	if subscription.TokenIds != nil {
		subCopy.TokenIds = append([]string{}, subscription.TokenIds...)
	}
	res := m.subscriptions.Add(subCopy, websockets.SubscriptionRegistryAddOptions[subscriptions.MarketEvent]{
		Matches: MarketMatcherFor(subCopy),
	})

	if err := m.registerSubscriber(ctx, res.Entry, res.Change); err != nil {
		return nil, err
	}
	return websockets.CreateSubscriptionHandle(res.Entry.Subscriber.Queue, func() error {
		return m.closeSubscriber(res.Entry)
	}), nil
}

func (m *ClobMarketWebSocketManager) registerSubscriber(
	ctx context.Context,
	entry *MarketSubscriptionEntry,
	change websockets.SubscriptionRegistryChange[MarketServerSubscription],
) error {
	connRes, err := m.connect(ctx)
	if err != nil {
		_ = m.closeSubscriber(entry)
		return err
	}
	if connRes.ReusedOpenSocket {
		SyncMarketSubscription(
			func(message any) { m.connection.Send(message) },
			change.Before,
			change.After,
		)
	}
	return nil
}

func (m *ClobMarketWebSocketManager) closeSubscriber(entry *MarketSubscriptionEntry) error {
	change := m.subscriptions.Remove(entry)

	if !m.subscriptions.HasActiveSubscriptions() {
		return m.Close()
	}

	SyncMarketSubscription(
		func(message any) { m.connection.Send(message) },
		change.Before,
		change.After,
	)
	return nil
}

// Close shuts down the reconnect scheduler, ends all active subscriber handles, and closes the socket (market.ts:111-125).
func (m *ClobMarketWebSocketManager) Close() error {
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

func (m *ClobMarketWebSocketManager) shutdown() error {
	m.reconnectScheduler.Stop()
	m.subscriptions.EndAll(nil)
	return m.connection.Close()
}

func (m *ClobMarketWebSocketManager) connect(ctx context.Context) (websockets.WebSocketConnectionResult, error) {
	return m.connection.Connect(ctx, websockets.WebSocketConnectionOptions{
		OnConnectionLost: func(websockets.WebSocketCloseInfo) { m.onConnectionLost() },
		OnError:          func() { m.onConnectionError() },
		OnMessage:        func(message json.RawMessage) { m.onConnectionMessage(message) },
		OnOpen:           func(any) { m.onConnectionOpen() },
		Headers:          m.headers,
		URL:              m.url,
	})
}

func (m *ClobMarketWebSocketManager) onConnectionOpen() {
	m.reconnectScheduler.ResetBackoff()
	m.sendInitialSubscription()
}

func (m *ClobMarketWebSocketManager) onConnectionMessage(message json.RawMessage) {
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
			ev, err := subscriptions.ParseMarketEvent(item)
			if err != nil {
				continue
			}
			m.subscriptions.Dispatch(ev)
		}
		return
	}
	ev, err := subscriptions.ParseMarketEvent(trimmed)
	if err != nil {
		return
	}
	m.subscriptions.Dispatch(ev)
}

func (m *ClobMarketWebSocketManager) onConnectionLost() {
	if m.subscriptions.HasActiveSubscriptions() {
		m.scheduleReconnect()
	}
}

func (m *ClobMarketWebSocketManager) onConnectionError() {
	// Keep subscriber queues open on transport errors so the close path reconnects active handles.
}

func (m *ClobMarketWebSocketManager) sendInitialSubscription() {
	m.connection.Send(BuildMarketSubscribeMessage(m.subscriptions.ServerState()))
}

func (m *ClobMarketWebSocketManager) scheduleReconnect() {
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
