// 翻译自 packages/types/src/helpers.ts
package types

import (
	"context"
	"sync"
	"time"
)

// Invariant asserts that a condition is true, returning an *InvariantError otherwise.
func Invariant(condition bool, message string) error {
	if !condition {
		return NewInvariantError(message)
	}
	return nil
}

// MustInvariant panics with an *InvariantError when condition is false.
func MustInvariant(condition bool, message string) {
	if !condition {
		panic(NewInvariantError(message))
	}
}

// Never returns an *InvariantError for unreachable branches and exhaustive checks.
func Never(message ...string) error {
	msg := "Unexpected call to never()"
	if len(message) > 0 && message[0] != "" {
		msg = message[0]
	}
	return NewInvariantError(msg)
}

// Delay waits for the provided duration or until ctx is canceled.
func Delay(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// SetNonBlockingInterval runs callback on an interval until the returned stop
// function is called or ctx is canceled.
func SetNonBlockingInterval(ctx context.Context, interval time.Duration, callback func()) (stop func()) {
	if interval <= 0 || callback == nil {
		return func() {}
	}
	stopCh := make(chan struct{})
	var once sync.Once
	stop = func() {
		once.Do(func() {
			close(stopCh)
		})
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stopCh:
				return
			case <-ticker.C:
				callback()
			}
		}
	}()

	return stop
}

// SetNonBlockingTimeout runs callback once after timeout unless the returned stop
// function is called or ctx is canceled first.
func SetNonBlockingTimeout(ctx context.Context, timeout time.Duration, callback func()) (stop func()) {
	if callback == nil {
		return func() {}
	}
	if timeout < 0 {
		timeout = 0
	}
	stopCh := make(chan struct{})
	var once sync.Once
	stop = func() {
		once.Do(func() {
			close(stopCh)
		})
	}

	go func() {
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-stopCh:
			return
		case <-timer.C:
			callback()
		}
	}()

	return stop
}
