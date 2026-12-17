package client

import (
	"errors"
	"testing"
)

func TestFormatInputValidationError(t *testing.T) {
	// Source: packages/client/src/validation.test.ts:7-84 (exact inline snapshots).
	tests := []struct {
		name string
		err  *ValidationError
		want string
	}{
		{
			name: "empty issues fallback",
			err:  &ValidationError{},
			want: "It was not possible to determine a more specific reason.",
		},
		{
			name: "object and array issues sorted with root issues first",
			err: &ValidationError{
				Issues: []ValidationIssue{
					{Code: "invalid_type", Message: "Invalid input: expected boolean, received string", Path: []any{"active"}},
					{Code: "unrecognized_keys", Message: `Unrecognized key: "extra"`},
					{Code: "too_small", Message: "Too small: expected number to be >0", Path: []any{"limit"}},
					{Code: "invalid_type", Message: "Invalid input: expected string, received number", Path: []any{"slug", 1}},
				},
			},
			want: "Fix the following issues:\n" +
				"- Unrecognized key: \"extra\"\n" +
				"- active: Invalid input: expected boolean, received string\n" +
				"- limit: Too small: expected number to be >0\n" +
				"- slug[1]: Invalid input: expected string, received number",
		},
		{
			name: "flattens and deduplicates invalid_union branches",
			err: &ValidationError{
				Issues: []ValidationIssue{
					{
						Code: "invalid_union",
						UnionBranches: [][]ValidationIssue{
							{
								{Code: "unrecognized_keys", Message: `Unrecognized key: "slug"`},
								{Code: "invalid_type", Message: "Invalid input: expected string, received number", Path: []any{"id"}},
							},
							{
								{Code: "unrecognized_keys", Message: `Unrecognized key: "id"`},
								{Code: "invalid_type", Message: "Invalid input: expected string, received number", Path: []any{"slug"}},
								// Duplicate issue across branches must be deduped.
								{Code: "invalid_type", Message: "Invalid input: expected string, received number", Path: []any{"id"}},
							},
						},
					},
				},
			},
			want: "Fix the following issues:\n" +
				"- Unrecognized key: \"slug\"\n" +
				"- Unrecognized key: \"id\"\n" +
				"- id: Invalid input: expected string, received number\n" +
				"- slug: Invalid input: expected string, received number",
		},
		{
			name: "formats non-identifier and quoted path segments",
			err: &ValidationError{
				Issues: []ValidationIssue{
					{Code: "custom", Message: "bad key", Path: []any{"foo-bar", `a"b`, "ok"}},
				},
			},
			want: "Fix the following issues:\n" +
				`- ["foo-bar"]["a\"b"].ok: bad key`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatInputValidationError(tc.err); got != tc.want {
				t.Fatalf("FormatInputValidationError() =\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

func TestFormatResponseValidationErrorAndFactories(t *testing.T) {
	// Source: packages/client/src/validation.test.ts:86-166 (exact inline snapshots).
	valErr := &ValidationError{
		Issues: []ValidationIssue{
			{
				Code:    "invalid_type",
				Message: "Invalid input: expected string, received undefined",
				Path:    []any{"conditionId"},
			},
		},
	}

	got := FormatResponseValidationError(valErr, ResponseValidationContext{
		Endpoint: "https://gamma.polymarket.com/markets/123",
	})
	want := "Received an incompatible API response.\n" +
		"Endpoint: https://gamma.polymarket.com/markets/123\n" +
		"This usually means the API response shape changed in a breaking way or the SDK is outdated.\n" +
		"Fix the following issues:\n" +
		"- conditionId: Invalid input: expected string, received undefined"
	if got != want {
		t.Fatalf("FormatResponseValidationError() =\n%s\nwant:\n%s", got, want)
	}

	emptyGot := FormatResponseValidationError(&ValidationError{}, ResponseValidationContext{
		Endpoint: "https://gamma.polymarket.com/markets",
	})
	emptyWant := "Received an incompatible API response.\n" +
		"Endpoint: https://gamma.polymarket.com/markets\n" +
		"This usually means the API response shape changed in a breaking way or the SDK is outdated.\n" +
		"It was not possible to determine a more specific reason."
	if emptyGot != emptyWant {
		t.Fatalf("empty FormatResponseValidationError() =\n%s\nwant:\n%s", emptyGot, emptyWant)
	}

	userErr := NewUserInputErrorFromValidation(&ValidationError{
		Issues: []ValidationIssue{
			{Code: "invalid_type", Message: "Invalid input: expected number, received string", Path: []any{"limit"}},
		},
	})
	if !errors.Is(userErr, userErr.Cause) {
		t.Fatalf("UserInputError did not wrap cause")
	}
	wantUserMsg := "Fix the following issues:\n- limit: Invalid input: expected number, received string"
	if userErr.Message != wantUserMsg {
		t.Fatalf("UserInputError.Message = %q, want %q", userErr.Message, wantUserMsg)
	}

	respErr := NewUnexpectedResponseErrorFromValidation(valErr, ResponseValidationContext{
		Endpoint: "https://gamma.polymarket.com/markets",
	})
	if !errors.Is(respErr, valErr) {
		t.Fatalf("UnexpectedResponseError did not wrap cause")
	}
}
