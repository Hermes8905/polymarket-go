// 翻译自 packages/client/src/actions/account.ts
//
// 裁剪说明（按 FILE_MAP #43）：
//   - 移除通知相关函数：fetchNotifications (:558-570)、dropNotifications (:604-622)（依赖未翻译的 bindings/clob/notifications.ts）
//   - 移除用户奖励与评分函数：fetchOrderScoring (:816-830)、fetchOrdersScoring (:872-886)、
//     listUserEarningsForDay (:949-986)、fetchTotalEarningsForUserForDay (:1033-1056)、
//     listUserEarningsAndMarketsConfig (:1123-1160)、fetchRewardPercentages (:1193-1205)
//   - 移除 Deposit Wallet 专属 listWalletOpenOrders (:286-325)
package actions

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

// Error guards matching packages/client/src/actions/account.ts.
var (
	FetchClosedOnlyModeErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	ListOpenOrdersErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	FetchOrderErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	ListAccountTradesErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	FetchBalanceAllowanceErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	UpdateBalanceAllowanceErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)
)

// FetchClosedOnlyMode fetches whether the authenticated account is restricted to closed-only trading.
func FetchClosedOnlyMode(
	ctx context.Context,
	c *client.SecureClient,
	options ...client.RequestOptions,
) (bool, error) {
	if c == nil {
		return false, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return false, err
	}
	resp, err := client.GetJSON(
		c.SecureClob(),
		"/auth/ban-status/closed-only",
		toServiceRequestOptions(ctx, reqOpts, nil),
		clob.ParseClosedOnlyMode,
	)
	if err != nil {
		return false, err
	}
	return resp.ClosedOnly, nil
}

// ListOpenOrdersRequest filters open orders for the authenticated account.
// AssetId and deprecated TokenId are mutually exclusive and require a non-blank Market.
type ListOpenOrdersRequest struct {
	AssetId string
	TokenId string
	Cursor  *bindings.PaginationCursor
	Id      string
	Market  string
}

// ListOpenOrders creates a paginated reader over open orders for the authenticated account (GET /data/orders).
func ListOpenOrders(
	c *client.SecureClient,
	request ListOpenOrdersRequest,
	options ...client.RequestOptions,
) (*client.Paginated[[]clob.OpenOrder], error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(nil, options)
	if err != nil {
		return nil, err
	}

	assetID, err := ResolveOptionalExchangeAsset(request.AssetId, request.TokenId)
	if err != nil {
		return nil, err
	}
	if assetID != nil && strings.TrimSpace(request.Market) == "" {
		return nil, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "market is required when filtering by assetId or tokenId",
				Path:    []any{"market"},
			}},
		})
	}
	var initialCursor *bindings.PaginationCursor
	if request.Cursor != nil {
		parsed, err := bindings.ParsePaginationCursor(string(*request.Cursor))
		if err != nil {
			return nil, client.NewUserInputError(err.Error(), err)
		}
		initialCursor = &parsed
	}

	return client.Paginate(
		func(ctx context.Context, nextCursor *bindings.PaginationCursor) (client.Page[[]clob.OpenOrder], error) {
			paramMap := map[string]any{}
			if assetID != nil {
				paramMap["assetId"] = string(*assetID)
			}
			if request.Id != "" {
				paramMap["id"] = request.Id
			}
			if request.Market != "" {
				paramMap["market"] = request.Market
			}
			if nextCursor != nil {
				paramMap["nextCursor"] = string(*nextCursor)
			}

			params := ToSnakeCaseSearchParams(paramMap, SnakeCase(map[string]string{
				"assetId": "asset_id",
			}))

			resp, err := client.GetJSON(
				c.SecureClob(),
				"/data/orders",
				toServiceRequestOptions(ctx, reqOpts, params),
				clob.ParseOpenOrdersPage,
			)
			if err != nil {
				return client.Page[[]clob.OpenOrder]{}, err
			}
			hasMore, next := client.ResolveClobNextCursor(resp.NextCursor)
			return client.Page[[]clob.OpenOrder]{
				Items:      resp.Data,
				HasMore:    hasMore,
				NextCursor: next,
			}, nil
		},
		initialCursor,
		[]clob.OpenOrder{},
	), nil
}

