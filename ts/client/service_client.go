// 翻译自 packages/client/src/ServiceClient.ts
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

// ServiceRequestMethod enumerates supported HTTP verbs for ServiceClient.
type ServiceRequestMethod string

const (
	ServiceRequestMethodDelete ServiceRequestMethod = "DELETE"
	ServiceRequestMethodGet    ServiceRequestMethod = "GET"
	ServiceRequestMethodPatch  ServiceRequestMethod = "PATCH"
	ServiceRequestMethodPost   ServiceRequestMethod = "POST"
)

// ServiceRequest carries the structured HTTP request fields passed to RequestHeadersResolver.
// Path and Params are strictly separated so HMAC signatures never include query strings.
type ServiceRequest struct {
	Context context.Context
	Method  ServiceRequestMethod
	Path    string
	Body    *string
	Headers http.Header
	JSON    any
	Params  url.Values
}

// RequestHeadersResolver dynamically computes headers (such as L2 HMAC or client metadata) for a request.
type RequestHeadersResolver func(ctx context.Context, request ServiceRequest) (http.Header, error)

// ServiceClientConfig configures a ServiceClient instance.
type ServiceClientConfig struct {
	// Fetch overrides the HTTP executor (defaults to an internal net/http.Client with no global timeout).
	Fetch Fetch
	// RetryMutations disables automatic replay of mutation requests when set to false.
	RetryMutations *bool
	// Root is the service base URL; leave empty to create an unconfigured client whose requests fail with UserInputError.
	Root string
	// Headers are static default headers applied to every request.
	Headers http.Header
	// ResolveHeaders computes dynamic per-request headers (highest precedence over static & per-call headers).
	ResolveHeaders RequestHeadersResolver
	// OnRateLimitUpdate receives parsed Poly-RateLimit-* updates.
	OnRateLimitUpdate RateLimitUpdateListener
	// Now overrides the clock used for HTTP-date Retry-After parsing (defaults to time.Now).
	Now func() time.Time
	// Sleep overrides retry backoff waiting (defaults to types.Delay).
	Sleep func(ctx context.Context, d time.Duration) error
}

// ServiceClientResponseType selects how ServiceClient consumes a successful response body.
type ServiceClientResponseType string

const (
	ResponseTypeJSON        ServiceClientResponseType = "json"
	ResponseTypeBlob        ServiceClientResponseType = "blob"
	ResponseTypeArrayBuffer ServiceClientResponseType = "arrayBuffer"
	ResponseTypeText        ServiceClientResponseType = "text"
	ResponseTypeEmpty       ServiceClientResponseType = "empty"
	ResponseTypeRaw         ServiceClientResponseType = "raw"
)

// ServiceClientRequestOptions configures a single HTTP request dispatched by ServiceClient.
type ServiceClientRequestOptions struct {
	Context         context.Context
	ResponseType    ServiceClientResponseType
	RateLimitBucket *RateLimitBucket
	Timeout         *time.Duration
	DisableTimeout  bool
	Headers         http.Header
	Params          url.Values
	JSON            any
	// Retries sets the shared retry budget (0..5, default 2) for read requests (Get / PostRead).
	Retries *int
	// Retry disables transport retries on mutations when explicitly set to false.
	Retry *bool
	// Parse optionally validates and transforms JSON response bytes.
	Parse func([]byte) (any, error)
}

// ServiceClientGetOptions configures a GET request.
type ServiceClientGetOptions = ServiceClientRequestOptions

// ServiceClientWorkflowGetOptions configures a workflow GET request.
type ServiceClientWorkflowGetOptions = ServiceClientRequestOptions

// ServiceClientPostOptions configures a POST request.
type ServiceClientPostOptions = ServiceClientRequestOptions

// ServiceClientPatchOptions configures a PATCH request.
type ServiceClientPatchOptions = ServiceClientRequestOptions

// ServiceClientDeleteOptions configures a DELETE request.
type ServiceClientDeleteOptions = ServiceClientRequestOptions

// ServiceClientRequestErrorGuard matches errors returned by ServiceClient requests.
var ServiceClientRequestErrorGuard = MakeErrorGuard(
	IsErrorType[*RateLimitError](),
	IsErrorType[*RequestAbortedError](),
	IsErrorType[*RequestRejectedError](),
	IsErrorType[*TransportError](),
	IsErrorType[*UnexpectedResponseError](),
	IsErrorType[*UserInputError](),
)

