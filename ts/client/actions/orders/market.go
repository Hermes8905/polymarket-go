// 翻译自 packages/client/src/actions/orders/market.ts
package orders

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"sync"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/client/actions"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

// PrepareMarketOrderDraftParams holds validated, normalized parameters for PrepareMarketOrderDraft.
type PrepareMarketOrderDraftParams struct {
	AssetId     bindings.ClobAssetId
	Side        bindings.OrderSide
	Amount      float64
	MaxSpend    *float64
	MaxPrice    *float64
	Shares      float64
	MinPrice    *float64
	BuilderCode *bindings.BuilderCode
	OrderType   bindings.OrderType
}

// ParsePrepareMarketOrderParams validates PrepareMarketOrderRequest (market.ts:37-91).
// OrderType defaults to OrderTypeFAK when empty.
func ParsePrepareMarketOrderParams(request PrepareMarketOrderRequest) (PrepareMarketOrderDraftParams, error) {
	assetID, err := ResolveOrderAsset(request.AssetId, request.TokenId)
	if err != nil {
		return PrepareMarketOrderDraftParams{}, err
	}
	if err := request.Side.Validate(); err != nil {
		return PrepareMarketOrderDraftParams{}, client.NewUserInputError(err.Error(), err)
	}

	orderType := request.OrderType
	if orderType == "" {
		orderType = bindings.OrderTypeFAK
	}
	if orderType != bindings.OrderTypeFAK && orderType != bindings.OrderTypeFOK {
		return PrepareMarketOrderDraftParams{}, client.NewUserInputError("orderType must be FAK or FOK")
	}

	var builderCode *bindings.BuilderCode
	if request.BuilderCode != nil {
		parsed, err := bindings.ToBuilderCode(string(*request.BuilderCode))
		if err != nil {
			return PrepareMarketOrderDraftParams{}, client.NewUserInputError(err.Error(), err)
		}
		builderCode = &parsed
	}

	if request.Side == bindings.OrderSideBuy {
		if request.Shares != 0 || request.MinPrice != nil {
			return PrepareMarketOrderDraftParams{}, client.NewUserInputError("shares and minPrice are not valid for BUY market orders")
		}
		if !isPositiveFinite(request.Amount) {
			return PrepareMarketOrderDraftParams{}, client.NewUserInputError("amount must be a positive number")
		}
		var maxSpend *float64
		if request.MaxSpend != nil {
			if !isPositiveFinite(*request.MaxSpend) {
				return PrepareMarketOrderDraftParams{}, client.NewUserInputError("maxSpend must be a positive number")
			}
			v := *request.MaxSpend
			maxSpend = &v
		}
		var maxPrice *float64
		if request.MaxPrice != nil {
			if !isPositiveFinite(*request.MaxPrice) {
				return PrepareMarketOrderDraftParams{}, client.NewUserInputError("maxPrice must be a positive number")
			}
			v := *request.MaxPrice
			maxPrice = &v
		}
		return PrepareMarketOrderDraftParams{
			AssetId:     assetID,
			Side:        bindings.OrderSideBuy,
			Amount:      request.Amount,
			MaxSpend:    maxSpend,
			MaxPrice:    maxPrice,
			BuilderCode: builderCode,
			OrderType:   orderType,
		}, nil
	}

	if request.Amount != 0 || request.MaxSpend != nil || request.MaxPrice != nil {
		return PrepareMarketOrderDraftParams{}, client.NewUserInputError("amount, maxSpend, and maxPrice are not valid for SELL market orders")
	}
	if !isPositiveFinite(request.Shares) {
		return PrepareMarketOrderDraftParams{}, client.NewUserInputError("shares must be a positive number")
	}
	var minPrice *float64
	if request.MinPrice != nil {
		if !isPositiveFinite(*request.MinPrice) {
			return PrepareMarketOrderDraftParams{}, client.NewUserInputError("minPrice must be a positive number")
		}
		v := *request.MinPrice
		minPrice = &v
	}
	return PrepareMarketOrderDraftParams{
		AssetId:     assetID,
		Side:        bindings.OrderSideSell,
		Shares:      request.Shares,
		MinPrice:    minPrice,
		BuilderCode: builderCode,
		OrderType:   orderType,
	}, nil
}

