// 翻译自 packages/client/src/hmac.ts
package client

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
)

// BuildHmacSignature builds the canonical L2 HMAC-SHA256 signature for authenticated requests.
//
// The signed payload is the raw string concatenation:
//
//	timestamp + method + requestPath (+ body when non-empty)
//
// Callers must pass requestPath WITHOUT query string (ServiceClient keeps path and params separate).
// The secret is decoded using forgiving base64/base64url rules matching hmac.ts, and the returned
// signature is URL-safe Base64 WITH '=' padding preserved.
//
// This function is completely deterministic: callers must supply timestamp explicitly.
func BuildHmacSignature(secret string, timestamp int64, method string, requestPath string, body string) (string, error) {
	keyBytes, err := decodeBase64Secret(secret)
	if err != nil {
		return "", err
	}

	var msg strings.Builder
	msg.Grow(20 + len(method) + len(requestPath) + len(body))
	msg.WriteString(strconv.FormatInt(timestamp, 10))
	msg.WriteString(method)
	msg.WriteString(requestPath)
	if body != "" {
		msg.WriteString(body)
	}

	mac := hmac.New(sha256.New, keyBytes)
	_, _ = mac.Write([]byte(msg.String()))
	sum := mac.Sum(nil)

	// URL-safe Base64 with '=' padding preserved (matches toUrlSafeBase64(btoa(...))).
	return base64.URLEncoding.EncodeToString(sum), nil
}

// decodeBase64Secret mirrors hmac.ts's base64ToArrayBuffer + WHATWG forgiving atob decoding.
func decodeBase64Secret(secret string) ([]byte, error) {
	var sanitized strings.Builder
	sanitized.Grow(len(secret))

	for i := 0; i < len(secret); i++ {
		c := secret[i]
		switch {
		case c == '-':
			sanitized.WriteByte('+')
		case c == '_':
			sanitized.WriteByte('/')
		case (c >= 'A' && c <= 'Z') ||
			(c >= 'a' && c <= 'z') ||
			(c >= '0' && c <= '9') ||
			c == '+' || c == '/' || c == '=':
			sanitized.WriteByte(c)
		}
	}

	s := sanitized.String()
	if len(s) == 0 {
		return nil, errors.New("hmac secret must not be empty")
	}

	// WHATWG forgiving base64 decoding (atob):
	// When len%4 == 0, strip at most two trailing '=' characters.
	// When len%4 == 1, input is invalid.
	// Any remaining '=' anywhere in the string is invalid.
	switch len(s) % 4 {
	case 0:
		if strings.HasSuffix(s, "==") {
			s = s[:len(s)-2]
		} else if strings.HasSuffix(s, "=") {
			s = s[:len(s)-1]
		}
	case 1:
		return nil, errors.New("invalid base64 hmac secret length")
	}

	if strings.ContainsRune(s, '=') {
		return nil, errors.New("invalid base64 hmac secret padding")
	}

	decoded, err := base64.RawStdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	if len(decoded) == 0 {
		return nil, errors.New("hmac secret decoded to empty key")
	}
	return decoded, nil
}
