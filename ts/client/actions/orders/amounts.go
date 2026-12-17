// 翻译自 packages/client/src/actions/orders/amounts.ts
package orders

import (
	"math/big"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

// OrderAmounts holds the 6-decimal base-unit offered (makerAmount) and requested (takerAmount) quantities.
type OrderAmounts struct {
	OfferedAmount   *big.Int
	RequestedAmount *big.Int
}

// ComputeLimitOrderAmountsParams specifies inputs for ComputeLimitOrderAmounts.
type ComputeLimitOrderAmountsParams struct {
	Price    ScaledPrice
	Side     bindings.OrderSide
	Size     float64
	TickSize bindings.TickSizeValue
}

// ComputeMarketOrderAmountsParams specifies inputs for ComputeMarketOrderAmounts.
type ComputeMarketOrderAmountsParams struct {
	Amount   float64
	Price    ScaledPrice
	Side     bindings.OrderSide
	TickSize bindings.TickSizeValue
}

func multiplyAmountByPrice(
	amount ScaledAmount,
	price ScaledPrice,
	decimalPlaces int,
	rounding Rounding,
) (*big.Int, error) {
	quantum, err := ScaledQuantum(decimalPlaces)
	if err != nil {
		return nil, err
	}
	denom := new(big.Int).Mul(FixedScaleBig(), quantum)
	units, err := MulDiv(amount, price, denom, rounding)
	if err != nil {
		return nil, err
	}
	return new(big.Int).Mul(units, quantum), nil
}

func divideAmountByPrice(
	amount ScaledAmount,
	price ScaledPrice,
	decimalPlaces int,
	rounding Rounding,
) (*big.Int, error) {
	quantum, err := ScaledQuantum(decimalPlaces)
	if err != nil {
		return nil, err
	}
	denom := new(big.Int).Mul(price, quantum)
	units, err := MulDiv(amount, FixedScaleBig(), denom, rounding)
	if err != nil {
		return nil, err
	}
	return new(big.Int).Mul(units, quantum), nil
}

// ComputeLimitOrderAmounts computes makerAmount (OfferedAmount) and takerAmount (RequestedAmount)
// for a limit order, rounding size down to 2 decimals and products down to the tick-tier precision
// (amounts.ts:34-71).
//
// Direction:
//   - BUY:  OfferedAmount = floor(size * price), RequestedAmount = size
//   - SELL: OfferedAmount = size,                RequestedAmount = floor(size * price)
func ComputeLimitOrderAmounts(params ComputeLimitOrderAmountsParams) (OrderAmounts, error) {
	if err := params.Side.Validate(); err != nil {
		return OrderAmounts{}, client.NewUserInputError(err.Error(), err)
	}
	roundConfig, err := ResolveRoundingConfig(params.TickSize)
	if err != nil {
		return OrderAmounts{}, err
	}
	scaledSize, err := ToScaledAmount(params.Size)
	if err != nil {
		return OrderAmounts{}, err
	}
	size, err := Quantize(scaledSize, roundConfig.Size, RoundingDown)
	if err != nil {
		return OrderAmounts{}, err
	}

	product, err := multiplyAmountByPrice(size, params.Price, roundConfig.Amount, RoundingDown)
	if err != nil {
		return OrderAmounts{}, err
	}

	if params.Side == bindings.OrderSideBuy {
		return OrderAmounts{
			OfferedAmount:   product,
			RequestedAmount: size,
		}, nil
	}

	return OrderAmounts{
		OfferedAmount:   size,
		RequestedAmount: product,
	}, nil
}

// ComputeMarketOrderAmounts computes makerAmount (OfferedAmount) and takerAmount (RequestedAmount)
// for a market order, rounding input amount down to 2 decimals and derived quantities down to the
// tick-tier precision (amounts.ts:73-110).
//
// Direction:
//   - BUY:  OfferedAmount = amount (USDC),   RequestedAmount = floor(amount / price) (shares)
//   - SELL: OfferedAmount = amount (shares), RequestedAmount = floor(amount * price) (USDC)
func ComputeMarketOrderAmounts(params ComputeMarketOrderAmountsParams) (OrderAmounts, error) {
	if err := params.Side.Validate(); err != nil {
		return OrderAmounts{}, client.NewUserInputError(err.Error(), err)
	}
	roundConfig, err := ResolveRoundingConfig(params.TickSize)
	if err != nil {
		return OrderAmounts{}, err
	}
	scaledAmount, err := ToScaledAmount(params.Amount)
	if err != nil {
		return OrderAmounts{}, err
	}
	amount, err := Quantize(scaledAmount, roundConfig.Size, RoundingDown)
	if err != nil {
		return OrderAmounts{}, err
	}

	if params.Side == bindings.OrderSideBuy {
		requested, err := divideAmountByPrice(amount, params.Price, roundConfig.Amount, RoundingDown)
		if err != nil {
			return OrderAmounts{}, err
		}
		return OrderAmounts{
			OfferedAmount:   amount,
			RequestedAmount: requested,
		}, nil
	}

	requested, err := multiplyAmountByPrice(amount, params.Price, roundConfig.Amount, RoundingDown)
	if err != nil {
		return OrderAmounts{}, err
	}
	return OrderAmounts{
		OfferedAmount:   amount,
		RequestedAmount: requested,
	}, nil
}