// PrepareMarketOrderDraft resolves protected or book-estimated market order amounts and returns
// an OrderDraft (market.ts:93-116).
func PrepareMarketOrderDraft(
	ctx context.Context,
	c *client.SecureClient,
	params PrepareMarketOrderDraftParams,
) (OrderDraft, error) {
	if c == nil {
		return OrderDraft{}, client.NewUserInputError("client is required")
	}
	orderCtx, err := resolveMarketOrderContext(ctx, c, params, params.AssetId)
	if err != nil {
		return OrderDraft{}, err
	}
	return OrderDraft{
		AssetId:         params.AssetId,
		BuilderCode:     params.BuilderCode,
		ChainID:         c.Environment().ChainID,
		ExchangeAddress: orderCtx.exchangeAddress,
		Expiration:      0,
		FunderAddress:   orderCtx.funderAddress,
		OfferedAmount:   orderCtx.amounts.OfferedAmount,
		OrderType:       params.OrderType,
		Side:            params.Side,
		Signer:          orderCtx.signerAddress,
		RequestedAmount: orderCtx.amounts.RequestedAmount,
	}, nil
}

type marketOrderContext struct {
	amounts         OrderAmounts
	exchangeAddress types.EvmAddress
	funderAddress   types.EvmAddress
	signerAddress   types.EvmAddress
}

func resolveMarketOrderContext(
	ctx context.Context,
	c *client.SecureClient,
	params PrepareMarketOrderDraftParams,
	assetID bindings.ClobAssetId,
) (marketOrderContext, error) {
	if hasProtectedPrice(params) {
		return resolveProtectedMarketOrderContext(ctx, c, params, assetID)
	}
	return resolveUnprotectedMarketOrderContext(ctx, c, params, assetID)
}

func resolveProtectedMarketOrderContext(
	ctx context.Context,
	c *client.SecureClient,
	params PrepareMarketOrderDraftParams,
	assetID bindings.ClobAssetId,
) (marketOrderContext, error) {
	resolved, err := ResolveProtectedMarketOrderAmounts(ctx, params, ProtectedMarketOrderDeps{
		ResolveMarket: func(stepCtx context.Context) (OrderMarketMetadata, error) {
			return ResolveOrderMarketMetadata(stepCtx, c, assetID)
		},
		FetchCurrentMarket: func(stepCtx context.Context) (OrderMarketMetadata, error) {
			return FetchCurrentOrderMarketMetadata(stepCtx, c, assetID)
		},
		ResolveBuilderTakerFeeRate: func(stepCtx context.Context) (float64, error) {
			return ResolveBuilderTakerFeeRate(stepCtx, c, params.BuilderCode)
		},
	})
	if err != nil {
		return marketOrderContext{}, err
	}
	acc := c.Account()
	return marketOrderContext{
		amounts:         resolved.Amounts,
		exchangeAddress: ResolveOrderExchangeAddress(c, assetID, resolved.Metadata.NegRisk),
		funderAddress:   acc.Wallet,
		signerAddress:   acc.Signer,
	}, nil
}

// ProtectedMarketOrderDeps injects metadata and builder-fee resolvers for ResolveProtectedMarketOrderAmounts.
type ProtectedMarketOrderDeps struct {
	ResolveMarket              func(ctx context.Context) (OrderMarketMetadata, error)
	FetchCurrentMarket         func(ctx context.Context) (OrderMarketMetadata, error)
	ResolveBuilderTakerFeeRate func(ctx context.Context) (float64, error)
}

// ProtectedMarketOrderAmounts pairs computed market order amounts with the metadata snapshot used.
type ProtectedMarketOrderAmounts struct {
	Amounts  OrderAmounts
	Metadata OrderMarketMetadata
}

