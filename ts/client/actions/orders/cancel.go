// 翻译自 packages/client/src/actions/orders/cancel.ts
package orders

import (
	"context"
	"regexp"

	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/client/actions"
)

var walletOrderHashRegex = regexp.MustCompile(`^0x[0-9a-fA-F]{64}$`)

// Error guards matching packages/client/src/actions/orders/cancel.ts.
var (
	CancelOrderErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	CancelOrdersErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	CancelWalletOrdersErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	CancelAllWalletOrdersErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	CancelAllErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
	)

	CancelMarketOrdersErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)
)

// CancelOrderRequest identifies a single open order to cancel.
type CancelOrderRequest struct {
	OrderId string
}

type cancelOrderPayload struct {
	OrderID string `json:"orderID"`
}

// CancelOrder cancels a single open order via DELETE /order (cancel.ts:85-94).
// Returns the raw CancelOrdersResponse ({Canceled, NotCanceled}) without converting not_canceled to an error.
func CancelOrder(
	ctx context.Context,
	c *client.SecureClient,
	request CancelOrderRequest,
) (clob.CancelOrdersResponse, error) {
	if c == nil {
		return clob.CancelOrdersResponse{}, client.NewUserInputError("client is required")
	}
	if request.OrderId == "" {
		return clob.CancelOrdersResponse{}, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "invalid_type",
				Message: "orderId is required",
				Path:    []any{"orderId"},
			}},
		})
	}
	return cancelRequest(ctx, c, "/order", cancelOrderPayload{OrderID: request.OrderId})
}

// CancelOrdersRequest identifies 1 to 3000 open orders to cancel.
type CancelOrdersRequest struct {
	OrderIds []string
}

// CancelOrders cancels multiple open orders via DELETE /orders (cancel.ts:133-140).
func CancelOrders(
	ctx context.Context,
	c *client.SecureClient,
	request CancelOrdersRequest,
) (clob.CancelOrdersResponse, error) {
	if c == nil {
		return clob.CancelOrdersResponse{}, client.NewUserInputError("client is required")
	}
	if len(request.OrderIds) < 1 || len(request.OrderIds) > 3000 {
		return clob.CancelOrdersResponse{}, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "orderIds must contain between 1 and 3000 items",
				Path:    []any{"orderIds"},
			}},
		})
	}
	return cancelRequest(ctx, c, "/orders", request.OrderIds)
}

func assertDepositWalletOwner(c *client.SecureClient) error {
	acc := c.Account()
	if acc.WalletType != gamma.WalletTypeDepositWallet || acc.SignerType != client.SignerTypeOwner {
		return client.NewUserInputError("Wallet-wide cancellation requires the Deposit Wallet owner.")
	}
	return nil
}

// CancelWalletOrdersRequest identifies 1 to 1000 32-byte order hashes to cancel across a Deposit Wallet.
type CancelWalletOrdersRequest struct {
	OrderIds []string
}

type cancelWalletOrdersPayload struct {
	OrderIDs []string `json:"order_ids"`
}

// CancelWalletOrders cancels selected orders across a Deposit Wallet (DELETE /cancel-wallet-orders, cancel.ts:189-198).
func CancelWalletOrders(
	ctx context.Context,
	c *client.SecureClient,
	request CancelWalletOrdersRequest,
) (clob.CancelOrdersResponse, error) {
	if c == nil {
		return clob.CancelOrdersResponse{}, client.NewUserInputError("client is required")
	}
	if err := assertDepositWalletOwner(c); err != nil {
		return clob.CancelOrdersResponse{}, err
	}
	if len(request.OrderIds) < 1 || len(request.OrderIds) > 1000 {
		return clob.CancelOrdersResponse{}, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "orderIds must contain between 1 and 1000 items",
				Path:    []any{"orderIds"},
			}},
		})
	}
	for i, id := range request.OrderIds {
		if !walletOrderHashRegex.MatchString(id) {
			return clob.CancelOrdersResponse{}, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "invalid_format",
					Message: "Expected a 32-byte order hash",
					Path:    []any{"orderIds", i},
				}},
			})
		}
	}
	return cancelRequest(ctx, c, "/cancel-wallet-orders", cancelWalletOrdersPayload{OrderIDs: request.OrderIds})
}

type cancelAllWalletOrdersPayload struct {
	All bool `json:"all"`
}

// CancelAllWalletOrders cancels all open orders across a Deposit Wallet (DELETE /cancel-wallet-orders, cancel.ts:226-231).
func CancelAllWalletOrders(
	ctx context.Context,
	c *client.SecureClient,
) (clob.CancelOrdersResponse, error) {
	if c == nil {
		return clob.CancelOrdersResponse{}, client.NewUserInputError("client is required")
	}
	if err := assertDepositWalletOwner(c); err != nil {
		return clob.CancelOrdersResponse{}, err
	}
	return cancelRequest(ctx, c, "/cancel-wallet-orders", cancelAllWalletOrdersPayload{All: true})
}

// CancelAll cancels all open orders placed with this client's credentials (DELETE /cancel-all, cancel.ts:265-269).
func CancelAll(
	ctx context.Context,
	c *client.SecureClient,
) (clob.CancelOrdersResponse, error) {
	if c == nil {
		return clob.CancelOrdersResponse{}, client.NewUserInputError("client is required")
	}
	return cancelRequest(ctx, c, "/cancel-all", nil)
}

// CancelMarketOrdersRequest filters orders to cancel by market condition ID and/or asset ID.
// AssetId and deprecated TokenId are mutually exclusive; at least one of Market or AssetId/TokenId is required.
type CancelMarketOrdersRequest struct {
	AssetId string
	TokenId string
	Market  string
}

type cancelMarketOrdersPayload struct {
	AssetID *string `json:"asset_id,omitempty"`
	Market  *string `json:"market,omitempty"`
}

// CancelMarketOrders cancels open orders matching market and/or asset filter
// (DELETE /cancel-market-orders, cancel.ts:319-329).
func CancelMarketOrders(
	ctx context.Context,
	c *client.SecureClient,
	request CancelMarketOrdersRequest,
) (clob.CancelOrdersResponse, error) {
	if c == nil {
		return clob.CancelOrdersResponse{}, client.NewUserInputError("client is required")
	}
	assetID, err := actions.ResolveOptionalExchangeAsset(request.AssetId, request.TokenId)
	if err != nil {
		return clob.CancelOrdersResponse{}, err
	}
	if request.Market == "" && assetID == nil {
		return clob.CancelOrdersResponse{}, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "At least one of market or assetId is required.",
				Path:    []any{"market"},
			}},
		})
	}

	var payload cancelMarketOrdersPayload
	if assetID != nil {
		s := string(*assetID)
		payload.AssetID = &s
	}
	if request.Market != "" {
		m := request.Market
		payload.Market = &m
	}

	return cancelRequest(ctx, c, "/cancel-market-orders", payload)
}

func cancelRequest(
	ctx context.Context,
	c *client.SecureClient,
	path string,
	payload any,
) (clob.CancelOrdersResponse, error) {
	bucket := client.RateLimitBucketCancel
	resp, err := client.DelJSON(
		c.SecureClob(),
		path,
		&client.ServiceClientDeleteOptions{
			Context:         ctx,
			JSON:            payload,
			RateLimitBucket: &bucket,
		},
		clob.ParseCancelOrdersResponse,
	)
	if err != nil {
		return clob.CancelOrdersResponse{}, MapTradingRestrictionError(err)
	}
	return resp, nil
}
