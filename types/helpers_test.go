package types

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestInvariantAndNever(t *testing.T) {
	if err := Invariant(true, "should pass"); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
	err := Invariant(false, "broken")
	var inv *InvariantError
	if !errors.As(err, &inv) || inv.Message != "broken" {
		t.Fatalf("unexpected err: %v", err)
	}

	neverErr := Never()
	if !errors.As(neverErr, &inv) || inv.Message != "Unexpected call to never()" {
		t.Fatalf("unexpected Never() err: %v", neverErr)
	}

	neverCustom := Never("unreachable branch")
	if !errors.As(neverCustom, &inv) || inv.Message != "unreachable branch" {
		t.Fatalf("unexpected Never(custom) err: %v", neverCustom)
	}
}

func TestDelayAndNonBlockingTimers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Delay(ctx, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if err := Delay(context.Background(), time.Millisecond); err != nil {
		t.Fatalf("expected nil delay, got %v", err)
	}

	var fired atomic.Int32
	done := make(chan struct{})
	stopTimeout := SetNonBlockingTimeout(context.Background(), 5*time.Millisecond, func() {
		fired.Add(1)
		close(done)
	})
	defer stopTimeout()
	<-done
	if fired.Load() != 1 {
		t.Fatalf("expected timeout callback to fire once, got %d", fired.Load())
	}

	var ticks atomic.Int32
	tickDone := make(chan struct{})
	stopInterval := SetNonBlockingInterval(context.Background(), 5*time.Millisecond, func() {
		if ticks.Add(1) == 2 {
			close(tickDone)
		}
	})
	<-tickDone
	stopInterval()
	if ticks.Load() < 2 {
		t.Fatalf("expected at least 2 ticks, got %d", ticks.Load())
	}
}