// ResolveProtectedMarketOrderAmounts resolves protected market order amounts, rebuilding once with
// freshly fetched metadata if cached metadata produces a UserInputError and the cached tick size
// is coarser than MinimumTickSizeValue (market.ts:181-231).
func ResolveProtectedMarketOrderAmounts(
	ctx context.Context,
	params PrepareMarketOrderDraftParams,
	deps ProtectedMarketOrderDeps,
) (ProtectedMarketOrderAmounts, error) {
	var (
		metadata            OrderMarketMetadata
		metaErr             error
		builderTakerFeeRate float64
		feeErr              error
	)

	needBuilderFee := params.Side == bindings.OrderSideBuy && params.MaxSpend != nil
	if needBuilderFee {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			metadata, metaErr = deps.ResolveMarket(ctx)
		}()
		go func() {
			defer wg.Done()
			builderTakerFeeRate, feeErr = deps.ResolveBuilderTakerFeeRate(ctx)
		}()
		wg.Wait()
	} else {
		metadata, metaErr = deps.ResolveMarket(ctx)
	}
	if metaErr != nil {
		return ProtectedMarketOrderAmounts{}, metaErr
	}
	if feeErr != nil {
		return ProtectedMarketOrderAmounts{}, feeErr
	}

	amounts, err := buildProtectedMarketOrderAmounts(params, metadata, builderTakerFeeRate)
	if err == nil {
		return ProtectedMarketOrderAmounts{
			Amounts:  amounts,
			Metadata: metadata,
		}, nil
	}

	var rejection *client.UserInputError
	if !errors.As(err, &rejection) {
		return ProtectedMarketOrderAmounts{}, err
	}

	// Ticks only get finer, so a market already on the finest grid cannot produce a different answer after refresh.
	if metadata.TickSize == bindings.MinimumTickSizeValue {
		return ProtectedMarketOrderAmounts{}, rejection
	}

	currentMetadata, refreshErr := deps.FetchCurrentMarket(ctx)
	if refreshErr != nil {
		// Keep the actionable input error; the refresh failure explains why it could not be retried (market.ts:218-222).
		return ProtectedMarketOrderAmounts{}, client.NewUserInputError(rejection.Message, refreshErr)
	}

	retriedAmounts, err := buildProtectedMarketOrderAmounts(params, currentMetadata, builderTakerFeeRate)
	if err != nil {
		return ProtectedMarketOrderAmounts{}, err
	}
	return ProtectedMarketOrderAmounts{
		Amounts:  retriedAmounts,
		Metadata: currentMetadata,
	}, nil
}

// minSupportedTickSizeScaled equals ToScaledPrice(0.0001) = 100.
func minSupportedTickSizeScaled() *big.Int {
	return big.NewInt(100)
}

func buildProtectedMarketOrderAmounts(
	params PrepareMarketOrderDraftParams,
	metadata OrderMarketMetadata,
	builderTakerFeeRate float64,
) (OrderAmounts, error) {
	price, err := resolveProtectedMarketOrderPrice(params, metadata.TickSize)
	if err != nil {
		return OrderAmounts{}, err
	}

	amount := params.Shares
	if params.Side == bindings.OrderSideBuy {
		amount = params.Amount
		if params.MaxSpend != nil {
			amount = AdjustBuyAmountForFees(AdjustBuyAmountForFeesParams{
				Amount:              amount,
				BuilderTakerFeeRate: builderTakerFeeRate,
				MaxSpend:            *params.MaxSpend,
				PlatformFeeExponent: metadata.FeeInfo.Exponent,
				PlatformFeeRate:     metadata.FeeInfo.Rate,
				Price:               FromScaledPrice(price),
			})
		}
	}

	amounts, err := ComputeMarketOrderAmounts(ComputeMarketOrderAmountsParams{
		Amount:   amount,
		Price:    price,
		Side:     params.Side,
		TickSize: metadata.TickSize,
	})
	if err != nil {
		return OrderAmounts{}, err
	}

	if params.Side == bindings.OrderSideBuy {
		if amounts.OfferedAmount.Sign() <= 0 || amounts.RequestedAmount.Sign() <= 0 {
			return OrderAmounts{}, client.NewUserInputError(
				"Protected BUY amount rounds to zero; increase amount and, if set, maxSpend.",
			)
		}

		// Flooring shares makes the implied bid reach maxPrice. Keep it strictly below the next
		// executable price, even if the cached tick becomes finer before submission (market.ts:267-277).
		lhs := new(big.Int).Mul(amounts.OfferedAmount, FixedScaleBig())
		nextTickPrice := new(big.Int).Add(price, minSupportedTickSizeScaled())
		rhs := new(big.Int).Mul(amounts.RequestedAmount, nextTickPrice)
		if lhs.Cmp(rhs) >= 0 {
			return OrderAmounts{}, client.NewUserInputError(
				"Cannot preserve maxPrice with this BUY amount and tick precision; increase amount and, if set, maxSpend, or choose a different maxPrice.",
			)
		}
	}

	return amounts, nil
}

