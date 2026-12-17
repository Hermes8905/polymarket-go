package client

import (
	"context"
	"encoding/base64"
	"errors"
	"reflect"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
)

func intPtr(v int) *int { return &v }

func cursorPtr(s string) *bindings.PaginationCursor {
	c := bindings.ToPaginationCursor(s)
	return &c
}

func TestClobEndCursorHelpers(t *testing.T) {
	// Source: bindings/clob/pagination.ts (EndCursor = "LTE=").
	if !IsClobEndCursor(nil) {
		t.Fatalf("nil cursor should be end cursor")
	}
	if !IsClobEndCursor(cursorPtr("")) {
		t.Fatalf("empty cursor should be end cursor")
	}
	if !IsClobEndCursor(cursorPtr(clob.EndCursor)) {
		t.Fatalf("LTE= should be end cursor")
	}
	if IsClobEndCursor(cursorPtr("MA==")) {
		t.Fatalf("MA== should not be end cursor")
	}

	hasMore, next := ResolveClobNextCursor("LTE=")
	if hasMore || next != nil {
		t.Fatalf("ResolveClobNextCursor(LTE=) = (%v, %v), want (false, nil)", hasMore, next)
	}
	hasMore, next = ResolveClobNextCursor("MTI=")
	if !hasMore || next == nil || *next != "MTI=" {
		t.Fatalf("ResolveClobNextCursor(MTI=) = (%v, %v), want (true, MTI=)", hasMore, next)
	}
}

