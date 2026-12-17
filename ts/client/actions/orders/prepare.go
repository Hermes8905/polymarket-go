// 翻译自 packages/client/src/actions/orders/prepare.ts
package orders

import (
	"context"

	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

// Error guards matching packages/client/src/actions/orders/prepare.ts.
var (
	PrepareMarketOrderErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.InsufficientLiquidityError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	PrepareLimitOrderErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	PrepareMarketOrderPostingErrorGuard = PrepareMarketOrderErrorGuard
	PrepareLimitOrderPostingErrorGuard  = PrepareLimitOrderErrorGuard
)

// PrepareMarketOrder validates request and returns an OrderWorkflow that builds, signs, and wraps
// a market order (prepare.ts:71-94).
func PrepareMarketOrder(
	c *client.SecureClient,
	request PrepareMarketOrderRequest,
) (OrderWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	params, err := ParsePrepareMarketOrderParams(request)
	if err != nil {
		return nil, err
	}
	unsignedOpts := UnsignedOrderOptions{
		Salt:      request.Salt,
		Timestamp: request.Timestamp,
	}

	return func(ctx context.Context, dispatch client.WorkflowDispatch) (SignedOrder, error) {
		draft, err := PrepareMarketOrderDraft(ctx, c, params)
		if err != nil {
			return SignedOrder{}, err
		}
		unsignedOrder, err := CreateUnsignedOrder(draft, c.Account(), unsignedOpts)
		if err != nil {
			return SignedOrder{}, err
		}
		typedData, err := CreateOrderTypedDataPayload(unsignedOrder)
		if err != nil {
			return SignedOrder{}, err
		}
		sigRes, err := dispatch(ctx, SignOrder(typedData))
		if err != nil {
			return SignedOrder{}, err
		}
		evmSig, err := types.ExpectEvmSignature(string(sigRes.Signature))
		if err != nil {
			return SignedOrder{}, err
		}
		orderSig, err := CreateOrderSignature(unsignedOrder, evmSig)
		if err != nil {
			return SignedOrder{}, err
		}
		wrappedSig, err := client.WrapDepositWalletSignature(c.Account(), orderSig)
		if err != nil {
			return SignedOrder{}, err
		}
		return CreateSignedOrder(unsignedOrder, wrappedSig), nil
	}, nil
}

// PrepareLimitOrder validates request and returns an OrderWorkflow that builds, signs, and wraps
// a limit order (prepare.ts:132-157).
func PrepareLimitOrder(
	c *client.SecureClient,
	request PrepareLimitOrderRequest,
) (OrderWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	params, err := ParsePrepareLimitOrderParams(request)
	if err != nil {
		return nil, err
	}
	unsignedOpts := UnsignedOrderOptions{
		Salt:      request.Salt,
		Timestamp: request.Timestamp,
	}

	return func(ctx context.Context, dispatch client.WorkflowDispatch) (SignedOrder, error) {
		draft, err := PrepareLimitOrderDraft(ctx, c, params)
		if err != nil {
			return SignedOrder{}, err
		}
		unsignedOrder, err := CreateUnsignedOrder(draft, c.Account(), unsignedOpts)
		if err != nil {
			return SignedOrder{}, err
		}
		typedData, err := CreateOrderTypedDataPayload(unsignedOrder)
		if err != nil {
			return SignedOrder{}, err
		}
		sigRes, err := dispatch(ctx, SignOrder(typedData))
		if err != nil {
			return SignedOrder{}, err
		}
		evmSig, err := types.ExpectEvmSignature(string(sigRes.Signature))
		if err != nil {
			return SignedOrder{}, err
		}
		orderSig, err := CreateOrderSignature(unsignedOrder, evmSig)
		if err != nil {
			return SignedOrder{}, err
		}
		wrappedSig, err := client.WrapDepositWalletSignature(c.Account(), orderSig)
		if err != nil {
			return SignedOrder{}, err
		}
		signed := CreateSignedOrder(unsignedOrder, wrappedSig)
		if params.PostOnly {
			postOnly := true
			signed.PostOnly = &postOnly
		}
		return signed, nil
	}, nil
}

// PrepareMarketOrderPosting prepares and posts a market order in a single workflow (prepare.ts:181-189).
func PrepareMarketOrderPosting(
	c *client.SecureClient,
	request PrepareMarketOrderRequest,
) (OrderPostingWorkflow, error) {
	wf, err := PrepareMarketOrder(c, request)
	if err != nil {
		return nil, err
	}
	return createOrderPostingWorkflow(c, wf), nil
}

// PrepareLimitOrderPosting prepares and posts a limit order in a single workflow (prepare.ts:214-219).
func PrepareLimitOrderPosting(
	c *client.SecureClient,
	request PrepareLimitOrderRequest,
) (OrderPostingWorkflow, error) {
	wf, err := PrepareLimitOrder(c, request)
	if err != nil {
		return nil, err
	}
	return createOrderPostingWorkflow(c, wf), nil
}

func createOrderPostingWorkflow(c *client.SecureClient, wf OrderWorkflow) OrderPostingWorkflow {
	return func(ctx context.Context, dispatch client.WorkflowDispatch) (clob.OrderResponse, error) {
		order, err := wf(ctx, dispatch)
		if err != nil {
			return clob.OrderResponse{}, err
		}
		return PostOrder(ctx, c, order)
	}
}
