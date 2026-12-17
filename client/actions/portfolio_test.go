package actions

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/data"
	"github.com/Hermes8905/polymarket-go/client"
)

func newDataTestClient(srv *httptest.Server) *client.PublicClient {
	env := client.Production()
	env.Data.Rest = srv.URL
	return client.NewPublicClient(client.PublicClientOptions{
		Environment: &env,
		Fetch:       srv.Client().Do,
		Sleep:       func(context.Context, time.Duration) error { return nil },
	})
}

func testWirePosition(tokenID, condID string, size, avgPrice, curValue string, redeemable bool, outcomeIdx int) map[string]any {
	return map[string]any{
		"proxy_wallet":         "0x7c3db723f1d4d8cb9c550095203b686cb11e5c6b",
		"token_id":             tokenID,
		"condition_id":         condID,
		"current_size":         json.Number(size),
		"avg_price":            json.Number(avgPrice),
		"entry_cost_usdc":      10,
		"entry_fees_usdc":      0,
		"total_cost_usdc":      10,
		"current_price":        0.55,
		"current_value":        json.Number(curValue),
		"total_size":           json.Number(size),
		"realized_pnl":         0,
		"unrealized_pnl":       1.25,
		"total_pnl":            1.25,
		"percent_pnl":          12.5,
		"percent_realized_pnl": 0,
		"status":               "OPEN",
		"redeemable":           redeemable,
		"mergeable":            false,
		"negative_risk":        false,
		"archived":             false,
		"title":                "Sample Market",
		"slug":                 "sample-market",
		"outcome":              "Yes",
		"outcome_index":        outcomeIdx,
		"end_date":             "2026-12-31",
		"last_event_at":        1700000000,
		"verified":             true,
	}
}