func TestPaginate(t *testing.T) {
	// Source: packages/client/src/pagination.test.ts:24-282.
	limits := OffsetCursorLimits{MaxOffset: intPtr(200), MaxPageSize: intPtr(100)}

	t.Run("from(nil) returns empty paginator without fetching", func(t *testing.T) {
		calls := 0
		p := Paginate(func(_ context.Context, _ *bindings.PaginationCursor) (Page[[]int], error) {
			calls++
			return Page[[]int]{Items: []int{1}, HasMore: true, NextCursor: cursorPtr("next")}, nil
		}, nil, []int{})

		page, err := p.From(nil).FirstPage(context.Background())
		if err != nil || len(page.Items) != 0 || page.HasMore {
			t.Fatalf("From(nil).FirstPage() = (%+v, %v)", page, err)
		}
		if calls != 0 {
			t.Fatalf("expected 0 fetches, got %d", calls)
		}
	})

	t.Run("stops aborted traversal before invoking fetch again", func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(context.Background())
		defer cancel(nil)
		cause := errors.New("query disposed")
		calls := 0
		p := Paginate(func(ctx context.Context, _ *bindings.PaginationCursor) (Page[[]int], error) {
			if err := AssertNotAborted(ctx); err != nil {
				return Page[[]int]{}, err
			}
			calls++
			return Page[[]int]{Items: []int{1}, HasMore: true, NextCursor: cursorPtr("next")}, nil
		}, nil, []int{})

		var gotErr error
		for page, err := range p.Pages(ctx) {
			if err != nil {
				gotErr = err
				break
			}
			if !reflect.DeepEqual(page.Items, []int{1}) {
				t.Fatalf("unexpected page: %+v", page)
			}
			cancel(cause)
		}
		var aborted *RequestAbortedError
		if !errors.As(gotErr, &aborted) || !errors.Is(gotErr, cause) {
			t.Fatalf("expected RequestAbortedError wrapping cause, got %v", gotErr)
		}
		if calls != 1 {
			t.Fatalf("expected 1 fetch call, got %d", calls)
		}
	})

	t.Run("yields depth-limited page and stops without following its cursor", func(t *testing.T) {
		boundaryCursor, _ := EncodeOffsetCursor(OffsetCursorState{Offset: 200, PageSize: 100})
		nextCursor, _ := EncodeOffsetCursor(OffsetCursorState{Offset: 300, PageSize: 100})
		var requested []string

		p := Paginate(func(_ context.Context, cursor *bindings.PaginationCursor) (Page[[]int], error) {
			if cursor == nil {
				requested = append(requested, "<nil>")
			} else {
				requested = append(requested, string(*cursor))
			}
			if _, err := DecodeOffsetCursor(cursor, 100, limits); err != nil {
				return Page[[]int]{}, err
			}
			if cursor == nil {
				return Page[[]int]{Items: []int{1}, HasMore: true, NextCursor: &boundaryCursor}, nil
			}
			return Page[[]int]{Items: []int{2}, HasMore: true, LimitReached: true, NextCursor: &nextCursor}, nil
		}, nil, []int{})

		var pages []Page[[]int]
		for page, err := range p.Pages(context.Background()) {
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			pages = append(pages, page)
		}
		if len(pages) != 2 || !pages[1].LimitReached {
			t.Fatalf("unexpected pages: %+v", pages)
		}
		if !reflect.DeepEqual(requested, []string{"<nil>", string(boundaryCursor)}) {
			t.Fatalf("requested = %v", requested)
		}

		// Explicitly resuming past cap throws PaginationLimitError.
		_, err := p.From(&nextCursor).FirstPage(context.Background())
		var limitErr *PaginationLimitError
		if !errors.As(err, &limitErr) {
			t.Fatalf("expected PaginationLimitError, got %v", err)
		}
	})

	t.Run("refuses continuing page without cursor", func(t *testing.T) {
		p := Paginate(func(_ context.Context, _ *bindings.PaginationCursor) (Page[[]int], error) {
			return Page[[]int]{Items: []int{1}, HasMore: true}, nil
		}, nil, []int{})

		var pages int
		var gotErr error
		for _, err := range p.Pages(context.Background()) {
			if err != nil {
				gotErr = err
				break
			}
			pages++
		}
		var respErr *UnexpectedResponseError
		if pages != 1 || !errors.As(gotErr, &respErr) {
			t.Fatalf("got pages=%d err=%v, want 1 page and UnexpectedResponseError", pages, gotErr)
		}
	})

	repeatCases := []struct {
		name          string
		initialCursor *bindings.PaginationCursor
		nextCursors   []string
	}{
		{"immediate repeat", nil, []string{"a", "a"}},
		{"two-cursor cycle", nil, []string{"a", "b", "a"}},
		{"resume at repeated cursor", cursorPtr("a"), []string{"a"}},
	}
	for _, tc := range repeatCases {
		t.Run("refuses "+tc.name, func(t *testing.T) {
			idx := 0
			p := Paginate(func(_ context.Context, _ *bindings.PaginationCursor) (Page[[]int], error) {
				next := cursorPtr(tc.nextCursors[idx])
				idx++
				return Page[[]int]{Items: []int{idx}, HasMore: true, NextCursor: next}, nil
			}, tc.initialCursor, []int{})

			var pages int
			var gotErr error
			for _, err := range p.Pages(context.Background()) {
				if err != nil {
					gotErr = err
					break
				}
				pages++
			}
			var respErr *UnexpectedResponseError
			if pages != len(tc.nextCursors) || !errors.As(gotErr, &respErr) ||
				respErr.Message != "Paginated response repeated a cursor that was already requested." {
				t.Fatalf("got pages=%d err=%v", pages, gotErr)
			}
		})
	}

	t.Run("does not share requested cursors between walks", func(t *testing.T) {
		cursorA := bindings.ToPaginationCursor("a")
		p := Paginate(func(_ context.Context, cursor *bindings.PaginationCursor) (Page[[]int], error) {
			if cursor == nil {
				return Page[[]int]{Items: []int{1}, HasMore: true, NextCursor: &cursorA}, nil
			}
			return Page[[]int]{Items: []int{2}, HasMore: false}, nil
		}, nil, []int{})

		walk := func() [][]int {
			var out [][]int
			for page, err := range p.Pages(context.Background()) {
				if err != nil {
					t.Fatalf("walk error: %v", err)
				}
				out = append(out, page.Items)
			}
			return out
		}
		w1 := walk()
		w2 := walk()
		if !reflect.DeepEqual(w1, [][]int{{1}, {2}}) || !reflect.DeepEqual(w1, w2) {
			t.Fatalf("walks mismatched: %v vs %v", w1, w2)
		}
	})
}

