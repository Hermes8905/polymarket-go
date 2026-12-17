// 翻译自 packages/client/src/actions/orders/limit.ts
package orders

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

// MinimumLimitOrderExpirationSeconds enforces that GTD limit orders expire at least 3 minutes
// (180 seconds) in the future (limit.ts:29).
const MinimumLimitOrderExpirationSeconds int64 = 180

// PrepareLimitOrderDraftParams holds validated, normalized parameters for PrepareLimitOrderDraft.
type PrepareLimitOrderDraftParams struct {
	AssetId     bindings.ClobAssetId
	BuilderCode *bindings.BuilderCode
	Expiration  *int64
	PostOnly    bool
	Price       float64
	Side        bindings.OrderSide
	Size        float64
}

// ParsePrepareLimitOrderParams validates PrepareLimitOrderRequest, including mutual exclusivity of
// AssetId/TokenId, positive Price/Size, valid Side/BuilderCode, and the >= 180s GTD expiration floor
// (limit.ts:31-75).
func ParsePrepareLimitOrderParams(request PrepareLimitOrderRequest) (PrepareLimitOrderDraftParams, error) {
	assetID, err := ResolveOrderAsset(request.AssetId, request.TokenId)
	if err != nil {
		return PrepareLimitOrderDraftParams{}, err
	}
	if math.IsNaN(request.Price) || math.IsInf(request.Price, 0) || request.Price <= 0 {
		return PrepareLimitOrderDraftParams{}, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "too_small",
				Message: "price must be a positive number",
				Path:    []any{"price"},
			}},
		})
	}
	if math.IsNaN(request.Size) || math.IsInf(request.Size, 0) || request.Size <= 0 {
		return PrepareLimitOrderDraftParams{}, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "too_small",
				Message: "size must be a positive number",
				Path:    []any{"size"},
			}},
		})
	}
	if err := request.Side.Validate(); err != nil {
		return PrepareLimitOrderDraftParams{}, client.NewUserInputError(err.Error(), err)
	}

	var builderCode *bindings.BuilderCode
	if request.BuilderCode != nil {
		parsed, err := bindings.ToBuilderCode(string(*request.BuilderCode))
		if err != nil {
			return PrepareLimitOrderDraftParams{}, client.NewUserInputError(err.Error(), err)
		}
		builderCode = &parsed
	}

	var expiration *int64
	if request.Expiration != nil {
		exp := *request.Expiration
		if exp < 0 {
			return PrepareLimitOrderDraftParams{}, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "too_small",
					Message: "Expiration must be non-negative.",
					Path:    []any{"expiration"},
				}},
			})
		}
		nowFn := request.Now
		if nowFn == nil {
			nowFn = time.Now
		}
		minExpiration := nowFn().Unix() + MinimumLimitOrderExpirationSeconds
		if exp < minExpiration {
			return PrepareLimitOrderDraftParams{}, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: "Expiration must be at least 3 minutes in the future.",
					Path:    []any{"expiration"},
				}},
			})
		}
		expiration = &exp
	}

	return PrepareLimitOrderDraftParams{
		AssetId:     assetID,
		BuilderCode: builderCode,
		Expiration:  expiration,
		PostOnly:    request.PostOnly,
		Price:       request.Price,
		Side:        request.Side,
		Size:        request.Size,
	}, nil
}

// PrepareLimitOrderDraft resolves market metadata (with a single refresh retry on stale tick size),
// computes quantized limit order amounts, and returns an OrderDraft (limit.ts:82-110).
func PrepareLimitOrderDraft(
	ctx context.Context,
	c *client.SecureClient,
	params PrepareLimitOrderDraftParams,
) (OrderDraft, error) {
	if c == nil {
		return OrderDraft{}, client.NewUserInputError("client is required")
	}
	orderCtx, err := resolveLimitOrderContext(ctx, c, params.AssetId, params.Price)
	if err != nil {
		return OrderDraft{}, err
	}
	amounts, err := ComputeLimitOrderAmounts(ComputeLimitOrderAmountsParams{
		Price:    orderCtx.price,
		Side:     params.Side,
		Size:     params.Size,
		TickSize: orderCtx.tickSize,
	})
	if err != nil {
		return OrderDraft{}, err
	}

	var expiration int64
	orderType := bindings.OrderTypeGTC
	if params.Expiration != nil {
		expiration = *params.Expiration
		orderType = bindings.OrderTypeGTD
	}

	return OrderDraft{
		AssetId:         params.AssetId,
		BuilderCode:     params.BuilderCode,
		ChainID:         c.Environment().ChainID,
		ExchangeAddress: orderCtx.exchangeAddress,
		Expiration:      expiration,
		FunderAddress:   orderCtx.funderAddress,
		OfferedAmount:   amounts.OfferedAmount,
		OrderType:       orderType,
		Side:            params.Side,
		Signer:          orderCtx.signerAddress,
		RequestedAmount: amounts.RequestedAmount,
	}, nil
}

type limitOrderContext struct {
	exchangeAddress types.EvmAddress
	funderAddress   types.EvmAddress
	price           ScaledPrice
	signerAddress   types.EvmAddress
	tickSize        bindings.TickSizeValue
}

// resolveLimitOrderContext resolves market metadata and validates price on the tick grid,
// refreshing metadata once if cached tick validation throws UserInputError (limit.ts:120-140).
func resolveLimitOrderContext(
	ctx context.Context,
	c *client.SecureClient,
	assetID bindings.ClobAssetId,
	price float64,
) (limitOrderContext, error) {
	metadata, err := ResolveOrderMarketMetadata(ctx, c, assetID)
	if err != nil {
		return limitOrderContext{}, err
	}

	orderCtx, err := buildLimitOrderContext(c, assetID, price, metadata)
	if err == nil {
		return orderCtx, nil
	}
	var userErr *client.UserInputError
	if !errors.As(err, &userErr) {
		return limitOrderContext{}, err
	}

	currentMetadata, err := FetchCurrentOrderMarketMetadata(ctx, c, assetID)
	if err != nil {
		return limitOrderContext{}, err
	}
	return buildLimitOrderContext(c, assetID, price, currentMetadata)
}

func buildLimitOrderContext(
	c *client.SecureClient,
	assetID bindings.ClobAssetId,
	price float64,
	metadata OrderMarketMetadata,
) (limitOrderContext, error) {
	scaledPrice, err := validateExactPriceOnTickGrid(price, metadata.TickSize)
	if err != nil {
		return limitOrderContext{}, err
	}
	acc := c.Account()
	return limitOrderContext{
		exchangeAddress: ResolveOrderExchangeAddress(c, assetID, metadata.NegRisk),
		funderAddress:   acc.Wallet,
		price:           scaledPrice,
		signerAddress:   acc.Signer,
		tickSize:        metadata.TickSize,
	}, nil
}

func validateExactPriceOnTickGrid(price float64, tickSize bindings.TickSizeValue) (ScaledPrice, error) {
	scaled, err := ValidatePriceOnTickGrid(price, tickSize)
	if err == nil {
		return scaled, nil
	}
	var userErr *client.UserInputError
	if !errors.As(err, &userErr) {
		return nil, err
	}
	return nil, client.NewUserInputError("Price "+userErr.Message, userErr)
}
