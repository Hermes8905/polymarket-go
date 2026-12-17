// 翻译自 packages/types/src/errors.ts
package types

import "errors"

// PolymarketError is the base interface implemented by all errors returned by the Polymarket SDK.
type PolymarketError interface {
	error
	PolymarketErrorName() string
}

// BasePolymarketError provides common fields and methods for Polymarket SDK errors.
type BasePolymarketError struct {
	Name    string
	Message string
	Cause   error
}

// Error implements the error interface.
func (e *BasePolymarketError) Error() string {
	if e == nil {
		return ""
	}
	if e.Name != "" && e.Message != "" {
		return e.Name + ": " + e.Message
	}
	if e.Message != "" {
		return e.Message
	}
	return e.Name
}

// Unwrap returns the underlying cause, if any.
func (e *BasePolymarketError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// PolymarketErrorName identifies this error as a PolymarketError and returns its error name.
func (e *BasePolymarketError) PolymarketErrorName() string {
	if e == nil {
		return ""
	}
	return e.Name
}

// IsPolymarketError reports whether err is or wraps a PolymarketError.
func IsPolymarketError(err error) bool {
	var pe PolymarketError
	return errors.As(err, &pe)
}

// InvariantError is returned when code reaches a state that should be impossible.
type InvariantError struct {
	BasePolymarketError
}

// NewInvariantError constructs an InvariantError with the given message.
func NewInvariantError(message string) *InvariantError {
	return &InvariantError{
		BasePolymarketError: BasePolymarketError{
			Name:    "InvariantError",
			Message: message,
		},
	}
}
