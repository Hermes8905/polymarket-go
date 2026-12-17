// 翻译自 packages/client/src/actions/orders/fixed.ts
package orders

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
	"github.com/shopspring/decimal"
)

const (
	// FixedScale is the 6-decimal fixed-point base-unit scaling factor (1_000_000).
	FixedScale int64 = 1_000_000
	// FixedDecimals is the number of fractional digits in FixedScale.
	FixedDecimals = 6
	// NumberEpsilon matches IEEE-754 double precision Number.EPSILON (2^-52).
	NumberEpsilon = 2.220446049250313e-16
	// MaxPriceDrift is the maximum accepted floating-point drift (8 * Number.EPSILON) when converting prices.
	MaxPriceDrift = 8 * NumberEpsilon

	maxScaledAmountDrift = 8 * NumberEpsilon
	maxSafeIntegerFloat  = float64((int64(1) << 53) - 1)
)

// FixedScaleBig returns a fresh *big.Int equal to 1_000_000 so callers cannot mutate shared state.
func FixedScaleBig() *big.Int {
	return big.NewInt(FixedScale)
}

// ScaledAmount is a 6-decimal fixed-point integer amount.
type ScaledAmount = *big.Int

// ScaledPrice is a 6-decimal fixed-point integer price.
type ScaledPrice = *big.Int

// Rounding selects directional rounding for MulDiv and Quantize.
type Rounding string

const (
	RoundingDown Rounding = "down"
	RoundingUp   Rounding = "up"
)

// ToScaledAmount converts a float64 amount to a 6-decimal fixed-point integer,
// recovering insignificant binary floating-point drift (<= 8 * EPSILON * max(1, |scaled|))
// and truncating genuine precision beyond the 6-decimal boundary (fixed.ts:17-25).
func ToScaledAmount(value float64) (ScaledAmount, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, client.NewUserInputError("amount must be a finite number")
	}
	scaled := value * float64(FixedScale)
	if math.IsNaN(scaled) || math.IsInf(scaled, 0) {
		return nil, client.NewUserInputError("amount overflowed finite range")
	}
	candidate := jsMathRound(scaled)
	maxDrift := maxScaledAmountDrift * math.Max(1, math.Abs(scaled))
	normalized := math.Trunc(scaled)
	if math.Abs(scaled-candidate) <= maxDrift {
		normalized = candidate
	}
	if normalized == 0 {
		return big.NewInt(0), nil
	}
	if math.Abs(normalized) <= float64(math.MaxInt64/2) {
		return big.NewInt(int64(normalized)), nil
	}
	out, _ := new(big.Float).SetFloat64(normalized).Int(nil)
	return out, nil
}

// ToScaledPrice converts a float64 price to a 6-decimal fixed-point integer,
// rejecting values outside safe-integer range or with drift > MaxPriceDrift (fixed.ts:27-39).
func ToScaledPrice(value float64) (ScaledPrice, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, client.NewUserInputError("has unsupported precision.")
	}
	candidate := jsMathRound(value * float64(FixedScale))
	canonical := candidate / float64(FixedScale)

	if math.IsNaN(candidate) ||
		math.IsInf(candidate, 0) ||
		math.Abs(candidate) > maxSafeIntegerFloat ||
		math.Abs(value-canonical) > MaxPriceDrift {
		return nil, client.NewUserInputError("has unsupported precision.")
	}
	return big.NewInt(int64(candidate)), nil
}

// FromScaledPrice converts a 6-decimal ScaledPrice back to float64 (fixed.ts:41-43).
func FromScaledPrice(value ScaledPrice) float64 {
	if value == nil {
		return 0
	}
	f, _ := new(big.Float).SetInt(value).Float64()
	return f / float64(FixedScale)
}

// ScaledQuantum returns 10^(6 - decimalPlaces) as a fresh *big.Int (fixed.ts:45-54).
func ScaledQuantum(decimalPlaces int) (*big.Int, error) {
	if err := types.Invariant(
		decimalPlaces >= 0 && decimalPlaces <= FixedDecimals,
		fmt.Sprintf("Decimal places must be an integer between 0 and %d.", FixedDecimals),
	); err != nil {
		return nil, err
	}
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(FixedDecimals-decimalPlaces)), nil), nil
}

// MulDiv computes floor((value * multiplier) / denominator) for RoundingDown
// or ceil((value * multiplier) / denominator) for RoundingUp (fixed.ts:56-74).
func MulDiv(value, multiplier, denominator *big.Int, rounding Rounding) (*big.Int, error) {
	if err := types.Invariant(value != nil && value.Sign() >= 0, "Value must be non-negative."); err != nil {
		return nil, err
	}
	if err := types.Invariant(multiplier != nil && multiplier.Sign() >= 0, "Multiplier must be non-negative."); err != nil {
		return nil, err
	}
	if err := types.Invariant(denominator != nil && denominator.Sign() > 0, "Denominator must be positive."); err != nil {
		return nil, err
	}

	numerator := new(big.Int).Mul(value, multiplier)
	quotient, rem := new(big.Int).QuoRem(numerator, denominator, new(big.Int))
	if rounding == RoundingUp && rem.Sign() != 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	return quotient, nil
}

// Quantize rounds a 6-decimal fixed-point value to the quantum of decimalPlaces (fixed.ts:76-83).
func Quantize(value *big.Int, decimalPlaces int, rounding Rounding) (*big.Int, error) {
	quantum, err := ScaledQuantum(decimalPlaces)
	if err != nil {
		return nil, err
	}
	units, err := MulDiv(value, big.NewInt(1), quantum, rounding)
	if err != nil {
		return nil, err
	}
	return new(big.Int).Mul(units, quantum), nil
}

// ParsePositiveDecimalNumber normalizes numeric or string positive decimal inputs into float64,
// matching PositiveDecimalNumberSchema in @polymarket/bindings.
func ParsePositiveDecimalNumber(raw any) (float64, error) {
	var f float64
	switch v := raw.(type) {
	case float64:
		f = v
	case float32:
		f = float64(v)
	case int:
		f = float64(v)
	case int64:
		f = float64(v)
	case uint:
		f = float64(v)
	case uint64:
		f = float64(v)
	case decimal.Decimal:
		f, _ = v.Float64()
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, client.NewUserInputError("expected positive decimal number", err)
		}
		f = parsed
	default:
		return 0, client.NewUserInputError(fmt.Sprintf("expected positive decimal number, got %T", raw))
	}
	if math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
		return 0, client.NewUserInputError(fmt.Sprintf("expected positive decimal number, got %v", f))
	}
	return f, nil
}

// jsMathRound replicates JavaScript Math.round (half towards +infinity) without IEEE-754 x+0.5 edge bugs.
func jsMathRound(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) || x == 0 {
		return x
	}
	if x > 0 {
		f := math.Floor(x)
		if x-f >= 0.5 {
			return f + 1
		}
		return f
	}
	c := math.Ceil(x)
	if c-x > 0.5 {
		return c - 1
	}
	return c
}
