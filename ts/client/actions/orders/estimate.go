// 翻译自 packages/client/src/actions/orders/estimate.ts
package orders

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/client/actions"
	"github.com/Hermes8905/polymarket-go/ts/types"
	"github.com/shopspring/decimal"
)

// EstimateMarketPriceErrorGuard matches errors returned by EstimateMarketPrice.
var EstimateMarketPriceErrorGuard = client.MakeErrorGuard(
	client.IsErrorType[*client.RequestAbortedError](),
	client.IsErrorType[*client.InsufficientLiquidityError](),
	client.IsErrorType[*client.RateLimitError](),
	client.IsErrorType[*client.RequestRejectedError](),
	client.IsErrorType[*client.TransportError](),
	client.IsErrorType[*client.UnexpectedResponseError](),
	client.IsErrorType[*client.UserInputError](),
)

// EstimateMarketPriceRequest specifies parameters for EstimateMarketPrice.
// For BUY: provide Amount (>0); for SELL: provide Shares (>0).
// OrderType defaults to OrderTypeFOK when empty (matching estimate.ts:33).
type EstimateMarketPriceRequest struct {
	AssetId   string
	TokenId   string
	Side      bindings.OrderSide
	Amount    float64
	Shares    float64
	OrderType bindings.OrderType
}

// ResolveEstimatedMarketPriceParams specifies normalized inputs for ResolveEstimatedMarketPrice.
type ResolveEstimatedMarketPriceParams struct {
	AssetId   bindings.ClobAssetId
	Amount    float64
	OrderType bindings.OrderType
	Side      bindings.OrderSide
}

// ResolveMarketPriceFromOrderBookParams specifies inputs for ResolveMarketPriceFromOrderBook.
type ResolveMarketPriceFromOrderBookParams struct {
	Amount    float64
	OrderBook clob.OrderBook
	OrderType bindings.OrderType
	Side      bindings.OrderSide
}

// EstimateMarketPrice estimates the price level a market order would cross at current book depth
// (estimate.ts:193-212).
func EstimateMarketPrice(
	ctx context.Context,
	c client.Client,
	request EstimateMarketPriceRequest,
	options ...client.RequestOptions,
) (float64, error) {
	if c == nil {
		return 0, client.NewUserInputError("client is required")
	}
	var reqOpt client.RequestOptions
	if len(options) > 0 {
		reqOpt = options[0]
	}
	if reqOpt.Context == nil {
		reqOpt.Context = ctx
	}
	parsedOpts, err := client.ParseRequestOptions(reqOpt)
	if err != nil {
		return 0, err
	}

	assetID, err := ResolveOrderAsset(request.AssetId, request.TokenId)
	if err != nil {
		return 0, err
	}
	if err := request.Side.Validate(); err != nil {
		return 0, client.NewUserInputError(err.Error(), err)
	}

	orderType := request.OrderType
	if orderType == "" {
		orderType = bindings.OrderTypeFOK
	}
	if orderType != bindings.OrderTypeFAK && orderType != bindings.OrderTypeFOK {
		return 0, client.NewUserInputError("orderType must be FAK or FOK")
	}

	var amount float64
	if request.Side == bindings.OrderSideBuy {
		if request.Shares != 0 {
			return 0, client.NewUserInputError("shares is not valid for BUY market price estimates")
		}
		if math.IsNaN(request.Amount) || math.IsInf(request.Amount, 0) || request.Amount <= 0 {
			return 0, client.NewUserInputError("amount must be a positive number")
		}
		amount = request.Amount
	} else {
		if request.Amount != 0 {
			return 0, client.NewUserInputError("amount is not valid for SELL market price estimates")
		}
		if math.IsNaN(request.Shares) || math.IsInf(request.Shares, 0) || request.Shares <= 0 {
			return 0, client.NewUserInputError("shares must be a positive number")
		}
		amount = request.Shares
	}

	return ResolveEstimatedMarketPrice(
		ctx,
		c,
		ResolveEstimatedMarketPriceParams{
			Amount:    amount,
			AssetId:   assetID,
			OrderType: orderType,
			Side:      request.Side,
		},
		parsedOpts,
	)
}

