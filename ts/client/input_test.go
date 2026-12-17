package client

import (
	"errors"
	"testing"
)

func TestParseUserInput(t *testing.T) {
	// Source: packages/client/src/input.test.ts:6-34.
	type req struct{ Limit int }
	parseLimit := func(v any) (req, error) {
		n, ok := v.(int)
		if !ok {
			return req{}, &ValidationError{
				Issues: []ValidationIssue{{
					Code:    "invalid_type",
					Message: "Invalid input: expected number, received string",
					Path:    []any{"limit"},
				}},
			}
		}
		if n <= 0 {
			return req{}, &ValidationError{
				Issues: []ValidationIssue{{
					Code:    "too_small",
					Message: "Too small: expected number to be >0",
					Path:    []any{"limit"},
				}},
			}
		}
		return req{Limit: n}, nil
	}

	got, err := ParseUserInput[any, req](10, parseLimit)
	if err != nil || got.Limit != 10 {
		t.Fatalf("ParseUserInput(10) = (%+v, %v), want ({Limit:10}, nil)", got, err)
	}

	_, err = ParseUserInput[any, req]("ten", parseLimit)
	var userErr *UserInputError
	if !errors.As(err, &userErr) {
		t.Fatalf("expected *UserInputError, got %T (%v)", err, err)
	}
	wantMsg := "Fix the following issues:\n- limit: Invalid input: expected number, received string"
	if userErr.Message != wantMsg {
		t.Fatalf("Message = %q, want %q", userErr.Message, wantMsg)
	}
}
