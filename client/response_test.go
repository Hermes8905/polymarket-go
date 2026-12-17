package client

import (
	"errors"
	"testing"
)

func TestParseResponse(t *testing.T) {
	// Source: packages/client/src/response.ts:5-21 & ServiceClient.test.ts:1037-1050.
	t.Run("returns parsed value on success", func(t *testing.T) {
		got, err := ParseResponse("https://example.com/ok", func(b []byte) (string, error) {
			return string(b), nil
		}, []byte("ok"))
		if err != nil || got != "ok" {
			t.Fatalf("ParseResponse = (%q, %v), want (\"ok\", nil)", got, err)
		}
	})

	t.Run("wraps ValidationError with endpoint context", func(t *testing.T) {
		valErr := &ValidationError{
			Issues: []ValidationIssue{{Code: "invalid_type", Message: "bad field", Path: []any{"count"}}},
		}
		_, err := ParseResponse("https://example.com/bad", func([]byte) (int, error) {
			return 0, valErr
		}, []byte(`{}`))
		var respErr *UnexpectedResponseError
		if !errors.As(err, &respErr) || !errors.Is(err, valErr) {
			t.Fatalf("expected UnexpectedResponseError wrapping valErr, got %v", err)
		}
	})

	t.Run("wraps arbitrary transform error into UnexpectedResponseError", func(t *testing.T) {
		cause := errors.New("transform failed")
		_, err := ParseResponse("https://example.com/throwing-schema", func([]byte) (int, error) {
			return 0, cause
		}, []byte(`"value"`))
		var respErr *UnexpectedResponseError
		if !errors.As(err, &respErr) || !errors.Is(err, cause) {
			t.Fatalf("expected UnexpectedResponseError wrapping cause, got %v", err)
		}
		if respErr.Message != "Could not validate response from https://example.com/throwing-schema" {
			t.Fatalf("unexpected message: %q", respErr.Message)
		}
	})
}
