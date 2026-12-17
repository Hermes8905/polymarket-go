package orders

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

func TestParsePrepareLimitOrderParams(t *testing.T) {
	// Source: packages/client/src/actions/orders/limit.test.ts:6-77.
	baseNow := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fixedNow := func() time.Time { return baseNow }

	// Accepts a GTD expiration exactly 3 minutes (180s) in the future (limit.test.ts:11-24).
	exp180 := baseNow.Unix() + 180
	parsed, err := ParsePrepareLimitOrderParams(PrepareLimitOrderRequest{
		AssetId:    "123",
		Expiration: &exp180,
		Price:      0.52,
		Side:       bindings.OrderSideBuy,
		Size:       10,
		Now:        fixedNow,
	})
	if err != nil || parsed.Expiration == nil || *parsed.Expiration != exp180 {
		t.Fatalf("exp +180s = (%+v, %v), want accepted", parsed, err)
	}

	// Rejects a GTD expiration 179s in the future (limit.test.ts:26-39).
	exp179 := baseNow.Unix() + 179
	var userErr *client.UserInputError
	if _, err := ParsePrepareLimitOrderParams(PrepareLimitOrderRequest{
		AssetId:    "123",
		Expiration: &exp179,
		Price:      0.52,
		Side:       bindings.OrderSideBuy,
		Size:       10,
		Now:        fixedNow,
	}); !errors.As(err, &userErr) {
		t.Fatalf("exp +179s expected UserInputError, got %v", err)
	}

	// Normalizes equivalent numeric and string prices before grid validation (limit.test.ts:41-59).
	priceCases := []struct {
		raw      any
		tickSize bindings.TickSizeValue
		want     int64
	}{
		{0.4 + 0.2, bindings.TickSize0_1, 600_000},
		{"0.6000000000000001", bindings.TickSize0_1, 600_000},
		{1 - 0.9999, bindings.TickSize0_0001, 100},
		{"0.00009999999999998899", bindings.TickSize0_0001, 100},
	}
	for _, tc := range priceCases {
		pFloat, err := ParsePositiveDecimalNumber(tc.raw)
		if err != nil {
			t.Fatalf("ParsePositiveDecimalNumber(%v): %v", tc.raw, err)
		}
		params, err := ParsePrepareLimitOrderParams(PrepareLimitOrderRequest{
			TokenId: "123",
			Price:   pFloat,
			Side:    bindings.OrderSideBuy,
			Size:    10,
		})
		if err != nil {
			t.Fatalf("ParsePrepareLimitOrderParams(%v): %v", tc.raw, err)
		}
		got, err := ValidatePriceOnTickGrid(params.Price, tc.tickSize)
		if err != nil || got.Cmp(big.NewInt(tc.want)) != 0 {
			t.Fatalf("ValidatePriceOnTickGrid(%v, %v) = (%v, %v), want %d", tc.raw, tc.tickSize, got, err, tc.want)
		}
	}

	// Normalizes deprecated tokenId to assetId (limit.test.ts:61-76).
	norm, err := ParsePrepareLimitOrderParams(PrepareLimitOrderRequest{
		TokenId: "123",
		Price:   0.52,
		Side:    bindings.OrderSideBuy,
		Size:    10,
	})
	if err != nil || norm.AssetId != "123" || norm.PostOnly || norm.Price != 0.52 || norm.Size != 10 {
		t.Fatalf("tokenId normalization = (%+v, %v)", norm, err)
	}
}

func TestPrepareLimitOrderDraftSingleRefreshRetryOnStaleTick(t *testing.T) {
	// Source: packages/client/src/actions/orders/limit.ts:120-140.
	const condID = "0xbd31dc8a20211944f6b70f31557f1001557b59905b7738480ca09bd4532f84af"
	var marketCalls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/markets-by-token/limit-tok-1":
			_, _ = w.Write([]byte(`{"condition_id":"` + condID + `"}`))
		case "/clob-markets/" + condID:
			n := marketCalls.Add(1)
			tick := "0.1"
			if n >= 2 {
				tick = "0.01"
			}
			_, _ = w.Write([]byte(`{"mts":` + tick + `,"nr":false,"fd":{"r":0,"e":0},"t":[{"t":"limit-tok-1","o":"Yes"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sc := newOrderTestSecureClient(t, srv.URL, nil)

	// Price 0.52 fails on cached tick 0.1 -> triggers exactly ONE refresh to tick 0.01 -> succeeds!
	draft, err := PrepareLimitOrderDraft(context.Background(), sc, PrepareLimitOrderDraftParams{
		AssetId: "limit-tok-1",
		Price:   0.52,
		Side:    bindings.OrderSideBuy,
		Size:    10,
	})
	if err != nil {
		t.Fatalf("PrepareLimitOrderDraft retry error: %v", err)
	}
	if draft.OrderType != bindings.OrderTypeGTC ||
		draft.OfferedAmount.Cmp(big.NewInt(5_200_000)) != 0 ||
		draft.RequestedAmount.Cmp(big.NewInt(10_000_000)) != 0 {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	if marketCalls.Load() != 2 {
		t.Fatalf("marketCalls = %d, want 2 (1 initial + 1 single refresh)", marketCalls.Load())
	}

	// Price 0.523 still fails after single refresh on tick 0.01 -> fails with UserInputError (only 1 refresh).
	_, err = PrepareLimitOrderDraft(context.Background(), sc, PrepareLimitOrderDraftParams{
		AssetId: "limit-tok-1",
		Price:   0.523,
		Side:    bindings.OrderSideBuy,
		Size:    10,
	})
	var userErr *client.UserInputError
	if !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError for off-grid 0.523, got %v", err)
	}
	if marketCalls.Load() != 3 {
		t.Fatalf("marketCalls = %d, want 3 (1 cached miss + 1 single refresh)", marketCalls.Load())
	}
}
