// 翻译自 packages/client/src/actions/params.ts
package actions

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

// ClosedFilter represents the Gamma closed-state filter (`false`, `true`, or `"any"`).
type ClosedFilter string

const (
	ClosedFilterFalse ClosedFilter = "false"
	ClosedFilterTrue  ClosedFilter = "true"
	ClosedFilterAny   ClosedFilter = "any"
)

// ClosedFilterBool converts a boolean into a ClosedFilter ("true" or "false").
func ClosedFilterBool(closed bool) ClosedFilter {
	if closed {
		return ClosedFilterTrue
	}
	return ClosedFilterFalse
}

// ParseClosedFilter validates a ClosedFilter value ("false", "true", or "any").
func ParseClosedFilter(value string) (ClosedFilter, error) {
	switch ClosedFilter(value) {
	case ClosedFilterFalse, ClosedFilterTrue, ClosedFilterAny:
		return ClosedFilter(value), nil
	default:
		return "", fmt.Errorf("invalid closed filter: %q", value)
	}
}

// Validate checks that f is empty (unset) or one of the valid ClosedFilter values.
func (f ClosedFilter) Validate() error {
	if f == "" {
		return nil
	}
	_, err := ParseClosedFilter(string(f))
	return err
}

// IsSet reports whether the ClosedFilter has been explicitly set.
func (f ClosedFilter) IsSet() bool {
	return f != ""
}

// SearchParamMappings specifies explicit parameter-key to query-key mappings for ToSearchParams.
type SearchParamMappings map[string]string

// SnakeCaseSearchParamMappings selects automatic camelCase -> snake_case conversion with optional overrides.
type SnakeCaseSearchParamMappings struct {
	Exceptions map[string]string
}

// SnakeCase constructs a SnakeCaseSearchParamMappings with optional per-key wire overrides.
func SnakeCase(exceptions ...map[string]string) SnakeCaseSearchParamMappings {
	if len(exceptions) == 0 || exceptions[0] == nil {
		return SnakeCaseSearchParamMappings{}
	}
	return SnakeCaseSearchParamMappings{Exceptions: exceptions[0]}
}

// ToSearchParams serializes params into URL query parameters using explicit key mappings.
// Nil/absent entries are skipped; slices append one entry per element.
func ToSearchParams(params map[string]any, mappings SearchParamMappings) url.Values {
	out := make(url.Values)
	for paramKey, searchParamKey := range mappings {
		val, ok := params[paramKey]
		if !ok || isNilParam(val) {
			continue
		}
		appendSearchParam(out, searchParamKey, val)
	}
	return out
}

// ToSnakeCaseSearchParams serializes params into URL query parameters, converting keys to snake_case
// unless overridden in mappings.Exceptions. Slices append repeated query keys.
func ToSnakeCaseSearchParams(params map[string]any, mappings SnakeCaseSearchParamMappings) url.Values {
	out := make(url.Values)
	for paramKey, val := range params {
		if isNilParam(val) {
			continue
		}
		searchParamKey := ToSnakeCase(paramKey)
		if mappings.Exceptions != nil {
			if override, ok := mappings.Exceptions[paramKey]; ok && override != "" {
				searchParamKey = override
			}
		}
		appendSearchParam(out, searchParamKey, val)
	}
	return out
}

// ToDataSearchParams serializes params for Data API endpoints: snake_case keys and comma-separated arrays.
func ToDataSearchParams(params map[string]any) url.Values {
	out := make(url.Values)
	for key, val := range params {
		if isNilParam(val) {
			continue
		}
		searchParamKey := ToSnakeCase(key)
		if elems, isSlice := extractSliceValues(val); isSlice {
			parts := make([]string, len(elems))
			for i, item := range elems {
				parts[i] = ToSearchParamValue(item)
			}
			out.Add(searchParamKey, strings.Join(parts, ","))
			continue
		}
		out.Add(searchParamKey, ToSearchParamValue(val))
	}
	return out
}