// FetchOrderRequest identifies an order to fetch by ID.
type FetchOrderRequest struct {
	OrderId string
}

// FetchOrder fetches a single order for the authenticated account (GET /data/order/{orderId}).
// When the API returns HTTP 200 with JSON `null`, FetchOrder returns *client.RequestRejectedError
// with Status 404 (matching packages/client/src/actions/account.ts:380-384).
func FetchOrder(
	ctx context.Context,
	c *client.SecureClient,
	request FetchOrderRequest,
	options ...client.RequestOptions,
) (clob.OpenOrder, error) {
	if c == nil {
		return clob.OpenOrder{}, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return clob.OpenOrder{}, err
	}
	if request.OrderId == "" {
		return clob.OpenOrder{}, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "invalid_type",
				Message: "orderId is required",
				Path:    []any{"orderId"},
			}},
		})
	}

	order, err := client.GetJSON(
		c.SecureClob(),
		fmt.Sprintf("/data/order/%s", request.OrderId),
		toServiceRequestOptions(ctx, reqOpts, nil),
		clob.ParseFetchOrderResponse,
	)
	if err != nil {
		return clob.OpenOrder{}, err
	}
	if order == nil {
		return clob.OpenOrder{}, client.NewRequestRejectedError(
			fmt.Sprintf("Order %s not found", request.OrderId),
			client.RequestRejectedErrorOptions{
				Status: http.StatusNotFound,
			},
		)
	}
	return *order, nil
}

// ListAccountTradesRequest filters trades for the authenticated account.
type ListAccountTradesRequest struct {
	AssetId      string
	TokenId      string
	After        string
	Before       string
	Cursor       *bindings.PaginationCursor
	Id           string
	MakerAddress string
	Market       string
}

// ListAccountTrades creates a paginated reader over account trades (GET /data/trades, account.ts:478-516).
func ListAccountTrades(
	c *client.SecureClient,
	request ListAccountTradesRequest,
	options ...client.RequestOptions,
) (*client.Paginated[[]clob.ClobTrade], error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(nil, options)
	if err != nil {
		return nil, err
	}

	assetID, err := ResolveOptionalExchangeAsset(request.AssetId, request.TokenId)
	if err != nil {
		return nil, err
	}
	var initialCursor *bindings.PaginationCursor
	if request.Cursor != nil {
		parsed, err := bindings.ParsePaginationCursor(string(*request.Cursor))
		if err != nil {
			return nil, client.NewUserInputError(err.Error(), err)
		}
		initialCursor = &parsed
	}

	return client.Paginate(
		func(ctx context.Context, nextCursor *bindings.PaginationCursor) (client.Page[[]clob.ClobTrade], error) {
			paramMap := map[string]any{}
			if request.After != "" {
				paramMap["after"] = request.After
			}
			if assetID != nil {
				paramMap["assetId"] = string(*assetID)
			}
			if request.Before != "" {
				paramMap["before"] = request.Before
			}
			if request.Id != "" {
				paramMap["id"] = request.Id
			}
			if request.MakerAddress != "" {
				paramMap["makerAddress"] = request.MakerAddress
			}
			if request.Market != "" {
				paramMap["market"] = request.Market
			}
			if nextCursor != nil {
				paramMap["nextCursor"] = string(*nextCursor)
			}

			params := ToSnakeCaseSearchParams(paramMap, SnakeCase(map[string]string{
				"assetId": "asset_id",
			}))

			resp, err := client.GetJSON(
				c.SecureClob(),
				"/data/trades",
				toServiceRequestOptions(ctx, reqOpts, params),
				clob.ParseClobTradesPage,
			)
			if err != nil {
				return client.Page[[]clob.ClobTrade]{}, err
			}
			hasMore, next := client.ResolveClobNextCursor(resp.NextCursor)
			return client.Page[[]clob.ClobTrade]{
				Items:      resp.Data,
				HasMore:    hasMore,
				NextCursor: next,
			}, nil
		},
		initialCursor,
		[]clob.ClobTrade{},
	), nil
}

