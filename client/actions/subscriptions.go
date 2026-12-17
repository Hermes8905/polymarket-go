// 翻译自 packages/client/src/actions/subscriptions.ts
//
// 裁剪说明：
//   - 保留 CLOB market 与 user 主题订阅（MarketSubscription / UserSubscription / SubscriptionHandle / Subscribe / SubscribeErrorGuard）
//   - 移除 sports、perps.*（trades/bbo/book/candles/tickers/statistics）、prices.*（crypto/equity/twap）主题订阅与 price-subscriptions.ts 依赖
//   - Go 依赖对应：官方 TS SDK 使用 `it-merge` 合并多个异步迭代句柄；Go 版以扇入 goroutine 合并多个 SubscriptionHandle 的 Events() channel，
//     保持幂等 Close() 且不静默丢弃事件
package actions

import (
	"context"
	"sync"

	"github.com/Hermes8905/polymarket-go/bindings/subscriptions"
	"github.com/Hermes8905/polymarket-go/client"
	"github.com/Hermes8905/polymarket-go/client/websockets"
	"github.com/Hermes8905/polymarket-go/types"
)

// Event types re-exported from bindings/subscriptions for consumer convenience (subscriptions.ts:57-70).
type (
	CustomMarketEvent   = subscriptions.CustomMarketEvent
	MarketEvent         = subscriptions.MarketEvent
	StandardMarketEvent = subscriptions.StandardMarketEvent
	UserEvent           = subscriptions.UserEvent
	RealtimeEvent       = subscriptions.RealtimeEvent
)

// Subscription spec and handle types re-exported from client/websockets (subscriptions.ts:91-121, 356-363).
type (
	SubscriptionTopic              = websockets.SubscriptionTopic
	SubscriptionSpec               = websockets.SubscriptionSpec
	MarketSubscription             = websockets.MarketSubscription
	UserSubscription               = websockets.UserSubscription
	SubscriptionHandle[TEvent any] = websockets.SubscriptionHandle[TEvent]
)

const (
	TopicMarket = websockets.TopicMarket
	TopicUser   = websockets.TopicUser
)

// SubscribeErrorGuard matches documented subscription errors (subscriptions.ts:365-375).
var SubscribeErrorGuard = client.MakeErrorGuard(
	client.IsErrorType[*client.TransportError](),
	client.IsErrorType[*client.UserInputError](),
	client.IsErrorType[*client.RequestRejectedError](),
	client.IsErrorType[*client.ConnectionLostError](),
)

// Subscribe opens one or more realtime subscriptions on c, validates the entire batch before
// opening any sockets, rolls back opened handles if any subscription fails, and returns a
// merged SubscriptionHandle yielding events from all requested specs (subscriptions.ts:446-493).
func Subscribe(
	ctx context.Context,
	c client.Client,
	specs []SubscriptionSpec,
) (SubscriptionHandle[RealtimeEvent], error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	if sc, ok := c.(*client.SecureClient); ok {
		if err := sc.CheckActive(); err != nil {
			return nil, err
		}
	}

	// Validate the entire batch before opening any subscriptions (subscriptions.ts:462-479).
	for idx, spec := range specs {
		if err := validateSubscriptionSpec(idx, spec); err != nil {
			return nil, err
		}
	}

	if len(specs) == 0 {
		return mergedSubscription[RealtimeEvent](nil), nil
	}

	type subResult struct {
		handle SubscriptionHandle[RealtimeEvent]
		err    error
	}
	results := make([]subResult, len(specs))
	var wg sync.WaitGroup
	for i, spec := range specs {
		wg.Add(1)
		go func(idx int, s SubscriptionSpec) {
			defer wg.Done()
			h, err := subscribeOne(ctx, c, s)
			results[idx] = subResult{handle: h, err: err}
		}(i, spec)
	}
	wg.Wait()

	var (
		handles  []SubscriptionHandle[RealtimeEvent]
		firstErr error
	)
	for _, r := range results {
		if r.err != nil {
			if firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		if r.handle != nil {
			handles = append(handles, r.handle)
		}
	}
	if firstErr != nil {
		var closeWG sync.WaitGroup
		for _, h := range handles {
			closeWG.Add(1)
			go func(handle SubscriptionHandle[RealtimeEvent]) {
				defer closeWG.Done()
				_ = handle.Close()
			}(h)
		}
		closeWG.Wait()
		return nil, firstErr
	}

	return mergedSubscription(handles), nil
}

func validateSubscriptionSpec(idx int, spec SubscriptionSpec) error {
	if spec == nil {
		return client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "invalid_type",
				Message: "Expected subscription object",
				Path:    []any{idx},
			}},
		})
	}
	switch s := spec.(type) {
	case MarketSubscription:
		if s.Topic != TopicMarket {
			return client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "invalid_value",
					Message: "Expected topic \"market\"",
					Path:    []any{idx, "topic"},
				}},
			})
		}
		if s.AssetIds != nil && s.TokenIds != nil {
			return client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: "assetIds and tokenIds are mutually exclusive",
					Path:    []any{idx, "tokenIds"},
				}},
			})
		}
		if s.AssetIds == nil && s.TokenIds == nil {
			return client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: "Expected assetIds or tokenIds",
					Path:    []any{idx, "assetIds"},
				}},
			})
		}
		return nil
	case UserSubscription:
		if s.Topic != TopicUser {
			return client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "invalid_value",
					Message: "Expected topic \"user\"",
					Path:    []any{idx, "topic"},
				}},
			})
		}
		return nil
	default:
		return client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "invalid_value",
				Message: "Unsupported subscription topic",
				Path:    []any{idx, "topic"},
			}},
		})
	}
}

