// 翻译自 packages/client/src/pagination.ts
package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"iter"
	"math"
	"reflect"
	"sort"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
)

// ValidatePageSize validates that pageSize is a positive integer (> 0), matching PageSizeSchema.
func ValidatePageSize(pageSize int) error {
	if pageSize <= 0 {
		return NewUserInputErrorFromValidation(&ValidationError{
			Issues: []ValidationIssue{{
				Code:    "too_small",
				Message: "Too small: expected number to be >0",
				Path:    []any{"pageSize"},
			}},
		})
	}
	return nil
}

// Page represents a single page of paginated results.
type Page[T any] struct {
	Items        T
	HasMore      bool
	LimitReached bool
	NextCursor   *bindings.PaginationCursor
	TotalCount   *int
}

// PageFetcher fetches a single page starting at cursor (nil for the first page).
type PageFetcher[T any] func(ctx context.Context, cursor *bindings.PaginationCursor) (Page[T], error)

// Paginated provides first-page access, cursor continuation, and full lazy page iteration.
type Paginated[T any] struct {
	empty         bool
	emptyItems    T
	fetchPage     PageFetcher[T]
	initialCursor *bindings.PaginationCursor
}

// Paginate constructs a Paginated iterator over fetchPage starting from optional initialCursor.
func Paginate[T any](fetchPage PageFetcher[T], initialCursor *bindings.PaginationCursor, emptyItems T) *Paginated[T] {
	return &Paginated[T]{
		emptyItems:    emptyItems,
		fetchPage:     fetchPage,
		initialCursor: copyCursor(initialCursor),
	}
}

// FirstPage fetches only the starting page of this paginator.
func (p *Paginated[T]) FirstPage(ctx context.Context) (Page[T], error) {
	if p == nil || p.empty {
		var empty T
		if p != nil {
			empty = p.emptyItems
		}
		return Page[T]{
			Items:   empty,
			HasMore: false,
		}, nil
	}
	return p.fetchPage(ctx, copyCursor(p.initialCursor))
}

// From returns a new Paginated instance starting at nextCursor.
// Passing nil returns an empty paginator (matching pagination.ts:76-78).
func (p *Paginated[T]) From(nextCursor *bindings.PaginationCursor) *Paginated[T] {
	if p == nil || p.empty || nextCursor == nil {
		var empty T
		if p != nil {
			empty = p.emptyItems
		}
		return &Paginated[T]{
			empty:      true,
			emptyItems: empty,
		}
	}
	return &Paginated[T]{
		emptyItems:    p.emptyItems,
		fetchPage:     p.fetchPage,
		initialCursor: copyCursor(nextCursor),
	}
}

// Pages lazily iterates pages until completion, depth limit, or error.
// Each walk maintains an independent set of requested cursors and rejects missing or repeated cursors.
func (p *Paginated[T]) Pages(ctx context.Context) iter.Seq2[Page[T], error] {
	return func(yield func(Page[T], error) bool) {
		if p == nil || p.empty {
			return
		}

		currentCursor := copyCursor(p.initialCursor)
		requested := make(map[bindings.PaginationCursor]struct{})
		if currentCursor != nil {
			requested[*currentCursor] = struct{}{}
		}

		for {
			page, err := p.fetchPage(ctx, copyCursor(currentCursor))
			if err != nil {
				yield(Page[T]{}, err)
				return
			}

			if !yield(page, nil) {
				return
			}

			if !page.HasMore || page.LimitReached {
				return
			}

			if page.NextCursor == nil {
				yield(Page[T]{}, NewUnexpectedResponseError("Paginated response reported more items without a next cursor."))
				return
			}

			if _, seen := requested[*page.NextCursor]; seen {
				yield(Page[T]{}, NewUnexpectedResponseError("Paginated response repeated a cursor that was already requested."))
				return
			}

			requested[*page.NextCursor] = struct{}{}
			currentCursor = copyCursor(page.NextCursor)
		}
	}
}

// IsClobEndCursor reports whether cursor indicates the end of a CLOB paginated listing (nil, empty, or "LTE=").
func IsClobEndCursor(cursor *bindings.PaginationCursor) bool {
	return cursor == nil || *cursor == "" || string(*cursor) == clob.EndCursor
}

// ResolveClobNextCursor translates a raw CLOB `next_cursor` string into (hasMore, nextCursor),
// treating the CLOB EndCursor sentinel ("LTE=") and empty strings as terminal.
func ResolveClobNextCursor(raw string) (bool, *bindings.PaginationCursor) {
	if raw == "" || raw == clob.EndCursor {
		return false, nil
	}
	c := bindings.ToPaginationCursor(raw)
	return true, &c
}

// EncodeCursorState encodes SDK-owned cursor state as standard Base64 UTF-8 JSON.
func EncodeCursorState(state any) (bindings.PaginationCursor, error) {
	encoded, err := marshalJSONNoEscape(state)
	if err != nil {
		return "", err
	}
	return bindings.ToPaginationCursor(base64.StdEncoding.EncodeToString(encoded)), nil
}

