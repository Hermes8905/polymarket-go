package orders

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
)

func TestResolveMarketPriceFromOrderBook(t *testing.T) {
	// Source: packages/client/src/actions/orders/estimate.ts:243-344.
	// Asks are ordered descending (highest ask first, best/lowest ask last).
	// Bids are ordered ascending (lowest bid first, best/highest bid last).
	book := clob.OrderBook{
		AssetId:  "111",
		TokenId:  "111",
		TickSize: bindings.TickSize0_01,
		Asks: []clob.OrderBookLevel{
			{Price: "0.60", Size: "100"}, // notional 60
			{Price: "0.55", Size: "20"},  // notional 11
			{Price: "0.52", Size: "10"},  // notional 5.2 (best ask, index len-1)
		},
		Bids: []clob.OrderBookLevel{
			{Price: "0.40", Size: "50"}, // worst bid
			{Price: "0.48", Size: "15"},
			{Price: "0.50", Size: "10"}, // best bid (index len-1)
		},
	}

	// BUY $5 fits within best ask (10 * 0.52 = 5.2 >= 5) -> 0.52.
	p, err := ResolveMarketPriceFromOrderBook(ResolveMarketPriceFromOrderBookParams{
		Amount:    5,
		OrderBook: book,
		OrderType: bindings.OrderTypeFOK,
		Side:      bindings.OrderSideBuy,
	})
	if err != nil || p != 0.52 {
		t.Fatalf("BUY $5 = (%v, %v), want 0.52", p, err)
	}

	// BUY $10 crosses 0.52 (5.2) into 0.55 (5.2 + 11 = 16.2 >= 10) -> 0.55.
	p, err = ResolveMarketPriceFromOrderBook(ResolveMarketPriceFromOrderBookParams{
		Amount:    10,
		OrderBook: book,
		OrderType: bindings.OrderTypeFOK,
		Side:      bindings.OrderSideBuy,
	})
	if err != nil || p != 0.55 {
		t.Fatalf("BUY $10 = (%v, %v), want 0.55", p, err)
	}

	// BUY $1000 FOK fails with InsufficientLiquidityError; FAK falls back to asks[0] (0.60).
	var liqErr *client.InsufficientLiquidityError
	if _, err := ResolveMarketPriceFromOrderBook(ResolveMarketPriceFromOrderBookParams{
		Amount:    1000,
		OrderBook: book,
		OrderType: bindings.OrderTypeFOK,
		Side:      bindings.OrderSideBuy,
	}); !errors.As(err, &liqErr) {
		t.Fatalf("BUY $1000 FOK expected InsufficientLiquidityError, got %v", err)
	}
	p, err = ResolveMarketPriceFromOrderBook(ResolveMarketPriceFromOrderBookParams{
		Amount:    1000,
		OrderBook: book,
		OrderType: bindings.OrderTypeFAK,
		Side:      bindings.OrderSideBuy,
	})
	if err != nil || p != 0.60 {
		t.Fatalf("BUY $1000 FAK = (%v, %v), want 0.60", p, err)
	}

	// SELL 20 shares crosses 0.50 (10) into 0.48 (10+15=25 >= 20) -> 0.48.
	p, err = ResolveMarketPriceFromOrderBook(ResolveMarketPriceFromOrderBookParams{
		Amount:    20,
		OrderBook: book,
		OrderType: bindings.OrderTypeFOK,
		Side:      bindings.OrderSideSell,
	})
	if err != nil || p != 0.48 {
		t.Fatalf("SELL 20 = (%v, %v), want 0.48", p, err)
	}

	// Empty book throws InsufficientLiquidityError for both FAK and FOK.
	emptyBook := clob.OrderBook{TickSize: bindings.TickSize0_01}
	if _, err := ResolveMarketPriceFromOrderBook(ResolveMarketPriceFromOrderBookParams{
		Amount:    1,
		OrderBook: emptyBook,
		OrderType: bindings.OrderTypeFAK,
		Side:      bindings.OrderSideBuy,
	}); !errors.As(err, &liqErr) {
		t.Fatalf("empty book expected InsufficientLiquidityError, got %v", err)
	}
}

func TestEstimateMarketPriceHTTP(t *testing.T) {
	// Source: packages/client/src/actions/orders/estimate.ts:193-240.
	const condID = "0xbd31dc8a20211944f6b70f31557f1001557b59905b7738480ca09bd4532f84af"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"market":"` + condID + `","asset_id":"111",
			"bids":[{"price":"0.45","size":"20"}],
			"asks":[{"price":"0.55","size":"10"},{"price":"0.53","size":"10"}],
			"min_order_size":"5","tick_size":"0.01","neg_risk":false
		}`))
	}))
	defer srv.Close()

	clobURL := srv.URL
	env := client.ForkEnvironmentConfig(client.EnvironmentConfigFork{
		Name: "test",
		Clob: &client.ClobEndpointsFork{Rest: &clobURL},
	})
	pub := client.NewPublicClient(client.PublicClientOptions{
		Environment: &env,
		Now:         func() time.Time { return time.Unix(1700000000, 0) },
	})

	price, err := EstimateMarketPrice(context.Background(), pub, EstimateMarketPriceRequest{
		AssetId: "111",
		Side:    bindings.OrderSideBuy,
		Amount:  5,
	})
	if err != nil || price != 0.53 {
		t.Fatalf("EstimateMarketPrice = (%v, %v), want 0.53", price, err)
	}

	// Default orderType is FOK (estimate.ts:33), so excessive amount fails with InsufficientLiquidityError.
	var liqErr *client.InsufficientLiquidityError
	if _, err := EstimateMarketPrice(context.Background(), pub, EstimateMarketPriceRequest{
		TokenId: "111",
		Side:    bindings.OrderSideBuy,
		Amount:  999,
	}); !errors.As(err, &liqErr) {
		t.Fatalf("expected InsufficientLiquidityError for default FOK overflow, got %v", err)
	}
}
