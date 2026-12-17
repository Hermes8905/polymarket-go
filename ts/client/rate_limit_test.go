package client

import (
	"net/http"
	"testing"
)

func TestParseRateLimitHeaders(t *testing.T) {
	// Source: packages/client/src/ServiceClient.test.ts:1803-1991 & rate-limit.ts:53-106.
	orderBucket := RateLimitBucketOrder
	cancelBucket := RateLimitBucketCancel
	i64 := func(v int64) *int64 { return &v }
	str := func(v string) *string { return &v }

	tests := []struct {
		name    string
		headers http.Header
		bucket  *RateLimitBucket
		want    *RateLimitUpdate
	}{
		{
			name:    "no rate-limit headers returns nil",
			headers: http.Header{"Content-Type": {"application/json"}},
			bucket:  &orderBucket,
			want:    nil,
		},
		{
			name: "negative remaining with reset and tier",
			headers: http.Header{
				"Poly-RateLimit-Remaining": {"-2"},
				"Poly-RateLimit-Reset":     {"1784913054"},
				"Poly-RateLimit-Tier":      {"standard"},
			},
			bucket: &orderBucket,
			want: &RateLimitUpdate{
				Bucket:    &orderBucket,
				Remaining: i64(-2),
				Reset:     i64(1784913054),
				Tier:      str("standard"),
				Warning:   false,
			},
		},
		{
			name: "warning mode true case-insensitive",
			headers: http.Header{
				"Poly-RateLimit-Remaining": {"59"},
				"Poly-RateLimit-Reset":     {"1784913054"},
				"Poly-RateLimit-Tier":      {"standard"},
				"Poly-RateLimit-Warning":   {" TRUE "},
			},
			bucket: &cancelBucket,
			want: &RateLimitUpdate{
				Bucket:    &cancelBucket,
				Remaining: i64(59),
				Reset:     i64(1784913054),
				Tier:      str("standard"),
				Warning:   true,
			},
		},
		{
			name: "nil bucket preserved without inferring",
			headers: http.Header{
				"Poly-RateLimit-Remaining": {"10"},
			},
			bucket: nil,
			want: &RateLimitUpdate{
				Remaining: i64(10),
				Warning:   false,
			},
		},
		{
			name: "ignores non-integer header values",
			headers: http.Header{
				"Poly-RateLimit-Remaining": {"1e3"},
				"Poly-RateLimit-Reset":     {"1.5"},
				"Poly-RateLimit-Tier":      {"standard"},
			},
			bucket: &orderBucket,
			want: &RateLimitUpdate{
				Bucket:  &orderBucket,
				Tier:    str("standard"),
				Warning: false,
			},
		},
		{
			name: "ignores negative reset and blank tier",
			headers: http.Header{
				"Poly-RateLimit-Reset": {"-5"},
				"Poly-RateLimit-Tier":  {"   "},
			},
			bucket: &orderBucket,
			want:   nil,
		},
		{
			name: "warning true alone triggers update",
			headers: http.Header{
				"Poly-RateLimit-Warning": {"true"},
			},
			bucket: nil,
			want: &RateLimitUpdate{
				Warning: true,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseRateLimitHeaders(tc.headers, tc.bucket)
			if tc.want == nil {
				if got != nil {
					t.Fatalf("got %+v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("got nil, want %+v", tc.want)
			}
			if !eqPtr(got.Bucket, tc.want.Bucket) ||
				!eqPtr(got.Remaining, tc.want.Remaining) ||
				!eqPtr(got.Reset, tc.want.Reset) ||
				!eqPtr(got.Tier, tc.want.Tier) ||
				got.Warning != tc.want.Warning {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func eqPtr[T comparable](a, b *T) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
