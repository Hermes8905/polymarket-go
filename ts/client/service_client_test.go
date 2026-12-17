package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

func mockHTTPResponse(req *http.Request, status int, headers http.Header, body string) *http.Response {
	h := cloneHeader(headers)
	if h == nil {
		h = make(http.Header)
	}
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}

func mockJSONResponse(req *http.Request, status int, headers http.Header, body string) *http.Response {
	h := cloneHeader(headers)
	if h == nil {
		h = make(http.Header)
	}
	if h.Get("Content-Type") == "" {
		h.Set("Content-Type", "application/json")
	}
	return mockHTTPResponse(req, status, h, body)
}

func noOpSleep(ctx context.Context, _ time.Duration) error {
	return ctx.Err()
}

func TestServiceClientPathAndParamsSeparationForHMAC(t *testing.T) {
	// Source: ServiceClient.ts:630-648 & ServiceClient.test.ts:110-154.
	// Guarantees query params are NEVER included in the HMAC signed path while still sent on the wire URL.
	const wantHeartbeatSig = "3_c5sT1tHT2Sm7jgfGPtZ03rilKNJN7iP02q2n-0Pmc="
	const wantOrdersSig = "CQaNj_Z1ZUxmk8SY7soCOpExNXXiCH42RWHAyloTRIY="

	t.Run("GET separates path from params when resolving L2 HMAC", func(t *testing.T) {
		var observedReq *http.Request
		var signedPath string
		client := NewServiceClient(ServiceClientConfig{
			Root: "https://clob.polymarket.com",
			Fetch: func(req *http.Request) (*http.Response, error) {
				observedReq = req
				return mockJSONResponse(req, http.StatusOK, nil, `{"ok":true}`), nil
			},
			ResolveHeaders: func(_ context.Context, req ServiceRequest) (http.Header, error) {
				signedPath = req.Path
				sig, err := BuildHmacSignature("dGVzdA==", 1700000000, string(req.Method), req.Path, "")
				if err != nil {
					return nil, err
				}
				h := make(http.Header)
				h.Set("POLY_SIGNATURE", sig)
				return h, nil
			},
		})

		params := url.Values{}
		params.Set("market", "0xabc")
		params.Set("limit", "10")
		if _, err := client.Get("/orders", &ServiceClientGetOptions{Params: params}); err != nil {
			t.Fatalf("Get error: %v", err)
		}
		if signedPath != "/orders" {
			t.Fatalf("signedPath = %q, want /orders (no query string)", signedPath)
		}
		if observedReq.URL.Path != "/orders" || observedReq.URL.Query().Get("market") != "0xabc" || observedReq.URL.Query().Get("limit") != "10" {
			t.Fatalf("unexpected wire URL: %s", observedReq.URL.String())
		}
		if got := observedReq.Header.Get("POLY_SIGNATURE"); got != wantOrdersSig {
			t.Fatalf("POLY_SIGNATURE = %q, want %q", got, wantOrdersSig)
		}
	})

	t.Run("POST signs exact serialized JSON body bytes", func(t *testing.T) {
		var observedBody, observedSig, observedCT string
		retryFalse := false
		client := NewServiceClient(ServiceClientConfig{
			Root: "http://localhost:4011",
			Fetch: func(req *http.Request) (*http.Response, error) {
				b, _ := io.ReadAll(req.Body)
				observedBody = string(b)
				observedSig = req.Header.Get("POLY_SIGNATURE")
				observedCT = req.Header.Get("Content-Type")
				return mockJSONResponse(req, http.StatusOK, nil, `{"heartbeat_id":"next-id"}`), nil
			},
			ResolveHeaders: func(_ context.Context, req ServiceRequest) (http.Header, error) {
				body := ""
				if req.Body != nil {
					body = *req.Body
				}
				sig, err := BuildHmacSignature("dGVzdA==", 1, string(req.Method), req.Path, body)
				if err != nil {
					return nil, err
				}
				h := make(http.Header)
				h.Set("POLY_SIGNATURE", sig)
				return h, nil
			},
		})

		_, err := client.Post("/v1/heartbeats", &ServiceClientPostOptions{
			JSON:  map[string]string{"heartbeat_id": "current-id"},
			Retry: &retryFalse,
		})
		if err != nil {
			t.Fatalf("Post error: %v", err)
		}
		if observedBody != `{"heartbeat_id":"current-id"}` {
			t.Fatalf("body = %q", observedBody)
		}
		if observedSig != wantHeartbeatSig {
			t.Fatalf("POLY_SIGNATURE = %q, want %q", observedSig, wantHeartbeatSig)
		}
		if observedCT != "application/json" {
			t.Fatalf("Content-Type = %q, want application/json", observedCT)
		}
	})
}

