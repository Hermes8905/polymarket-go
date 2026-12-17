package client

import (
	"errors"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/types"
)

func TestErrorGuardsAndHierarchy(t *testing.T) {
	// Source: packages/client/src/errors.test.ts:11-54.
	listMarketsGuard := MakeErrorGuard(
		IsErrorType[*RateLimitError](),
		IsErrorType[*RequestRejectedError](),
		IsErrorType[*TransportError](),
		IsErrorType[*UnexpectedResponseError](),
		IsErrorType[*UserInputError](),
	)

	inUnion := []struct {
		name     string
		err      error
		wantName string
	}{
		{"RateLimitError", NewRateLimitError("rate limited"), "RateLimitError"},
		{"RequestRejectedError", NewRequestRejectedError("rejected", RequestRejectedErrorOptions{Status: 400}), "RequestRejectedError"},
		{"OrderHeartbeatMismatchError inherits RequestRejectedError", NewOrderHeartbeatMismatchError("hb-1"), "OrderHeartbeatMismatchError"},
		{"TransportError", NewTransportError("transport failed"), "TransportError"},
		{"UnexpectedResponseError", NewUnexpectedResponseError("unexpected"), "UnexpectedResponseError"},
		{"UserInputError", NewUserInputError("bad input"), "UserInputError"},
	}

	for _, tc := range inUnion {
		t.Run(tc.name, func(t *testing.T) {
			if !listMarketsGuard.IsError(tc.err) {
				t.Fatalf("IsError(%T) = false, want true", tc.err)
			}
			if !types.IsPolymarketError(tc.err) {
				t.Fatalf("IsPolymarketError(%T) = false, want true", tc.err)
			}
			var pe types.PolymarketError
			if !errors.As(tc.err, &pe) || pe.PolymarketErrorName() != tc.wantName {
				t.Fatalf("PolymarketErrorName = %q, want %q", pe.PolymarketErrorName(), tc.wantName)
			}
		})
	}

	notInUnion := []error{
		nil,
		errors.New("plain error"),
		NewSigningError("signing failed"),
		NewCancelledSigningError("cancelled"),
		NewPaginationLimitError("limit reached"),
	}
	for _, err := range notInUnion {
		if listMarketsGuard.IsError(err) {
			t.Fatalf("IsError(%v) = true, want false", err)
		}
	}

	t.Run("OrderHeartbeatMismatchError matches RequestRejectedError via errors.As", func(t *testing.T) {
		hbErr := NewOrderHeartbeatMismatchError("expected-id")
		var rej *RequestRejectedError
		if !errors.As(hbErr, &rej) {
			t.Fatalf("errors.As(OrderHeartbeatMismatchError, *RequestRejectedError) = false")
		}
		if rej.Status != 400 || hbErr.HeartbeatID != "expected-id" {
			t.Fatalf("unexpected fields: status=%d heartbeatID=%q", rej.Status, hbErr.HeartbeatID)
		}
	})

	t.Run("TradingRestriction enum values", func(t *testing.T) {
		if TradingRestrictionRestarting != "restarting" || TradingRestrictionPostOnly != "post_only" {
			t.Fatalf("unexpected TradingRestriction values: %q, %q", TradingRestrictionRestarting, TradingRestrictionPostOnly)
		}
	})
}
