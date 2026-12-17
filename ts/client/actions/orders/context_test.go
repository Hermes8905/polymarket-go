package orders

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

func TestResolveRoundingConfig(t *testing.T) {
	// Source: packages/client/src/actions/orders/context.test.ts:7-34.
	cases := []struct {
		tick bindings.TickSizeValue
		want RoundingConfig
	}{
		{bindings.TickSize0_1, RoundingConfig{Amount: 3, Size: 2}},
		{bindings.TickSize0_01, RoundingConfig{Amount: 4, Size: 2}},
		{bindings.TickSize0_005, RoundingConfig{Amount: 5, Size: 2}},
		{bindings.TickSize0_0025, RoundingConfig{Amount: 6, Size: 2}},
		{bindings.TickSize0_001, RoundingConfig{Amount: 5, Size: 2}},
		{bindings.TickSize0_0001, RoundingConfig{Amount: 6, Size: 2}},
	}
	for _, tc := range cases {
		got, err := ResolveRoundingConfig(tc.tick)
		if err != nil || got != tc.want {
			t.Fatalf("ResolveRoundingConfig(%v) = (%+v, %v), want %+v", tc.tick, got, err, tc.want)
		}
	}
}

func tickGrid(tick bindings.TickSizeValue) (scale, step int) {
	switch tick {
	case bindings.TickSize0_1:
		return 10, 1
	case bindings.TickSize0_01:
		return 100, 1
	case bindings.TickSize0_005:
		return 1_000, 5
	case bindings.TickSize0_0025:
		return 10_000, 25
	case bindings.TickSize0_001:
		return 1_000, 1
	case bindings.TickSize0_0001:
		return 10_000, 1
	default:
		panic("unsupported tick")
	}
}

func TestValidatePriceOnTickGrid(t *testing.T) {
	// Source: packages/client/src/actions/orders/context.test.ts:57-150.
	allTicks := []bindings.TickSizeValue{
		bindings.TickSize0_1,
		bindings.TickSize0_01,
		bindings.TickSize0_005,
		bindings.TickSize0_0025,
		bindings.TickSize0_001,
		bindings.TickSize0_0001,
	}

	t.Run("accepts every on-grid price in range", func(t *testing.T) {
		for _, tick := range allTicks {
			scale, step := tickGrid(tick)
			for k := step; k <= scale-step; k += step {
				got, err := ValidatePriceOnTickGrid(float64(k)/float64(scale), tick)
				want := new(big.Int).Quo(new(big.Int).Mul(big.NewInt(int64(k)), FixedScaleBig()), big.NewInt(int64(scale)))
				if err != nil || got.Cmp(want) != 0 {
					t.Fatalf("ValidatePriceOnTickGrid(%d/%d, %v) = (%v, %v), want %v", k, scale, tick, got, err, want)
				}
			}
		}
	})

	t.Run("rejects every off-grid price on half-step ticks", func(t *testing.T) {
		for _, tick := range []bindings.TickSizeValue{bindings.TickSize0_005, bindings.TickSize0_0025} {
			scale, step := tickGrid(tick)
			for k := step; k <= scale-step; k++ {
				if k%step == 0 {
					continue
				}
				_, err := ValidatePriceOnTickGrid(float64(k)/float64(scale), tick)
				if err == nil || !strings.Contains(err.Error(), "must be a multiple of tick size") {
					t.Fatalf("expected off-grid error for %d/%d on %v, got %v", k, scale, tick, err)
				}
			}
		}
	})

	t.Run("rejects representable off-grid prices", func(t *testing.T) {
		cases := []struct {
			price float64
			tick  bindings.TickSizeValue
		}{
			{0.15, bindings.TickSize0_1},
			{0.555, bindings.TickSize0_01},
			{0.0125, bindings.TickSize0_005},
			{0.00255, bindings.TickSize0_0025},
			{0.5555, bindings.TickSize0_001},
			{0.55555, bindings.TickSize0_0001},
			{0.555001, bindings.TickSize0_01},
		}
		for _, tc := range cases {
			_, err := ValidatePriceOnTickGrid(tc.price, tc.tick)
			if err == nil || !strings.Contains(err.Error(), "must be a multiple of tick size") {
				t.Fatalf("ValidatePriceOnTickGrid(%v, %v) = %v, want multiple-of-tick error", tc.price, tc.tick, err)
			}
		}
	})

	t.Run("rejects unsupported precision instead of snapping", func(t *testing.T) {
		cases := []struct {
			price float64
			tick  bindings.TickSizeValue
		}{
			{0.0100001, bindings.TickSize0_005},
			{0.60000000001, bindings.TickSize0_1},
			{0.00250000001, bindings.TickSize0_0025},
		}
		for _, tc := range cases {
			_, err := ValidatePriceOnTickGrid(tc.price, tc.tick)
			if err == nil || !strings.Contains(err.Error(), "unsupported precision") {
				t.Fatalf("ValidatePriceOnTickGrid(%v, %v) = %v, want unsupported precision", tc.price, tc.tick, err)
			}
		}
	})

	t.Run("snaps arithmetic noise", func(t *testing.T) {
		cases := []struct {
			price float64
			tick  bindings.TickSizeValue
			want  int64
		}{
			{0.4 + 0.2, bindings.TickSize0_1, 600_000},
			{(0.2 + 0.4) / 2, bindings.TickSize0_1, 300_000},
			{1 - 0.9999, bindings.TickSize0_0001, 100},
		}
		for _, tc := range cases {
			got, err := ValidatePriceOnTickGrid(tc.price, tc.tick)
			if err != nil || got.Cmp(big.NewInt(tc.want)) != 0 {
				t.Fatalf("ValidatePriceOnTickGrid(%v, %v) = (%v, %v), want %d", tc.price, tc.tick, got, err, tc.want)
			}
		}
	})

	t.Run("accepts drift at MaxPriceDrift and rejects one epsilon beyond", func(t *testing.T) {
		price := 0.6
		atBoundary := price + MaxPriceDrift
		beyondBoundary := atBoundary + NumberEpsilon

		got, err := ValidatePriceOnTickGrid(atBoundary, bindings.TickSize0_1)
		if err != nil || got.Cmp(big.NewInt(600_000)) != 0 {
			t.Fatalf("atBoundary = (%v, %v), want 600000", got, err)
		}
		_, err = ValidatePriceOnTickGrid(beyondBoundary, bindings.TickSize0_1)
		if err == nil || !strings.Contains(err.Error(), "unsupported precision") {
			t.Fatalf("beyondBoundary = %v, want unsupported precision", err)
		}
	})

	t.Run("rejects prices outside [tick, 1 - tick]", func(t *testing.T) {
		var userErr *client.UserInputError
		for _, tick := range allTicks {
			tf := float64(tick)
			for _, price := range []float64{0, 1, 1.5, -tf, tf / 2} {
				_, err := ValidatePriceOnTickGrid(price, tick)
				if !errors.As(err, &userErr) || !strings.Contains(err.Error(), "must be between") {
					t.Fatalf("ValidatePriceOnTickGrid(%v, %v) = %v, want UserInputError 'must be between'", price, tick, err)
				}
			}
		}
	})
}

