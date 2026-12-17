// 翻译自 packages/client/src/request-options.ts
package client

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

const (
	// DefaultRequestTimeoutMs is the default per-attempt HTTP timeout in milliseconds (30s).
	DefaultRequestTimeoutMs = 30_000
	// DefaultRequestTimeout is the default per-attempt HTTP timeout duration (30s).
	DefaultRequestTimeout = DefaultRequestTimeoutMs * time.Millisecond

	// DefaultReadRetries is the default number of retries after the first attempt for read requests.
	DefaultReadRetries = 2
	// MinReadRetries is the minimum valid read retry count.
	MinReadRetries = 0
	// MaxReadRetries is the maximum valid read retry count.
	MaxReadRetries = 5
)

// Fetch is a Fetch-compatible HTTP executor used for SDK HTTP requests.
type Fetch func(req *http.Request) (*http.Response, error)

// RequestOptions controls one data read operation, including subsequent pages.
type RequestOptions struct {
	// Context cancels this operation's requests and retry waits (replaces JS AbortSignal).
	Context context.Context
	// Timeout overrides the per-attempt timeout until response headers arrive.
	// When nil and DisableTimeout is false, DefaultRequestTimeout (30s) is used.
	Timeout *time.Duration
	// DisableTimeout disables the per-attempt timeout (equivalent to JS `timeout: false`).
	DisableTimeout bool
	// Retries sets optional retries after the first attempt (must be an integer from 0 to 5).
	// When nil, defaults to DefaultReadRetries (2).
	Retries *int
}

// ParseRequestOptions validates and snapshots controls at the read boundary.
func ParseRequestOptions(options RequestOptions) (RequestOptions, error) {
	if err := AssertNotAborted(options.Context); err != nil {
		return RequestOptions{}, err
	}

	retries := DefaultReadRetries
	if options.Retries != nil {
		r := *options.Retries
		if r < MinReadRetries {
			return RequestOptions{}, NewUserInputErrorFromValidation(&ValidationError{
				Issues: []ValidationIssue{{
					Code:    "too_small",
					Message: fmt.Sprintf("Too small: expected number to be >=%d", MinReadRetries),
					Path:    []any{"retries"},
				}},
			})
		}
		if r > MaxReadRetries {
			return RequestOptions{}, NewUserInputErrorFromValidation(&ValidationError{
				Issues: []ValidationIssue{{
					Code:    "too_big",
					Message: fmt.Sprintf("Too big: expected number to be <=%d", MaxReadRetries),
					Path:    []any{"retries"},
				}},
			})
		}
		retries = r
	}

	var timeoutCopy *time.Duration
	if options.Timeout != nil {
		d := *options.Timeout
		timeoutCopy = &d
	}

	return RequestOptions{
		Context:        options.Context,
		Timeout:        timeoutCopy,
		DisableTimeout: options.DisableTimeout,
		Retries:        &retries,
	}, nil
}

// AssertNotAborted returns *RequestAbortedError when ctx has already been canceled.
func AssertNotAborted(ctx context.Context) error {
	if ctx != nil && ctx.Err() != nil {
		return NewRequestAbortedError("Request aborted", context.Cause(ctx))
	}
	return nil
}

// WithAbort stops awaiting work when ctx is canceled, returning *RequestAbortedError.
func WithAbort[T any](ctx context.Context, fn func() (T, error)) (T, error) {
	var zero T
	if err := AssertNotAborted(ctx); err != nil {
		return zero, err
	}
	if ctx == nil || ctx.Done() == nil {
		return fn()
	}

	type outcome struct {
		val T
		err error
	}
	ch := make(chan outcome, 1)
	go func() {
		v, err := fn()
		ch <- outcome{val: v, err: err}
	}()

	select {
	case <-ctx.Done():
		return zero, NewRequestAbortedError("Request aborted", context.Cause(ctx))
	case res := <-ch:
		if err := AssertNotAborted(ctx); err != nil {
			return zero, err
		}
		return res.val, res.err
	}
}
