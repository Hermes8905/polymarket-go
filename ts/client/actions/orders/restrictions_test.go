package orders

import (
	"errors"
	"net/http"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/client"
)

func TestMapTradingRestrictionError(t *testing.T) {
	// Source: packages/client/src/actions/orders/restrictions.test.ts:9-52.
	retry1 := 1.0
	retry79 := 79.0
	codePostOnly := client.GatewayErrorCode("post_only_mode")

	cases := []struct {
		name       string
		status     int
		code       *client.GatewayErrorCode
		retryAfter *float64
		wantRestr  client.TradingRestriction
	}{
		{
			name:       "HTTP 425 maps to restarting",
			status:     http.StatusTooEarly,
			code:       nil,
			retryAfter: &retry1,
			wantRestr:  client.TradingRestrictionRestarting,
		},
		{
			name:       "HTTP 503 with post_only_mode maps to post_only",
			status:     http.StatusServiceUnavailable,
			code:       &codePostOnly,
			retryAfter: &retry79,
			wantRestr:  client.TradingRestrictionPostOnly,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			orig := client.NewRequestRejectedError("request rejected", client.RequestRejectedErrorOptions{
				Code:       tc.code,
				RetryAfter: tc.retryAfter,
				Status:     tc.status,
			})
			mapped := MapTradingRestrictionError(orig)
			var rej *client.RequestRejectedError
			if !errors.As(mapped, &rej) {
				t.Fatalf("expected RequestRejectedError, got %T", mapped)
			}
			if rej.Restriction == nil || *rej.Restriction != tc.wantRestr {
				t.Fatalf("restriction = %v, want %q", rej.Restriction, tc.wantRestr)
			}
			if rej.Cause != orig || rej.Status != tc.status || rej.Code != tc.code || rej.RetryAfter != tc.retryAfter {
				t.Fatalf("mapped error did not preserve fields: %+v", rej)
			}
		})
	}

	// Leaves 503 without post_only_mode code unchanged (restrictions.test.ts:39-45).
	plain503 := client.NewRequestRejectedError("trading is disabled", client.RequestRejectedErrorOptions{
		Status: http.StatusServiceUnavailable,
	})
	if got := MapTradingRestrictionError(plain503); got != plain503 {
		t.Fatalf("expected plain 503 unchanged, got %v", got)
	}

	// Leaves unrelated errors unchanged (restrictions.test.ts:47-51).
	retry3 := 3.0
	rateErr := client.NewRateLimitError("rate limited", client.RateLimitErrorOptions{RetryAfter: &retry3})
	if got := MapTradingRestrictionError(rateErr); got != rateErr {
		t.Fatalf("expected RateLimitError unchanged, got %v", got)
	}
}
