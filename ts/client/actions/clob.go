// 翻译自 packages/client/src/actions/clob.ts
//
// 裁剪说明（按 FILE_MAP #45 与计划裁剪规则）：
//   - 移除奖励与返佣函数：listCurrentRewards (:1088-1123)、listMarketRewards (:1189-1224)、
//     listRewardMarkets (:1304-1342)、fetchCurrentRebates (:1385-1397)（依赖未翻译的 rewards/data 绑定）
//   - 移除未使用的辅助行情接口：fetchMidpoint/fetchMidpoints、fetchTickSize、fetchNegRisk、
//     fetchPrices、fetchSpread/fetchSpreads、fetchLastTradePrice/fetchLastTradePrices
package actions

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

// Error guards matching packages/client/src/actions/clob.ts.
var (
	ResolveConditionByTokenErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	FetchMarketInfoErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	FetchBuilderFeeRatesErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	FetchPriceErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	FetchOrderBookErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	FetchOrderBooksErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)
)

// ResolveConditionByTokenRequest identifies an exchange asset (mutually exclusive AssetId / TokenId).
type ResolveConditionByTokenRequest = ExchangeAssetSelector

// ResolveConditionByToken resolves the condition ID for an exchange asset (GET /markets-by-token/{assetId}, clob.ts:369-381).
func ResolveConditionByToken(
	ctx context.Context,
	c client.Client,
	request ResolveConditionByTokenRequest,
	options ...client.RequestOptions,
) (bindings.ConditionId, error) {
	if c == nil {
		return "", client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return "", err
	}
	assetID, err := ResolveRequiredExchangeAsset(request.AssetId, request.TokenId)
	if err != nil {
		return "", err
	}
	return client.GetJSON(
		c.Clob(),
		fmt.Sprintf("/markets-by-token/%s", assetID),
		toServiceRequestOptions(ctx, reqOpts, nil),
		clob.ParseConditionByToken,
	)
}

// FetchMarketInfoRequest identifies a market condition ID for /clob-markets/{conditionId}.
type FetchMarketInfoRequest struct {
	ConditionId bindings.ConditionId
}

// FetchMarketInfo fetches market-level metadata for a condition (GET /clob-markets/{conditionId}, clob.ts:416-428).
func FetchMarketInfo(
	ctx context.Context,
	c client.Client,
	request FetchMarketInfoRequest,
	options ...client.RequestOptions,
) (clob.MarketInfo, error) {
	if c == nil {
		return clob.MarketInfo{}, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return clob.MarketInfo{}, err
	}
	condID, err := bindings.ParseConditionId(string(request.ConditionId))
	if err != nil {
		return clob.MarketInfo{}, client.NewUserInputError(err.Error(), err)
	}
	return client.GetJSON(
		c.Clob(),
		fmt.Sprintf("/clob-markets/%s", condID),
		toServiceRequestOptions(ctx, reqOpts, nil),
		clob.ParseMarketInfo,
	)
}

// FetchBuilderFeeRatesRequest specifies a 32-byte hex BuilderCode.
type FetchBuilderFeeRatesRequest struct {
	BuilderCode bindings.BuilderCode
}

// FetchBuilderFeeRates fetches builder maker and taker fee rates (GET /fees/builder-fees/{builderCode}, clob.ts:463-486).
// An HTTP 404 rejection is translated to *client.UserInputError("Unknown builder code: ...").
func FetchBuilderFeeRates(
	ctx context.Context,
	c client.Client,
	request FetchBuilderFeeRatesRequest,
	options ...client.RequestOptions,
) (clob.BuilderFeeRates, error) {
	if c == nil {
		return clob.BuilderFeeRates{}, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return clob.BuilderFeeRates{}, err
	}
	code, err := bindings.ToBuilderCode(string(request.BuilderCode))
	if err != nil {
		return clob.BuilderFeeRates{}, client.NewUserInputError(err.Error(), err)
	}

	rates, err := client.GetJSON(
		c.Clob(),
		fmt.Sprintf("/fees/builder-fees/%s", code),
		toServiceRequestOptions(ctx, reqOpts, nil),
		clob.ParseBuilderFeeRates,
	)
	if err != nil {
		var rejected *client.RequestRejectedError
		if errors.As(err, &rejected) && rejected.Status == http.StatusNotFound {
			return clob.BuilderFeeRates{}, client.NewUserInputError(
				fmt.Sprintf("Unknown builder code: %s", code),
				err,
			)
		}
		return clob.BuilderFeeRates{}, err
	}
	return rates, nil
}

