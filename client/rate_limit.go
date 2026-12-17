// 翻译自 packages/client/src/rate-limit.ts
package client

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// RateLimitBucket identifies an independent rate-limit bucket affected by an order or cancellation.
type RateLimitBucket string

const (
	RateLimitBucketOrder  RateLimitBucket = "order"
	RateLimitBucketCancel RateLimitBucket = "cancel"
)

// RateLimitUpdate describes per-signer rate-limit state reported by Poly-RateLimit-* response headers.
type RateLimitUpdate struct {
	Bucket    *RateLimitBucket
	Remaining *int64
	Reset     *int64
	Tier      *string
	Warning   bool
}

// RateLimitUpdateListener is invoked whenever a response reports per-signer rate-limit state.
type RateLimitUpdateListener func(update RateLimitUpdate)

const maxSafeJSInteger = int64(1<<53 - 1) // 9007199254740991

var (
	signedIntegerHeaderRegex   = regexp.MustCompile(`^-?\d+$`)
	unsignedIntegerHeaderRegex = regexp.MustCompile(`^\d+$`)
)

// ParseRateLimitHeaders parses Poly-RateLimit-* response headers, returning nil when none are present.
func ParseRateLimitHeaders(headers http.Header, bucket *RateLimitBucket) *RateLimitUpdate {
	if headers == nil {
		return nil
	}

	remRaw, remPresent := getHeaderCaseInsensitive(headers, "Poly-RateLimit-Remaining")
	remaining := parseIntegerHeader(remRaw, remPresent, signedIntegerHeaderRegex)
	resetRaw, resetPresent := getHeaderCaseInsensitive(headers, "Poly-RateLimit-Reset")
	reset := parseIntegerHeader(resetRaw, resetPresent, unsignedIntegerHeaderRegex)
	tierRaw, tierPresent := getHeaderCaseInsensitive(headers, "Poly-RateLimit-Tier")
	tier := parseTextHeader(tierRaw, tierPresent)
	warnRaw, warnPresent := getHeaderCaseInsensitive(headers, "Poly-RateLimit-Warning")
	warning := warnPresent && strings.EqualFold(strings.TrimSpace(warnRaw), "true")

	if remaining == nil && reset == nil && tier == nil && !warning {
		return nil
	}

	var bucketCopy *RateLimitBucket
	if bucket != nil {
		b := *bucket
		bucketCopy = &b
	}

	return &RateLimitUpdate{
		Bucket:    bucketCopy,
		Remaining: remaining,
		Reset:     reset,
		Tier:      tier,
		Warning:   warning,
	}
}

func parseIntegerHeader(value string, present bool, format *regexp.Regexp) *int64 {
	if !present {
		return nil
	}
	normalized := strings.TrimSpace(value)
	if !format.MatchString(normalized) {
		return nil
	}
	parsed, err := strconv.ParseInt(normalized, 10, 64)
	if err != nil {
		return nil
	}
	if parsed > maxSafeJSInteger || parsed < -maxSafeJSInteger {
		return nil
	}
	return &parsed
}

func parseTextHeader(value string, present bool) *string {
	if !present || strings.TrimSpace(value) == "" {
		return nil
	}
	v := value
	return &v
}

func getHeaderCaseInsensitive(headers http.Header, name string) (string, bool) {
	if headers == nil {
		return "", false
	}
	canonical := http.CanonicalHeaderKey(name)
	if vals, ok := headers[canonical]; ok && len(vals) > 0 {
		return vals[0], true
	}
	for k, vals := range headers {
		if strings.EqualFold(k, name) && len(vals) > 0 {
			return vals[0], true
		}
	}
	return "", false
}