func TestOffsetAndKeysetCursors(t *testing.T) {
	// Source: packages/client/src/pagination.test.ts:284-406.
	limits := OffsetCursorLimits{MaxOffset: intPtr(200), MaxPageSize: intPtr(100)}

	t.Run("offset cursor exact limits", func(t *testing.T) {
		atCap, err := EncodeOffsetCursor(OffsetCursorState{Offset: 200, PageSize: 100})
		if err != nil {
			t.Fatalf("EncodeOffsetCursor: %v", err)
		}
		got, err := DecodeOffsetCursor(&atCap, 100, limits)
		if err != nil || got != (OffsetCursorState{Offset: 200, PageSize: 100}) {
			t.Fatalf("DecodeOffsetCursor at cap = (%+v, %v)", got, err)
		}

		pastCap, _ := EncodeOffsetCursor(OffsetCursorState{Offset: 201, PageSize: 20})
		_, err = DecodeOffsetCursor(&pastCap, 20, limits)
		var limitErr *PaginationLimitError
		if !errors.As(err, &limitErr) {
			t.Fatalf("expected PaginationLimitError, got %v", err)
		}

		tooLargePage, _ := EncodeOffsetCursor(OffsetCursorState{Offset: 0, PageSize: 101})
		_, err = DecodeOffsetCursor(&tooLargePage, 20, limits)
		var userErr *UserInputError
		if !errors.As(err, &userErr) {
			t.Fatalf("expected UserInputError for oversized pageSize, got %v", err)
		}

		// Exact base64 compatibility with btoa(JSON.stringify({ offset: 20, pageSize: 20 })).
		c20, _ := EncodeOffsetCursor(OffsetCursorState{Offset: 20, PageSize: 20})
		wantB64 := base64.StdEncoding.EncodeToString([]byte(`{"offset":20,"pageSize":20}`))
		if string(c20) != wantB64 {
			t.Fatalf("EncodeOffsetCursor(20, 20) = %q, want %q", c20, wantB64)
		}
	})

	t.Run("keyset cursor query fingerprinting and Unicode", func(t *testing.T) {
		query := map[string]any{
			"ascending":      false,
			"order":          "createdAt",
			"parentEntityId": "45915",
		}
		cursor, err := EncodeKeysetCursor(bindings.ToPaginationCursor("token-1"), query)
		if err != nil {
			t.Fatalf("EncodeKeysetCursor: %v", err)
		}
		payload, ok := ReadCursorPayload(cursor)
		if !ok {
			t.Fatalf("ReadCursorPayload returned false")
		}

		// Same query with different key order and UndefinedQueryValue must match.
		got, err := KeysetCursorFromPayload(payload, map[string]any{
			"parentEntityId": "45915",
			"order":          "createdAt",
			"ascending":      false,
			"extra":          UndefinedQueryValue,
		})
		if err != nil || got == nil || *got != "token-1" {
			t.Fatalf("KeysetCursorFromPayload matching query = (%v, %v), want token-1", got, err)
		}

		// Different queries or nil must fail with UserInputError.
		for _, other := range []any{
			map[string]any{"ascending": false, "order": "createdAt", "parentEntityId": "1"},
			map[string]any{"ascending": false, "order": "id", "parentEntityId": "45915"},
			map[string]any{"ascending": true, "order": "createdAt", "parentEntityId": "45915"},
			nil,
		} {
			if _, err := KeysetCursorFromPayload(payload, other); !MakeErrorGuard(IsErrorType[*UserInputError]()).IsError(err) {
				t.Fatalf("expected UserInputError for mismatched query %v, got %v", other, err)
			}
		}

		// Unicode query round-trip (pagination.test.ts:364-373).
		unicodeQuery := map[string]any{"slug": []string{"日本-🚀"}}
		uCursor, err := EncodeKeysetCursor(bindings.ToPaginationCursor("token-1"), unicodeQuery)
		if err != nil {
			t.Fatalf("unicode EncodeKeysetCursor: %v", err)
		}
		uPayload, ok := ReadCursorPayload(uCursor)
		if !ok {
			t.Fatalf("unicode ReadCursorPayload failed")
		}
		uGot, err := KeysetCursorFromPayload(uPayload, unicodeQuery)
		if err != nil || uGot == nil || *uGot != "token-1" {
			t.Fatalf("unicode KeysetCursorFromPayload = (%v, %v)", uGot, err)
		}

		// Damaged keyset envelope must fail with UserInputError rather than returning nil.
		_, err = KeysetCursorFromPayload(map[string]any{
			"kind":        "keyset",
			"fingerprint": 42,
			"cursor":      "token",
		}, query)
		var userErr *UserInputError
		if !errors.As(err, &userErr) {
			t.Fatalf("expected UserInputError for damaged keyset envelope, got %v", err)
		}

		// Foreign raw service token and offset cursor handling (pagination.test.ts:389-406).
		if _, ok := ReadCursorPayload(bindings.ToPaginationCursor("0d4LIEDh_M-BNmjH")); ok {
			t.Fatalf("expected raw service token to return ok=false")
		}
		offsetCursor, _ := EncodeOffsetCursor(OffsetCursorState{Offset: 20, PageSize: 20})
		offsetPayload, _ := ReadCursorPayload(offsetCursor)
		if got, err := KeysetCursorFromPayload(offsetPayload, query); err != nil || got != nil {
			t.Fatalf("expected offset payload to be foreign to keyset, got (%v, %v)", got, err)
		}
		if _, err := OffsetCursorFromPayload(map[string]any{"kind": "other", "offset": 0, "pageSize": 20}, limits); !errors.As(err, &userErr) {
			t.Fatalf("expected strict offset parser to reject unknown key 'kind', got %v", err)
		}
	})
}