// FetchBalanceAllowanceRequest specifies the asset type and optional asset/token ID for balance/allowance lookup.
type FetchBalanceAllowanceRequest struct {
	AssetId   string
	TokenId   string
	AssetType clob.AssetType
}

// FetchBalanceAllowance fetches balance and spender allowances for the authenticated account
// (GET /balance-allowance, account.ts:680-701).
func FetchBalanceAllowance(
	ctx context.Context,
	c *client.SecureClient,
	request FetchBalanceAllowanceRequest,
	options ...client.RequestOptions,
) (clob.BalanceAllowanceResponse, error) {
	if c == nil {
		return clob.BalanceAllowanceResponse{}, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return clob.BalanceAllowanceResponse{}, err
	}
	if err := request.AssetType.Validate(); err != nil {
		return clob.BalanceAllowanceResponse{}, client.NewUserInputError(err.Error(), err)
	}
	assetID, err := ResolveOptionalExchangeAsset(request.AssetId, request.TokenId)
	if err != nil {
		return clob.BalanceAllowanceResponse{}, err
	}
	sigType, err := client.ToSignatureType(c.Account().WalletType)
	if err != nil {
		return clob.BalanceAllowanceResponse{}, client.NewUserInputError(err.Error(), err)
	}

	paramMap := map[string]any{
		"assetType":     string(request.AssetType),
		"signatureType": int(sigType),
	}
	if assetID != nil {
		paramMap["tokenId"] = string(*assetID)
	}
	params := ToSnakeCaseSearchParams(paramMap, SnakeCase())

	return client.GetJSON(
		c.SecureClob(),
		"/balance-allowance",
		toServiceRequestOptions(ctx, reqOpts, params),
		clob.ParseBalanceAllowanceResponse,
	)
}

// UpdateBalanceAllowanceRequest specifies the asset type and optional asset/token ID for balance/allowance refresh.
type UpdateBalanceAllowanceRequest = FetchBalanceAllowanceRequest

// UpdateBalanceAllowance refreshes balance and allowance on CLOB via GET /balance-allowance/update
// and then fetches the updated BalanceAllowanceResponse (account.ts:753-774).
func UpdateBalanceAllowance(
	ctx context.Context,
	c *client.SecureClient,
	request UpdateBalanceAllowanceRequest,
) (clob.BalanceAllowanceResponse, error) {
	if c == nil {
		return clob.BalanceAllowanceResponse{}, client.NewUserInputError("client is required")
	}
	if err := request.AssetType.Validate(); err != nil {
		return clob.BalanceAllowanceResponse{}, client.NewUserInputError(err.Error(), err)
	}
	assetID, err := ResolveOptionalExchangeAsset(request.AssetId, request.TokenId)
	if err != nil {
		return clob.BalanceAllowanceResponse{}, err
	}
	sigType, err := client.ToSignatureType(c.Account().WalletType)
	if err != nil {
		return clob.BalanceAllowanceResponse{}, client.NewUserInputError(err.Error(), err)
	}

	paramMap := map[string]any{
		"assetType":     string(request.AssetType),
		"signatureType": int(sigType),
	}
	if assetID != nil {
		paramMap["tokenId"] = string(*assetID)
	}
	params := ToSnakeCaseSearchParams(paramMap, SnakeCase())

	if _, err := c.SecureClob().GetWorkflow("/balance-allowance/update", &client.ServiceClientWorkflowGetOptions{
		Context:      ctx,
		ResponseType: client.ResponseTypeEmpty,
		Params:       params,
	}); err != nil {
		return clob.BalanceAllowanceResponse{}, err
	}

	var normalizedAssetID string
	if assetID != nil {
		normalizedAssetID = string(*assetID)
	}
	return FetchBalanceAllowance(ctx, c, FetchBalanceAllowanceRequest{
		AssetId:   normalizedAssetID,
		AssetType: request.AssetType,
	})
}
