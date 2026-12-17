// 翻译自 packages/client/src/errors.ts
// 裁剪说明：按计划裁剪点 ③ 移除 Perps（PerpsCancelOrderResult / PerpsCancelRetryError / AutoCancelDailyLimitError）
// 与实时价格流专属错误码（RealtimeErrorCode / RealtimeKnownErrorCode）；保留 WebSocketKnownCloseCode 与 ConnectionLostError。
package client

import (
	"errors"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/client/websockets"
	"github.com/Hermes8905/polymarket-go/types"
)

// Re-exported gateway error code types matching packages/client/src/errors.ts.
type GatewayErrorCode = bindings.GatewayErrorCode
type GatewayKnownErrorCode = bindings.GatewayKnownErrorCode

// Re-exported WebSocket close code types matching packages/client/src/errors.ts:120-142.
type WebSocketKnownCloseCode = websockets.WebSocketKnownCloseCode
type WebSocketCloseCode = websockets.WebSocketCloseCode

const (
	WebSocketCloseNormalClosure       = websockets.WebSocketCloseNormalClosure
	WebSocketCloseGoingAway           = websockets.WebSocketCloseGoingAway
	WebSocketCloseProtocolError       = websockets.WebSocketCloseProtocolError
	WebSocketCloseUnsupportedData     = websockets.WebSocketCloseUnsupportedData
	WebSocketCloseNoStatusReceived    = websockets.WebSocketCloseNoStatusReceived
	WebSocketCloseAbnormalClosure     = websockets.WebSocketCloseAbnormalClosure
	WebSocketCloseInvalidFramePayload = websockets.WebSocketCloseInvalidFramePayload
	WebSocketClosePolicyViolation     = websockets.WebSocketClosePolicyViolation
	WebSocketCloseMessageTooBig       = websockets.WebSocketCloseMessageTooBig
	WebSocketCloseInternalError       = websockets.WebSocketCloseInternalError
	WebSocketCloseServiceRestart      = websockets.WebSocketCloseServiceRestart
	WebSocketCloseTryAgainLater       = websockets.WebSocketCloseTryAgainLater
)

// UserInputError is returned when an action input fails SDK validation before a request is sent.
type UserInputError struct {
	types.BasePolymarketError
}

// NewUserInputError constructs a UserInputError.
func NewUserInputError(message string, cause ...error) *UserInputError {
	return &UserInputError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "UserInputError",
			Message: message,
			Cause:   firstError(cause),
		},
	}
}

// NewUserInputErrorFromValidation formats a ValidationError into a UserInputError.
func NewUserInputErrorFromValidation(err *ValidationError) *UserInputError {
	return NewUserInputError(FormatInputValidationError(err), err)
}

// PaginationLimitError is returned when pagination would pass the deepest page the service serves.
type PaginationLimitError struct {
	types.BasePolymarketError
}

// NewPaginationLimitError constructs a PaginationLimitError.
func NewPaginationLimitError(message string, cause ...error) *PaginationLimitError {
	return &PaginationLimitError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "PaginationLimitError",
			Message: message,
			Cause:   firstError(cause),
		},
	}
}

// UnexpectedResponseError is returned when a service response does not match the expected response shape.
type UnexpectedResponseError struct {
	types.BasePolymarketError
}

// NewUnexpectedResponseError constructs an UnexpectedResponseError.
func NewUnexpectedResponseError(message string, cause ...error) *UnexpectedResponseError {
	return &UnexpectedResponseError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "UnexpectedResponseError",
			Message: message,
			Cause:   firstError(cause),
		},
	}
}

// NewUnexpectedResponseErrorFromValidation formats a ValidationError with endpoint context.
func NewUnexpectedResponseErrorFromValidation(err *ValidationError, ctx ResponseValidationContext) *UnexpectedResponseError {
	return NewUnexpectedResponseError(FormatResponseValidationError(err, ctx), err)
}

// TransportError is returned when a request cannot complete because of a network or runtime transport failure.
type TransportError struct {
	types.BasePolymarketError
}

// NewTransportError constructs a TransportError.
func NewTransportError(message string, cause ...error) *TransportError {
	return &TransportError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "TransportError",
			Message: message,
			Cause:   firstError(cause),
		},
	}
}

// TransportErrorFromError wraps an arbitrary error into a TransportError.
func TransportErrorFromError(err error) *TransportError {
	msg := "Request failed"
	if err != nil && err.Error() != "" {
		msg = err.Error()
	}
	return NewTransportError(msg, err)
}

