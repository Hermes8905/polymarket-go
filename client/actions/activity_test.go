package actions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/data"
	"github.com/Hermes8905/polymarket-go/client"
)

func testWireTradeActivity(wallet, txHash, cid, tokenID, side, size, usdcSize, price string, ts int64) map[string]any {
	return map[string]any{
		"proxy_wallet":            wallet,
		"timestamp":               ts,
		"condition_id":            cid,
		"type":                    "TRADE",
		"size":                    json.Number(size),
		"usdc_size":               json.Number(usdcSize),
		"transaction_hash":        txHash,
		"price":                   json.Number(price),
		"token_id":                tokenID,
		"side":                    side,
		"outcome_index":           1,
		"title":                   "Team A vs. Team B",
		"slug":                    "team-a-vs-team-b",
		"icon":                    "",
		"event_slug":              "esports-event-1",
		"outcome":                 "Team B",
		"name":                    "ExampleTrader",
		"pseudonym":               "",
		"bio":                     "",
		"profile_image":           "",
		"profile_image_optimized": "",
	}
}

func TestListActivityQueryParamsFirstPageAndUnknownType(t *testing.T) {
	t.Parallel()

	user := bindings.EvmAddress("0x7c3db723f1d4d8cb9c550095203b686cb11e5c6b")
	cid := "0x" + strings.Repeat("a", 64)
	txHash := "0x" + strings.Repeat("b", 64)

	t.Run("disables_deposits_withdrawals_exclusion_by_default", func(t *testing.T) {
		t.Parallel()
		var gotQuery url.Values
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v2/activity" {
				http.NotFound(w, r)
				return
			}
			gotQuery = r.URL.Query()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[],"pagination":{"limit":100,"offset":0,"has_more":false,"next_cursor":null}}`))
		}))
		defer srv.Close()

		pager, err := ListActivity(newDataTestClient(srv), ListActivityRequest{User: user})
		if err != nil {
			t.Fatalf("ListActivity() error: %v", err)
		}
		if _, err := pager.FirstPage(context.Background()); err != nil {
			t.Fatalf("FirstPage() error: %v", err)
		}
		if gotQuery.Get("user") != string(user) ||
			gotQuery.Get("exclude_deposits_withdrawals") != "false" ||
			gotQuery.Get("limit") != "100" ||
			gotQuery.Has("type") {
			t.Fatalf("unexpected default query: %v", gotQuery)
		}
	})

	t.Run("type_filter_first_page_only_and_unknown_type_tolerance", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		var gotQuery url.Values
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			gotQuery = r.URL.Query()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []any{
					testWireTradeActivity(string(user), txHash, cid, "123456", "BUY", "400.5", "208.26", "0.52", 1765700000),
					map[string]any{
						"proxy_wallet":            string(user),
						"timestamp":               1765700001,
						"condition_id":            "",
						"type":                    "FUTURE_TYPE",
						"size":                    0,
						"usdc_size":               10,
						"transaction_hash":        txHash,
						"price":                   0,
						"token_id":                "",
						"side":                    "",
						"outcome_index":           999,
						"title":                   "",
						"slug":                    "",
						"icon":                    "",
						"event_slug":              "",
						"outcome":                 "",
						"name":                    "",
						"pseudonym":               "",
						"bio":                     "",
						"profile_image":           "",
						"profile_image_optimized": "",
					},
				},
				"pagination": map[string]any{
					"limit":       50,
					"offset":      0,
					"has_more":    true,
					"next_cursor": "cur-page-2",
				},
			})
		}))
		defer srv.Close()

		pageSize := 50
		pager, err := ListActivity(newDataTestClient(srv), ListActivityRequest{
			User:     user,
			Type:     []data.ActivityType{data.ActivityTypeTrade},
			PageSize: &pageSize,
		})
		if err != nil {
			t.Fatalf("ListActivity() error: %v", err)
		}
		page, err := pager.FirstPage(context.Background())
		if err != nil {
			t.Fatalf("FirstPage() error: %v", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("FirstPage must send exactly 1 HTTP request, got %d", calls.Load())
		}
		if gotQuery.Get("user") != string(user) ||
			gotQuery.Get("type") != "TRADE" ||
			gotQuery.Get("exclude_deposits_withdrawals") != "false" ||
			gotQuery.Get("limit") != "50" {
			t.Fatalf("unexpected query: %v", gotQuery)
		}
		if !page.HasMore || page.NextCursor == nil || string(*page.NextCursor) != "cur-page-2" {
			t.Fatalf("unexpected page cursor state: %+v", page)
		}
		if len(page.Items) != 2 {
			t.Fatalf("expected 2 items, got %d", len(page.Items))
		}
		trade, ok := page.Items[0].AsClobTrade()
		if !ok || trade.Timestamp != 1765700000000 || string(trade.Shares) != "400.5" || string(trade.Amount) != "208.26" || string(trade.Price) != "0.52" {
			t.Fatalf("unexpected trade row: %+v", page.Items[0])
		}
		opaque, ok := page.Items[1].AsOpaque()
		if !ok || opaque.Type.String() != "FUTURE_TYPE" {
			t.Fatalf("expected opaque FUTURE_TYPE row, got %+v", page.Items[1])
		}
	})

	t.Run("multiple_types_comma_separated", func(t *testing.T) {
		t.Parallel()
		var gotQuery url.Values
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotQuery = r.URL.Query()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[],"pagination":{"limit":100,"offset":0,"has_more":false,"next_cursor":null}}`))
		}))
		defer srv.Close()

		pager, err := ListActivity(newDataTestClient(srv), ListActivityRequest{
			User: user,
			Type: []data.ActivityType{data.ActivityTypeTrade, data.ActivityTypeDeposit},
		})
		if err != nil {
			t.Fatalf("ListActivity() error: %v", err)
		}
		if _, err := pager.FirstPage(context.Background()); err != nil {
			t.Fatalf("FirstPage() error: %v", err)
		}
		if gotQuery.Get("type") != "TRADE,DEPOSIT" || gotQuery.Get("exclude_deposits_withdrawals") != "false" {
			t.Fatalf("unexpected query: %v", gotQuery)
		}
	})
}