var (
	httpDateMonths = []string{
		"Jan", "Feb", "Mar", "Apr", "May", "Jun",
		"Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
	}
	httpDatePatterns = []*regexp.Regexp{
		regexp.MustCompile(`^(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun), (?P<day>\d{2}) (?P<month>Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) (?P<year>\d{4}) (?P<hour>\d{2}):(?P<minute>\d{2}):(?P<second>\d{2}) GMT$`),
		regexp.MustCompile(`^(?:Monday|Tuesday|Wednesday|Thursday|Friday|Saturday|Sunday), (?P<day>\d{2})-(?P<month>Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)-(?P<year>\d{2}) (?P<hour>\d{2}):(?P<minute>\d{2}):(?P<second>\d{2}) GMT$`),
		regexp.MustCompile(`^(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun) (?P<month>Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) (?P<day> \d|\d{2}) (?P<hour>\d{2}):(?P<minute>\d{2}):(?P<second>\d{2}) (?P<year>\d{4})$`),
	}
	retryAfterDigitsRegex = regexp.MustCompile(`^\d+$`)
	inferredCodeRegex     = regexp.MustCompile(`^(?:[a-z][a-z0-9]*(?:_[a-z0-9]+)*|[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*)$`)
)

const (
	fiftyYearsMs       = int64(50 * 365.25 * 24 * 60 * 60 * 1000)
	maxAutoRetryAfterS = 5.0
	baseBackoffMs      = 300
)

// ParseHTTPDate parses an RFC 9110 HTTP-date (IMF-fixdate, RFC 850, or asctime) into UTC epoch milliseconds.
// A two-digit year more than 50 years ahead of now is interpreted in the previous century.
func ParseHTTPDate(value string, now time.Time) (int64, bool) {
	var groups map[string]string
	for _, pat := range httpDatePatterns {
		match := pat.FindStringSubmatch(value)
		if match == nil {
			continue
		}
		groups = make(map[string]string, len(match))
		for i, name := range pat.SubexpNames() {
			if i > 0 && name != "" {
				groups[name] = match[i]
			}
		}
		break
	}
	if groups == nil {
		return 0, false
	}

	monthIdx := -1
	for i, m := range httpDateMonths {
		if m == groups["month"] {
			monthIdx = i
			break
		}
	}
	if monthIdx < 0 {
		return 0, false
	}

	day, err := strconv.Atoi(strings.TrimSpace(groups["day"]))
	if err != nil {
		return 0, false
	}
	hour, err := strconv.Atoi(groups["hour"])
	if err != nil {
		return 0, false
	}
	minute, err := strconv.Atoi(groups["minute"])
	if err != nil {
		return 0, false
	}
	second, err := strconv.Atoi(groups["second"])
	if err != nil {
		return 0, false
	}
	if hour > 23 || minute > 59 || second > 59 {
		return 0, false
	}

	yearDigits := groups["year"]
	year, err := strconv.Atoi(yearDigits)
	if err != nil {
		return 0, false
	}

	nowUTC := now.UTC()
	nowMs := nowUTC.UnixMilli()
	if len(yearDigits) == 2 {
		year += (nowUTC.Year() / 100) * 100
		candidate := time.Date(year, time.Month(monthIdx+1), day, hour, minute, second, 0, time.UTC)
		if candidate.UnixMilli()-nowMs > fiftyYearsMs {
			year -= 100
		}
	}

	parsed := time.Date(year, time.Month(monthIdx+1), day, hour, minute, second, 0, time.UTC)
	if parsed.Year() != year || int(parsed.Month()) != monthIdx+1 || parsed.Day() != day {
		return 0, false
	}
	return parsed.UnixMilli(), true
}

// ParseRetryAfterHeader parses a Retry-After header value (delta-seconds or RFC 9110 HTTP-date)
// relative to now, returning whole seconds clamped to >= 0.
func ParseRetryAfterHeader(value string, now time.Time) (float64, bool) {
	if retryAfterDigitsRegex.MatchString(value) {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return 0, false
		}
		return float64(n), true
	}
	deadlineMs, ok := ParseHTTPDate(value, now)
	if !ok {
		return 0, false
	}
	diffSeconds := float64(deadlineMs-now.UTC().UnixMilli()) / 1000.0
	return math.Max(0, math.Ceil(diffSeconds)), true
}

// ServiceClient sends HTTP requests and consumes and validates their responses.
type ServiceClient struct {
	root              string
	fetch             Fetch
	retryMutations    bool
	headers           http.Header
	resolveHeaders    RequestHeadersResolver
	onRateLimitUpdate RateLimitUpdateListener
	now               func() time.Time
	sleep             func(ctx context.Context, d time.Duration) error
}

