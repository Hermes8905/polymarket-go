package actions

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

func newTestSecureClient(t *testing.T, clobURL string) *client.SecureClient {
	t.Helper()
	signer := newLocalL1TestSigner(t)
	pub := newTestPublicClient(clobURL, clobURL, time.Unix(1700000000, 0))
	identity := client.ResolveAccountIdentity(pub.Environment(), signer.addr, signer.addr)
	return pub.NewSecureClient(
		clob.ApiKeyCreds{
			Key:        bindings.ToApiKey("test-key"),
			Secret:     "dGVzdA==",
			Passphrase: "test-pass",
		},
		identity,
		signer,
	)
}

func TestFetchOrderNullReturns404AndFoundReturnsOrder(t *testing.T) {
	// Source: packages/client/src/actions/account.ts:367-387 (HTTP 200 null -> 404 RequestRejectedError).
	const condID = "0xbd31dc8a20211944f6b70f31557f1001557b59905b7738480ca09bd4532f84af"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/data/order/missing-id":
			_, _ = w.Write([]byte(`null`))
		case "/data/order/ord-1":
			_, _ = w.Write([]byte(`{
				"id":"ord-1",
				"asset_id":"123",
				"market":"` + condID + `",
				"owner":"test-key",
				"maker_address":"0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266",
				"side":"BUY",
				"price":"0.52",
				"original_size":"10",
				"size_matched":"0",
				"outcome":"Yes",
				"order_type":"GTC",
				"status":"LIVE",
				"created_at":1700000000,
				"expiration":"0"
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sc := newTestSecureClient(t, srv.URL)

	// HTTP 200 null -> 404 RequestRejectedError.
	_, err := FetchOrder(context.Background(), sc, FetchOrderRequest{OrderId: "missing-id"})
	var rejected *client.RequestRejectedError
	if !errors.As(err, &rejected) || rejected.Status != http.StatusNotFound {
		t.Fatalf("expected 404 RequestRejectedError for HTTP 200 null, got %v", err)
	}

	// HTTP 200 order -> decoded OpenOrder.
	order, err := FetchOrder(context.Background(), sc, FetchOrderRequest{OrderId: "ord-1"})
	if err != nil {
		t.Fatalf("FetchOrder(ord-1) error: %v", err)
	}
	if order.Id != "ord-1" || order.AssetId != "123" || order.Price != "0.52" {
		t.Fatalf("unexpected order: %+v", order)
	}
}

func TestListOpenOrdersRequiresMarketWhenFilteringByAsset(t *testing.T) {
	// Source: packages/client/tests/integration/account.test.ts:18-34 & actions/account.ts:107-115.
	sc := newTestSecureClient(t, "http://127.0.0.1:1")
	var userErr *client.UserInputError

	for _, req := range []ListOpenOrdersRequest{
		{AssetId: "1"},
		{TokenId: "1"},
		{AssetId: "1", Market: "   "},
		{TokenId: "1", Market: "\t"},
	} {
		if _, err := ListOpenOrders(sc, req); !errors.As(err, &userErr) {
			t.Fatalf("ListOpenOrders(%+v): expected UserInputError, got %v", req, err)
		}
	}
}

func TestListAccountTradesPaginationAndQueryParams(t *testing.T) {
	// Source: packages/client/src/actions/account.ts:478-516.
	const condID = "0xbd31dc8a20211944f6b70f31557f1001557b59905b7738480ca09bd4532f84af"
	var seenQueries []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/data/trades" {
			http.NotFound(w, r)
			return
		}
		seenQueries = append(seenQueries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("next_cursor") == "" {
			_, _ = w.Write([]byte(`{
				"count":1,"limit":100,"next_cursor":"CUR2",
				"data":[{
					"id":"t-1","asset_id":"999","market":"` + condID + `",
					"owner":"test-key","maker_address":"0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266",
					"taker_order_id":"o-1","side":"BUY","trader_side":"TAKER",
					"price":"0.5","size":"10","outcome":"Yes","status":"CONFIRMED",
					"fee_rate_bps":"0","bucket_index":0,"maker_orders":[],
					"match_time":"1700000000","last_update":"1700000001"
				}]
			}`))
			return
		}
		_, _ = w.Write([]byte(`{"count":0,"limit":100,"next_cursor":"LTE=","data":[]}`))
	}))
	defer srv.Close()

	sc := newTestSecureClient(t, srv.URL)
	pager, err := ListAccountTrades(sc, ListAccountTradesRequest{
		AssetId: "999",
		Market:  condID,
		After:   "1700000000",
	})
	if err != nil {
		t.Fatalf("ListAccountTrades error: %v", err)
	}

	var pageCount int
	var trades []clob.ClobTrade
	for page, err := range pager.Pages(context.Background()) {
		if err != nil {
			t.Fatalf("Pages error: %v", err)
		}
		pageCount++
		trades = append(trades, page.Items...)
	}

	if pageCount != 2 || len(trades) != 1 || trades[0].Id != "t-1" {
		t.Fatalf("pages=%d trades=%+v", pageCount, trades)
	}
	if len(seenQueries) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(seenQueries))
	}
}

func TestFetchAndUpdateBalanceAllowance(t *testing.T) {
	// Source: packages/client/src/actions/account.ts:680-774.
	const spender = types.EvmAddress("0xE111180000d2663C0091e4f400237545B87B996B")
	var sequence []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sequence = append(sequence, r.URL.Path+"?"+r.URL.RawQuery)
		switch r.URL.Path {
		case "/balance-allowance/update":
			w.WriteHeader(http.StatusOK)
		case "/balance-allowance":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"balance":"5000000","allowances":{"` + string(spender) + `":"9999999"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sc := newTestSecureClient(t, srv.URL)
	resp, err := UpdateBalanceAllowance(context.Background(), sc, UpdateBalanceAllowanceRequest{
		AssetType: clob.AssetTypeConditionalV2,
		AssetId:   "2",
	})
	if err != nil {
		t.Fatalf("UpdateBalanceAllowance error: %v", err)
	}
	if resp.Balance != "5000000" {
		t.Fatalf("balance = %q, want 5000000", resp.Balance)
	}
	if len(sequence) != 2 {
		t.Fatalf("expected 2 HTTP calls (update then fetch), got %v", sequence)
	}
	wantQuery := "asset_type=CONDITIONAL-V2&signature_type=0&token_id=2"
	if sequence[0] != "/balance-allowance/update?"+wantQuery || sequence[1] != "/balance-allowance?"+wantQuery {
		t.Fatalf("unexpected call sequence: %v", sequence)
	}
}
