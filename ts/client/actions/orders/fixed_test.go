package orders

import (
	"math/big"
	"testing"
)

func TestFixedPointConversion(t *testing.T) {
	// Source: packages/client/src/actions/orders/fixed.test.ts:11-26.
	amt, err := ToScaledAmount(12.34)
	if err != nil || amt.Cmp(big.NewInt(12_340_000)) != 0 {
		t.Fatalf("ToScaledAmount(12.34) = (%v, %v), want 12340000", amt, err)
	}
	price, err := ToScaledPrice(0.3725)
	if err != nil || price.Cmp(big.NewInt(372_500)) != 0 {
		t.Fatalf("ToScaledPrice(0.3725) = (%v, %v), want 372500", price, err)
	}

	// Recovers insignificant drift introduced while scaling amounts (fixed.test.ts:17-20).
	for _, tc := range []struct {
		in   float64
		want int64
	}{
		{2.01, 2_010_000},
		{8.03, 8_030_000},
	} {
		got, err := ToScaledAmount(tc.in)
		if err != nil || got.Cmp(big.NewInt(tc.want)) != 0 {
			t.Fatalf("ToScaledAmount(%v) = (%v, %v), want %d", tc.in, got, err, tc.want)
		}
	}

	// Truncates precision beyond the six-decimal boundary (fixed.test.ts:22-25).
	for _, tc := range []struct {
		in   float64
		want int64
	}{
		{12.340000000001, 12_340_000},
		{12.3499999, 12_349_999},
	} {
		got, err := ToScaledAmount(tc.in)
		if err != nil || got.Cmp(big.NewInt(tc.want)) != 0 {
			t.Fatalf("ToScaledAmount(%v) = (%v, %v), want %d", tc.in, got, err, tc.want)
		}
	}
}

func TestScaledQuantum(t *testing.T) {
	// Source: packages/client/src/actions/orders/fixed.test.ts:28-39.
	cases := []struct {
		decimals int
		want     int64
	}{
		{0, 1_000_000},
		{2, 10_000},
		{3, 1_000},
		{4, 100},
		{5, 10},
		{6, 1},
	}
	for _, tc := range cases {
		got, err := ScaledQuantum(tc.decimals)
		if err != nil || got.Cmp(big.NewInt(tc.want)) != 0 {
			t.Fatalf("ScaledQuantum(%d) = (%v, %v), want %d", tc.decimals, got, err, tc.want)
		}
	}
}

func TestMulDiv(t *testing.T) {
	// Source: packages/client/src/actions/orders/fixed.test.ts:41-55.
	got, err := MulDiv(big.NewInt(10), big.NewInt(10), big.NewInt(3), RoundingDown)
	if err != nil || got.Cmp(big.NewInt(33)) != 0 {
		t.Fatalf("MulDiv(10,10,3,Down) = (%v, %v), want 33", got, err)
	}

	got, err = MulDiv(big.NewInt(10), big.NewInt(10), big.NewInt(3), RoundingUp)
	if err != nil || got.Cmp(big.NewInt(34)) != 0 {
		t.Fatalf("MulDiv(10,10,3,Up) = (%v, %v), want 34", got, err)
	}

	got, err = MulDiv(big.NewInt(9_990_000), big.NewInt(100_000), big.NewInt(1_000_000), RoundingUp)
	if err != nil || got.Cmp(big.NewInt(999_000)) != 0 {
		t.Fatalf("MulDiv exact Up = (%v, %v), want 999000", got, err)
	}
}

func TestQuantize(t *testing.T) {
	// Source: packages/client/src/actions/orders/fixed.test.ts:57-66.
	got, err := Quantize(big.NewInt(12_349_999), 2, RoundingDown)
	if err != nil || got.Cmp(big.NewInt(12_340_000)) != 0 {
		t.Fatalf("Quantize(12349999, 2, Down) = (%v, %v), want 12340000", got, err)
	}

	got, err = Quantize(big.NewInt(12_340_001), 2, RoundingUp)
	if err != nil || got.Cmp(big.NewInt(12_350_000)) != 0 {
		t.Fatalf("Quantize(12340001, 2, Up) = (%v, %v), want 12350000", got, err)
	}

	got, err = Quantize(big.NewInt(12_340_000), 2, RoundingUp)
	if err != nil || got.Cmp(big.NewInt(12_340_000)) != 0 {
		t.Fatalf("Quantize(12340000, 2, Up) = (%v, %v), want 12340000", got, err)
	}
}