// NewServiceClient constructs a new ServiceClient from config.
func NewServiceClient(config ServiceClientConfig) *ServiceClient {
	fetchFn := config.Fetch
	if fetchFn == nil {
		httpClient := &http.Client{}
		fetchFn = httpClient.Do
	}
	retryMutations := true
	if config.RetryMutations != nil {
		retryMutations = *config.RetryMutations
	}
	nowFn := config.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	sleepFn := config.Sleep
	if sleepFn == nil {
		sleepFn = types.Delay
	}
	return &ServiceClient{
		root:              config.Root,
		fetch:             fetchFn,
		retryMutations:    retryMutations,
		headers:           cloneHeader(config.Headers),
		resolveHeaders:    config.ResolveHeaders,
		onRateLimitUpdate: config.OnRateLimitUpdate,
		now:               nowFn,
		sleep:             sleepFn,
	}
}

// Get sends a read-only GET request (with read retry budget and 429 handling).
func (c *ServiceClient) Get(path string, options *ServiceClientGetOptions) (any, error) {
	return c.request(ServiceRequestMethodGet, path, options, true)
}

// GetWorkflow sends a workflow GET with transport recovery and no automatic 429 retries.
func (c *ServiceClient) GetWorkflow(path string, options *ServiceClientWorkflowGetOptions) (any, error) {
	return c.request(ServiceRequestMethodGet, path, options, false)
}

// PostRead sends an idempotent JSON read whose endpoint requires POST, with read retry budget.
func (c *ServiceClient) PostRead(path string, options *ServiceClientPostOptions) (any, error) {
	return c.request(ServiceRequestMethodPost, path, options, true)
}

// Post sends a POST request.
func (c *ServiceClient) Post(path string, options *ServiceClientPostOptions) (any, error) {
	return c.request(ServiceRequestMethodPost, path, options, false)
}

// Patch sends a PATCH request.
func (c *ServiceClient) Patch(path string, options *ServiceClientPatchOptions) (any, error) {
	return c.request(ServiceRequestMethodPatch, path, options, false)
}

// Del sends a DELETE request.
func (c *ServiceClient) Del(path string, options *ServiceClientDeleteOptions) (any, error) {
	return c.request(ServiceRequestMethodDelete, path, options, false)
}

// GetRaw sends a GET request in raw mode and returns the *http.Response without consuming its body.
func (c *ServiceClient) GetRaw(path string, options *ServiceClientGetOptions) (*http.Response, error) {
	opts := copyOptions(options)
	opts.ResponseType = ResponseTypeRaw
	v, err := c.request(ServiceRequestMethodGet, path, &opts, true)
	if err != nil {
		return nil, err
	}
	return v.(*http.Response), nil
}

// PostRaw sends a POST request in raw mode and returns the *http.Response without consuming its body.
func (c *ServiceClient) PostRaw(path string, options *ServiceClientPostOptions) (*http.Response, error) {
	opts := copyOptions(options)
	opts.ResponseType = ResponseTypeRaw
	v, err := c.request(ServiceRequestMethodPost, path, &opts, false)
	if err != nil {
		return nil, err
	}
	return v.(*http.Response), nil
}

// DelRaw sends a DELETE request in raw mode and returns the *http.Response without consuming its body.
func (c *ServiceClient) DelRaw(path string, options *ServiceClientDeleteOptions) (*http.Response, error) {
	opts := copyOptions(options)
	opts.ResponseType = ResponseTypeRaw
	v, err := c.request(ServiceRequestMethodDelete, path, &opts, false)
	if err != nil {
		return nil, err
	}
	return v.(*http.Response), nil
}

// GetJSON sends a GET request and decodes/validates the JSON response into T.
func GetJSON[T any](c *ServiceClient, path string, options *ServiceClientGetOptions, parse func([]byte) (T, error)) (T, error) {
	return requestTypedJSON(c, ServiceRequestMethodGet, path, options, true, parse)
}

// GetWorkflowJSON sends a workflow GET request and decodes/validates the JSON response into T.
func GetWorkflowJSON[T any](c *ServiceClient, path string, options *ServiceClientWorkflowGetOptions, parse func([]byte) (T, error)) (T, error) {
	return requestTypedJSON(c, ServiceRequestMethodGet, path, options, false, parse)
}

// PostReadJSON sends an idempotent read-only POST request and decodes/validates the JSON response into T.
func PostReadJSON[T any](c *ServiceClient, path string, options *ServiceClientPostOptions, parse func([]byte) (T, error)) (T, error) {
	return requestTypedJSON(c, ServiceRequestMethodPost, path, options, true, parse)
}

