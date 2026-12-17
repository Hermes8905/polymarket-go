package actions

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

func TestListMarketsKeysetVersionAndClosedAnyValidation(t *testing.T) {
	// Source: packages/client/tests/integration/markets.test.ts:49-120 & actions/markets.ts:60-253.
	var seenURLs []*url.URL

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenURLs = append(seenURLs, r.URL)
		if r.URL.Path != "/markets/keyset" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("after_cursor") == "" {
			_, _ = w.Write([]byte(`{
				"markets":[{"id":"10","question":"Q1","outcomes":"[\"Yes\",\"No\"]","outcomePrices":"[\"0.5\",\"0.5\"]"}],
				"next_cursor":"mkt-cur-2"
			}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"markets":[{"id":"11","question":"Q2","outcomes":"[\"Yes\",\"No\"]","outcomePrices":"[\"0.6\",\"0.4\"]"}]
		}`))
	}))
	defer srv.Close()

	pub := newTestPublicClient(srv.URL, srv.URL, time.Unix(1700000000, 0))

	// 1. closed: 'any' without identifiers rejected before transport (markets.test.ts:72-82).
	var userErr *client.UserInputError
	tagID := 1
	for _, req := range []ListMarketsRequest{
		{Closed: ClosedFilterAny},
		{Closed: ClosedFilterAny, Ids: []int{}},
		{Closed: ClosedFilterAny, Slug: []string{}, TagId: &tagID},
	} {
		if _, err := ListMarkets(pub, req); !errors.As(err, &userErr) {
			t.Fatalf("ListMarkets(%+v): expected UserInputError, got %v", req, err)
		}
	}

	// 2. Malformed version rejected before transport (markets.test.ts:109-119).
	for _, badVer := range [][]gamma.ProtocolVersion{
		{},
		{gamma.ProtocolVersionV1, gamma.ProtocolVersionV2, gamma.ProtocolVersionV1},
		{gamma.ProtocolVersionV1, gamma.ProtocolVersion("v3")},
	} {
		if _, err := ListMarkets(pub, ListMarketsRequest{Version: badVer}); !errors.As(err, &userErr) {
			t.Fatalf("ListMarkets(version=%v): expected UserInputError, got %v", badVer, err)
		}
	}
	if len(seenURLs) != 0 {
		t.Fatalf("expected 0 requests on validation failures, got %d", len(seenURLs))
	}

	// 3. Default request explicitly sends version=v1&version=v2 and retains it across pages (markets.test.ts:84-107).
	ps := 2
	pager, err := ListMarkets(pub, ListMarketsRequest{PageSize: &ps})
	if err != nil {
		t.Fatalf("ListMarkets error: %v", err)
	}
	var all []gamma.Market
	for page, err := range pager.Pages(context.Background()) {
		if err != nil {
			t.Fatalf("Pages error: %v", err)
		}
		all = append(all, page.Items...)
	}
	if len(all) != 2 || all[0].Id != "10" || all[1].Id != "11" {
		t.Fatalf("unexpected markets: %+v", all)
	}
	if len(seenURLs) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(seenURLs))
	}
	for i, u := range seenURLs {
		if !slices.Equal(u.Query()["version"], []string{"v1", "v2"}) {
			t.Fatalf("request %d version = %v, want [v1 v2]", i, u.Query()["version"])
		}
	}
	if seenURLs[0].Query().Has("after_cursor") || seenURLs[1].Query().Get("after_cursor") != "mkt-cur-2" {
		t.Fatalf("unexpected after_cursor progression: %v -> %v", seenURLs[0].RawQuery, seenURLs[1].RawQuery)
	}

	// 4. closed: 'any' with slug succeeds and sends closed=any&slug=... (markets.test.ts:49-70).
	seenURLs = nil
	pClosedAny, err := ListMarkets(pub, ListMarketsRequest{
		Closed: ClosedFilterAny,
		Slug:   []string{"some-market"},
	})
	if err != nil {
		t.Fatalf("ListMarkets(closed=any, slug) error: %v", err)
	}
	if _, err := pClosedAny.FirstPage(context.Background()); err != nil {
		t.Fatalf("FirstPage error: %v", err)
	}
	q := seenURLs[0].Query()
	if q.Get("closed") != "any" || !slices.Equal(q["slug"], []string{"some-market"}) {
		t.Fatalf("unexpected query: %v", q)
	}
}
