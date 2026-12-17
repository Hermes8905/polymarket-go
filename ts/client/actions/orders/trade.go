// 翻译自 packages/client/src/actions/orders/trade.ts
//
// 裁剪说明（按 FILE_MAP #64 与任务约束）：
//   - 移除 ../approvals 导入 (:20) 与自动链上授权恢复逻辑 (:198-297: postOrderWithAllowanceRecovery /
//     approveOrderAndRetry / isBalanceOrAllowanceRequestRejection / ensureOrderApproval)。
//     机器人钱包已预先完成链上授权，PlaceMarketOrder / PlaceLimitOrder 直接调用 PostOrder，不触发链上交易或中继器。
package orders

import (
	"context"

	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

// Error guards matching packages/client/src/actions/orders/trade.ts.
var (
	CreateMarketOrderErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.CancelledSigningError](),
		client.IsErrorType[*client.InsufficientLiquidityError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	PlaceMarketOrderErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.CancelledSigningError](),
		client.IsErrorType[*client.InsufficientLiquidityError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TimeoutError](),
		client.IsErrorType[*client.TransactionFailedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	CreateLimitOrderErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.CancelledSigningError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	PlaceLimitOrderErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.CancelledSigningError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TimeoutError](),
		client.IsErrorType[*client.TransactionFailedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)
)

// CreateMarketOrder prepares and signs a market order using c.Signer() (trade.ts:73-78).
func CreateMarketOrder(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareMarketOrderRequest,
) (SignedOrder, error) {
	if c == nil {
		return SignedOrder{}, client.NewUserInputError("client is required")
	}
	wf, err := PrepareMarketOrder(c, request)
	if err != nil {
		return SignedOrder{}, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

// PlaceMarketOrder creates and posts a market order directly via PostOrder
// (auto on-chain allowance recovery trimmed per FILE_MAP #64, trade.ts:117-124).
func PlaceMarketOrder(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareMarketOrderRequest,
) (clob.OrderResponse, error) {
	order, err := CreateMarketOrder(ctx, c, request)
	if err != nil {
		return clob.OrderResponse{}, err
	}
	return PostOrder(ctx, c, order)
}

// CreateLimitOrder prepares and signs a limit order using c.Signer() (trade.ts:152-157).
func CreateLimitOrder(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareLimitOrderRequest,
) (SignedOrder, error) {
	if c == nil {
		return SignedOrder{}, client.NewUserInputError("client is required")
	}
	wf, err := PrepareLimitOrder(c, request)
	if err != nil {
		return SignedOrder{}, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

// PlaceLimitOrder creates and posts a limit order directly via PostOrder
// (auto on-chain allowance recovery trimmed per FILE_MAP #64, trade.ts:189-196).
func PlaceLimitOrder(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareLimitOrderRequest,
) (clob.OrderResponse, error) {
	order, err := CreateLimitOrder(ctx, c, request)
	if err != nil {
		return clob.OrderResponse{}, err
	}
	return PostOrder(ctx, c, order)
}
