// 翻译自 packages/client/src/response.ts
package client

import (
	"errors"
	"fmt"
)

// ParseResponse validates a raw response payload using parse and wraps failures into *UnexpectedResponseError.
func ParseResponse[T any](endpoint string, parse func([]byte) (T, error), raw []byte) (T, error) {
	return ParseResponseValue(endpoint, parse, raw)
}

// ParseResponseValue validates an already decoded response value and wraps failures into *UnexpectedResponseError.
func ParseResponseValue[TInput any, TOutput any](endpoint string, parse func(TInput) (TOutput, error), response TInput) (TOutput, error) {
	var zero TOutput
	if parse == nil {
		return zero, NewUnexpectedResponseError(fmt.Sprintf("Could not validate response from %s", endpoint))
	}

	out, err := parse(response)
	if err == nil {
		return out, nil
	}

	var unexpectedErr *UnexpectedResponseError
	if errors.As(err, &unexpectedErr) {
		return zero, unexpectedErr
	}

	var valErr *ValidationError
	if errors.As(err, &valErr) {
		return zero, NewUnexpectedResponseErrorFromValidation(valErr, ResponseValidationContext{
			Endpoint: endpoint,
		})
	}

	return zero, NewUnexpectedResponseError(
		fmt.Sprintf("Could not validate response from %s", endpoint),
		err,
	)
}