// PostJSON sends a POST request and decodes/validates the JSON response into T.
func PostJSON[T any](c *ServiceClient, path string, options *ServiceClientPostOptions, parse func([]byte) (T, error)) (T, error) {
	return requestTypedJSON(c, ServiceRequestMethodPost, path, options, false, parse)
}

// PatchJSON sends a PATCH request and decodes/validates the JSON response into T.
func PatchJSON[T any](c *ServiceClient, path string, options *ServiceClientPatchOptions, parse func([]byte) (T, error)) (T, error) {
	return requestTypedJSON(c, ServiceRequestMethodPatch, path, options, false, parse)
}

// DelJSON sends a DELETE request and decodes/validates the JSON response into T.
func DelJSON[T any](c *ServiceClient, path string, options *ServiceClientDeleteOptions, parse func([]byte) (T, error)) (T, error) {
	return requestTypedJSON(c, ServiceRequestMethodDelete, path, options, false, parse)
}

func requestTypedJSON[T any](
	c *ServiceClient,
	method ServiceRequestMethod,
	path string,
	options *ServiceClientRequestOptions,
	readOnly bool,
	parse func([]byte) (T, error),
) (T, error) {
	var zero T
	opts := copyOptions(options)
	if opts.ResponseType == "" {
		opts.ResponseType = ResponseTypeJSON
	}
	if parse != nil {
		opts.Parse = func(raw []byte) (any, error) {
			return parse(raw)
		}
	} else {
		opts.Parse = func(raw []byte) (any, error) {
			var out T
			if err := json.Unmarshal(raw, &out); err != nil {
				return nil, err
			}
			return out, nil
		}
	}
	val, err := c.request(method, path, &opts, readOnly)
	if err != nil {
		return zero, err
	}
	typed, ok := val.(T)
	if !ok {
		return zero, NewUnexpectedResponseError(fmt.Sprintf("Could not validate response from %s", c.buildRequestURL(path, opts.Params)))
	}
	return typed, nil
}

func normalizePath(path string) string {
	return strings.TrimPrefix(path, "/")
}

func (c *ServiceClient) request(
	method ServiceRequestMethod,
	path string,
	options *ServiceClientRequestOptions,
	readOnly bool,
) (any, error) {
	opts := copyOptions(options)
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}

	result, err := c.executeRequest(ctx, method, path, opts, readOnly)
	if err == nil {
		return result, nil
	}

	if abortErr := AssertNotAborted(ctx); abortErr != nil {
		return nil, abortErr
	}
	return nil, normalizeClientError(err)
}

func (c *ServiceClient) executeRequest(
	ctx context.Context,
	method ServiceRequestMethod,
	path string,
	opts ServiceClientRequestOptions,
	readOnly bool,
) (any, error) {
	if err := AssertNotAborted(ctx); err != nil {
		return nil, err
	}

	if err := validateResponseControls(opts.ResponseType, opts.Parse != nil); err != nil {
		return nil, err
	}

	var readRetries *int
	if readOnly {
		parsedOpts, err := ParseRequestOptions(RequestOptions{
			Context:        ctx,
			Timeout:        opts.Timeout,
			DisableTimeout: opts.DisableTimeout,
			Retries:        opts.Retries,
		})
		if err != nil {
			return nil, err
		}
		readRetries = parsedOpts.Retries
	}

	resp, reqURL, cancelReq, err := c.send(ctx, method, path, opts, readRetries)
	if err != nil {
		return nil, err
	}

	if err := AssertNotAborted(ctx); err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if cancelReq != nil {
			cancelReq()
		}
		return nil, err
	}

	rateLimit := ParseRateLimitHeaders(resp.Header, opts.RateLimitBucket)
	if rateLimit != nil {
		c.notifyRateLimitUpdate(*rateLimit)
	}

	if opts.ResponseType == ResponseTypeRaw {
		// Caller owns closing resp.Body; wrap body so Close cancels the derived request context.
		if cancelReq != nil && resp.Body != nil {
			resp.Body = &cancelOnCloseReadCloser{ReadCloser: resp.Body, cancel: cancelReq}
		} else if cancelReq != nil {
			cancelReq()
		}
		return resp, nil
	}

	defer func() {
		if resp.Body != nil {
			_ = resp.Body.Close()
		}
		if cancelReq != nil {
			cancelReq()
		}
	}()

	responseURL := reqURL
	if resp.Request != nil && resp.Request.URL != nil && resp.Request.URL.String() != "" {
		responseURL = resp.Request.URL.String()
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		retryAfter := c.parseResponseRetryAfter(resp)
		if resp.StatusCode == http.StatusTooManyRequests {
			return nil, NewRateLimitError(
				fmt.Sprintf("Request to %s was rate limited", responseURL),
				RateLimitErrorOptions{
					RateLimit:  rateLimit,
					RetryAfter: retryAfter,
				},
			)
		}

		extracted, err := c.extractResponseError(ctx, resp, path, responseURL)
		if err != nil {
			return nil, err
		}
		if extracted.heartbeatID != nil {
			return nil, NewOrderHeartbeatMismatchError(*extracted.heartbeatID)
		}
		finalRetryAfter := retryAfter
		if finalRetryAfter == nil {
			finalRetryAfter = extracted.retryAfter
		}
		return nil, NewRequestRejectedError(extracted.message, RequestRejectedErrorOptions{
			Code:       extracted.code,
			RetryAfter: finalRetryAfter,
			Status:     resp.StatusCode,
		})
	}

	return c.consumeResponse(ctx, resp, opts, responseURL)
}