// RequestAbortedError is returned when a caller cancels a read through its context.
type RequestAbortedError struct {
	types.BasePolymarketError
}

// NewRequestAbortedError constructs a RequestAbortedError.
func NewRequestAbortedError(message string, cause ...error) *RequestAbortedError {
	return &RequestAbortedError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "RequestAbortedError",
			Message: message,
			Cause:   firstError(cause),
		},
	}
}

// ConnectionLostErrorOptions configures a ConnectionLostError (errors.ts:144-149).
type ConnectionLostErrorOptions struct {
	Code   WebSocketCloseCode
	Reason string
	Cause  error
}

// ConnectionLostError is returned when a live WebSocket connection ends without the SDK requesting it (errors.ts:154-168).
type ConnectionLostError struct {
	types.BasePolymarketError

	Code   WebSocketCloseCode
	Reason string
}

// NewConnectionLostError constructs a ConnectionLostError.
func NewConnectionLostError(message string, opts ConnectionLostErrorOptions) *ConnectionLostError {
	return &ConnectionLostError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "ConnectionLostError",
			Message: message,
			Cause:   opts.Cause,
		},
		Code:   opts.Code,
		Reason: opts.Reason,
	}
}

// TradingRestriction describes a venue-reported restriction while orders cannot be placed normally.
type TradingRestriction string

const (
	// TradingRestrictionRestarting indicates the matching engine is restarting.
	TradingRestrictionRestarting TradingRestriction = "restarting"
	// TradingRestrictionPostOnly indicates only cancels and post-only orders are accepted.
	TradingRestrictionPostOnly TradingRestriction = "post_only"
)

// RequestRejectedErrorOptions configures a RequestRejectedError.
type RequestRejectedErrorOptions struct {
	Status      int
	Code        *GatewayErrorCode
	RetryAfter  *float64
	Restriction *TradingRestriction
	Cause       error
}

// RequestRejectedError is returned when a service responds with a non-success status other than rate limiting.
type RequestRejectedError struct {
	types.BasePolymarketError

	Status      int
	Code        *GatewayErrorCode
	RetryAfter  *float64
	Restriction *TradingRestriction
}

// NewRequestRejectedError constructs a RequestRejectedError.
func NewRequestRejectedError(message string, opts RequestRejectedErrorOptions) *RequestRejectedError {
	return &RequestRejectedError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "RequestRejectedError",
			Message: message,
			Cause:   opts.Cause,
		},
		Status:      opts.Status,
		Code:        opts.Code,
		RetryAfter:  opts.RetryAfter,
		Restriction: opts.Restriction,
	}
}

// OrderHeartbeatMismatchError is returned when an order heartbeat used a stale ID.
type OrderHeartbeatMismatchError struct {
	RequestRejectedError

	HeartbeatID string
}

// NewOrderHeartbeatMismatchError constructs an OrderHeartbeatMismatchError with status 400.
func NewOrderHeartbeatMismatchError(heartbeatID string) *OrderHeartbeatMismatchError {
	return &OrderHeartbeatMismatchError{
		RequestRejectedError: RequestRejectedError{
			BasePolymarketError: types.BasePolymarketError{
				Name:    "OrderHeartbeatMismatchError",
				Message: "Invalid Heartbeat ID",
			},
			Status: 400,
		},
		HeartbeatID: heartbeatID,
	}
}

// As enables errors.As to match OrderHeartbeatMismatchError as *RequestRejectedError,
// preserving TypeScript inheritance semantics.
func (e *OrderHeartbeatMismatchError) As(target any) bool {
	if e == nil {
		return false
	}
	if ptr, ok := target.(**RequestRejectedError); ok {
		*ptr = &e.RequestRejectedError
		return true
	}
	return false
}

// RateLimitErrorOptions configures a RateLimitError.
type RateLimitErrorOptions struct {
	RetryAfter *float64
	RateLimit  *RateLimitUpdate
	Cause      error
}

// RateLimitError is returned when the service rejects a request because the rate limit has been exceeded.
type RateLimitError struct {
	types.BasePolymarketError

	RetryAfter *float64
	RateLimit  *RateLimitUpdate
}

// NewRateLimitError constructs a RateLimitError.
func NewRateLimitError(message string, opts ...RateLimitErrorOptions) *RateLimitError {
	var o RateLimitErrorOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	return &RateLimitError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "RateLimitError",
			Message: message,
			Cause:   o.Cause,
		},
		RetryAfter: o.RetryAfter,
		RateLimit:  o.RateLimit,
	}
}