func TestServiceClientRetriesAnd429RetryAfter(t *testing.T) {
	// Source: ServiceClient.test.ts:252-402, 473-575, 1410-1423, 1498-1514.
	t.Run("shares retry budget across alternating transport failures and 429s", func(t *testing.T) {
		for _, retries := range []int{0, 1, 2, 3, 4, 5} {
			r := retries
			attempts := 0
			client := NewServiceClient(ServiceClientConfig{
				Root:  "http://localhost:4011",
				Sleep: noOpSleep,
				Fetch: func(req *http.Request) (*http.Response, error) {
					attempts++
					if attempts%2 == 1 {
						return nil, errors.New("connection reset")
					}
					return mockHTTPResponse(req, http.StatusTooManyRequests, http.Header{"Retry-After": {"0"}}, ""), nil
				},
			})

			_, err := client.Get("/read", &ServiceClientGetOptions{Retries: &r, DisableTimeout: true})
			if attempts != 1+retries {
				t.Fatalf("retries=%d: attempts=%d, want %d", retries, attempts, 1+retries)
			}
			if attempts%2 == 1 {
				var te *TransportError
				if !errors.As(err, &te) {
					t.Fatalf("retries=%d: expected TransportError, got %T (%v)", retries, err, err)
				}
			} else {
				var rl *RateLimitError
				if !errors.As(err, &rl) {
					t.Fatalf("retries=%d: expected RateLimitError, got %T (%v)", retries, err, err)
				}
			}
		}
	})

	t.Run("honors 429 Retry-After <= 5s and surfaces > 5s immediately", func(t *testing.T) {
		var slept []time.Duration
		calls := 0
		client := NewServiceClient(ServiceClientConfig{
			Root: "http://localhost:4011",
			Sleep: func(_ context.Context, d time.Duration) error {
				slept = append(slept, d)
				return nil
			},
			Fetch: func(req *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					return mockHTTPResponse(req, http.StatusTooManyRequests, http.Header{"Retry-After": {"2"}}, ""), nil
				}
				return mockJSONResponse(req, http.StatusOK, nil, `"served"`), nil
			},
		})
		val, err := client.Get("/read", &ServiceClientGetOptions{DisableTimeout: true})
		if err != nil || val != "served" || calls != 2 {
			t.Fatalf("got (%v, %v, calls=%d), want (served, nil, 2)", val, err, calls)
		}
		if len(slept) != 1 || slept[0] != 2*time.Second {
			t.Fatalf("slept = %v, want [2s]", slept)
		}

		// Retry-After: 6 must NOT retry.
		longCalls := 0
		longClient := NewServiceClient(ServiceClientConfig{
			Root:  "http://localhost:4011",
			Sleep: noOpSleep,
			Fetch: func(req *http.Request) (*http.Response, error) {
				longCalls++
				return mockHTTPResponse(req, http.StatusTooManyRequests, http.Header{"Retry-After": {"6"}}, ""), nil
			},
		})
		_, err = longClient.Get("/read", &ServiceClientGetOptions{DisableTimeout: true})
		var rlErr *RateLimitError
		if !errors.As(err, &rlErr) || rlErr.RetryAfter == nil || *rlErr.RetryAfter != 6 || longCalls != 1 {
			t.Fatalf("expected immediate RateLimitError(retryAfter=6, calls=1), got err=%v calls=%d", err, longCalls)
		}
	})

	t.Run("does not retry timeouts even with remaining budget", func(t *testing.T) {
		calls := 0
		timeout := 20 * time.Millisecond
		r := 5
		client := NewServiceClient(ServiceClientConfig{
			Root:  "http://localhost:4011",
			Sleep: noOpSleep,
			Fetch: func(req *http.Request) (*http.Response, error) {
				calls++
				<-req.Context().Done()
				return nil, req.Context().Err()
			},
		})
		_, err := client.Get("/slow", &ServiceClientGetOptions{Timeout: &timeout, Retries: &r})
		var te *TransportError
		var to *TimeoutError
		if !errors.As(err, &te) || !errors.As(err, &to) || calls != 1 {
			t.Fatalf("expected TransportError(TimeoutError) with 1 call, got err=%v calls=%d", err, calls)
		}
	})

	t.Run("getWorkflow retries transport errors but does not retry 429", func(t *testing.T) {
		calls := 0
		client := NewServiceClient(ServiceClientConfig{
			Root:  "http://localhost:4011",
			Sleep: noOpSleep,
			Fetch: func(req *http.Request) (*http.Response, error) {
				calls++
				return mockHTTPResponse(req, http.StatusTooManyRequests, http.Header{"Retry-After": {"0"}}, ""), nil
			},
		})
		_, err := client.GetWorkflow("/balance-allowance/update", &ServiceClientWorkflowGetOptions{ResponseType: ResponseTypeEmpty})
		var rl *RateLimitError
		if !errors.As(err, &rl) || calls != 1 {
			t.Fatalf("expected RateLimitError with 1 call, got err=%v calls=%d", err, calls)
		}

		// Transport recovery still performs 3 attempts (1 + 2 retries).
		tCalls := 0
		tClient := NewServiceClient(ServiceClientConfig{
			Root:  "http://localhost:4011",
			Sleep: noOpSleep,
			Fetch: func(req *http.Request) (*http.Response, error) {
				tCalls++
				if tCalls < 3 {
					return nil, errors.New("connection reset")
				}
				return mockJSONResponse(req, http.StatusOK, nil, `{"ok":true}`), nil
			},
		})
		if _, err := tClient.GetWorkflow("/workflow", nil); err != nil || tCalls != 3 {
			t.Fatalf("getWorkflow transport recovery = (%v, calls=%d), want (nil, 3)", err, tCalls)
		}
	})

	t.Run("mutations with retry:false or retryMutations:false never replay", func(t *testing.T) {
		retryFalse := false
		for _, method := range []string{"post", "patch", "del"} {
			calls := 0
			client := NewServiceClient(ServiceClientConfig{
				Root:           "http://localhost:4011",
				RetryMutations: &retryFalse,
				Sleep:          noOpSleep,
				Fetch: func(*http.Request) (*http.Response, error) {
					calls++
					return nil, errors.New("dropped")
				},
			})
			var err error
			switch method {
			case "post":
				_, err = client.Post("/m", nil)
			case "patch":
				_, err = client.Patch("/m", nil)
			case "del":
				_, err = client.Del("/m", nil)
			}
			var te *TransportError
			if !errors.As(err, &te) || calls != 1 {
				t.Fatalf("%s: expected TransportError with 1 call, got err=%v calls=%d", method, err, calls)
			}
		}
	})
}