func (c *ServiceClient) consumeResponse(
	ctx context.Context,
	resp *http.Response,
	opts ServiceClientRequestOptions,
	responseURL string,
) (any, error) {
	mode := opts.ResponseType
	if mode == "" {
		mode = ResponseTypeJSON
	}

	if err := AssertNotAborted(ctx); err != nil {
		return nil, err
	}

	raw, err := readBodyWithAbort(ctx, resp.Body)
	if err != nil {
		if abortErr := AssertNotAborted(ctx); abortErr != nil {
			return nil, abortErr
		}
		var abortedErr *RequestAbortedError
		if errors.As(err, &abortedErr) {
			return nil, abortedErr
		}
		return nil, NewUnexpectedResponseError(unreadableBodyMessage(mode, responseURL), err)
	}

	if err := AssertNotAborted(ctx); err != nil {
		return nil, err
	}

	switch mode {
	case ResponseTypeBlob, ResponseTypeArrayBuffer:
		return raw, nil
	case ResponseTypeText:
		return string(raw), nil
	case ResponseTypeEmpty:
		return nil, nil
	case ResponseTypeJSON:
		var decoded any
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return nil, NewUnexpectedResponseError(fmt.Sprintf("Received non-JSON response from %s", responseURL), err)
		}
		if err := AssertNotAborted(ctx); err != nil {
			return nil, err
		}
		if opts.Parse != nil {
			parsed, err := ParseResponse(responseURL, opts.Parse, raw)
			if err != nil {
				return nil, err
			}
			if err := AssertNotAborted(ctx); err != nil {
				return nil, err
			}
			return parsed, nil
		}
		return decoded, nil
	default:
		return nil, NewUserInputError(fmt.Sprintf("Unsupported responseType: %q", mode))
	}
}

func unreadableBodyMessage(mode ServiceClientResponseType, responseURL string) string {
	if mode == ResponseTypeJSON {
		return fmt.Sprintf("Received non-JSON response from %s", responseURL)
	}
	label := string(mode)
	if mode == ResponseTypeBlob || mode == ResponseTypeArrayBuffer {
		label = "binary"
	}
	return fmt.Sprintf("Received unreadable %s response from %s", label, responseURL)
}