func TestListActivityValidationAndErrors(t *testing.T) {
	t.Parallel()

	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer srv.Close()
	c := newDataTestClient(srv)

	validUser := bindings.EvmAddress("0x7c3db723f1d4d8cb9c550095203b686cb11e5c6b")
	cid := bindings.ConditionId("0x" + strings.Repeat("a", 64))
	badSide := bindings.OrderSide("HOLD")
	zeroPage := 0
	hugePage := 1001
	start, end := int64(200), int64(100)

	invalidReqs := []struct {
		name string
		req  ListActivityRequest
	}{
		{name: "empty_user", req: ListActivityRequest{}},
		{name: "invalid_user", req: ListActivityRequest{User: "not-an-address"}},
		{name: "empty_type_slice", req: ListActivityRequest{User: validUser, Type: []data.ActivityType{}}},
		{name: "invalid_type", req: ListActivityRequest{User: validUser, Type: []data.ActivityType{"BOGUS"}}},
		{name: "invalid_side", req: ListActivityRequest{User: validUser, Side: &badSide}},
		{name: "condition_and_event_mutually_exclusive", req: ListActivityRequest{User: validUser, ConditionIds: []bindings.ConditionId{cid}, EventIds: []bindings.EventId{"1"}}},
		{name: "page_size_zero", req: ListActivityRequest{User: validUser, PageSize: &zeroPage}},
		{name: "page_size_over_1000", req: ListActivityRequest{User: validUser, PageSize: &hugePage}},
		{name: "window_end_before_start", req: ListActivityRequest{User: validUser, Window: &TimeWindow{Start: &start, End: &end}}},
	}

	for _, tc := range invalidReqs {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ListActivity(c, tc.req)
			if err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
			var inputErr *client.UserInputError
			if !errors.As(err, &inputErr) || !ListActivityErrorGuard.IsError(err) {
				t.Fatalf("expected *UserInputError matched by guard, got %T: %v", err, err)
			}
		})
	}
	if called {
		t.Fatal("invalid requests must fail locally without HTTP calls")
	}

	t.Run("http_400_rejected_error", func(t *testing.T) {
		t.Parallel()
		errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"bad cursor","code":"invalid_request"}`))
		}))
		defer errSrv.Close()

		pager, err := ListActivity(newDataTestClient(errSrv), ListActivityRequest{User: validUser})
		if err != nil {
			t.Fatalf("ListActivity() error: %v", err)
		}
		_, err = pager.FirstPage(context.Background())
		var rejErr *client.RequestRejectedError
		if !errors.As(err, &rejErr) || rejErr.Status != http.StatusBadRequest || !ListActivityErrorGuard.IsError(err) {
			t.Fatalf("expected 400 *RequestRejectedError matched by guard, got %T: %v", err, err)
		}
	})
}
