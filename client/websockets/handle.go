// 翻译自 packages/client/src/websockets/handle.ts
//
// Go 依赖对应说明：
//   - 官方 TS SDK 使用 `it-pushable`（无界内存 FIFO 队列 + AsyncIterable）；
//     Go 版以 Pushable[TEvent]（无界 FIFO 切片 + 专用转发 goroutine -> 无缓冲 channel）实现：
//   - Push 非阻塞追加，永不静默丢弃有效事件，也不阻塞 WebSocket 读循环；
//   - Return（由 handle.Close 调用）立即丢弃未消费的缓冲事件并关闭 Events()，保证 Close 后不再收到事件；
//   - End（由 registry.Remove / registry.EndAll 调用）立即终止队列与转发 goroutine，避免 manager.Close 泄漏 goroutine。
package websockets

import "sync"

// Pushable is an unbounded in-memory FIFO queue delivering items onto an unbuffered channel,
// mirroring `it-pushable` in the official TypeScript SDK.
type Pushable[TEvent any] struct {
	mu       sync.Mutex
	buf      []TEvent
	head     int
	closed   bool
	returned bool
	endErr   error

	notify   chan struct{}
	abortCh  chan struct{}
	abortEnd sync.Once
	out      chan TEvent
	pumpDone chan struct{}
}

// NewPushable creates and starts a Pushable queue.
func NewPushable[TEvent any]() *Pushable[TEvent] {
	p := &Pushable[TEvent]{
		notify:   make(chan struct{}, 1),
		abortCh:  make(chan struct{}),
		out:      make(chan TEvent),
		pumpDone: make(chan struct{}),
	}
	go p.pump()
	return p
}

// Push enqueues event without blocking and without dropping valid events.
// Calls after End or Return are ignored.
func (p *Pushable[TEvent]) Push(event TEvent) {
	p.mu.Lock()
	if p.closed || p.returned {
		p.mu.Unlock()
		return
	}
	p.buf = append(p.buf, event)
	p.mu.Unlock()

	select {
	case p.notify <- struct{}{}:
	default:
	}
}

// Events returns the output channel delivering queued events in FIFO order.
func (p *Pushable[TEvent]) Events() <-chan TEvent {
	return p.out
}

// Err returns any terminal error passed to End once the stream has closed.
func (p *Pushable[TEvent]) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.endErr
}

// Return immediately terminates delivery without draining buffered events (matching queue.return() in handle.ts:13).
func (p *Pushable[TEvent]) Return() {
	p.mu.Lock()
	p.returned = true
	p.closed = true
	clear(p.buf)
	p.buf = nil
	p.head = 0
	p.mu.Unlock()

	p.abortEnd.Do(func() { close(p.abortCh) })
	<-p.pumpDone
}

// End closes the queue with an optional terminal error and stops delivery without leaking goroutines.
func (p *Pushable[TEvent]) End(err error) {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		if err != nil && p.endErr == nil {
			p.endErr = err
		}
	}
	clear(p.buf)
	p.buf = nil
	p.head = 0
	p.mu.Unlock()

	p.abortEnd.Do(func() { close(p.abortCh) })
	<-p.pumpDone
}

func (p *Pushable[TEvent]) pop() (TEvent, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.returned || p.closed || p.head >= len(p.buf) {
		var zero TEvent
		return zero, false
	}
	var zero TEvent
	ev := p.buf[p.head]
	p.buf[p.head] = zero
	p.head++
	if p.head == len(p.buf) {
		p.buf = p.buf[:0]
		p.head = 0
	} else if p.head >= 64 && p.head*2 >= len(p.buf) {
		remaining := copy(p.buf, p.buf[p.head:])
		clear(p.buf[remaining:])
		p.buf = p.buf[:remaining]
		p.head = 0
	}
	return ev, true
}

func (p *Pushable[TEvent]) pump() {
	defer close(p.pumpDone)
	defer close(p.out)

	for {
		ev, ok := p.pop()
		if ok {
			select {
			case p.out <- ev:
			case <-p.abortCh:
				return
			}
			continue
		}

		select {
		case <-p.abortCh:
			return
		case <-p.notify:
		}
	}
}

type subscriptionHandle[TEvent any] struct {
	queue             *Pushable[TEvent]
	closeSubscription func() error

	closeOnce sync.Once
	closeErr  error
}

// CreateSubscriptionHandle wraps queue and closeSubscription into an idempotent SubscriptionHandle (handle.ts:4-23).
func CreateSubscriptionHandle[TEvent any](
	queue *Pushable[TEvent],
	closeSubscription func() error,
) SubscriptionHandle[TEvent] {
	return &subscriptionHandle[TEvent]{
		queue:             queue,
		closeSubscription: closeSubscription,
	}
}

func (h *subscriptionHandle[TEvent]) Events() <-chan TEvent {
	return h.queue.Events()
}

func (h *subscriptionHandle[TEvent]) Err() error {
	return h.queue.Err()
}

func (h *subscriptionHandle[TEvent]) Close() error {
	h.closeOnce.Do(func() {
		h.queue.Return()
		if h.closeSubscription != nil {
			h.closeErr = h.closeSubscription()
		}
	})
	return h.closeErr
}