func (c *ServiceClient) send(
	ctx context.Context,
	method ServiceRequestMethod,
	path string,
	opts ServiceClientRequestOptions,
	readRetries *int,
) (*http.Response, string, context.CancelFunc, error) {
	if err := AssertNotAborted(ctx); err != nil {
		return nil, "", nil, err
	}
	if c.root == "" {
		return nil, "", nil, NewUserInputError("This service client has no configured endpoint")
	}

	req, err := c.createRequest(ctx, method, path, opts)
	if err != nil {
		return nil, "", nil, err
	}

	var resolvedHeaders http.Header
	if c.resolveHeaders != nil {
		resolvedHeaders, err = WithAbort(ctx, func() (http.Header, error) {
			return c.resolveHeaders(ctx, req)
		})
		if err != nil {
			return nil, "", nil, err
		}
	}
	if err := AssertNotAborted(ctx); err != nil {
		return nil, "", nil, err
	}

	headers := mergeHeaders(c.headers, req.Headers, resolvedHeaders)
	if req.Body != nil {
		if _, hasCT := getHeaderCaseInsensitive(headers, "Content-Type"); !hasCT {
			headers.Set("Content-Type", "application/json")
		}
	}

	fullURL := c.buildRequestURL(req.Path, req.Params)

	maxRetries := 0
	allowRateLimitRetry := false
	if readRetries != nil {
		maxRetries = *readRetries
		allowRateLimitRetry = true
	} else {
		switch method {
		case ServiceRequestMethodGet:
			maxRetries = DefaultReadRetries
		case ServiceRequestMethodDelete:
			if c.retryMutations && (opts.Retry == nil || *opts.Retry) {
				maxRetries = DefaultReadRetries
			}
		case ServiceRequestMethodPost, ServiceRequestMethodPatch:
			maxRetries = 0
		}
	}
	if opts.Retry != nil && !*opts.Retry && readRetries == nil {
		maxRetries = 0
	}

	perAttemptTimeout := DefaultRequestTimeout
	if opts.DisableTimeout {
		perAttemptTimeout = 0
	} else if opts.Timeout != nil {
		perAttemptTimeout = *opts.Timeout
	}

	for attempt := 0; ; attempt++ {
		if err := AssertNotAborted(ctx); err != nil {
			return nil, "", nil, err
		}

		reqCtx, reqCancel := context.WithCancel(ctx)
		var timedOut atomic.Bool
		var timer *time.Timer
		if perAttemptTimeout > 0 {
			timer = time.AfterFunc(perAttemptTimeout, func() {
				timedOut.Store(true)
				reqCancel()
			})
		}

		var bodyReader io.Reader
		if req.Body != nil {
			bodyReader = strings.NewReader(*req.Body)
		}
		httpReq, err := http.NewRequestWithContext(reqCtx, string(method), fullURL, bodyReader)
		if err != nil {
			if timer != nil {
				timer.Stop()
			}
			reqCancel()
			return nil, "", nil, err
		}
		httpReq.Header = cloneHeader(headers)

		resp, fetchErr := c.fetch(httpReq)
		if timer != nil {
			timer.Stop()
		}

		if err := AssertNotAborted(ctx); err != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			reqCancel()
			return nil, "", nil, err
		}

		if fetchErr != nil {
			reqCancel()
			if timedOut.Load() {
				// Timeouts are never retried even when retry budget remains.
				return nil, "", nil, NewTransportError("Request timed out", NewTimeoutError("Request timed out"))
			}
			if attempt >= maxRetries {
				return nil, "", nil, fetchErr
			}
			backoff := time.Duration(baseBackoffMs*(1<<attempt)) * time.Millisecond
			if sleepErr := c.sleep(ctx, backoff); sleepErr != nil {
				return nil, "", nil, AssertNotAborted(ctx)
			}
			continue
		}

		if allowRateLimitRetry &&
			opts.ResponseType != ResponseTypeRaw &&
			resp.StatusCode == http.StatusTooManyRequests &&
			attempt < maxRetries {
			delaySeconds := 1.0
			if parsed := c.parseResponseRetryAfter(resp); parsed != nil {
				delaySeconds = *parsed
			}
			if delaySeconds <= maxAutoRetryAfterS {
				if rl := ParseRateLimitHeaders(resp.Header, opts.RateLimitBucket); rl != nil {
					c.notifyRateLimitUpdate(*rl)
				}
				if resp.Body != nil {
					_ = resp.Body.Close()
				}
				reqCancel()
				wait := time.Duration(delaySeconds * float64(time.Second))
				if sleepErr := c.sleep(ctx, wait); sleepErr != nil {
					return nil, "", nil, AssertNotAborted(ctx)
				}
				continue
			}
		}

		return resp, fullURL, reqCancel, nil
	}
}

// createRequest strictly separates Path (without query string) and Params, and pre-serializes JSON Body once.
func (c *ServiceClient) createRequest(
	ctx context.Context,
	method ServiceRequestMethod,
	path string,
	opts ServiceClientRequestOptions,
) (ServiceRequest, error) {
	cleanPath := path
	params := cloneValues(opts.Params)

	// Defensively ensure ServiceRequest.Path never carries a query string (HMAC signing invariant).
	if qIdx := strings.IndexByte(path, '?'); qIdx >= 0 {
		cleanPath = path[:qIdx]
		rawQuery := path[qIdx+1:]
		if parsedQuery, err := url.ParseQuery(rawQuery); err == nil {
			if params == nil {
				params = make(url.Values, len(parsedQuery))
			}
			for k, vals := range parsedQuery {
				for _, v := range vals {
					params.Add(k, v)
				}
			}
		}
	}

	var bodyPtr *string
	if opts.JSON != nil {
		serialized, err := marshalJSONNoEscape(opts.JSON)
		if err != nil {
			return ServiceRequest{}, err
		}
		s := string(serialized)
		bodyPtr = &s
	}

	return ServiceRequest{
		Context: ctx,
		Method:  method,
		Path:    cleanPath,
		Body:    bodyPtr,
		Headers: cloneHeader(opts.Headers),
		JSON:    opts.JSON,
		Params:  params,
	}, nil
}