// TimeoutError is returned when an async wait operation exceeds its allotted polling time.
type TimeoutError struct {
	types.BasePolymarketError
}

// NewTimeoutError constructs a TimeoutError.
func NewTimeoutError(message string, cause ...error) *TimeoutError {
	return &TimeoutError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "TimeoutError",
			Message: message,
			Cause:   firstError(cause),
		},
	}
}

// OperationAbortedError is returned when an operation is interrupted through cancellation.
type OperationAbortedError struct {
	types.BasePolymarketError
}

// NewOperationAbortedError constructs an OperationAbortedError.
func NewOperationAbortedError(message string, cause ...error) *OperationAbortedError {
	return &OperationAbortedError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "OperationAbortedError",
			Message: message,
			Cause:   firstError(cause),
		},
	}
}

// OperationAbortedErrorFromReason constructs an OperationAbortedError wrapping reason.
func OperationAbortedErrorFromReason(reason error) *OperationAbortedError {
	return NewOperationAbortedError("Operation was aborted.", reason)
}

// TransactionFailedError is returned when a submitted transaction reaches a terminal failure state.
type TransactionFailedError struct {
	types.BasePolymarketError
}

// NewTransactionFailedError constructs a TransactionFailedError.
func NewTransactionFailedError(message string, cause ...error) *TransactionFailedError {
	return &TransactionFailedError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "TransactionFailedError",
			Message: message,
			Cause:   firstError(cause),
		},
	}
}

// CancelledSigningError is returned when the user cancels a required wallet signing action.
type CancelledSigningError struct {
	types.BasePolymarketError
}

// NewCancelledSigningError constructs a CancelledSigningError.
func NewCancelledSigningError(message string, cause ...error) *CancelledSigningError {
	return &CancelledSigningError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "CancelledSigningError",
			Message: message,
			Cause:   firstError(cause),
		},
	}
}

// CancelledSigningErrorFromError wraps err into a CancelledSigningError.
func CancelledSigningErrorFromError(err error) *CancelledSigningError {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	return NewCancelledSigningError(msg, err)
}

// InsufficientLiquidityError is returned when resting market liquidity cannot satisfy execution semantics.
type InsufficientLiquidityError struct {
	types.BasePolymarketError
}

// NewInsufficientLiquidityError constructs an InsufficientLiquidityError.
func NewInsufficientLiquidityError(message string, cause ...error) *InsufficientLiquidityError {
	return &InsufficientLiquidityError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "InsufficientLiquidityError",
			Message: message,
			Cause:   firstError(cause),
		},
	}
}

// SigningError is returned when the SDK cannot produce a required signature or authentication payload.
type SigningError struct {
	types.BasePolymarketError
}

// NewSigningError constructs a SigningError.
func NewSigningError(message string, cause ...error) *SigningError {
	return &SigningError{
		BasePolymarketError: types.BasePolymarketError{
			Name:    "SigningError",
			Message: message,
			Cause:   firstError(cause),
		},
	}
}

// SigningErrorFromError wraps err into a SigningError, using message when non-empty.
func SigningErrorFromError(err error, message ...string) *SigningError {
	msg := "Signing failed"
	if len(message) > 0 && message[0] != "" {
		msg = message[0]
	} else if err != nil && err.Error() != "" {
		msg = err.Error()
	}
	return NewSigningError(msg, err)
}

// ErrorMatcher reports whether an error matches a member of an ErrorGuard union.
type ErrorMatcher func(err error) bool

// ErrorGuard checks whether an error belongs to a set of SDK error types.
type ErrorGuard struct {
	matchers []ErrorMatcher
}

// IsError reports whether err matches any error type registered in the guard.
func (g ErrorGuard) IsError(err error) bool {
	if err == nil {
		return false
	}
	for _, m := range g.matchers {
		if m != nil && m(err) {
			return true
		}
	}
	return false
}

// IsErrorType constructs an ErrorMatcher matching errors assignable to T via errors.As.
func IsErrorType[T error]() ErrorMatcher {
	return func(err error) bool {
		var target T
		return errors.As(err, &target)
	}
}

// MakeErrorGuard creates an ErrorGuard from one or more ErrorMatchers.
func MakeErrorGuard(matchers ...ErrorMatcher) ErrorGuard {
	copied := make([]ErrorMatcher, len(matchers))
	copy(copied, matchers)
	return ErrorGuard{matchers: copied}
}

func firstError(errs []error) error {
	if len(errs) == 0 {
		return nil
	}
	return errs[0]
}