func subscribeOne(
	ctx context.Context,
	c client.Client,
	spec SubscriptionSpec,
) (SubscriptionHandle[RealtimeEvent], error) {
	switch s := spec.(type) {
	case MarketSubscription:
		mgr := c.PublicWebSockets().ClobMarket
		if mgr == nil {
			return nil, types.NewInvariantError("clobMarket WebSocket manager is not configured")
		}
		h, err := mgr.Subscribe(ctx, s)
		if err != nil {
			return nil, err
		}
		return adaptHandle(h, func(ev MarketEvent) RealtimeEvent { return ev }), nil
	case UserSubscription:
		if err := types.Invariant(c.IsSecureClient(), "A 'user' subscription requires a secure client instance."); err != nil {
			return nil, err
		}
		sc, ok := c.(*client.SecureClient)
		if !ok {
			return nil, types.NewInvariantError("A 'user' subscription requires a secure client instance.")
		}
		mgr := sc.WebSockets().ClobUser
		if mgr == nil {
			return nil, types.NewInvariantError("clobUser WebSocket manager is not configured")
		}
		h, err := mgr.Subscribe(ctx, s)
		if err != nil {
			return nil, err
		}
		return adaptHandle(h, func(ev UserEvent) RealtimeEvent { return ev }), nil
	default:
		return nil, client.NewUserInputError("Unsupported subscription topic")
	}
}

type mappedHandle[TSrc, TDst any] struct {
	src       SubscriptionHandle[TSrc]
	out       chan TDst
	stopCh    chan struct{}
	doneCh    chan struct{}
	closeOnce sync.Once
	closeErr  error
}

func adaptHandle[TSrc, TDst any](src SubscriptionHandle[TSrc], convert func(TSrc) TDst) SubscriptionHandle[TDst] {
	mh := &mappedHandle[TSrc, TDst]{
		src:    src,
		out:    make(chan TDst),
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
	go func() {
		defer close(mh.doneCh)
		defer close(mh.out)
		for {
			select {
			case <-mh.stopCh:
				return
			case ev, ok := <-mh.src.Events():
				if !ok {
					return
				}
				select {
				case mh.out <- convert(ev):
				case <-mh.stopCh:
					return
				}
			}
		}
	}()
	return mh
}

func (m *mappedHandle[TSrc, TDst]) Events() <-chan TDst { return m.out }
func (m *mappedHandle[TSrc, TDst]) Err() error          { return m.src.Err() }

func (m *mappedHandle[TSrc, TDst]) Close() error {
	m.closeOnce.Do(func() {
		close(m.stopCh)
		m.closeErr = m.src.Close()
		<-m.doneCh
	})
	return m.closeErr
}

type mergedHandle[TEvent any] struct {
	children  []SubscriptionHandle[TEvent]
	out       chan TEvent
	stopCh    chan struct{}
	doneCh    chan struct{}
	errMu     sync.Mutex
	streamErr error
	closeOnce sync.Once
	closeErr  error
}

// mergedSubscription merges child handles into a single SubscriptionHandle with idempotent Close() (subscriptions.ts:527-553).
func mergedSubscription[TEvent any](children []SubscriptionHandle[TEvent]) SubscriptionHandle[TEvent] {
	out := make(chan TEvent)
	doneCh := make(chan struct{})
	if len(children) == 0 {
		close(out)
		close(doneCh)
		return &mergedHandle[TEvent]{
			out:    out,
			stopCh: make(chan struct{}),
			doneCh: doneCh,
		}
	}
	mh := &mergedHandle[TEvent]{
		children: append([]SubscriptionHandle[TEvent](nil), children...),
		out:      out,
		stopCh:   make(chan struct{}),
		doneCh:   doneCh,
	}

	var wg sync.WaitGroup
	for _, child := range mh.children {
		wg.Add(1)
		go func(ch SubscriptionHandle[TEvent]) {
			defer wg.Done()
			for {
				select {
				case <-mh.stopCh:
					return
				case ev, ok := <-ch.Events():
					if !ok {
						if err := ch.Err(); err != nil {
							mh.errMu.Lock()
							if mh.streamErr == nil {
								mh.streamErr = err
							}
							mh.errMu.Unlock()
						}
						return
					}
					select {
					case mh.out <- ev:
					case <-mh.stopCh:
						return
					}
				}
			}
		}(child)
	}
	go func() {
		wg.Wait()
		close(mh.out)
		close(mh.doneCh)
	}()
	return mh
}

func (m *mergedHandle[TEvent]) Events() <-chan TEvent { return m.out }

func (m *mergedHandle[TEvent]) Err() error {
	m.errMu.Lock()
	defer m.errMu.Unlock()
	return m.streamErr
}

func (m *mergedHandle[TEvent]) Close() error {
	m.closeOnce.Do(func() {
		close(m.stopCh)
		var wg sync.WaitGroup
		var errMu sync.Mutex
		for _, child := range m.children {
			wg.Add(1)
			go func(ch SubscriptionHandle[TEvent]) {
				defer wg.Done()
				if err := ch.Close(); err != nil {
					errMu.Lock()
					if m.closeErr == nil {
						m.closeErr = err
					}
					errMu.Unlock()
				}
			}(child)
		}
		wg.Wait()
		<-m.doneCh
	})
	return m.closeErr
}