func (c *ServiceClient) buildRequestURL(path string, params url.Values) string {
	base := strings.TrimRight(c.root, "/")
	norm := normalizePath(path)
	full := base
	if norm != "" {
		full = base + "/" + norm
	} else if strings.HasPrefix(path, "/") {
		full = base + "/"
	}
	if len(params) > 0 {
		full += "?" + params.Encode()
	}
	return full
}

func (c *ServiceClient) parseResponseRetryAfter(resp *http.Response) *float64 {
	if resp == nil {
		return nil
	}
	raw, ok := getHeaderCaseInsensitive(resp.Header, "Retry-After")
	if !ok {
		return nil
	}
	// Multiple Retry-After header values joined by comma fail RFC parsing (matching ServiceClient.test.ts:1793).
	if vals := resp.Header.Values("Retry-After"); len(vals) > 1 {
		raw = strings.Join(vals, ", ")
	}
	sec, valid := ParseRetryAfterHeader(raw, c.now())
	if !valid {
		return nil
	}
	return &sec
}

type extractedResponseError struct {
	message     string
	code        *GatewayErrorCode
	retryAfter  *float64
	heartbeatID *string
}

func (c *ServiceClient) extractResponseError(
	ctx context.Context,
	resp *http.Response,
	path string,
	responseURL string,
) (extractedResponseError, error) {
	ctRaw, _ := getHeaderCaseInsensitive(resp.Header, "Content-Type")
	contentType := strings.ToLower(ctRaw)

	if strings.Contains(contentType, "application/json") {
		raw, err := readBodyWithAbort(ctx, resp.Body)
		if err != nil {
			if abortErr := AssertNotAborted(ctx); abortErr != nil {
				return extractedResponseError{}, abortErr
			}
			var abortedErr *RequestAbortedError
			if errors.As(err, &abortedErr) {
				return extractedResponseError{}, abortedErr
			}
		} else {
			if resp.StatusCode == http.StatusBadRequest && normalizePath(path) == "v1/heartbeats" {
				if hbMsg, hbID, ok := parseOrderHeartbeatMismatchResponse(raw); ok {
					return extractedResponseError{
						message:     hbMsg,
						heartbeatID: &hbID,
					}, nil
				}
			}
			if parsed, parseErr := bindings.ParseErrorResponse(raw); parseErr == nil {
				code := parsed.Code
				if code == nil &&
					resp.StatusCode != http.StatusBadRequest &&
					inferredCodeRegex.MatchString(parsed.Message) {
					inferred := GatewayErrorCode(parsed.Message)
					code = &inferred
				}
				return extractedResponseError{
					message:    fmt.Sprintf("%s (%s)", parsed.Message, responseURL),
					code:       code,
					retryAfter: parsed.RetryAfter,
				}, nil
			}
		}
	}

	if strings.Contains(contentType, "text/plain") {
		raw, err := readBodyWithAbort(ctx, resp.Body)
		if err != nil {
			if abortErr := AssertNotAborted(ctx); abortErr != nil {
				return extractedResponseError{}, abortErr
			}
			var abortedErr *RequestAbortedError
			if errors.As(err, &abortedErr) {
				return extractedResponseError{}, abortedErr
			}
		} else {
			text := strings.TrimSpace(string(raw))
			if text != "" {
				return extractedResponseError{
					message: fmt.Sprintf("%s (%s)", text, responseURL),
				}, nil
			}
		}
	}

	serverRaw, _ := getHeaderCaseInsensitive(resp.Header, "Server")
	if strings.Contains(strings.ToLower(serverRaw), "cloudflare") {
		return extractedResponseError{
			message: fmt.Sprintf("Request to %s was blocked by Cloudflare with status %d", responseURL, resp.StatusCode),
		}, nil
	}

	if strings.Contains(contentType, "text/html") || strings.Contains(contentType, "application/xhtml+xml") {
		return extractedResponseError{
			message: fmt.Sprintf("Request to %s failed with status %d and an unexpected HTML response body", responseURL, resp.StatusCode),
		}, nil
	}

	return extractedResponseError{
		message: fmt.Sprintf("Request to %s failed with status %d and unreadable response body", responseURL, resp.StatusCode),
	}, nil
}

