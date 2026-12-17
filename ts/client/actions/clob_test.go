package actions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

func TestClobPublicMarketActions(t *testing.T) {
	// Source: packages/client/src/actions/clob.ts:369-759.
	const (
		condID      = "0xbd31dc8a20211944f6b70f31557f1001557b59905b7738480ca09bd4532f84af"
		builderCode = "0xabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcd"
		unknownCode = "0x1111111111111111111111111111111111111111111111111111111111111111"
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/markets-by-token/111":
			_, _ = w.Write([]byte(`{"condition_id":"` + condID + `"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/clob-markets/"+condID:
			_, _ = w.Write([]byte(`{"mts":0.01,"nr":true,"fd":{"r":0.02,"e":1},"t":[{"t":"111","o":"Yes"},{"t":"222","o":"No"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/fees/builder-fees/"+builderCode:
			_, _ = w.Write([]byte(`{"builder_maker_fee_rate_bps":50,"builder_taker_fee_rate_bps":100}`))
		case r.Method == http.MethodGet && r.URL.Path == "/fees/builder-fees/"+unknownCode:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/price":
			if r.URL.Query().Get("token_id") != "111" || r.URL.Query().Get("side") != "BUY" {
				t.Errorf("unexpected /price query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"price":"0.52"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/book":
			if r.URL.Query().Get("token_id") != "111" {
				t.Errorf("unexpected /book query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{
				"market":"` + condID + `","asset_id":"111","bids":[{"price":"0.50","size":"10"}],
				"asks":[{"price":"0.52","size":"20"}],"min_order_size":"5","tick_size":"0.01","neg_risk":false
			}`))
		case r.Method == http.MethodPost && r.URL.Path == "/books":
			var body []map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 2 || body[0]["token_id"] != "111" || body[1]["token_id"] != "222" {
				t.Errorf("unexpected /books body: %+v err=%v", body, err)
			}
			_, _ = w.Write([]byte(`[
				{"market":"` + condID + `","asset_id":"111","bids":[],"asks":[],"min_order_size":"5","tick_size":"0.01","neg_risk":false},
				{"market":"` + condID + `","asset_id":"222","bids":[],"asks":[],"min_order_size":"5","tick_size":"0.01","neg_risk":false}
			]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	pub := newTestPublicClient(srv.URL, srv.URL, time.Unix(1700000000, 0))

	gotCond, err := ResolveConditionByToken(context.Background(), pub, ResolveConditionByTokenRequest{AssetId: "111"})
	if err != nil || gotCond != condID {
		t.Fatalf("ResolveConditionByToken = (%q, %v)", gotCond, err)
	}

	info, err := FetchMarketInfo(context.Background(), pub, FetchMarketInfoRequest{ConditionId: condID})
	if err != nil || info.TickSize != bindings.TickSize0_01 || !info.NegRisk || info.FeeInfo.Rate != 0.02 || len(info.Tokens) != 2 {
		t.Fatalf("FetchMarketInfo = (%+v, %v)", info, err)
	}

	rates, err := FetchBuilderFeeRates(context.Background(), pub, FetchBuilderFeeRatesRequest{BuilderCode: builderCode})
	if err != nil || rates.Maker != 0.005 || rates.Taker != 0.01 {
		t.Fatalf("FetchBuilderFeeRates = (%+v, %v)", rates, err)
	}

	// 404 on builder fee rates maps to UserInputError("Unknown builder code: ...") (clob.ts:476-482).
	_, err = FetchBuilderFeeRates(context.Background(), pub, FetchBuilderFeeRatesRequest{BuilderCode: unknownCode})
	var userErr *client.UserInputError
	if !errors.As(err, &userErr) || !strings.Contains(userErr.Message, "Unknown builder code: "+unknownCode) {
		t.Fatalf("expected UserInputError for unknown builder code, got %v", err)
	}

	price, err := FetchPrice(context.Background(), pub, FetchPriceRequest{TokenId: "111", Side: bindings.OrderSideBuy})
	if err != nil || price != "0.52" {
		t.Fatalf("FetchPrice = (%q, %v)", price, err)
	}

	book, err := FetchOrderBook(context.Background(), pub, FetchOrderBookRequest{AssetId: "111"})
	if err != nil || book.AssetId != "111" || len(book.Asks) != 1 || book.TickSize != bindings.TickSize0_01 {
		t.Fatalf("FetchOrderBook = (%+v, %v)", book, err)
	}

	books, err := FetchOrderBooks(context.Background(), pub, FetchOrderBooksRequest{{AssetId: "111"}, {TokenId: "222"}})
	if err != nil || len(books) != 2 || books[1].AssetId != "222" {
		t.Fatalf("FetchOrderBooks = (%+v, %v)", books, err)
	}

	if _, err := FetchOrderBooks(context.Background(), pub, nil); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError for empty FetchOrderBooks, got %v", err)
	}
}