// DecodeCursorState decodes an SDK-owned cursor and validates its state using decode.
// Any failure is returned as *UserInputError.
func DecodeCursorState[T any](cursor bindings.PaginationCursor, decode func([]byte) (T, error), message ...string) (T, error) {
	var zero T
	msg := "Invalid pagination cursor"
	if len(message) > 0 && message[0] != "" {
		msg = message[0]
	}
	raw, err := decodeCursorBase64(string(cursor))
	if err != nil {
		return zero, NewUserInputError(msg, err)
	}
	if decode == nil {
		return zero, NewUserInputError(msg)
	}
	out, err := decode(raw)
	if err != nil {
		return zero, NewUserInputError(msg, err)
	}
	return out, nil
}

// ReadCursorPayload reads the JSON state of an SDK-owned cursor, returning (nil, false)
// when cursor was not minted by EncodeCursorState (such as a raw service token).
func ReadCursorPayload(cursor bindings.PaginationCursor) (any, bool) {
	raw, err := decodeCursorBase64(string(cursor))
	if err != nil {
		return nil, false
	}
	var payload any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		return nil, false
	}
	return payload, true
}

func decodeCursorBase64(cursor string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(cursor)
}

// OffsetCursorState represents an SDK offset-pagination cursor payload.
type OffsetCursorState struct {
	Offset   int `json:"offset"`
	PageSize int `json:"pageSize"`
}

// OffsetCursorLimits declares service depth and page-size caps for offset pagination.
type OffsetCursorLimits struct {
	MaxOffset   *int
	MaxPageSize *int
}

// EncodeOffsetCursor validates and encodes OffsetCursorState as an opaque PaginationCursor.
func EncodeOffsetCursor(state OffsetCursorState) (bindings.PaginationCursor, error) {
	if state.Offset < 0 {
		return "", NewUserInputError("Invalid pagination cursor: offset must be >= 0")
	}
	if err := ValidatePageSize(state.PageSize); err != nil {
		return "", err
	}
	return EncodeCursorState(state)
}

// DecodeOffsetCursor decodes an optional offset cursor and enforces limits.
func DecodeOffsetCursor(cursor *bindings.PaginationCursor, pageSize int, limits OffsetCursorLimits) (OffsetCursorState, error) {
	if cursor == nil {
		return OffsetCursorState{
			Offset:   0,
			PageSize: pageSize,
		}, nil
	}
	payload, ok := ReadCursorPayload(*cursor)
	if !ok {
		return OffsetCursorState{}, NewUserInputError("Invalid pagination cursor")
	}
	return OffsetCursorFromPayload(payload, limits)
}

// OffsetCursorFromPayload validates an already-read JSON payload as strict OffsetCursorState
// and applies limits.
func OffsetCursorFromPayload(payload any, limits OffsetCursorLimits) (OffsetCursorState, error) {
	obj, ok := payload.(map[string]any)
	if !ok || obj == nil {
		return OffsetCursorState{}, NewUserInputError("Invalid pagination cursor")
	}
	// Strict shape: only `offset` and `pageSize` keys are permitted.
	if len(obj) != 2 {
		return OffsetCursorState{}, NewUserInputError("Invalid pagination cursor")
	}
	offsetRaw, hasOffset := obj["offset"]
	pageSizeRaw, hasPageSize := obj["pageSize"]
	if !hasOffset || !hasPageSize {
		return OffsetCursorState{}, NewUserInputError("Invalid pagination cursor")
	}

	offset, ok := parseStrictInt(offsetRaw)
	if !ok || offset < 0 {
		return OffsetCursorState{}, NewUserInputError("Invalid pagination cursor")
	}
	pageSize, ok := parseStrictInt(pageSizeRaw)
	if !ok || pageSize <= 0 {
		return OffsetCursorState{}, NewUserInputError("Invalid pagination cursor")
	}

	if limits.MaxPageSize != nil && pageSize > *limits.MaxPageSize {
		return OffsetCursorState{}, NewUserInputError(
			fmt.Sprintf("Pagination cursor page size must be at most %d", *limits.MaxPageSize),
		)
	}
	if limits.MaxOffset != nil && offset > *limits.MaxOffset {
		return OffsetCursorState{}, NewPaginationLimitError(
			fmt.Sprintf("Pagination reached this listing's supported depth limit (%d); whether more items exist cannot be established.", *limits.MaxOffset),
		)
	}

	return OffsetCursorState{
		Offset:   offset,
		PageSize: pageSize,
	}, nil
}

type keysetCursorState struct {
	Kind        string `json:"kind"`
	Fingerprint string `json:"fingerprint"`
	Cursor      string `json:"cursor"`
}

// EncodeKeysetCursor wraps a service keyset token together with a canonical fingerprint of query.
func EncodeKeysetCursor(cursor bindings.PaginationCursor, query any) (bindings.PaginationCursor, error) {
	if cursor == "" {
		return "", NewUserInputError("Invalid pagination cursor")
	}
	fp, err := fingerprintQuery(query)
	if err != nil {
		return "", err
	}
	return EncodeCursorState(keysetCursorState{
		Kind:        "keyset",
		Fingerprint: fp,
		Cursor:      string(cursor),
	})
}