func TestListPositionsDefaultAndExplicitParamsAndPagination(t *testing.T) {
	t.Parallel()

	user := bindings.EvmAddress("0x7c3db723f1d4d8cb9c550095203b686cb11e5c6b")
	cid1 := "0x" + strings.Repeat("a", 64)
	cid2 := "0x" + strings.Repeat("b", 64)

	t.Run("default_params_omit_status_and_filter", func(t *testing.T) {
		t.Parallel()
		var gotQuery url.Values
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v2/positions" {
				http.NotFound(w, r)
				return
			}
			gotQuery = r.URL.Query()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[],"pagination":{"limit":100,"offset":0,"has_more":false,"next_cursor":null}}`))
		}))
		defer srv.Close()

		pager, err := ListPositions(newDataTestClient(srv), ListPositionsRequest{User: &user})
		if err != nil {
			t.Fatalf("ListPositions() error: %v", err)
		}
		page, err := pager.FirstPage(context.Background())
		if err != nil {
			t.Fatalf("FirstPage() error: %v", err)
		}
		if len(page.Items) != 0 || page.HasMore {
			t.Fatalf("unexpected page: %+v", page)
		}
		if gotQuery.Get("user") != string(user) || gotQuery.Get("limit") != "100" {
			t.Fatalf("unexpected default query: %v", gotQuery)
		}
		for _, absent := range []string{"status", "filter_type", "filter_amount", "cursor", "title"} {
			if gotQuery.Has(absent) {
				t.Fatalf("expected %q to be omitted by default, got query %v", absent, gotQuery)
			}
		}
	})

	t.Run("explicit_filters_and_multi_page_cursor_walk", func(t *testing.T) {
		t.Parallel()
		var queries []url.Values
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v2/positions" {
				http.NotFound(w, r)
				return
			}
			q := r.URL.Query()
			queries = append(queries, q)
			w.Header().Set("Content-Type", "application/json")

			switch q.Get("cursor") {
			case "":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": []any{testWirePosition("101", cid1, "32254.36", "0.57", "19191.3442", false, 1)},
					"pagination": map[string]any{
						"limit": 500, "offset": 0, "has_more": true, "next_cursor": "cur-2",
					},
				})
			case "cur-2":
				// Empty intermediate page with has_more=true must continue walking.
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": []any{},
					"pagination": map[string]any{
						"limit": 500, "offset": 1, "has_more": true, "next_cursor": "cur-3",
					},
				})
			case "cur-3":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": []any{testWirePosition("202", cid2, "10.5", "0.40", "10.5", true, 999)},
					"pagination": map[string]any{
						"limit": 500, "offset": 1, "has_more": false, "next_cursor": nil,
					},
				})
			default:
				http.Error(w, "unexpected cursor", http.StatusBadRequest)
			}
		}))
		defer srv.Close()

		pageSize := 500
		ft := data.PositionFilterTypeTokens
		fa := 0.0
		st := data.PositionStatusOpen
		title := "  spaced title  "
		pager, err := ListPositions(newDataTestClient(srv), ListPositionsRequest{
			User:         &user,
			PageSize:     &pageSize,
			FilterType:   &ft,
			FilterAmount: &fa,
			Status:       &st,
			Title:        &title,
			Window:       &TimeWindow{Full: true},
		})
		if err != nil {
			t.Fatalf("ListPositions() error: %v", err)
		}

		var all []data.Position
		for page, err := range pager.Pages(context.Background()) {
			if err != nil {
				t.Fatalf("Pages() error: %v", err)
			}
			all = append(all, page.Items...)
		}
		if len(all) != 2 {
			t.Fatalf("expected 2 positions across 3 pages, got %d", len(all))
		}
		if string(all[0].CurrentSize) != "32254.36" || all[0].OutcomeIndex == nil || *all[0].OutcomeIndex != 1 {
			t.Fatalf("unexpected first position: %+v", all[0])
		}
		if !all[1].Redeemable || all[1].OutcomeIndex != nil {
			t.Fatalf("unexpected second position (outcome_index=999 must be nil): %+v", all[1])
		}

		if len(queries) != 3 {
			t.Fatalf("expected 3 HTTP requests, got %d", len(queries))
		}
		for i, q := range queries {
			if q.Get("user") != string(user) ||
				q.Get("limit") != "500" ||
				q.Get("filter_type") != "TOKENS" ||
				q.Get("filter_amount") != "0" ||
				q.Get("status") != "OPEN" ||
				q.Get("title") != "  spaced title  " ||
				q.Get("start") != "1" {
				t.Fatalf("request[%d] query mismatch: %v", i, q)
			}
		}
		if queries[0].Has("cursor") || queries[1].Get("cursor") != "cur-2" || queries[2].Get("cursor") != "cur-3" {
			t.Fatalf("unexpected cursor progression: %v", queries)
		}
	})

	t.Run("condition_ids_canonicalized_deduped_and_blank_title_omitted", func(t *testing.T) {
		t.Parallel()
		var gotQuery url.Values
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotQuery = r.URL.Query()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[],"pagination":{"limit":100,"offset":0,"has_more":false,"next_cursor":null}}`))
		}))
		defer srv.Close()

		bin31 := bindings.ConditionId("0x01" + strings.Repeat("AB", 30))
		bin32 := bindings.ConditionId("0x01" + strings.Repeat("ab", 30) + "00")
		blankTitle := " \t\u00a0 "
		pager, err := ListPositions(newDataTestClient(srv), ListPositionsRequest{
			User:         &user,
			ConditionIds: []bindings.ConditionId{bin31, bin32},
			Title:        &blankTitle,
		})
		if err != nil {
			t.Fatalf("ListPositions() error: %v", err)
		}
		if _, err := pager.FirstPage(context.Background()); err != nil {
			t.Fatalf("FirstPage() error: %v", err)
		}
		wantCID := "0x01" + strings.Repeat("ab", 30) + "00"
		if gotQuery.Get("condition_id") != wantCID {
			t.Fatalf("condition_id = %q, want %q", gotQuery.Get("condition_id"), wantCID)
		}
		if gotQuery.Has("title") {
			t.Fatalf("blank title must be omitted, got %q", gotQuery.Get("title"))
		}
	})
}

