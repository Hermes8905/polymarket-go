package orders

import (
	"context"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

func TestCreateAndPlaceOrdersDeterministicAndTrimmedApprovals(t *testing.T) {
	// Source: packages/client/src/actions/orders/trade.ts (:73-78, :117-124, :152-157, :189-196)
	// with on-chain allowance recovery trimmed per FILE_MAP #64.
	const condID = "0xbd31dc8a20211944f6b70f31557f1001557b59905b7738480ca09bd4532f84af"
	ctfAssetID := new(big.Int).Lsh(big.NewInt(1), 40).String()
	signer := newLocalOrderSigner(t)

	var (
		lastOrderBody string
		postStatus    = http.StatusOK
		postRespBody  = `{"success":true,"orderID":"live-ord-1","status":"live","makingAmount":"5.2","takingAmount":"10"}`
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/markets-by-token/"+ctfAssetID:
			_, _ = w.Write([]byte(`{"condition_id":"` + condID + `"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/clob-markets/"+condID:
			_, _ = w.Write([]byte(`{"mts":0.01,"nr":false,"fd":{"r":0,"e":0},"t":[{"t":"` + ctfAssetID + `","o":"Yes"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/order":
			b, _ := io.ReadAll(r.Body)
			lastOrderBody = string(b)
			w.WriteHeader(postStatus)
			_, _ = w.Write([]byte(postRespBody))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sc := newOrderTestSecureClient(t, srv.URL, signer)

	// 1. Deterministic CreateLimitOrder with explicit Salt & Timestamp produces identical signatures across runs.
	req := PrepareLimitOrderRequest{
		AssetId:   ctfAssetID,
		Price:     0.52,
		Size:      10,
		Side:      bindings.OrderSideBuy,
		PostOnly:  true,
		Salt:      "987654321",
		Timestamp: "1700000000123",
	}
	order1, err := CreateLimitOrder(context.Background(), sc, req)
	if err != nil {
		t.Fatalf("CreateLimitOrder #1: %v", err)
	}
	order2, err := CreateLimitOrder(context.Background(), sc, req)
	if err != nil {
		t.Fatalf("CreateLimitOrder #2: %v", err)
	}
	if order1.Signature != order2.Signature || order1.MakerAmount != "5200000" || order1.TakerAmount != "10000000" ||
		order1.PostOnly == nil || !*order1.PostOnly || order1.Salt != "987654321" || order1.Timestamp != "1700000000123" {
		t.Fatalf("unexpected deterministic limit order: %+v vs %+v", order1, order2)
	}

	// 2. PlaceLimitOrder posts wire JSON with numeric salt and postOnly:true.
	resp, err := PlaceLimitOrder(context.Background(), sc, req)
	if err != nil || !resp.Ok || resp.OrderId != "live-ord-1" {
		t.Fatalf("PlaceLimitOrder = (%+v, %v)", resp, err)
	}
	if !strings.Contains(lastOrderBody, `"salt":987654321,`) || !strings.Contains(lastOrderBody, `"postOnly":true`) {
		t.Fatalf("unexpected POST /order body: %s", lastOrderBody)
	}

	// 3. CreateMarketOrder and PlaceMarketOrder with protected maxPrice succeed deterministically.
	maxPrice := 0.55
	mktReq := PrepareMarketOrderRequest{
		AssetId:   ctfAssetID,
		Side:      bindings.OrderSideBuy,
		Amount:    10,
		MaxPrice:  &maxPrice,
		Salt:      "55555",
		Timestamp: "1700000000456",
	}
	mktOrder, err := CreateMarketOrder(context.Background(), sc, mktReq)
	if err != nil {
		t.Fatalf("CreateMarketOrder: %v", err)
	}
	if mktOrder.OrderType != bindings.OrderTypeFAK || mktOrder.Salt != "55555" || mktOrder.Timestamp != "1700000000456" {
		t.Fatalf("unexpected CreateMarketOrder output: %+v", mktOrder)
	}

	mktResp, err := PlaceMarketOrder(context.Background(), sc, mktReq)
	if err != nil || !mktResp.Ok {
		t.Fatalf("PlaceMarketOrder = (%+v, %v)", mktResp, err)
	}
	if !strings.Contains(lastOrderBody, `"salt":55555,`) || !strings.Contains(lastOrderBody, `"orderType":"FAK"`) {
		t.Fatalf("unexpected market POST /order body: %s", lastOrderBody)
	}

	// 4. Verify auto on-chain allowance recovery is trimmed (FILE_MAP #64):
	// HTTP 400 "allowance is not enough" returns RequestRejectedError directly without SendTransaction.
	postStatus = http.StatusBadRequest
	postRespBody = `{"error":"allowance is not enough"}`
	_, err = PlaceLimitOrder(context.Background(), sc, req)
	var rejected *client.RequestRejectedError
	if !errors.As(err, &rejected) || rejected.Status != http.StatusBadRequest {
		t.Fatalf("expected direct 400 RequestRejectedError without on-chain approval retry, got %v", err)
	}
}
