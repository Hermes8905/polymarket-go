// 翻译自 packages/client/src/websockets/registry.ts
package websockets

import "sync"

// SubscriptionRegistrySubscriber holds a subscriber's optional event predicate and FIFO queue (registry.ts:3-6).
type SubscriptionRegistrySubscriber[TEvent any] struct {
	Matches func(event TEvent) bool
	Queue   *Pushable[TEvent]
}

// SubscriptionRegistryEntry binds a subscription spec to its subscriber state (registry.ts:8-11).
type SubscriptionRegistryEntry[TSubscription, TEvent any] struct {
	Subscription TSubscription
	Subscriber   SubscriptionRegistrySubscriber[TEvent]
}

// SubscriptionRegistryChange captures the derived server state before and after a registry mutation (registry.ts:13-16).
type SubscriptionRegistryChange[TState any] struct {
	Before TState
	After  TState
}

// SubscriptionRegistryAddOptions configures subscriber filtering during Add (registry.ts:18-20).
type SubscriptionRegistryAddOptions[TEvent any] struct {
	Matches func(event TEvent) bool
}

// SubscriptionRegistryAddResult is returned by SubscriptionRegistry.Add (registry.ts:22-25).
type SubscriptionRegistryAddResult[TSubscription, TEvent, TState any] struct {
	Change SubscriptionRegistryChange[TState]
	Entry  *SubscriptionRegistryEntry[TSubscription, TEvent]
}

// DeriveServerStateFunc computes the connection-level server subscription state from active entries (registry.ts:27-29).
type DeriveServerStateFunc[TSubscription, TEvent, TState any] func(
	entries []*SubscriptionRegistryEntry[TSubscription, TEvent],
) TState

// SubscriptionRegistryOptions configures NewSubscriptionRegistry (registry.ts:31-33).
type SubscriptionRegistryOptions[TSubscription, TEvent, TState any] struct {
	DeriveServerState DeriveServerStateFunc[TSubscription, TEvent, TState]
}

// SubscriptionRegistry tracks active subscribers on a shared WebSocket connection, derives
// connection-level server subscription state on mutations, and fans out matching events (registry.ts:35-112).
type SubscriptionRegistry[TSubscription, TEvent, TServerState any] struct {
	mu                sync.RWMutex
	entries           []*SubscriptionRegistryEntry[TSubscription, TEvent]
	deriveServerState DeriveServerStateFunc[TSubscription, TEvent, TServerState]
}

// NewSubscriptionRegistry constructs a SubscriptionRegistry with an optional state derivation function.
func NewSubscriptionRegistry[TSubscription, TEvent, TServerState any](
	options ...SubscriptionRegistryOptions[TSubscription, TEvent, TServerState],
) *SubscriptionRegistry[TSubscription, TEvent, TServerState] {
	var derive DeriveServerStateFunc[TSubscription, TEvent, TServerState]
	if len(options) > 0 && options[0].DeriveServerState != nil {
		derive = options[0].DeriveServerState
	} else {
		derive = func([]*SubscriptionRegistryEntry[TSubscription, TEvent]) TServerState {
			var zero TServerState
			return zero
		}
	}
	return &SubscriptionRegistry[TSubscription, TEvent, TServerState]{
		deriveServerState: derive,
	}
}

// Add registers a new subscriber and returns the created entry plus before/after derived server state (registry.ts:56-71).
func (r *SubscriptionRegistry[TSubscription, TEvent, TServerState]) Add(
	subscription TSubscription,
	options ...SubscriptionRegistryAddOptions[TEvent],
) SubscriptionRegistryAddResult[TSubscription, TEvent, TServerState] {
	subscriber := SubscriptionRegistrySubscriber[TEvent]{
		Queue: NewPushable[TEvent](),
	}
	if len(options) > 0 && options[0].Matches != nil {
		subscriber.Matches = options[0].Matches
	}
	entry := &SubscriptionRegistryEntry[TSubscription, TEvent]{
		Subscription: subscription,
		Subscriber:   subscriber,
	}

	r.mu.Lock()
	before := r.deriveServerState(r.entries)
	r.entries = append(r.entries, entry)
	after := r.deriveServerState(r.entries)
	r.mu.Unlock()

	return SubscriptionRegistryAddResult[TSubscription, TEvent, TServerState]{
		Change: SubscriptionRegistryChange[TServerState]{
			Before: before,
			After:  after,
		},
		Entry: entry,
	}
}

// Remove unregisters entry, ends its queue, and returns before/after derived server state (registry.ts:81-88).
func (r *SubscriptionRegistry[TSubscription, TEvent, TServerState]) Remove(
	entry *SubscriptionRegistryEntry[TSubscription, TEvent],
) SubscriptionRegistryChange[TServerState] {
	r.mu.Lock()
	before := r.deriveServerState(r.entries)
	for i, cur := range r.entries {
		if cur == entry {
			copy(r.entries[i:], r.entries[i+1:])
			r.entries[len(r.entries)-1] = nil
			r.entries = r.entries[:len(r.entries)-1]
			break
		}
	}
	after := r.deriveServerState(r.entries)
	r.mu.Unlock()

	if entry != nil && entry.Subscriber.Queue != nil {
		entry.Subscriber.Queue.End(nil)
	}
	return SubscriptionRegistryChange[TServerState]{
		Before: before,
		After:  after,
	}
}

// Dispatch fans out event to every subscriber whose predicate matches (or has no predicate) (registry.ts:90-96).
func (r *SubscriptionRegistry[TSubscription, TEvent, TServerState]) Dispatch(event TEvent) {
	r.mu.RLock()
	snapshot := make([]*SubscriptionRegistryEntry[TSubscription, TEvent], len(r.entries))
	copy(snapshot, r.entries)
	r.mu.RUnlock()

	for _, entry := range snapshot {
		if entry.Subscriber.Matches == nil || entry.Subscriber.Matches(event) {
			entry.Subscriber.Queue.Push(event)
		}
	}
}

// HasActiveSubscriptions reports whether at least one subscriber is currently registered (registry.ts:98-100).
func (r *SubscriptionRegistry[TSubscription, TEvent, TServerState]) HasActiveSubscriptions() bool {
	r.mu.RLock()
	n := len(r.entries)
	r.mu.RUnlock()
	return n > 0
}

// EndAll ends all registered subscriber queues with err and clears the registry (registry.ts:102-107).
func (r *SubscriptionRegistry[TSubscription, TEvent, TServerState]) EndAll(err error) {
	r.mu.Lock()
	entries := r.entries
	r.entries = nil
	r.mu.Unlock()

	for _, entry := range entries {
		if entry.Subscriber.Queue != nil {
			entry.Subscriber.Queue.End(err)
		}
	}
}

// ServerState derives the current connection-level server subscription state (registry.ts:109-111).
func (r *SubscriptionRegistry[TSubscription, TEvent, TServerState]) ServerState() TServerState {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.deriveServerState(r.entries)
}