// KeysetCursorFromPayload extracts the underlying service token from a keyset cursor payload
// when it matches query. Returns (nil, nil) if payload is not a keyset cursor (foreign cursor),
// or *UserInputError if the keyset envelope is malformed or minted for a different query.
func KeysetCursorFromPayload(payload any, query any) (*bindings.PaginationCursor, error) {
	obj, ok := payload.(map[string]any)
	if !ok || obj == nil {
		return nil, nil
	}
	kindVal, hasKind := obj["kind"]
	if !hasKind {
		return nil, nil
	}
	kindStr, ok := kindVal.(string)
	if !ok || kindStr != "keyset" {
		return nil, nil
	}

	fpRaw, hasFP := obj["fingerprint"]
	fpStr, okFP := fpRaw.(string)
	cursorRaw, hasCursor := obj["cursor"]
	cursorStr, okCursor := cursorRaw.(string)
	if !hasFP || !okFP || !hasCursor || !okCursor || len(cursorStr) == 0 {
		return nil, NewUserInputError("Invalid pagination cursor")
	}

	if query == nil {
		return nil, NewUserInputError("Pagination cursor was created for a different query")
	}
	expectedFP, err := fingerprintQuery(query)
	if err != nil {
		return nil, NewUserInputError("Pagination cursor was created for a different query", err)
	}
	if fpStr != expectedFP {
		return nil, NewUserInputError("Pagination cursor was created for a different query")
	}

	c := bindings.ToPaginationCursor(cursorStr)
	return &c, nil
}

// UndefinedField marks an explicitly absent field in map-based queries (equivalent to JS `undefined`).
type undefinedSentinel struct{}

// UndefinedQueryValue represents an absent query field (matching JS `undefined`) omitted from keyset fingerprints.
var UndefinedQueryValue any = undefinedSentinel{}

func fingerprintQuery(query any) (string, error) {
	canonical, err := canonicalizeValue(query)
	if err != nil {
		return "", err
	}
	b, err := marshalJSONNoEscape(canonical)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func canonicalizeValue(value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	if _, isUndef := value.(undefinedSentinel); isUndef {
		return undefinedSentinel{}, nil
	}

	switch v := value.(type) {
	case map[string]any:
		return canonicalizeMap(v)
	case []any:
		out := make([]any, len(v))
		for i, elem := range v {
			c, err := canonicalizeValue(elem)
			if err != nil {
				return nil, err
			}
			if _, isUndef := c.(undefinedSentinel); isUndef {
				out[i] = nil
			} else {
				out[i] = c
			}
		}
		return out, nil
	case string, bool, int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64, float32, float64, json.Number:
		return v, nil
	}

	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Pointer:
		if rv.IsNil() {
			return nil, nil
		}
		return canonicalizeValue(rv.Elem().Interface())
	case reflect.Slice, reflect.Array:
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			c, err := canonicalizeValue(rv.Index(i).Interface())
			if err != nil {
				return nil, err
			}
			if _, isUndef := c.(undefinedSentinel); isUndef {
				out[i] = nil
			} else {
				out[i] = c
			}
		}
		return out, nil
	case reflect.Map, reflect.Struct:
		// Normalize via JSON round-trip (respecting json tags & omitempty), then sort keys recursively.
		raw, err := marshalJSONNoEscape(value)
		if err != nil {
			return nil, err
		}
		var generic any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&generic); err != nil {
			return nil, err
		}
		return canonicalizeValue(generic)
	default:
		return value, nil
	}
}

// orderedMap serializes JSON object keys in deterministic sorted order.
type orderedMap struct {
	keys   []string
	values map[string]any
}

func (m orderedMap) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range m.keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, err := marshalJSONNoEscape(k)
		if err != nil {
			return nil, err
		}
		vb, err := marshalJSONNoEscape(m.values[k])
		if err != nil {
			return nil, err
		}
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(vb)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func canonicalizeMap(input map[string]any) (orderedMap, error) {
	keys := make([]string, 0, len(input))
	values := make(map[string]any, len(input))
	for k, v := range input {
		if _, isUndef := v.(undefinedSentinel); isUndef {
			continue
		}
		c, err := canonicalizeValue(v)
		if err != nil {
			return orderedMap{}, err
		}
		if _, isUndef := c.(undefinedSentinel); isUndef {
			continue
		}
		keys = append(keys, k)
		values[k] = c
	}
	sort.Strings(keys)
	return orderedMap{keys: keys, values: values}, nil
}

func parseStrictInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i), true
		}
		f, err := n.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f {
			return 0, false
		}
		return int(f), true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n {
			return 0, false
		}
		return int(n), true
	default:
		return 0, false
	}
}

func copyCursor(c *bindings.PaginationCursor) *bindings.PaginationCursor {
	if c == nil {
		return nil
	}
	v := *c
	return &v
}

func marshalJSONNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	b := buf.Bytes()
	if len(b) > 0 && b[len(b)-1] == '\n' {
		b = b[:len(b)-1]
	}
	return b, nil
}