func TestServiceClientRetryAfterHTTPDateAndErrorExtraction(t *testing.T) {
	// Source: ServiceClient.test.ts:1721-1801, 1395-1660, 2049-2116.
	fixedNow := time.Date(2026, 9, 10, 6, 0, 0, 400_000_000, time.UTC)

	dateCases := []struct {
		name      string
		header    string
		wantValid bool
		wantSec   float64
	}{
		{"IMF-fixdate", "Thu, 10 Sep 2026 06:02:00 GMT", true, 120},
		{"RFC 850", "Thursday, 10-Sep-26 06:02:00 GMT", true, 120},
		{"asctime", "Thu Sep 10 06:02:00 2026", true, 120},
		{"past date clamps to 0", "Thu, 10 Sep 2026 05:00:00 GMT", true, 0},
		{"two-digit year >50y ahead clamps to 0", "Thursday, 10-Sep-77 06:02:00 GMT", true, 0},
		{"digits", "17", true, 17},
		{"garbage", "not-a-date", false, 0},
		{"impossible calendar day", "Thu, 31 Feb 2026 06:02:00 GMT", false, 0},
		{"leap second", "Thu, 10 Sep 2026 23:59:60 GMT", false, 0},
		{"bare date", "10 Sep 2026", false, 0},
		{"two headers", "120, Thu, 10 Sep 2026 06:02:00 GMT", false, 0},
	}

	for _, tc := range dateCases {
		t.Run("Retry-After "+tc.name, func(t *testing.T) {
			got, ok := ParseRetryAfterHeader(tc.header, fixedNow)
			if ok != tc.wantValid || (ok && got != tc.wantSec) {
				t.Fatalf("ParseRetryAfterHeader(%q) = (%v, %v), want (%v, %v)", tc.header, got, ok, tc.wantSec, tc.wantValid)
			}
		})
	}

	t.Run("error extraction shapes and precedence", func(t *testing.T) {
		root := "http://localhost:4011"
		r0 := 0
		newMockClient := func(status int, headers http.Header, body string) *ServiceClient {
			return NewServiceClient(ServiceClientConfig{
				Root: root,
				Now:  func() time.Time { return fixedNow },
				Fetch: func(req *http.Request) (*http.Response, error) {
					return mockHTTPResponse(req, status, headers, body), nil
				},
			})
		}

		// Native gateway error code
		_, err := newMockClient(400, http.Header{"Content-Type": {"application/json"}},
			`{"code":"invalid_query_param","message":"Invalid page size"}`).Get("/invalid", &ServiceClientGetOptions{Retries: &r0})
		var rej *RequestRejectedError
		if !errors.As(err, &rej) || rej.Status != 400 || rej.Code == nil || *rej.Code != bindings.GatewayErrorInvalidQueryParam {
			t.Fatalf("native error = %v", err)
		}

		// Non-400 snake_case fallback code inferred; 400 NOT inferred
		_, err = newMockClient(422, http.Header{"Content-Type": {"application/json"}},
			`{"error":"signer_does_not_match_account"}`).Get("/id", &ServiceClientGetOptions{Retries: &r0})
		if !errors.As(err, &rej) || rej.Code == nil || string(*rej.Code) != "signer_does_not_match_account" {
			t.Fatalf("expected inferred code on 422, got %v", err)
		}
		_, err = newMockClient(400, http.Header{"Content-Type": {"application/json"}},
			`{"error":"invalid_request"}`).Get("/id", &ServiceClientGetOptions{Retries: &r0})
		if !errors.As(err, &rej) || rej.Code != nil {
			t.Fatalf("expected nil code on 400 validation detail, got %v", err)
		}

		// Header Retry-After beats body retry_after_seconds; invalid header falls back to body
		_, err = newMockClient(503, http.Header{
			"Content-Type": {"application/json"},
			"Retry-After":  {"Thu, 10 Sep 2026 06:02:00 GMT"},
		}, `{"code":"post_only_mode","error":"Post-only mode","retry_after_seconds":79}`).Get("/po", &ServiceClientGetOptions{Retries: &r0})
		if !errors.As(err, &rej) || rej.RetryAfter == nil || *rej.RetryAfter != 120 {
			t.Fatalf("expected header retryAfter=120, got %v", err)
		}
		_, err = newMockClient(503, http.Header{
			"Content-Type": {"application/json"},
			"Retry-After":  {"not-a-date"},
		}, `{"code":"post_only_mode","error":"Post-only mode","retry_after_seconds":79}`).Get("/po", &ServiceClientGetOptions{Retries: &r0})
		if !errors.As(err, &rej) || rej.RetryAfter == nil || *rej.RetryAfter != 79 {
			t.Fatalf("expected body fallback retryAfter=79, got %v", err)
		}

		// OrderHeartbeatMismatchError on 400 /v1/heartbeats
		_, err = newMockClient(400, http.Header{"Content-Type": {"application/json"}},
			`{"error_msg":"Invalid Heartbeat ID","heartbeat_id":"expected-id"}`).Post("/v1/heartbeats", nil)
		var hbErr *OrderHeartbeatMismatchError
		if !errors.As(err, &hbErr) || hbErr.HeartbeatID != "expected-id" || !errors.As(err, &rej) {
			t.Fatalf("expected OrderHeartbeatMismatchError, got %v", err)
		}

		// Plain text, Cloudflare, HTML, binary fallback
		_, err = newMockClient(400, http.Header{"Content-Type": {"text/plain"}}, "plain failure").Get("/t", &ServiceClientGetOptions{Retries: &r0})
		if !errors.As(err, &rej) || rej.Message != "plain failure (http://localhost:4011/t)" {
			t.Fatalf("text error = %v", err)
		}
		_, err = newMockClient(502, http.Header{"Content-Type": {"text/html"}, "Server": {"cloudflare"}}, "<html>CF</html>").Get("/cf", &ServiceClientGetOptions{Retries: &r0})
		if !errors.As(err, &rej) || !strings.Contains(rej.Message, "blocked by Cloudflare with status 502") {
			t.Fatalf("cloudflare error = %v", err)
		}
		_, err = newMockClient(502, http.Header{"Content-Type": {"text/html"}}, "<html>GW</html>").Get("/h", &ServiceClientGetOptions{Retries: &r0})
		if !errors.As(err, &rej) || !strings.Contains(rej.Message, "unexpected HTML response body") {
			t.Fatalf("html error = %v", err)
		}
		_, err = newMockClient(500, http.Header{"Content-Type": {"application/octet-stream"}}, string([]byte{0, 1, 2})).Get("/b", &ServiceClientGetOptions{Retries: &r0})
		if !errors.As(err, &rej) || !strings.Contains(rej.Message, "unreadable response body") {
			t.Fatalf("binary error = %v", err)
		}
	})

	t.Run("response modes, validation controls, empty client, and listener panic safety", func(t *testing.T) {
		// Empty client fails with UserInputError before resolveHeaders or fetch.
		fetchCalled := false
		emptyClient := NewServiceClient(ServiceClientConfig{
			Fetch: func(*http.Request) (*http.Response, error) {
				fetchCalled = true
				return nil, nil
			},
		})
		_, err := emptyClient.Get("/unused", nil)
		var userErr *UserInputError
		if !errors.As(err, &userErr) || userErr.Message != "This service client has no configured endpoint" || fetchCalled {
			t.Fatalf("empty client err = %v fetchCalled=%v", err, fetchCalled)
		}

		// Pre-aborted context wins over empty client and invalid responseType.
		abortedCtx, cancel := context.WithCancelCause(context.Background())
		cancel(errors.New("abort wins"))
		_, err = emptyClient.Get("/unused", &ServiceClientGetOptions{
			Context:      abortedCtx,
			ResponseType: ServiceClientResponseType("unsupported"),
		})
		var abortedErr *RequestAbortedError
		if !errors.As(err, &abortedErr) {
			t.Fatalf("expected RequestAbortedError, got %v", err)
		}

		// Non-JSON schema rejected before fetch.
		client := NewServiceClient(ServiceClientConfig{
			Root: "http://localhost:4011",
			OnRateLimitUpdate: func(RateLimitUpdate) {
				panic("listener failure must be ignored")
			},
			Fetch: func(req *http.Request) (*http.Response, error) {
				return mockHTTPResponse(req, http.StatusOK, http.Header{
					"Poly-RateLimit-Remaining": {"10"},
				}, "download"), nil
			},
		})
		_, err = client.Get("/bytes", &ServiceClientGetOptions{
			ResponseType: ResponseTypeBlob,
			Parse:        func(b []byte) (any, error) { return string(b), nil },
		})
		if !errors.As(err, &userErr) {
			t.Fatalf("expected UserInputError for schema on blob, got %v", err)
		}

		// Text / Blob / Empty / Raw modes + panicking rate-limit listener ignored.
		txt, err := client.Get("/bytes", &ServiceClientGetOptions{ResponseType: ResponseTypeText})
		if err != nil || txt != "download" {
			t.Fatalf("text mode = (%v, %v)", txt, err)
		}
		blob, err := client.Get("/bytes", &ServiceClientGetOptions{ResponseType: ResponseTypeBlob})
		if err != nil || !bytes.Equal(blob.([]byte), []byte("download")) {
			t.Fatalf("blob mode = (%v, %v)", blob, err)
		}
		empty, err := client.Get("/bytes", &ServiceClientGetOptions{ResponseType: ResponseTypeEmpty})
		if err != nil || empty != nil {
			t.Fatalf("empty mode = (%v, %v)", empty, err)
		}
		rawResp, err := client.GetRaw("/bytes", nil)
		if err != nil {
			t.Fatalf("raw mode err: %v", err)
		}
		rawBytes, _ := io.ReadAll(rawResp.Body)
		_ = rawResp.Body.Close()
		if string(rawBytes) != "download" {
			t.Fatalf("raw body = %q", string(rawBytes))
		}
	})
}