// ResolveEstimatedMarketPrice fetches the order book and calculates the estimated market crossing price
// (estimate.ts:215-240).
func ResolveEstimatedMarketPrice(
	ctx context.Context,
	c client.Client,
	params ResolveEstimatedMarketPriceParams,
	options ...client.RequestOptions,
) (float64, error) {
	orderBook, err := actions.FetchOrderBook(
		ctx,
		c,
		actions.FetchOrderBookRequest{AssetId: string(params.AssetId)},
		options...,
	)
	if err != nil {
		return 0, err
	}
	return ResolveMarketPriceFromOrderBook(ResolveMarketPriceFromOrderBookParams{
		Amount:    params.Amount,
		OrderBook: orderBook,
		OrderType: params.OrderType,
		Side:      params.Side,
	})
}

// ResolveMarketPriceFromOrderBook walks resting order book depth to compute the crossing price
// for a BUY (against asks, highest-first -> traversed in reverse) or SELL (against bids,
// lowest-first -> traversed in reverse) market order (estimate.ts:243-266).
func ResolveMarketPriceFromOrderBook(params ResolveMarketPriceFromOrderBookParams) (float64, error) {
	var (
		price float64
		err   error
	)
	if params.Side == bindings.OrderSideBuy {
		price, err = calculateBuyMarketPrice(params.OrderBook.Asks, params.Amount, params.OrderType)
	} else {
		price, err = calculateSellMarketPrice(params.OrderBook.Bids, params.Amount, params.OrderType)
	}
	if err != nil {
		return 0, err
	}

	if err := types.Invariant(
		isValidEstimatedPrice(price, params.OrderBook.TickSize),
		fmt.Sprintf("Resolved market price fell outside the valid range for tick size %s.", params.OrderBook.TickSize.String()),
	); err != nil {
		return 0, err
	}
	return price, nil
}

func isValidEstimatedPrice(price float64, tickSize bindings.TickSizeValue) bool {
	if math.IsNaN(price) || math.IsInf(price, 0) {
		return false
	}
	tick := float64(tickSize)
	return price >= tick && price <= 1-tick
}

func parseLevelFloat(raw bindings.DecimalString) float64 {
	if f, err := strconv.ParseFloat(string(raw), 64); err == nil {
		return f
	}
	if d, err := decimal.NewFromString(string(raw)); err == nil {
		f, _ := d.Float64()
		return f
	}
	return math.NaN()
}

func calculateBuyMarketPrice(
	positions []clob.OrderBookLevel,
	amountToMatch float64,
	orderType bindings.OrderType,
) (float64, error) {
	if len(positions) == 0 {
		return 0, client.NewInsufficientLiquidityError("No resting liquidity.")
	}

	sum := 0.0
	for index := len(positions) - 1; index >= 0; index-- {
		pos := positions[index]
		price := parseLevelFloat(pos.Price)
		size := parseLevelFloat(pos.Size)
		sum += size * price
		if sum >= amountToMatch {
			return price, nil
		}
	}

	if orderType == bindings.OrderTypeFOK {
		return 0, client.NewInsufficientLiquidityError("Insufficient liquidity for full fill.")
	}

	return parseLevelFloat(positions[0].Price), nil
}

func calculateSellMarketPrice(
	positions []clob.OrderBookLevel,
	amountToMatch float64,
	orderType bindings.OrderType,
) (float64, error) {
	if len(positions) == 0 {
		return 0, client.NewInsufficientLiquidityError("No resting liquidity.")
	}

	sum := 0.0
	for index := len(positions) - 1; index >= 0; index-- {
		pos := positions[index]
		size := parseLevelFloat(pos.Size)
		sum += size
		if sum >= amountToMatch {
			return parseLevelFloat(pos.Price), nil
		}
	}

	if orderType == bindings.OrderTypeFOK {
		return 0, client.NewInsufficientLiquidityError("Insufficient liquidity for full fill.")
	}

	return parseLevelFloat(positions[0].Price), nil
}
