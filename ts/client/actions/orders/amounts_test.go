package orders

import (
	"math/big"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

func mustScaledPrice(t *testing.T, v float64) ScaledPrice {
	t.Helper()
	p, err := ToScaledPrice(v)
	if err != nil {
		t.Fatalf("ToScaledPrice(%v): %v", v, err)
	}
	return p
}

func TestComputeLimitOrderAmounts(t *testing.T) {
	// Source: packages/client/src/actions/orders/amounts.test.ts:7-134.
	const inputAmount = 12.34
	scaledInputAmount := big.NewInt(12_340_000)

	tickCases := []struct {
		tickSize      bindings.TickSizeValue
		price         float64
		limitProduct  int64
		marketBuyDown int64
	}{
		{bindings.TickSize0_1, 0.3, 3_702_000, 41_133_000},
		{bindings.TickSize0_01, 0.37, 4_565_800, 33_351_300},
		{bindings.TickSize0_005, 0.375, 4_627_500, 32_906_660},
		{bindings.TickSize0_0025, 0.3725, 4_596_650, 33_127_516},
		{bindings.TickSize0_001, 0.373, 4_602_820, 33_083_100},
		{bindings.TickSize0_0001, 0.3729, 4_601_586, 33_091_981},
	}

	for _, tc := range tickCases {
		scaledPrice := mustScaledPrice(t, tc.price)

		buy, err := ComputeLimitOrderAmounts(ComputeLimitOrderAmountsParams{
			Price:    scaledPrice,
			Side:     bindings.OrderSideBuy,
			Size:     inputAmount,
			TickSize: tc.tickSize,
		})
		if err != nil {
			t.Fatalf("BUY limit (%v): %v", tc.tickSize, err)
		}
		if buy.OfferedAmount.Cmp(big.NewInt(tc.limitProduct)) != 0 || buy.RequestedAmount.Cmp(scaledInputAmount) != 0 {
			t.Fatalf("BUY limit (%v) = {offered:%v requested:%v}, want {%d %v}",
				tc.tickSize, buy.OfferedAmount, buy.RequestedAmount, tc.limitProduct, scaledInputAmount)
		}

		sell, err := ComputeLimitOrderAmounts(ComputeLimitOrderAmountsParams{
			Price:    scaledPrice,
			Side:     bindings.OrderSideSell,
			Size:     inputAmount,
			TickSize: tc.tickSize,
		})
		if err != nil {
			t.Fatalf("SELL limit (%v): %v", tc.tickSize, err)
		}
		if sell.OfferedAmount.Cmp(scaledInputAmount) != 0 || sell.RequestedAmount.Cmp(big.NewInt(tc.limitProduct)) != 0 {
			t.Fatalf("SELL limit (%v) = {offered:%v requested:%v}, want {%v %d}",
				tc.tickSize, sell.OfferedAmount, sell.RequestedAmount, scaledInputAmount, tc.limitProduct)
		}
	}

	// Rounds public size down to two decimals before calculating amounts (amounts.test.ts:91-103).
	trunc, err := ComputeLimitOrderAmounts(ComputeLimitOrderAmountsParams{
		Price:    mustScaledPrice(t, 0.37),
		Side:     bindings.OrderSideBuy,
		Size:     12.349,
		TickSize: bindings.TickSize0_01,
	})
	if err != nil || trunc.OfferedAmount.Cmp(big.NewInt(4_565_800)) != 0 || trunc.RequestedAmount.Cmp(scaledInputAmount) != 0 {
		t.Fatalf("limit size truncation = (%+v, %v)", trunc, err)
	}

	// Preserves a two-decimal size whose scaled product drifts down (amounts.test.ts:105-117).
	drift, err := ComputeLimitOrderAmounts(ComputeLimitOrderAmountsParams{
		Price:    mustScaledPrice(t, 0.5),
		Side:     bindings.OrderSideBuy,
		Size:     2.01,
		TickSize: bindings.TickSize0_1,
	})
	if err != nil || drift.OfferedAmount.Cmp(big.NewInt(1_005_000)) != 0 || drift.RequestedAmount.Cmp(big.NewInt(2_010_000)) != 0 {
		t.Fatalf("limit drift 2.01 = (%+v, %v)", drift, err)
	}

	// Calculates amounts from a price normalized after arithmetic (amounts.test.ts:119-133).
	normPrice, err := ValidatePriceOnTickGrid(0.4+0.2, bindings.TickSize0_1)
	if err != nil {
		t.Fatalf("ValidatePriceOnTickGrid(0.4+0.2): %v", err)
	}
	arith, err := ComputeLimitOrderAmounts(ComputeLimitOrderAmountsParams{
		Price:    normPrice,
		Side:     bindings.OrderSideBuy,
		Size:     10,
		TickSize: bindings.TickSize0_1,
	})
	if err != nil || arith.OfferedAmount.Cmp(big.NewInt(6_000_000)) != 0 || arith.RequestedAmount.Cmp(big.NewInt(10_000_000)) != 0 {
		t.Fatalf("limit arithmetic 0.4+0.2 = (%+v, %v)", arith, err)
	}
}

func TestComputeMarketOrderAmounts(t *testing.T) {
	// Source: packages/client/src/actions/orders/amounts.test.ts:136-255.
	const inputAmount = 12.34
	scaledInputAmount := big.NewInt(12_340_000)

	tickCases := []struct {
		tickSize      bindings.TickSizeValue
		price         float64
		limitProduct  int64
		marketBuyDown int64
	}{
		{bindings.TickSize0_1, 0.3, 3_702_000, 41_133_000},
		{bindings.TickSize0_01, 0.37, 4_565_800, 33_351_300},
		{bindings.TickSize0_005, 0.375, 4_627_500, 32_906_660},
		{bindings.TickSize0_0025, 0.3725, 4_596_650, 33_127_516},
		{bindings.TickSize0_001, 0.373, 4_602_820, 33_083_100},
		{bindings.TickSize0_0001, 0.3729, 4_601_586, 33_091_981},
	}

	for _, tc := range tickCases {
		scaledPrice := mustScaledPrice(t, tc.price)

		buy, err := ComputeMarketOrderAmounts(ComputeMarketOrderAmountsParams{
			Amount:   inputAmount,
			Price:    scaledPrice,
			Side:     bindings.OrderSideBuy,
			TickSize: tc.tickSize,
		})
		if err != nil {
			t.Fatalf("BUY market (%v): %v", tc.tickSize, err)
		}
		if buy.OfferedAmount.Cmp(scaledInputAmount) != 0 || buy.RequestedAmount.Cmp(big.NewInt(tc.marketBuyDown)) != 0 {
			t.Fatalf("BUY market (%v) = {offered:%v requested:%v}, want {%v %d}",
				tc.tickSize, buy.OfferedAmount, buy.RequestedAmount, scaledInputAmount, tc.marketBuyDown)
		}
		lhs := new(big.Int).Mul(buy.OfferedAmount, FixedScaleBig())
		rhs := new(big.Int).Mul(buy.RequestedAmount, scaledPrice)
		if lhs.Cmp(rhs) < 0 {
			t.Fatalf("BUY market (%v): offered*FIXED_SCALE < requested*price", tc.tickSize)
		}

		// Exact BUY division at price 0.5 (amounts.test.ts:176-194).
		exactPrice := mustScaledPrice(t, 0.5)
		exact, err := ComputeMarketOrderAmounts(ComputeMarketOrderAmountsParams{
			Amount:   1,
			Price:    exactPrice,
			Side:     bindings.OrderSideBuy,
			TickSize: tc.tickSize,
		})
		if err != nil || exact.OfferedAmount.Cmp(big.NewInt(1_000_000)) != 0 || exact.RequestedAmount.Cmp(big.NewInt(2_000_000)) != 0 {
			t.Fatalf("exact BUY (%v) = (%+v, %v)", tc.tickSize, exact, err)
		}
		if new(big.Int).Mul(exact.OfferedAmount, FixedScaleBig()).Cmp(new(big.Int).Mul(exact.RequestedAmount, exactPrice)) != 0 {
			t.Fatalf("exact BUY (%v): offered*FIXED_SCALE != requested*price", tc.tickSize)
		}

		// SELL proceeds match limitProduct (amounts.test.ts:196-212).
		sell, err := ComputeMarketOrderAmounts(ComputeMarketOrderAmountsParams{
			Amount:   inputAmount,
			Price:    scaledPrice,
			Side:     bindings.OrderSideSell,
			TickSize: tc.tickSize,
		})
		if err != nil || sell.OfferedAmount.Cmp(scaledInputAmount) != 0 || sell.RequestedAmount.Cmp(big.NewInt(tc.limitProduct)) != 0 {
			t.Fatalf("SELL market (%v) = (%+v, %v), want {%v %d}", tc.tickSize, sell, err, scaledInputAmount, tc.limitProduct)
		}
	}

	// Rounds a $1 BUY at 0.07 down to 14.2857 shares (amounts.test.ts:158-174).
	p007 := mustScaledPrice(t, 0.07)
	oneBuy, err := ComputeMarketOrderAmounts(ComputeMarketOrderAmountsParams{
		Amount:   1,
		Price:    p007,
		Side:     bindings.OrderSideBuy,
		TickSize: bindings.TickSize0_01,
	})
	if err != nil || oneBuy.OfferedAmount.Cmp(big.NewInt(1_000_000)) != 0 || oneBuy.RequestedAmount.Cmp(big.NewInt(14_285_700)) != 0 {
		t.Fatalf("$1 BUY @ 0.07 = (%+v, %v), want {1000000 14285700}", oneBuy, err)
	}
	if new(big.Int).Mul(oneBuy.OfferedAmount, FixedScaleBig()).Cmp(new(big.Int).Mul(oneBuy.RequestedAmount, p007)) < 0 {
		t.Fatalf("$1 BUY @ 0.07: offered*FIXED_SCALE < requested*price")
	}

	// Rounds public amount down to 2 decimals (amounts.test.ts:214-226).
	trunc, err := ComputeMarketOrderAmounts(ComputeMarketOrderAmountsParams{
		Amount:   12.349,
		Price:    mustScaledPrice(t, 0.37),
		Side:     bindings.OrderSideBuy,
		TickSize: bindings.TickSize0_01,
	})
	if err != nil || trunc.OfferedAmount.Cmp(scaledInputAmount) != 0 || trunc.RequestedAmount.Cmp(big.NewInt(33_351_300)) != 0 {
		t.Fatalf("market amount truncation = (%+v, %v)", trunc, err)
	}

	// Preserves 8.03 drift (amounts.test.ts:228-240).
	drift, err := ComputeMarketOrderAmounts(ComputeMarketOrderAmountsParams{
		Amount:   8.03,
		Price:    mustScaledPrice(t, 0.5),
		Side:     bindings.OrderSideSell,
		TickSize: bindings.TickSize0_1,
	})
	if err != nil || drift.OfferedAmount.Cmp(big.NewInt(8_030_000)) != 0 || drift.RequestedAmount.Cmp(big.NewInt(4_015_000)) != 0 {
		t.Fatalf("market drift 8.03 = (%+v, %v)", drift, err)
	}

	// Preserves exact SELL proceeds for 9.99 @ 0.1 (amounts.test.ts:242-254).
	frac, err := ComputeMarketOrderAmounts(ComputeMarketOrderAmountsParams{
		Amount:   9.99,
		Price:    mustScaledPrice(t, 0.1),
		Side:     bindings.OrderSideSell,
		TickSize: bindings.TickSize0_1,
	})
	if err != nil || frac.OfferedAmount.Cmp(big.NewInt(9_990_000)) != 0 || frac.RequestedAmount.Cmp(big.NewInt(999_000)) != 0 {
		t.Fatalf("market SELL 9.99 @ 0.1 = (%+v, %v)", frac, err)
	}
}
