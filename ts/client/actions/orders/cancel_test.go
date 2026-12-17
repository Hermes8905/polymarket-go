package orders

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

func TestCancelOrderAllAndMarketOrders(t *testing.T) {
	// Source: packages/client/src/actions/orders/cancel.ts:85-94,265-269,319-345.
	var (
		lastMethod string
		lastPath   string
		lastBody   map[string]any
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastMethod = r.Method
		lastPath = r.URL.Path
		lastBody = nil
		_ = json.NewDecoder(r.Body).Decode(&lastBody)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/order" {
			// Verify HTTP 200 with not_canceled returns verbatim without throwing (plan section 2.1).
			_, _ = w.Write([]byte(`{"canceled":[],"not_canceled":{"ord-1":"already matched"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"canceled":["ord-1","ord-2"],"not_canceled":{}}`))
	}))
	defer srv.Close()

	sc := newOrderTestSecureClient(t, srv.URL, nil)

	resp, err := CancelOrder(context.Background(), sc, CancelOrderRequest{OrderId: "ord-1"})
	if err != nil {
		t.Fatalf("CancelOrder error: %v", err)
	}
	if lastMethod != http.MethodDelete || lastPath != "/order" || lastBody["orderID"] != "ord-1" {
		t.Fatalf("CancelOrder request = %s %s %+v", lastMethod, lastPath, lastBody)
	}
	if len(resp.Canceled) != 0 || resp.NotCanceled[bindings.ToOrderId("ord-1")] != "already matched" {
		t.Fatalf("CancelOrder must return not_canceled verbatim, got %+v", resp)
	}

	respAll, err := CancelAll(context.Background(), sc)
	if err != nil || lastMethod != http.MethodDelete || lastPath != "/cancel-all" || len(respAll.Canceled) != 2 {
		t.Fatalf("CancelAll = (%+v, %v) req=%s %s", respAll, err, lastMethod, lastPath)
	}

	respMkt, err := CancelMarketOrders(context.Background(), sc, CancelMarketOrdersRequest{
		AssetId: "111",
		Market:  "0xbd31dc8a20211944f6b70f31557f1001557b59905b7738480ca09bd4532f84af",
	})
	if err != nil || lastMethod != http.MethodDelete || lastPath != "/cancel-market-orders" ||
		lastBody["asset_id"] != "111" || lastBody["market"] == nil || len(respMkt.Canceled) != 2 {
		t.Fatalf("CancelMarketOrders = (%+v, %v) body=%+v", respMkt, err, lastBody)
	}

	// Missing both market and assetId fails with UserInputError before HTTP (cancel.ts:36-45).
	var userErr *client.UserInputError
	if _, err := CancelMarketOrders(context.Background(), sc, CancelMarketOrdersRequest{}); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError when market and assetId both absent, got %v", err)
	}

	// Non-deposit-wallet cannot call CancelAllWalletOrders (cancel.ts:142-151).
	if _, err := CancelAllWalletOrders(context.Background(), sc); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError for CancelAllWalletOrders on EOA, got %v", err)
	}
}