func parseOrderHeartbeatMismatchResponse(raw []byte) (string, string, bool) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return "", "", false
	}
	errMsgRaw, ok1 := obj["error_msg"]
	hbIDRaw, ok2 := obj["heartbeat_id"]
	if !ok1 || !ok2 {
		return "", "", false
	}
	var errMsg, hbID string
	if err := json.Unmarshal(errMsgRaw, &errMsg); err != nil {
		return "", "", false
	}
	if err := json.Unmarshal(hbIDRaw, &hbID); err != nil {
		return "", "", false
	}
	return errMsg, hbID, true
}

func (c *ServiceClient) notifyRateLimitUpdate(update RateLimitUpdate) {
	if c.onRateLimitUpdate == nil {
		return
	}
	defer func() {
		_ = recover()
	}()
	c.onRateLimitUpdate(update)
}

func validateResponseControls(responseType ServiceClientResponseType, hasSchema bool) error {
	if responseType != "" {
		switch responseType {
		case ResponseTypeJSON, ResponseTypeBlob, ResponseTypeArrayBuffer,
			ResponseTypeText, ResponseTypeEmpty, ResponseTypeRaw:
		default:
			return NewUserInputErrorFromValidation(&ValidationError{
				Issues: []ValidationIssue{{
					Code:    "invalid_value",
					Message: fmt.Sprintf("Invalid option: expected one of json|blob|arrayBuffer|text|empty|raw, received %q", responseType),
					Path:    []any{"responseType"},
				}},
			})
		}
	}
	if hasSchema && responseType != "" && responseType != ResponseTypeJSON {
		return NewUserInputErrorFromValidation(&ValidationError{
			Issues: []ValidationIssue{{
				Code:    "custom",
				Message: "Schemas are supported only with JSON responses",
				Path:    []any{"schema"},
			}},
		})
	}
	return nil
}

func normalizeClientError(err error) error {
	if err == nil {
		return nil
	}
	var (
		abortedErr    *RequestAbortedError
		rateLimitErr  *RateLimitError
		rejectedErr   *RequestRejectedError
		unexpectedErr *UnexpectedResponseError
		userInputErr  *UserInputError
		transportErr  *TransportError
		signingErr    *SigningError
		invariantErr  *types.InvariantError
	)
	if errors.As(err, &abortedErr) ||
		errors.As(err, &rateLimitErr) ||
		errors.As(err, &rejectedErr) ||
		errors.As(err, &unexpectedErr) ||
		errors.As(err, &userInputErr) ||
		errors.As(err, &transportErr) ||
		errors.As(err, &signingErr) ||
		errors.As(err, &invariantErr) {
		return err
	}
	return TransportErrorFromError(err)
}

func readBodyWithAbort(ctx context.Context, body io.ReadCloser) ([]byte, error) {
	if body == nil {
		return nil, nil
	}
	return WithAbort(ctx, func() ([]byte, error) {
		return io.ReadAll(body)
	})
}

func mergeHeaders(sources ...http.Header) http.Header {
	out := make(http.Header)
	for _, src := range sources {
		if src == nil {
			continue
		}
		for k, vals := range src {
			if len(vals) == 0 {
				continue
			}
			// Use canonical Set to deduplicate case variants and ensure later sources win.
			out.Set(k, vals[len(vals)-1])
		}
	}
	return out
}

func cloneHeader(h http.Header) http.Header {
	if h == nil {
		return nil
	}
	out := make(http.Header, len(h))
	for k, vals := range h {
		copied := make([]string, len(vals))
		copy(copied, vals)
		out[k] = copied
	}
	return out
}

func cloneValues(v url.Values) url.Values {
	if v == nil {
		return nil
	}
	out := make(url.Values, len(v))
	for k, vals := range v {
		copied := make([]string, len(vals))
		copy(copied, vals)
		out[k] = copied
	}
	return out
}

func copyOptions(opts *ServiceClientRequestOptions) ServiceClientRequestOptions {
	if opts == nil {
		return ServiceClientRequestOptions{}
	}
	cp := *opts
	cp.Headers = cloneHeader(opts.Headers)
	cp.Params = cloneValues(opts.Params)
	return cp
}

type cancelOnCloseReadCloser struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c *cancelOnCloseReadCloser) Close() error {
	err := c.ReadCloser.Close()
	if c.cancel != nil {
		c.cancel()
	}
	return err
}

func headersFromMap(m map[string]string) http.Header {
	if len(m) == 0 {
		return nil
	}
	h := make(http.Header, len(m))
	for k, v := range m {
		h.Set(k, v)
	}
	return h
}
