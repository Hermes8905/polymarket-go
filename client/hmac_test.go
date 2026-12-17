package client

import (
	"strings"
	"testing"
)

func TestBuildHmacSignature(t *testing.T) {
	// Expected values derived independently from hmac.ts concatenation spec
	// (`${timestamp}${method}${requestPath}${body}`) and Python stdlib hmac/hashlib +
	// base64.urlsafe_b64encode (preserving '=' padding), matching ServiceClient.test.ts:129-151.
	tests := []struct {
		name        string
		secret      string
		timestamp   int64
		method      string
		requestPath string
		body        string
		want        string
	}{
		{
			// Source: ServiceClient.test.ts:129-151; independently computed via RFC 2104 HMAC-SHA256.
			// Exercises '-', '_', and preserved '=' padding simultaneously.
			name:        "POST heartbeat with JSON body (ServiceClient.test.ts:129-151)",
			secret:      "dGVzdA==",
			timestamp:   1,
			method:      "POST",
			requestPath: "/v1/heartbeats",
			body:        `{"heartbeat_id":"current-id"}`,
			want:        "3_c5sT1tHT2Sm7jgfGPtZ03rilKNJN7iP02q2n-0Pmc=",
		},
		{
			// Source: hmac.ts:43-47 (no body); independently computed via Python stdlib hmac.
			name:        "GET without body",
			secret:      "dGVzdA==",
			timestamp:   1700000000,
			method:      "GET",
			requestPath: "/orders",
			body:        "",
			want:        "CQaNj_Z1ZUxmk8SY7soCOpExNXXiCH42RWHAyloTRIY=",
		},
		{
			// Source: hmac.ts:65-78 forgiving base64 decoding (unpadded standard base64).
			name:        "unpadded base64 secret",
			secret:      "dGVzdA",
			timestamp:   1700000000,
			method:      "GET",
			requestPath: "/orders",
			body:        "",
			want:        "CQaNj_Z1ZUxmk8SY7soCOpExNXXiCH42RWHAyloTRIY=",
		},
		{
			// Source: hmac.ts:66-69 strips non-base64 chars (whitespace/newlines) before atob.
			name:        "secret with whitespace and non-base64 noise stripped",
			secret:      "  dGVz\ndA== !@# ",
			timestamp:   1,
			method:      "POST",
			requestPath: "/v1/heartbeats",
			body:        `{"heartbeat_id":"current-id"}`,
			want:        "3_c5sT1tHT2Sm7jgfGPtZ03rilKNJN7iP02q2n-0Pmc=",
		},
		{
			// Source: hmac.ts:66-68 standard base64 secret containing '+' and '/' and '='.
			name:        "standard base64 secret with plus and slash",
			secret:      "8PHy8/T19vf4+fr7/P3+/wABAgMEBQYHCAkKCwwNDg8=",
			timestamp:   1739491200,
			method:      "DELETE",
			requestPath: "/order",
			body:        `{"orderID":"0xabc"}`,
			want:        "5e89LF0k9VND0WEXwoGH4FlHVybjJZ1_i3_6td9tSCY=",
		},
		{
			// Source: hmac.ts:66-68 URL-safe unpadded secret containing '-' and '_'.
			name:        "url-safe unpadded base64 secret produces identical signature",
			secret:      "8PHy8_T19vf4-fr7_P3-_wABAgMEBQYHCAkKCwwNDg8",
			timestamp:   1739491200,
			method:      "DELETE",
			requestPath: "/order",
			body:        `{"orderID":"0xabc"}`,
			want:        "5e89LF0k9VND0WEXwoGH4FlHVybjJZ1_i3_6td9tSCY=",
		},
		{
			// Source: rs-clob-client-v2/src/auth.rs:337-373 (l2_headers_should_succeed).
			name:        "Rust SDK L2 GET root vector (auth.rs:337-373)",
			secret:      "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
			timestamp:   1,
			method:      "GET",
			requestPath: "/",
			body:        "",
			want:        "eHaylCwqRSOa2LFD77Nt_SaTpbsxzN8eTEI3LryhEj4=",
		},
		{
			// Source: rs-clob-client-v2/src/auth.rs:393-415 (hmac_succeeds).
			name:        "Rust SDK HMAC custom method vector (auth.rs:393-415)",
			secret:      "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
			timestamp:   1_000_000,
			method:      "test-sign",
			requestPath: "/orders",
			body:        `{"hash":"0x123"}`,
			want:        "4gJVbox-R6XlDK4nlaicig0_ANVL1qdcahiL8CXfXLM=",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildHmacSignature(tc.secret, tc.timestamp, tc.method, tc.requestPath, tc.body)
			if err != nil {
				t.Fatalf("BuildHmacSignature() unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("BuildHmacSignature() = %q, want %q", got, tc.want)
			}
			// SHA-256 (32 bytes) encoded as Base64URL with '=' padding must always be 44 chars ending with '='
			// and contain neither '+' nor '/'.
			if len(got) != 44 || !strings.HasSuffix(got, "=") {
				t.Fatalf("expected 44-char padded base64url signature, got %q (len=%d)", got, len(got))
			}
			if strings.ContainsAny(got, "+/") {
				t.Fatalf("signature contains non-URL-safe base64 characters: %q", got)
			}
		})
	}
}

func TestBuildHmacSignature_InvalidSecret(t *testing.T) {
	tests := []struct {
		name   string
		secret string
	}{
		{name: "empty", secret: ""},
		{name: "only non-base64 chars", secret: "   !!!  "},
		{name: "invalid mod-4 length 1", secret: "A"},
		{name: "invalid mod-4 length 5", secret: "AAAAA"},
		{name: "misplaced padding", secret: "dGV=zdA="},
		{name: "unaligned padding", secret: "dGVzdA="},
		{name: "only padding", secret: "===="},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := BuildHmacSignature(tc.secret, 1, "GET", "/orders", ""); err == nil {
				t.Fatalf("expected error for invalid secret %q, got nil", tc.secret)
			}
		})
	}
}
