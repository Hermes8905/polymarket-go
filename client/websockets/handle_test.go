package websockets

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCreateSubscriptionHandle_EndsWithoutDrainingBufferedEvents(t *testing.T) {
	t.Parallel()

	queue := NewPushable[string]()
	var closeCalls atomic.Int32
	handle := CreateSubscriptionHandle(queue, func() error {
		closeCalls.Add(1)
		queue.End(nil)
		return nil
	})

	queue.Push("event-1")
	queue.Push("event-2")
	if err := handle.Close(); err != nil {
		t.Fatalf("Close(): %v", err)
	}

	select {
	case ev, ok := <-handle.Events():
		if ok {
			t.Fatalf("expected closed channel without draining buffered events, got %q", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for closed Events channel")
	}

	// Idempotent concurrent and repeated closes invoke closeSubscription once.
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := handle.Close(); err != nil {
				t.Errorf("concurrent Close(): %v", err)
			}
		}()
	}
	wg.Wait()
	if got := closeCalls.Load(); got != 1 {
		t.Fatalf("closeSubscription calls = %d, want 1", got)
	}
}

func TestPushable_PreservesBurstFIFOOrderWithoutDropping(t *testing.T) {
	t.Parallel()

	const count = 256
	queue := NewPushable[int]()
	defer queue.Return()

	for i := range count {
		queue.Push(i)
	}

	for i := range count {
		select {
		case got, ok := <-queue.Events():
			if !ok {
				t.Fatalf("channel closed early at %d", i)
			}
			if got != i {
				t.Fatalf("event[%d] = %d, want %d", i, got, i)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out reading event %d", i)
		}
	}
}

func TestCreateSubscriptionHandle_PropagatesFirstCloseErrorIdempotently(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("teardown failed")
	queue := NewPushable[string]()
	handle := CreateSubscriptionHandle(queue, func() error {
		return wantErr
	})

	if err := handle.Close(); !errors.Is(err, wantErr) {
		t.Fatalf("first Close() = %v, want %v", err, wantErr)
	}
	if err := handle.Close(); !errors.Is(err, wantErr) {
		t.Fatalf("second Close() = %v, want cached %v", err, wantErr)
	}
}
