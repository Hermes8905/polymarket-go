package orders

import (
	"context"
	"errors"
	"math"
	"math/big"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

func TestParsePrepareMarketOrderParams(t *testing.T) {
	// Source: packages/client/src/actions/orders/market.test.ts:13-28.
	parsed, err := ParsePrepareMarketOrderParams(PrepareMarketOrderRequest{
		TokenId: "123",
		Side:    bindings.OrderSideBuy,
		Amount:  10,
	})
	if err != nil {
		t.Fatalf("ParsePrepareMarketOrderParams error: %v", err)
	}
	if parsed.AssetId != "123" || parsed.Amount != 10 || parsed.OrderType != bindings.OrderTypeFAK || parsed.Side != bindings.OrderSideBuy {
		t.Fatalf("unexpected parsed params: %+v", parsed)
	}

	// Rejects mismatched side fields, unsupported order types, and dual assetId/tokenId.
	var userErr *client.UserInputError
	maxP := 0.5
	badReqs := []PrepareMarketOrderRequest{
		{AssetId: "123", TokenId: "123", Side: bindings.OrderSideBuy, Amount: 10},
		{AssetId: "123", Side: bindings.OrderSideBuy, Amount: 10, OrderType: bindings.OrderTypeGTC},
		{AssetId: "123", Side: bindings.OrderSideBuy, Amount: 10, Shares: 5},
		{AssetId: "123", Side: bindings.OrderSideSell, Shares: 10, MaxPrice: &maxP},
	}
	for i, req := range badReqs {
		if _, err := ParsePrepareMarketOrderParams(req); !errors.As(err, &userErr) {
			t.Fatalf("badReq[%d] expected UserInputError, got %v", i, err)
		}
	}
}

func TestResolveProtectedMarketOrderAmounts(t *testing.T) {
	// Source: packages/client/src/actions/orders/market.test.ts:30-250.
	meta := func(tick bindings.TickSizeValue) OrderMarketMetadata {
		return OrderMarketMetadata{FeeInfo: clob.MarketFeeInfo{Rate: 0, Exponent: 0}, NegRisk: false, TickSize: tick}
	}
	floatPtr := func(v float64) *float64 { return &v }
	buyParams := func(amount, maxPrice float64, maxSpend *float64, ot bindings.OrderType) PrepareMarketOrderDraftParams {
		p, err := ParsePrepareMarketOrderParams(PrepareMarketOrderRequest{
			AssetId:   "123",
			Side:      bindings.OrderSideBuy,
			Amount:    amount,
			MaxPrice:  &maxPrice,
			MaxSpend:  maxSpend,
			OrderType: ot,
		})
		if err != nil {
			t.Fatalf("buyParams: %v", err)
		}
		return p
	}

	type trackedDeps struct {
		deps         ProtectedMarketOrderDeps
		resolveCalls *atomic.Int32
		refreshCalls *atomic.Int32
		feeCalls     *atomic.Int32
	}
	makeDeps := func(cached, current OrderMarketMetadata, builderFee float64) trackedDeps {
		var rc, fc, bc atomic.Int32
		return trackedDeps{
			resolveCalls: &rc,
			refreshCalls: &fc,
			feeCalls:     &bc,
			deps: ProtectedMarketOrderDeps{
				ResolveMarket: func(context.Context) (OrderMarketMetadata, error) {
					rc.Add(1)
					return cached, nil
				},
				FetchCurrentMarket: func(context.Context) (OrderMarketMetadata, error) {
					fc.Add(1)
					return current, nil
				},
				ResolveBuilderTakerFeeRate: func(context.Context) (float64, error) {
					bc.Add(1)
					return builderFee, nil
				},
			},
		}
	}

	t.Run("preserves execution bound across all 6 tick sizes", func(t *testing.T) {
		cases := []struct {
			tick     bindings.TickSizeValue
			maxPrice float64
		}{
			{bindings.TickSize0_1, 0.3},
			{bindings.TickSize0_01, 0.37},
			{bindings.TickSize0_005, 0.375},
			{bindings.TickSize0_0025, 0.3725},
			{bindings.TickSize0_001, 0.373},
			{bindings.TickSize0_0001, 0.3729},
		}
		for _, tc := range cases {
			m := meta(tc.tick)
			td := makeDeps(m, m, 0)
			res, err := ResolveProtectedMarketOrderAmounts(context.Background(), buyParams(12.34, tc.maxPrice, nil, ""), td.deps)
			if err != nil {
				t.Fatalf("tick %v error: %v", tc.tick, err)
			}
			if res.Amounts.OfferedAmount.Cmp(big.NewInt(12_340_000)) != 0 {
				t.Fatalf("tick %v offered = %v, want 12340000", tc.tick, res.Amounts.OfferedAmount)
			}
			lhs := new(big.Int).Mul(res.Amounts.OfferedAmount, FixedScaleBig())
			pScaled := mustScaledPrice(t, tc.maxPrice)
			rhsLo := new(big.Int).Mul(res.Amounts.RequestedAmount, pScaled)
			rhsHi := new(big.Int).Mul(res.Amounts.RequestedAmount, new(big.Int).Add(pScaled, big.NewInt(100)))
			if lhs.Cmp(rhsLo) < 0 || lhs.Cmp(rhsHi) >= 0 {
				t.Fatalf("tick %v bound violated", tc.tick)
			}
			if td.refreshCalls.Load() != 0 {
				t.Fatalf("tick %v unexpected refresh", tc.tick)
			}
		}
	})

	t.Run("$1 BUY at 0.07 marketable without crossing next tick (FAK & FOK)", func(t *testing.T) {
		for _, ot := range []bindings.OrderType{bindings.OrderTypeFAK, bindings.OrderTypeFOK} {
			m := meta(bindings.TickSize0_01)
			td := makeDeps(m, m, 0)
			res, err := ResolveProtectedMarketOrderAmounts(context.Background(), buyParams(1, 0.07, nil, ot), td.deps)
			if err != nil {
				t.Fatalf("%s error: %v", ot, err)
			}
			if res.Amounts.OfferedAmount.Cmp(big.NewInt(1_000_000)) != 0 ||
				res.Amounts.RequestedAmount.Cmp(big.NewInt(14_285_700)) != 0 ||
				td.refreshCalls.Load() != 0 || td.feeCalls.Load() != 0 {
				t.Fatalf("%s unexpected result: %+v", ot, res)
			}
		}
	})

	t.Run("rebuilds once when cached tick 0.1 refined to 0.0001 (with and without maxSpend)", func(t *testing.T) {
		for _, ms := range []*float64{nil, floatPtr(1)} {
			current := meta(bindings.TickSize0_0001)
			current.NegRisk = true
			td := makeDeps(meta(bindings.TickSize0_1), current, 0)
			amt := 1.0
			if ms != nil {
				amt = 100.0
			}
			res, err := ResolveProtectedMarketOrderAmounts(context.Background(), buyParams(amt, 0.7, ms, ""), td.deps)
			if err != nil {
				t.Fatalf("maxSpend=%v error: %v", ms, err)
			}
			if res.Amounts.OfferedAmount.Cmp(big.NewInt(1_000_000)) != 0 ||
				res.Amounts.RequestedAmount.Cmp(big.NewInt(1_428_571)) != 0 ||
				res.Metadata != current ||
				td.resolveCalls.Load() != 1 || td.refreshCalls.Load() != 1 {
				t.Fatalf("maxSpend=%v unexpected: %+v resolve=%d refresh=%d", ms, res, td.resolveCalls.Load(), td.refreshCalls.Load())
			}
			wantFeeCalls := int32(0)
			if ms != nil {
				wantFeeCalls = 1
			}
			if td.feeCalls.Load() != wantFeeCalls {
				t.Fatalf("feeCalls = %d, want %d", td.feeCalls.Load(), wantFeeCalls)
			}
		}
	})

	t.Run("fails closed if refreshed coarse precision still cannot preserve maxPrice", func(t *testing.T) {
		for _, ot := range []bindings.OrderType{bindings.OrderTypeFAK, bindings.OrderTypeFOK} {
			m := meta(bindings.TickSize0_1)
			td := makeDeps(m, m, 0)
			_, err := ResolveProtectedMarketOrderAmounts(context.Background(), buyParams(1, 0.7, nil, ot), td.deps)
			var userErr *client.UserInputError
			if !errors.As(err, &userErr) || !strings.Contains(userErr.Message, "Cannot preserve maxPrice") || td.refreshCalls.Load() != 1 {
				t.Fatalf("%s expected Cannot preserve maxPrice after 1 refresh, got %v (refreshes=%d)", ot, err, td.refreshCalls.Load())
			}
		}
	})

	t.Run("resizes from original amount and refreshed platform fees, retaining builder fee", func(t *testing.T) {
		cached := meta(bindings.TickSize0_1)
		cached.FeeInfo = clob.MarketFeeInfo{Rate: 0.007, Exponent: 0}
		current := meta(bindings.TickSize0_0001)
		current.FeeInfo = clob.MarketFeeInfo{Rate: 0.07, Exponent: 0}
		td := makeDeps(cached, current, 0.01)

		res, err := ResolveProtectedMarketOrderAmounts(context.Background(), buyParams(100, 0.7, floatPtr(1.11), ""), td.deps)
		if err != nil {
			t.Fatalf("error: %v", err)
		}
		if res.Amounts.OfferedAmount.Cmp(big.NewInt(1_000_000)) != 0 ||
			res.Amounts.RequestedAmount.Cmp(big.NewInt(1_428_571)) != 0 ||
			td.refreshCalls.Load() != 1 || td.feeCalls.Load() != 1 {
			t.Fatalf("unexpected resized result: %+v", res)
		}
	})

	t.Run("checks safety after fee resizing even when original amount is safe", func(t *testing.T) {
		// Source: packages/client/src/actions/orders/market.test.ts:140-149.
		m := meta(bindings.TickSize0_1)
		td := makeDeps(m, m, 0)
		_, err := ResolveProtectedMarketOrderAmounts(context.Background(), buyParams(100, 0.7, floatPtr(1), ""), td.deps)
		var userErr *client.UserInputError
		if !errors.As(err, &userErr) || !strings.Contains(userErr.Message, "Cannot preserve maxPrice") || td.refreshCalls.Load() != 1 {
			t.Fatalf("expected Cannot preserve maxPrice after 1 refresh, got %v (refreshes=%d)", err, td.refreshCalls.Load())
		}
	})

	t.Run("rejects BUY rounding to zero and skips refresh when tick is already 0.0001", func(t *testing.T) {
		m := meta(bindings.TickSize0_0001)
		for _, tc := range []struct {
			amount   float64
			maxSpend *float64
		}{
			{0.005, nil},
			{100, floatPtr(0.005)},
		} {
			td := makeDeps(m, m, 0)
			_, err := ResolveProtectedMarketOrderAmounts(context.Background(), buyParams(tc.amount, 0.7, tc.maxSpend, ""), td.deps)
			var userErr *client.UserInputError
			if !errors.As(err, &userErr) || !strings.Contains(userErr.Message, "rounds to zero") || td.refreshCalls.Load() != 0 {
				t.Fatalf("expected rounds-to-zero without refresh, got %v (refreshes=%d)", err, td.refreshCalls.Load())
			}
		}
	})

	t.Run("reuses cached metadata for exact coarse-tick BUY and retries price-grid in same boundary", func(t *testing.T) {
		td1 := makeDeps(meta(bindings.TickSize0_1), meta(bindings.TickSize0_1), 0)
		res1, err := ResolveProtectedMarketOrderAmounts(context.Background(), buyParams(1, 0.1, nil, ""), td1.deps)
		if err != nil || res1.Amounts.OfferedAmount.Cmp(big.NewInt(1_000_000)) != 0 ||
			res1.Amounts.RequestedAmount.Cmp(big.NewInt(10_000_000)) != 0 || td1.refreshCalls.Load() != 0 {
			t.Fatalf("exact coarse BUY = (%+v, %v, refreshes=%d)", res1, err, td1.refreshCalls.Load())
		}

		td2 := makeDeps(meta(bindings.TickSize0_1), meta(bindings.TickSize0_01), 0)
		res2, err := ResolveProtectedMarketOrderAmounts(context.Background(), buyParams(1, 0.07, nil, ""), td2.deps)
		if err != nil || res2.Amounts.RequestedAmount.Cmp(big.NewInt(14_285_700)) != 0 || td2.refreshCalls.Load() != 1 {
			t.Fatalf("price-grid refresh = (%+v, %v, refreshes=%d)", res2, err, td2.refreshCalls.Load())
		}
	})

	t.Run("does not retry non-UserInputError and preserves input error with cause on refresh failure", func(t *testing.T) {
		sentinel := errors.New("metadata unavailable")
		var refreshCalls atomic.Int32
		_, err := ResolveProtectedMarketOrderAmounts(context.Background(), buyParams(1, 0.7, nil, ""), ProtectedMarketOrderDeps{
			ResolveMarket: func(context.Context) (OrderMarketMetadata, error) { return OrderMarketMetadata{}, sentinel },
			FetchCurrentMarket: func(context.Context) (OrderMarketMetadata, error) {
				refreshCalls.Add(1)
				return OrderMarketMetadata{}, nil
			},
		})
		if !errors.Is(err, sentinel) || refreshCalls.Load() != 0 {
			t.Fatalf("expected sentinel without refresh, got %v (refreshes=%d)", err, refreshCalls.Load())
		}

		refreshErr := errors.New("refresh unavailable")
		_, err = ResolveProtectedMarketOrderAmounts(context.Background(), buyParams(1, 0.7, nil, ""), ProtectedMarketOrderDeps{
			ResolveMarket: func(context.Context) (OrderMarketMetadata, error) { return meta(bindings.TickSize0_1), nil },
			FetchCurrentMarket: func(context.Context) (OrderMarketMetadata, error) {
				refreshCalls.Add(1)
				return OrderMarketMetadata{}, refreshErr
			},
		})
		var userErr *client.UserInputError
		if !errors.As(err, &userErr) || !strings.Contains(userErr.Message, "Cannot preserve maxPrice") || !errors.Is(err, refreshErr) || refreshCalls.Load() != 1 {
			t.Fatalf("expected UserInputError wrapping refreshErr, got %v (refreshes=%d)", err, refreshCalls.Load())
		}
	})

	t.Run("preserves protected SELL amounts and price-grid recovery", func(t *testing.T) {
		td := makeDeps(meta(bindings.TickSize0_1), meta(bindings.TickSize0_01), 0)
		sellParams, err := ParsePrepareMarketOrderParams(PrepareMarketOrderRequest{
			TokenId:  "123",
			Side:     bindings.OrderSideSell,
			Shares:   180,
			MinPrice: floatPtr(0.54),
		})
		if err != nil {
			t.Fatalf("sellParams: %v", err)
		}
		res, err := ResolveProtectedMarketOrderAmounts(context.Background(), sellParams, td.deps)
		if err != nil ||
			res.Amounts.OfferedAmount.Cmp(big.NewInt(180_000_000)) != 0 ||
			res.Amounts.RequestedAmount.Cmp(big.NewInt(97_200_000)) != 0 ||
			td.refreshCalls.Load() != 1 || td.feeCalls.Load() != 0 {
			t.Fatalf("protected SELL = (%+v, %v)", res, err)
		}
	})
}

func TestAdjustBuyAmountForFees(t *testing.T) {
	// Source: packages/client/src/actions/orders/market.test.ts:281-320.
	got1 := AdjustBuyAmountForFees(AdjustBuyAmountForFeesParams{
		Amount:              10,
		BuilderTakerFeeRate: 0,
		PlatformFeeExponent: 1,
		PlatformFeeRate:     0.02,
		MaxSpend:            11,
		Price:               0.5,
	})
	if got1 != 10 {
		t.Fatalf("case 1 = %v, want 10", got1)
	}

	got2 := AdjustBuyAmountForFees(AdjustBuyAmountForFeesParams{
		Amount:              10,
		BuilderTakerFeeRate: 0,
		PlatformFeeExponent: 1,
		PlatformFeeRate:     0.02,
		MaxSpend:            10,
		Price:               0.5,
	})
	if math.Abs(got2-9.900990099) > 1e-8 {
		t.Fatalf("case 2 = %.12f, want ~9.900990099", got2)
	}

	got3 := AdjustBuyAmountForFees(AdjustBuyAmountForFeesParams{
		Amount:              10,
		BuilderTakerFeeRate: 0.01,
		PlatformFeeExponent: 1,
		PlatformFeeRate:     0.02,
		MaxSpend:            10,
		Price:               0.5,
	})
	if math.Abs(got3-9.80392156862745) > 1e-8 {
		t.Fatalf("case 3 = %.12f, want ~9.803921568", got3)
	}
}