// FetchPriceRequest specifies an exchange asset and side for GET /price.
type FetchPriceRequest struct {
	AssetId string
	TokenId string
	Side    bindings.OrderSide
}

// FetchPrice fetches the current quoted price for an exchange asset and side (GET /price, clob.ts:542-556).
func FetchPrice(
	ctx context.Context,
	c client.Client,
	request FetchPriceRequest,
	options ...client.RequestOptions,
) (bindings.DecimalString, error) {
	if c == nil {
		return "", client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return "", err
	}
	assetID, err := ResolveRequiredExchangeAsset(request.AssetId, request.TokenId)
	if err != nil {
		return "", err
	}
	if err := request.Side.Validate(); err != nil {
		return "", client.NewUserInputError(err.Error(), err)
	}

	params := ToSnakeCaseSearchParams(map[string]any{
		"side":    string(request.Side),
		"tokenId": string(assetID),
	}, SnakeCase())

	resp, err := client.GetJSON(
		c.Clob(),
		"/price",
		toServiceRequestOptions(ctx, reqOpts, params),
		clob.ParsePrice,
	)
	if err != nil {
		return "", err
	}
	return resp.Price, nil
}

// FetchOrderBookRequest identifies an exchange asset for GET /book.
type FetchOrderBookRequest = ExchangeAssetSelector

// FetchOrderBook fetches the current order book for an exchange asset (GET /book, clob.ts:678-691).
func FetchOrderBook(
	ctx context.Context,
	c client.Client,
	request FetchOrderBookRequest,
	options ...client.RequestOptions,
) (clob.OrderBook, error) {
	if c == nil {
		return clob.OrderBook{}, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return clob.OrderBook{}, err
	}
	assetID, err := ResolveRequiredExchangeAsset(request.AssetId, request.TokenId)
	if err != nil {
		return clob.OrderBook{}, err
	}

	params := ToSnakeCaseSearchParams(map[string]any{
		"tokenId": string(assetID),
	}, SnakeCase())

	return client.GetJSON(
		c.Clob(),
		"/book",
		toServiceRequestOptions(ctx, reqOpts, params),
		clob.ParseOrderBook,
	)
}

// FetchOrderBooksRequest is a non-empty list of exchange asset selectors for POST /books.
type FetchOrderBooksRequest []ExchangeAssetSelector

type tokenRequestPayloadItem struct {
	TokenID string `json:"token_id"`
}

// FetchOrderBooks fetches order books for multiple exchange assets (POST books, clob.ts:746-759).
func FetchOrderBooks(
	ctx context.Context,
	c client.Client,
	request FetchOrderBooksRequest,
	options ...client.RequestOptions,
) ([]clob.OrderBook, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return nil, err
	}
	if len(request) == 0 {
		return nil, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "too_small",
				Message: "Expected at least 1 asset",
			}},
		})
	}

	payload := make([]tokenRequestPayloadItem, len(request))
	for i, item := range request {
		assetID, err := ResolveRequiredExchangeAsset(item.AssetId, item.TokenId)
		if err != nil {
			return nil, err
		}
		payload[i] = tokenRequestPayloadItem{TokenID: string(assetID)}
	}

	svcOpts := toServiceRequestOptions(ctx, reqOpts, nil)
	svcOpts.JSON = payload
	return client.PostReadJSON(
		c.Clob(),
		"books",
		svcOpts,
		clob.ParseOrderBooks,
	)
}
