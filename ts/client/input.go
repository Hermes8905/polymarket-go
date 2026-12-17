// 翻译自 packages/client/src/input.ts
package client

import "errors"

// ParseUserInput parses consumer input and wraps validation failures into *UserInputError.
func ParseUserInput[TInput any, TOutput any](input TInput, parse func(TInput) (TOutput, error)) (TOutput, error) {
	var zero TOutput
	if parse == nil {
		return zero, NewUserInputError("Missing input parser")
	}

	out, err := parse(input)
	if err == nil {
		return out, nil
	}

	var userErr *UserInputError
	if errors.As(err, &userErr) {
		return zero, userErr
	}

	var valErr *ValidationError
	if errors.As(err, &valErr) {
		return zero, NewUserInputErrorFromValidation(valErr)
	}

	return zero, NewUserInputError(err.Error(), err)
}
