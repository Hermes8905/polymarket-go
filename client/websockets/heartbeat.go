// 翻译自 packages/client/src/websockets/heartbeat.ts
//
// 裁剪说明：
//   - 仅保留 ClobWebSocketHeartbeat（PING / PONG 文本心跳与超时检测）
//   - 移除 SportsWebSocketHeartbeat、PerpsWebSocketHeartbeat、PolyboltWebSocketHeartbeat
package websockets

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	// ClobHeartbeatInterval is the default CLOB WebSocket PING interval (10s, heartbeat.ts:4).
	ClobHeartbeatInterval = 10 * time.Second
	// ClobHeartbeatStale is the default CLOB WebSocket PONG staleness threshold (30s, heartbeat.ts:5).
	ClobHeartbeatStale = 30 * time.Second
)

// ClobWebSocketHeartbeatOptions configures optional overrides for ClobWebSocketHeartbeat.
type ClobWebSocketHeartbeatOptions struct {
	Interval time.Duration
	Stale    time.Duration
	Now      func() time.Time
}

// ClobWebSocketHeartbeat sends text "PING" frames on a fixed interval and tracks "PONG" replies (heartbeat.ts:10-38).
type ClobWebSocketHeartbeat struct {
	interval time.Duration
	stale    time.Duration
	now      func() time.Time

	lastPongAt atomic.Int64 // unix milliseconds

	mu     sync.Mutex
	stopCh chan struct{}
}

// NewClobWebSocketHeartbeat constructs a ClobWebSocketHeartbeat with official 10s/30s defaults.
func NewClobWebSocketHeartbeat(options ...ClobWebSocketHeartbeatOptions) *ClobWebSocketHeartbeat {
	interval := ClobHeartbeatInterval
	stale := ClobHeartbeatStale
	nowFn := time.Now
	if len(options) > 0 {
		if options[0].Interval > 0 {
			interval = options[0].Interval
		}
		if options[0].Stale > 0 {
			stale = options[0].Stale
		}
		if options[0].Now != nil {
			nowFn = options[0].Now
		}
	}
	return &ClobWebSocketHeartbeat{
		interval: interval,
		stale:    stale,
		now:      nowFn,
	}
}

// Start begins periodic "PING" transmission using send and resets the staleness clock (heartbeat.ts:14-20).
func (h *ClobWebSocketHeartbeat) Start(send func(message string)) {
	h.Stop()
	h.lastPongAt.Store(h.now().UnixMilli())

	stopCh := make(chan struct{})
	h.mu.Lock()
	h.stopCh = stopCh
	h.mu.Unlock()

	go func() {
		ticker := time.NewTicker(h.interval)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				send("PING")
			}
		}
	}()
}

// HandleMessage consumes incoming "PONG" frames and updates the last-pong timestamp (heartbeat.ts:22-26).
func (h *ClobWebSocketHeartbeat) HandleMessage(message string) bool {
	if message != "PONG" {
		return false
	}
	h.lastPongAt.Store(h.now().UnixMilli())
	return true
}

// IsStale reports whether the elapsed time since the last PONG exceeds the stale threshold (heartbeat.ts:28-30).
func (h *ClobWebSocketHeartbeat) IsStale(now time.Time) bool {
	return now.UnixMilli()-h.lastPongAt.Load() > h.stale.Milliseconds()
}

// Stop halts the periodic PING loop (heartbeat.ts:32-37).
func (h *ClobWebSocketHeartbeat) Stop() {
	h.mu.Lock()
	stopCh := h.stopCh
	h.stopCh = nil
	h.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
}