func resolveUnprotectedMarketOrderContext(
	ctx context.Context,
	c *client.SecureClient,
	params PrepareMarketOrderDraftParams,
	assetID bindings.ClobAssetId,
) (marketOrderContext, error) {
	amount := params.Shares
	if params.Side == bindings.OrderSideBuy {
		amount = params.Amount
	}

	needFees := params.Side == bindings.OrderSideBuy && params.MaxSpend != nil
	var (
		orderBook         clob.OrderBook
		bookErr           error
		resolvedFeeInputs *feeInputs
		feeErr            error
	)

	if needFees {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			orderBook, bookErr = actions.FetchOrderBook(ctx, c, actions.FetchOrderBookRequest{
				AssetId: string(assetID),
			})
		}()
		go func() {
			defer wg.Done()
			fi, err := resolveFeeInputs(ctx, c, assetID, params.BuilderCode)
			if err != nil {
				feeErr = err
				return
			}
			resolvedFeeInputs = &fi
		}()
		wg.Wait()
	} else {
		orderBook, bookErr = actions.FetchOrderBook(ctx, c, actions.FetchOrderBookRequest{
			AssetId: string(assetID),
		})
	}
	if bookErr != nil {
		return marketOrderContext{}, bookErr
	}
	if feeErr != nil {
		return marketOrderContext{}, feeErr
	}

	if orderBook.AssetId != assetID {
		return marketOrderContext{}, client.NewUnexpectedResponseError(
			fmt.Sprintf("Order book returned asset %s for requested asset %s.", orderBook.AssetId, assetID),
		)
	}

	estimatedPrice, err := ResolveMarketPriceFromOrderBook(ResolveMarketPriceFromOrderBookParams{
		Amount:    amount,
		OrderBook: orderBook,
		OrderType: params.OrderType,
		Side:      params.Side,
	})
	if err != nil {
		return marketOrderContext{}, err
	}
	scaledPrice, err := ToScaledPrice(estimatedPrice)
	if err != nil {
		return marketOrderContext{}, err
	}

	adjustedAmount := resolveUnprotectedMarketOrderAmount(
		params,
		amount,
		FromScaledPrice(scaledPrice),
		resolvedFeeInputs,
	)
	amounts, err := ComputeMarketOrderAmounts(ComputeMarketOrderAmountsParams{
		Amount:   adjustedAmount,
		Price:    scaledPrice,
		Side:     params.Side,
		TickSize: orderBook.TickSize,
	})
	if err != nil {
		return marketOrderContext{}, err
	}

	acc := c.Account()
	return marketOrderContext{
		amounts:         amounts,
		exchangeAddress: ResolveOrderExchangeAddress(c, assetID, orderBook.NegRisk),
		funderAddress:   acc.Wallet,
		signerAddress:   acc.Signer,
	}, nil
}