func TestResolveOrderExchangeAddress(t *testing.T) {
	// Source: packages/client/src/actions/orders/context.ts:67-85 & environments.ts:153-204.
	pub := client.NewPublicClient()
	signerAddr := types.EvmAddress("0x0000000000000000000000000000000000000001")
	sc := pub.NewSecureClient(
		clob.ApiKeyCreds{Key: "k", Secret: "dGVzdA==", Passphrase: "p"},
		client.ResolveAccountIdentity(pub.Environment(), signerAddr, signerAddr),
		nil,
	)

	ctfToken := bindings.ClobAssetId(new(big.Int).Lsh(big.NewInt(1), 40).String())
	v2Pos := bindings.ClobAssetId(new(big.Int).Lsh(big.NewInt(1), 248).String())

	if got := ResolveOrderExchangeAddress(sc, ctfToken, false); got != client.ProductionStandardExchange {
		t.Fatalf("CTF standard exchange = %q, want %q", got, client.ProductionStandardExchange)
	}
	if got := ResolveOrderExchangeAddress(sc, ctfToken, true); got != client.ProductionNegRiskExchange {
		t.Fatalf("CTF negRisk exchange = %q, want %q", got, client.ProductionNegRiskExchange)
	}
	if got := ResolveOrderExchangeAddress(sc, v2Pos, false); got != client.ProductionExchangeV3 {
		t.Fatalf("V2 position exchange (negRisk=false) = %q, want %q", got, client.ProductionExchangeV3)
	}
	if got := ResolveOrderExchangeAddress(sc, v2Pos, true); got != client.ProductionExchangeV3 {
		t.Fatalf("V2 position exchange (negRisk=true) = %q, want %q", got, client.ProductionExchangeV3)
	}
}
