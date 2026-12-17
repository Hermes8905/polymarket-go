package client

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestParseRequestOptions(t *testing.T) {
	// Source: packages/client/src/request-options.ts & ServiceClient.test.ts:323-341 & clients.test.ts:83-108.
	t.Run("defaults retries to 2", func(t *testing.T) {
		opts, err := ParseRequestOptions(RequestOptions{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if opts.Retries == nil || *opts.Retries != 2 {
			t.Fatalf("Retries = %v, want 2", opts.Retries)
		}
	})

	for _, valid := range []int{0, 1, 2, 3, 4, 5} {
		r := valid
		opts, err := ParseRequestOptions(RequestOptions{Retries: &r})
		if err != nil || opts.Retries == nil || *opts.Retries != valid {
			t.Fatalf("retries=%d: got (%+v, %v)", valid, opts, err)
		}
	}

	for _, invalid := range []int{-1, 6, 100} {
		r := invalid
		_, err := ParseRequestOptions(RequestOptions{Retries: &r})
		var userErr *UserInputError
		if !errors.As(err, &userErr) {
			t.Fatalf("retries=%d: expected UserInputError, got %v", invalid, err)
		}
	}

	t.Run("snapshots pointer fields against later mutation", func(t *testing.T) {
		r := 0
		d := 5 * time.Second
		input := RequestOptions{Retries: &r, Timeout: &d}
		snap, err := ParseRequestOptions(input)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		r = 5
		d = 99 * time.Second
		if *snap.Retries != 0 || *snap.Timeout != 5*time.Second {
			t.Fatalf("snapshot mutated: retries=%d timeout=%v", *snap.Retries, *snap.Timeout)
		}
	})

	t.Run("pre-aborted context fails with RequestAbortedError preserving cause", func(t *testing.T) {
		cause := errors.New("query disposed")
		ctx, cancel := context.WithCancelCause(context.Background())
		cancel(cause)

		_, err := ParseRequestOptions(RequestOptions{Context: ctx})
		var aborted *RequestAbortedError
		if !errors.As(err, &aborted) || !errors.Is(err, cause) {
			t.Fatalf("expected RequestAbortedError wrapping cause, got %v", err)
		}
	})
}
