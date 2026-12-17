package bindings

import (
	"encoding/json"
	"testing"
)

func TestParseErrorResponse(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		wantErr        bool
		wantMsg        string
		wantCode       string
		wantHasCode    bool
		wantRetryAfter *float64
	}{
		{
			name:        "gateway error with known code and retry_after",
			input:       `{"code":"rate_limited","message":"too many requests","retry_after_seconds":2.5}`,
			wantMsg:     "too many requests",
			wantCode:    string(GatewayErrorRateLimited),
			wantHasCode: true,
			wantRetryAfter: func() *float64 {
				v := 2.5
				return &v
			}(),
		},
		{
			name:        "gateway error retains unknown future code",
			input:       `{"code":"future_server_code","message":"new error","retry_after_seconds":null}`,
			wantMsg:     "new error",
			wantCode:    "future_server_code",
			wantHasCode: true,
		},
		{
			name:        "passthrough error without code",
			input:       `{"error":"upstream failed"}`,
			wantMsg:     "upstream failed",
			wantHasCode: false,
		},
		{
			name:        "passthrough error normalizes empty code to nil",
			input:       `{"error":"upstream failed","code":"","retry_after_seconds":0}`,
			wantMsg:     "upstream failed",
			wantHasCode: false,
			wantRetryAfter: func() *float64 {
				v := 0.0
				return &v
			}(),
		},
		{
			name:        "passthrough takes precedence when both shapes present",
			input:       `{"error":"upstream msg","code":"upstream_unavailable","message":"gateway msg","retry_after_seconds":5}`,
			wantMsg:     "upstream msg",
			wantCode:    string(GatewayErrorUpstreamUnavailable),
			wantHasCode: true,
			wantRetryAfter: func() *float64 {
				v := 5.0
				return &v
			}(),
		},
		{
			name:    "rejects negative retry_after_seconds",
			input:   `{"code":"rate_limited","message":"slow down","retry_after_seconds":-1}`,
			wantErr: true,
		},
		{
			name:    "rejects empty message",
			input:   `{"code":"rate_limited","message":""}`,
			wantErr: true,
		},
		{
			name:    "rejects empty error",
			input:   `{"error":""}`,
			wantErr: true,
		},
		{
			name:    "rejects non-object",
			input:   `["not","an","object"]`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var resp ErrorResponse
			err := json.Unmarshal([]byte(tc.input), &resp)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %s, got %+v", tc.input, resp)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if resp.Message != tc.wantMsg {
				t.Fatalf("Message = %q, want %q", resp.Message, tc.wantMsg)
			}
			if tc.wantHasCode {
				if resp.Code == nil || string(*resp.Code) != tc.wantCode {
					t.Fatalf("Code = %v, want %q", resp.Code, tc.wantCode)
				}
			} else if resp.Code != nil {
				t.Fatalf("Code = %v, want nil", *resp.Code)
			}
			if tc.wantRetryAfter == nil {
				if resp.RetryAfter != nil {
					t.Fatalf("RetryAfter = %v, want nil", *resp.RetryAfter)
				}
			} else if resp.RetryAfter == nil || *resp.RetryAfter != *tc.wantRetryAfter {
				t.Fatalf("RetryAfter = %v, want %v", resp.RetryAfter, *tc.wantRetryAfter)
			}
		})
	}
}
