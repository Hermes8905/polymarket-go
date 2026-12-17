// 翻译自 packages/client/src/websockets/types.ts
//
// 裁剪说明：
//   - 仅保留 CLOB market 与 user WebSocket 订阅管理器接口（PublicWebSocketManagers / SecureWebSocketManagers / WebSocketSubscriptionManager）
//   - 移除 sports、perpsSubscriptions、realtime（价格流）、perpsSession、rfqQuoter 管理器类型与 WebSocketSession
//   - 为满足 Go 零循环依赖（client -> client/websockets/clob -> client/websockets），将订阅规格（MarketSubscription / UserSubscription）
//     与 SubscriptionHandle 置于本包定义，并由 client/actions/subscriptions.go 以类型别名 1:1 复导出
package websockets

import (
	"context"

	"github.com/Hermes8905/polymarket-go/bindings/subscriptions"
)

// SubscriptionTopic enumerates supported realtime subscription topics.
type SubscriptionTopic string

const (
	TopicMarket SubscriptionTopic = "market"
	TopicUser   SubscriptionTopic = "user"
)

// SubscriptionSpec is the sealed union of CLOB subscription specifications.
type SubscriptionSpec interface {
	SubscriptionTopic() SubscriptionTopic
	isSubscriptionSpec()
}

// MarketSubscription subscribes to CLOB /ws/market events for the specified asset IDs.
// AssetIds and deprecated TokenIds are mutually exclusive; when CustomFeatureEnabled is true,
// the server additionally emits MarketBestBidAskEvent, NewMarketEvent, and MarketResolvedEvent.
type MarketSubscription struct {
	Topic                SubscriptionTopic
	AssetIds             []string
	TokenIds             []string // deprecated alias of AssetIds
	CustomFeatureEnabled bool
}

func (s MarketSubscription) SubscriptionTopic() SubscriptionTopic { return s.Topic }
func (s MarketSubscription) isSubscriptionSpec()                  {}

// EffectiveAssetIDs returns AssetIds when non-nil, otherwise deprecated TokenIds.
func (s MarketSubscription) EffectiveAssetIDs() []string {
	if s.AssetIds != nil {
		return s.AssetIds
	}
	return s.TokenIds
}

// UserSubscription subscribes to authenticated CLOB /ws/user events.
// An empty or nil Markets slice subscribes to all user markets.
type UserSubscription struct {
	Topic   SubscriptionTopic
	Markets []string
}

func (s UserSubscription) SubscriptionTopic() SubscriptionTopic { return s.Topic }
func (s UserSubscription) isSubscriptionSpec()                  {}

// SubscriptionHandle provides a Go channel of typed events and idempotent Close().
// Equivalent to TS `SubscriptionHandle<TEvent> = { close(): Promise<void> } & AsyncIterable<TEvent>`.
type SubscriptionHandle[TEvent any] interface {
	// Events returns a read-only channel yielding events in FIFO order until closed.
	Events() <-chan TEvent
	// Err returns the terminal error passed to the underlying stream, if any, once Events() is closed.
	Err() error
	// Close closes the subscription. Idempotent: concurrent and subsequent calls share the same teardown result.
	Close() error
}

// WebSocketSubscriptionManager owns a single upstream WebSocket surface and exposes a typed
// Subscribe method plus an idempotent best-effort Close method (types.ts:54-58).
type WebSocketSubscriptionManager[TSpec, TEvent any] interface {
	Subscribe(ctx context.Context, subscription TSpec) (SubscriptionHandle[TEvent], error)
	Close() error
}

// PublicWebSocketManagers exposes public WebSocket subscription managers available on PublicClient (types.ts:61-77).
type PublicWebSocketManagers struct {
	ClobMarket WebSocketSubscriptionManager[MarketSubscription, subscriptions.MarketEvent]
}

// SecureWebSocketManagers exposes both public and authenticated WebSocket managers available on SecureClient (types.ts:80-91).
type SecureWebSocketManagers struct {
	PublicWebSocketManagers
	ClobUser WebSocketSubscriptionManager[UserSubscription, subscriptions.UserEvent]
}