func resolveUnprotectedMarketOrderAmount(
	params PrepareMarketOrderDraftParams,
	amount float64,
	price float64,
	fi *feeInputs,
) float64 {
	if params.Side != bindings.OrderSideBuy || params.MaxSpend == nil || fi == nil {
		return amount
	}
	return AdjustBuyAmountForFees(AdjustBuyAmountForFeesParams{
		Amount:              amount,
		BuilderTakerFeeRate: fi.builderTakerFeeRate,
		MaxSpend:            *params.MaxSpend,
		PlatformFeeExponent: fi.market.FeeInfo.Exponent,
		PlatformFeeRate:     fi.market.FeeInfo.Rate,
		Price:               price,
	})
}

func resolveProtectedMarketOrderPrice(
	params PrepareMarketOrderDraftParams,
	tickSize bindings.TickSizeValue,
) (ScaledPrice, error) {
	if params.Side == bindings.OrderSideBuy {
		if err := types.Invariant(params.MaxPrice != nil, "Protected BUY market order requires maxPrice."); err != nil {
			return nil, err
		}
		return validateProtectedPriceOnTickGrid("maxPrice", *params.MaxPrice, tickSize)
	}
	if err := types.Invariant(params.MinPrice != nil, "Protected SELL market order requires minPrice."); err != nil {
		return nil, err
	}
	return validateProtectedPriceOnTickGrid("minPrice", *params.MinPrice, tickSize)
}

func validateProtectedPriceOnTickGrid(field string, price float64, tickSize bindings.TickSizeValue) (ScaledPrice, error) {
	scaled, err := ValidatePriceOnTickGrid(price, tickSize)
	if err == nil {
		return scaled, nil
	}
	var userErr *client.UserInputError
	if !errors.As(err, &userErr) {
		return nil, err
	}
	return nil, client.NewUserInputError(field+" "+userErr.Message, userErr)
}

func hasProtectedPrice(params PrepareMarketOrderDraftParams) bool {
	return (params.Side == bindings.OrderSideBuy && params.MaxPrice != nil) ||
		(params.Side == bindings.OrderSideSell && params.MinPrice != nil)
}

type feeInputs struct {
	builderTakerFeeRate float64
	market              OrderMarketMetadata
}

func resolveFeeInputs(
	ctx context.Context,
	c *client.SecureClient,
	assetID bindings.ClobAssetId,
	builderCode *bindings.BuilderCode,
) (feeInputs, error) {
	var (
		market  OrderMarketMetadata
		mErr    error
		feeRate float64
		fErr    error
		wg      sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		market, mErr = ResolveOrderMarketMetadata(ctx, c, assetID)
	}()
	go func() {
		defer wg.Done()
		feeRate, fErr = ResolveBuilderTakerFeeRate(ctx, c, builderCode)
	}()
	wg.Wait()
	if mErr != nil {
		return feeInputs{}, mErr
	}
	if fErr != nil {
		return feeInputs{}, fErr
	}
	return feeInputs{
		builderTakerFeeRate: feeRate,
		market:              market,
	}, nil
}

// AdjustBuyAmountForFeesParams holds fee inputs for scaling a BUY notional to stay within MaxSpend.
type AdjustBuyAmountForFeesParams struct {
	Amount              float64
	Price               float64
	MaxSpend            float64
	PlatformFeeRate     float64
	PlatformFeeExponent float64
	BuilderTakerFeeRate float64
}

// AdjustBuyAmountForFees reduces a BUY notional when amount plus platform & builder taker fees
// would exceed MaxSpend (market.ts:427-450).
func AdjustBuyAmountForFees(params AdjustBuyAmountForFeesParams) float64 {
	platformFeeRate := params.PlatformFeeRate *
		math.Pow(params.Price*(1-params.Price), params.PlatformFeeExponent)
	platformFee := (params.Amount / params.Price) * platformFeeRate
	totalCost := params.Amount + platformFee + params.Amount*params.BuilderTakerFeeRate

	if params.MaxSpend <= totalCost {
		return params.MaxSpend / (1 + platformFeeRate/params.Price + params.BuilderTakerFeeRate)
	}
	return params.Amount
}

func isPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}