func TestListPositionsValidationAndEnvelopeErrors(t *testing.T) {
	t.Parallel()

	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer srv.Close()
	c := newDataTestClient(srv)

	validUser := bindings.EvmAddress("0x7c3db723f1d4d8cb9c550095203b686cb11e5c6b")
	badUser := bindings.EvmAddress("not-an-address")
	cidA := bindings.ConditionId("0x" + strings.Repeat("a", 64))
	cidB := bindings.ConditionId("0x" + strings.Repeat("b", 64))
	comboCID := bindings.ConditionId("0x03" + strings.Repeat("a", 60))
	closedStatus := data.PositionStatusClosed
	lostStatus := data.PositionStatusRedeemableLost
	trueVal := true
	negAmount := -0.1
	nanAmount := math.NaN()
	tooLargePage := 1001
	zeroPage := 0
	longTitle := strings.Repeat("a", 201)

	invalidReqs := []struct {
		name string
		req  ListPositionsRequest
	}{
		{name: "neither_user_nor_condition", req: ListPositionsRequest{}},
		{name: "invalid_user_address", req: ListPositionsRequest{User: &badUser}},
		{name: "multi_condition_without_user", req: ListPositionsRequest{ConditionIds: []bindings.ConditionId{cidA, cidB}}},
		{name: "combo_condition_rejected", req: ListPositionsRequest{User: &validUser, ConditionIds: []bindings.ConditionId{comboCID}}},
		{name: "both_condition_and_event", req: ListPositionsRequest{User: &validUser, ConditionIds: []bindings.ConditionId{cidA}, EventIds: []bindings.EventId{"1"}}},
		{name: "event_requires_user", req: ListPositionsRequest{ConditionIds: []bindings.ConditionId{cidA}, EventIds: []bindings.EventId{"1"}}},
		{name: "include_archived_with_closed", req: ListPositionsRequest{User: &validUser, Status: &closedStatus, IncludeArchived: &trueVal}},
		{name: "redeemable_lost_requires_user", req: ListPositionsRequest{ConditionIds: []bindings.ConditionId{cidA}, Status: &lostStatus}},
		{name: "negative_filter_amount", req: ListPositionsRequest{User: &validUser, FilterAmount: &negAmount}},
		{name: "nan_filter_amount", req: ListPositionsRequest{User: &validUser, FilterAmount: &nanAmount}},
		{name: "page_size_over_1000", req: ListPositionsRequest{User: &validUser, PageSize: &tooLargePage}},
		{name: "page_size_zero", req: ListPositionsRequest{User: &validUser, PageSize: &zeroPage}},
		{name: "title_over_200_runes", req: ListPositionsRequest{User: &validUser, Title: &longTitle}},
	}

	for _, tc := range invalidReqs {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ListPositions(c, tc.req)
			if err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
			var inputErr *client.UserInputError
			if !errors.As(err, &inputErr) || !ListPositionsErrorGuard.IsError(err) {
				t.Fatalf("expected *UserInputError matched by guard, got %T: %v", err, err)
			}
		})
	}
	if called {
		t.Fatal("invalid requests must fail locally without HTTP calls")
	}

	t.Run("inconsistent_pagination_envelope", func(t *testing.T) {
		t.Parallel()
		badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[],"pagination":{"limit":100,"offset":0,"has_more":true,"next_cursor":null}}`))
		}))
		defer badSrv.Close()

		pager, err := ListPositions(newDataTestClient(badSrv), ListPositionsRequest{User: &validUser})
		if err != nil {
			t.Fatalf("ListPositions() error: %v", err)
		}
		_, err = pager.FirstPage(context.Background())
		var unexpectedErr *client.UnexpectedResponseError
		if !errors.As(err, &unexpectedErr) || !ListPositionsErrorGuard.IsError(err) {
			t.Fatalf("expected *UnexpectedResponseError, got %T: %v", err, err)
		}
	})

	t.Run("repeated_cursor_rejected", func(t *testing.T) {
		t.Parallel()
		loopSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[],"pagination":{"limit":100,"offset":0,"has_more":true,"next_cursor":"same-cur"}}`))
		}))
		defer loopSrv.Close()

		pager, err := ListPositions(newDataTestClient(loopSrv), ListPositionsRequest{User: &validUser})
		if err != nil {
			t.Fatalf("ListPositions() error: %v", err)
		}
		var walkErr error
		for _, err := range pager.Pages(context.Background()) {
			if err != nil {
				walkErr = err
				break
			}
		}
		var unexpectedErr *client.UnexpectedResponseError
		if !errors.As(walkErr, &unexpectedErr) {
			t.Fatalf("expected *UnexpectedResponseError on repeated cursor, got %T: %v", walkErr, walkErr)
		}
	})
}