// ToSnakeCase converts a camelCase identifier into snake_case, matching TS `value.replace(/[A-Z]/g, ...)`.
func ToSnakeCase(value string) string {
	var b strings.Builder
	b.Grow(len(value) + 4)
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 'A' && c <= 'Z' {
			b.WriteByte('_')
			b.WriteByte(c + ('a' - 'A'))
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// ToSearchParamValue formats a primitive query parameter value consistently with JS String(value).
func ToSearchParamValue(value any) string {
	if value == nil {
		return ""
	}
	switch v := value.(type) {
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case int:
		return strconv.Itoa(v)
	case int8:
		return strconv.FormatInt(int64(v), 10)
	case int16:
		return strconv.FormatInt(int64(v), 10)
	case int32:
		return strconv.FormatInt(int64(v), 10)
	case int64:
		return strconv.FormatInt(v, 10)
	case uint:
		return strconv.FormatUint(uint64(v), 10)
	case uint8:
		return strconv.FormatUint(uint64(v), 10)
	case uint16:
		return strconv.FormatUint(uint64(v), 10)
	case uint32:
		return strconv.FormatUint(uint64(v), 10)
	case uint64:
		return strconv.FormatUint(v, 10)
	case float32:
		if s, err := bindings.FormatJSNumber(float64(v)); err == nil {
			return string(s)
		}
		return strconv.FormatFloat(float64(v), 'g', -1, 32)
	case float64:
		if s, err := bindings.FormatJSNumber(v); err == nil {
			return string(s)
		}
		return strconv.FormatFloat(v, 'g', -1, 64)
	}

	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return ""
		}
		return ToSearchParamValue(rv.Elem().Interface())
	}
	switch rv.Kind() {
	case reflect.String:
		return rv.String()
	case reflect.Bool:
		return strconv.FormatBool(rv.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(rv.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(rv.Uint(), 10)
	case reflect.Float32, reflect.Float64:
		f := rv.Float()
		if s, err := bindings.FormatJSNumber(f); err == nil {
			return string(s)
		}
		return strconv.FormatFloat(f, 'g', -1, 64)
	default:
		return fmt.Sprint(value)
	}
}

// ParseEpochSeconds validates a non-negative Unix epoch second integer.
func ParseEpochSeconds(seconds int64) (int64, error) {
	if seconds < 0 {
		return 0, client.NewUserInputError("epoch seconds must be >= 0")
	}
	return seconds, nil
}

// EpochSecondsFromTime converts t into floored Unix epoch seconds (matching JS Math.floor(date.getTime() / 1000)).
func EpochSecondsFromTime(t time.Time) (int64, error) {
	sec := t.Unix()
	if sec < 0 {
		return 0, client.NewUserInputError("epoch seconds must be >= 0")
	}
	return sec, nil
}

// TimeWindow represents a history time range: either Full ("full") or optional Start/End epoch seconds.
type TimeWindow struct {
	Full  bool
	Start *int64
	End   *int64
}

// NormalizedTimeWindow holds normalized wire epoch-second bounds.
type NormalizedTimeWindow struct {
	Start *int64
	End   *int64
}

// NormalizeTimeWindow validates and normalizes a TimeWindow (`Full` maps to `start=1`, matching params.ts:83-98).
func NormalizeTimeWindow(window TimeWindow) (NormalizedTimeWindow, error) {
	if window.Full {
		start := int64(1)
		return NormalizedTimeWindow{Start: &start}, nil
	}
	var out NormalizedTimeWindow
	var startVal int64
	if window.Start != nil {
		s, err := ParseEpochSeconds(*window.Start)
		if err != nil {
			return NormalizedTimeWindow{}, err
		}
		out.Start = &s
		startVal = s
	}
	if window.End != nil {
		e, err := ParseEpochSeconds(*window.End)
		if err != nil {
			return NormalizedTimeWindow{}, err
		}
		// A zero bound means unbounded on the wire, mirroring the service (params.ts:91-95).
		if e != 0 && e < startVal {
			return NormalizedTimeWindow{}, client.NewUserInputError("end must not precede start")
		}
		out.End = &e
	}
	return out, nil
}

var positiveDigitsPattern = regexp.MustCompile(`^[1-9]\d*$`)

// ParsePositiveInt32EventId validates a positive 32-bit signed integer EventId (1..2,147,483,647).
func ParsePositiveInt32EventId(value string) (bindings.EventId, error) {
	if !positiveDigitsPattern.MatchString(value) {
		return "", client.NewUserInputError("Expected a positive 32-bit event ID")
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n > math.MaxInt32 {
		return "", client.NewUserInputError("Expected a positive 32-bit event ID")
	}
	return bindings.ToEventId(value), nil
}

// DistinctIdList validates, case-insensitively deduplicates (preserving first-seen casing),
// and bounds a non-empty list of IDs to at most max distinct entries (params.ts:114-125).
func DistinctIdList[T ~string](ids []string, parse func(string) (T, error), max int) ([]T, error) {
	if len(ids) == 0 {
		return nil, client.NewUserInputError("Expected at least 1 id")
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]T, 0, len(ids))
	for _, raw := range ids {
		parsed, err := parse(raw)
		if err != nil {
			return nil, client.NewUserInputError(err.Error(), err)
		}
		key := strings.ToLower(string(parsed))
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, parsed)
	}
	if len(out) > max {
		return nil, client.NewUserInputError(fmt.Sprintf("At most %d distinct ids", max))
	}
	return out, nil
}

func appendSearchParam(out url.Values, key string, val any) {
	if elems, isSlice := extractSliceValues(val); isSlice {
		for _, item := range elems {
			out.Add(key, ToSearchParamValue(item))
		}
		return
	}
	out.Add(key, ToSearchParamValue(val))
}

func isNilParam(val any) bool {
	if val == nil {
		return true
	}
	rv := reflect.ValueOf(val)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface:
		return rv.IsNil()
	case reflect.Slice:
		return rv.IsNil()
	default:
		return false
	}
}

func extractSliceValues(val any) ([]any, bool) {
	rv := reflect.ValueOf(val)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, false
	}
	out := make([]any, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		out[i] = rv.Index(i).Interface()
	}
	return out, true
}

func resolveReadRequestOptions(ctx context.Context, options []client.RequestOptions) (client.RequestOptions, error) {
	var opt client.RequestOptions
	if len(options) > 0 {
		opt = options[0]
	}
	if opt.Context == nil {
		opt.Context = ctx
	}
	return client.ParseRequestOptions(opt)
}

func toServiceRequestOptions(ctx context.Context, parsed client.RequestOptions, params url.Values) *client.ServiceClientRequestOptions {
	reqCtx := parsed.Context
	if reqCtx == nil {
		reqCtx = ctx
	}
	return &client.ServiceClientRequestOptions{
		Context:        reqCtx,
		Timeout:        parsed.Timeout,
		DisableTimeout: parsed.DisableTimeout,
		Retries:        parsed.Retries,
		Params:         params,
	}
}
