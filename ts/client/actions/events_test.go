package actions

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

func TestListEventsKeysetVersionDefaultAndCursorFingerprint(t *testing.T) {
	// Source: packages/client/tests/integration/events.test.ts:33-250 & actions/events.ts:211-257
	// plus FILE_MAP #46 requirement to always explicitly send version=v1,v2 when omitted.
	var seenURLs []*url.URL

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenURLs = append(seenURLs, r.URL)
		if r.URL.Path != "/events/keyset" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("after_cursor") == "" {
			_, _ = w.Write([]byte(`{"events":[{"id":"1","title":"Event 1"}],"next_cursor":"raw-cur-2"}`))
			return
		}
		_, _ = w.Write([]byte(`{"events":[{"id":"2","title":"Event 2"}]}`))
	}))
	defer srv.Close()

	pub := newTestPublicClient(srv.URL, srv.URL, time.Unix(1700000000, 0))

	// 1. Default request sends closed=false and explicit version=v1&version=v2.
	ps := 2
	pager, err := ListEvents(pub, ListEventsRequest{PageSize: &ps})
	if err != nil {
		t.Fatalf("ListEvents error: %v", err)
	}
	first, err := pager.FirstPage(context.Background())
	if err != nil {
		t.Fatalf("FirstPage error: %v", err)
	}
	if len(first.Items) != 1 || first.Items[0].Id != "1" || !first.HasMore || first.NextCursor == nil {
		t.Fatalf("unexpected first page: %+v", first)
	}
	if len(seenURLs) != 1 {
		t.Fatalf("expected 1 request, got %d", len(seenURLs))
	}
	q := seenURLs[0].Query()
	if q.Get("closed") != "false" || q.Get("limit") != "2" || !slices.Equal(q["version"], []string{"v1", "v2"}) || q.Has("after_cursor") {
		t.Fatalf("unexpected query params: %v", q)
	}

	// 2. Reusing cursor for a different query (different version or closed) fails BEFORE transport.
	seenBefore := len(seenURLs)
	var userErr *client.UserInputError

	pWrongVersion, err := ListEvents(pub, ListEventsRequest{
		PageSize: &ps,
		Version:  []gamma.ProtocolVersion{gamma.ProtocolVersionV1},
	})
	if err != nil {
		t.Fatalf("ListEvents(v1) error: %v", err)
	}
	if _, err := pWrongVersion.From(first.NextCursor).FirstPage(context.Background()); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError on mismatched version cursor, got %v", err)
	}

	pWrongClosed, err := ListEvents(pub, ListEventsRequest{
		Closed:   ClosedFilterTrue,
		PageSize: &ps,
	})
	if err != nil {
		t.Fatalf("ListEvents(closed=true) error: %v", err)
	}
	if _, err := pWrongClosed.From(first.NextCursor).FirstPage(context.Background()); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError on mismatched closed cursor, got %v", err)
	}

	// Damaged keyset envelope is also rejected before transport (events.test.ts:218-227).
	damaged := bindings.ToPaginationCursor(base64.StdEncoding.EncodeToString([]byte(`{"kind":"keyset","fingerprint":42,"cursor":"t"}`)))
	if _, err := pager.From(&damaged).FirstPage(context.Background()); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError on damaged cursor, got %v", err)
	}
	if len(seenURLs) != seenBefore {
		t.Fatalf("expected zero HTTP requests for rejected cursors, got %d new requests", len(seenURLs)-seenBefore)
	}

	// 3. Same query with a different pageSize continues cleanly and sends after_cursor=raw-cur-2.
	ps3 := 3
	pDiffSize, err := ListEvents(pub, ListEventsRequest{PageSize: &ps3})
	if err != nil {
		t.Fatalf("ListEvents(pageSize=3) error: %v", err)
	}
	second, err := pDiffSize.From(first.NextCursor).FirstPage(context.Background())
	if err != nil {
		t.Fatalf("second page error: %v", err)
	}
	if len(second.Items) != 1 || second.Items[0].Id != "2" || second.HasMore {
		t.Fatalf("unexpected second page: %+v", second)
	}
	q2 := seenURLs[len(seenURLs)-1].Query()
	if q2.Get("after_cursor") != "raw-cur-2" || q2.Get("limit") != "3" || !slices.Equal(q2["version"], []string{"v1", "v2"}) {
		t.Fatalf("unexpected continuation query: %v", q2)
	}

	// 4. Legacy raw cursor (non-SDK envelope) continues unchecked (events.test.ts:238-250).
	legacy := bindings.ToPaginationCursor("legacy-service-token")
	if _, err := pager.From(&legacy).FirstPage(context.Background()); err != nil {
		t.Fatalf("legacy cursor failed: %v", err)
	}
	if got := seenURLs[len(seenURLs)-1].Query().Get("after_cursor"); got != "legacy-service-token" {
		t.Fatalf("legacy after_cursor = %q, want legacy-service-token", got)
	}
}

func TestListEventsRejectsMalformedVersionBeforeTransport(t *testing.T) {
	// Source: packages/client/tests/integration/events.test.ts:169-186.
	pub := newTestPublicClient("http://127.0.0.1:1", "http://127.0.0.1:1", time.Unix(1700000000, 0))
	var userErr *client.UserInputError

	badCases := [][]gamma.ProtocolVersion{
		{},
		{gamma.ProtocolVersionV1, gamma.ProtocolVersionV2, gamma.ProtocolVersionV1},
		{gamma.ProtocolVersionV1, gamma.ProtocolVersion("v3")},
		{gamma.ProtocolVersion("v3")},
	}
	for _, tc := range badCases {
		if _, err := ListEvents(pub, ListEventsRequest{Version: tc}); !errors.As(err, &userErr) {
			t.Fatalf("ListEvents(version=%v): expected UserInputError, got %v", tc, err)
		}
	}
}
