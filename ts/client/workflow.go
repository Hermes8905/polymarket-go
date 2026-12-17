// 翻译自 packages/client/src/workflow.ts
package client

import (
	"context"
	"fmt"

	"github.com/Hermes8905/polymarket-go/ts/types"
)

// WorkflowRequestKind discriminates signer actions requested by a signing workflow.
type WorkflowRequestKind string

const (
	WorkflowKindRequestAddress                       WorkflowRequestKind = "requestAddress"
	WorkflowKindSignAuthMessage                      WorkflowRequestKind = "signAuthMessage"
	WorkflowKindSendErc20ApprovalTransaction         WorkflowRequestKind = "sendErc20ApprovalTransaction"
	WorkflowKindSendErc1155ApprovalForAllTransaction WorkflowRequestKind = "sendErc1155ApprovalForAllTransaction"
	WorkflowKindSendErc20TransferTransaction         WorkflowRequestKind = "sendErc20TransferTransaction"
	WorkflowKindSendPerpsDepositTransaction          WorkflowRequestKind = "sendPerpsDepositTransaction"
	WorkflowKindSignGaslessTypedData                 WorkflowRequestKind = "signGaslessTypedData"
	WorkflowKindSignGaslessMessage                   WorkflowRequestKind = "signGaslessMessage"
	WorkflowKindSendConvertTransaction               WorkflowRequestKind = "sendConvertTransaction"
	WorkflowKindSendHorizontalSplitTransaction       WorkflowRequestKind = "sendHorizontalSplitTransaction"
	WorkflowKindSendHorizontalMergeTransaction       WorkflowRequestKind = "sendHorizontalMergeTransaction"
	WorkflowKindSendSplitPositionTransaction         WorkflowRequestKind = "sendSplitPositionTransaction"
	WorkflowKindSendMergePositionsTransaction        WorkflowRequestKind = "sendMergePositionsTransaction"
	WorkflowKindSendRedeemPositionsTransaction       WorkflowRequestKind = "sendRedeemPositionsTransaction"
	WorkflowKindSignOrder                            WorkflowRequestKind = "signOrder"
)

// WorkflowRequest is a tagged request produced by an authentication or signing workflow step.
type WorkflowRequest struct {
	Kind        WorkflowRequestKind
	TypedData   *TypedDataPayload
	Message     *types.HexString
	Transaction *SignerTransactionRequest
}

// WorkflowStepResult holds the value returned by a Signer for one WorkflowRequest.
type WorkflowStepResult struct {
	Address     types.EvmAddress
	Signature   types.EvmSignature
	Transaction TransactionHandle
}

// WorkflowDispatch executes a single WorkflowRequest and returns its result.
type WorkflowDispatch func(ctx context.Context, req WorkflowRequest) (WorkflowStepResult, error)

// WorkflowFunc models a synchronous/functional Go workflow replacing JS AsyncGenerator workflows.
// The workflow invokes dispatch for each signing/address/transaction step and returns the final result.
type WorkflowFunc[TReturn any] func(ctx context.Context, dispatch WorkflowDispatch) (TReturn, error)

// AuthenticateWithErrorGuard matches signer errors from authentication workflows.
var AuthenticateWithErrorGuard = MakeErrorGuard(
	IsErrorType[*CancelledSigningError](),
	IsErrorType[*SigningError](),
)

// CompleteWithErrorGuard matches signer errors from general signing/transaction workflows.
var CompleteWithErrorGuard = MakeErrorGuard(
	IsErrorType[*CancelledSigningError](),
	IsErrorType[*SigningError](),
)

// AuthenticateWith drives an authentication workflow using signer (supports requestAddress and signAuthMessage).
func AuthenticateWith[TReturn any](ctx context.Context, signer Signer, workflow WorkflowFunc[TReturn]) (TReturn, error) {
	var zero TReturn
	if signer == nil {
		return zero, types.NewInvariantError("signer must not be nil")
	}
	if workflow == nil {
		return zero, types.NewInvariantError("workflow must not be nil")
	}
	return workflow(ctx, func(stepCtx context.Context, req WorkflowRequest) (WorkflowStepResult, error) {
		return DispatchAuthWorkflowRequest(stepCtx, signer, req)
	})
}

// CompleteWith drives a signing/transaction workflow using signer.
func CompleteWith[TReturn any](ctx context.Context, signer Signer, workflow WorkflowFunc[TReturn]) (TReturn, error) {
	var zero TReturn
	if signer == nil {
		return zero, types.NewInvariantError("signer must not be nil")
	}
	if workflow == nil {
		return zero, types.NewInvariantError("workflow must not be nil")
	}
	return workflow(ctx, func(stepCtx context.Context, req WorkflowRequest) (WorkflowStepResult, error) {
		return DispatchCompleteWorkflowRequest(stepCtx, signer, req)
	})
}

// DispatchAuthWorkflowRequest dispatches one authentication workflow request to signer.
func DispatchAuthWorkflowRequest(ctx context.Context, signer Signer, req WorkflowRequest) (WorkflowStepResult, error) {
	if signer == nil {
		return WorkflowStepResult{}, types.NewInvariantError("signer must not be nil")
	}
	switch req.Kind {
	case WorkflowKindRequestAddress:
		addr, err := signer.GetAddress(ctx)
		if err != nil {
			return WorkflowStepResult{}, err
		}
		return WorkflowStepResult{Address: addr}, nil
	case WorkflowKindSignAuthMessage:
		if req.TypedData == nil {
			return WorkflowStepResult{}, types.NewInvariantError("signAuthMessage requires typed data payload")
		}
		sig, err := signer.SignTypedData(ctx, *req.TypedData)
		if err != nil {
			return WorkflowStepResult{}, err
		}
		return WorkflowStepResult{Signature: sig}, nil
	default:
		return WorkflowStepResult{}, types.NewInvariantError(fmt.Sprintf("unsupported authentication workflow request kind: %q", req.Kind))
	}
}

// DispatchCompleteWorkflowRequest dispatches one general workflow request to signer.
func DispatchCompleteWorkflowRequest(ctx context.Context, signer Signer, req WorkflowRequest) (WorkflowStepResult, error) {
	if signer == nil {
		return WorkflowStepResult{}, types.NewInvariantError("signer must not be nil")
	}
	switch req.Kind {
	case WorkflowKindRequestAddress:
		addr, err := signer.GetAddress(ctx)
		if err != nil {
			return WorkflowStepResult{}, err
		}
		return WorkflowStepResult{Address: addr}, nil

	case WorkflowKindSignGaslessTypedData, WorkflowKindSignOrder:
		if req.TypedData == nil {
			return WorkflowStepResult{}, types.NewInvariantError(fmt.Sprintf("%s requires typed data payload", req.Kind))
		}
		sig, err := signer.SignTypedData(ctx, *req.TypedData)
		if err != nil {
			return WorkflowStepResult{}, err
		}
		return WorkflowStepResult{Signature: sig}, nil

	case WorkflowKindSignGaslessMessage:
		if req.Message == nil {
			return WorkflowStepResult{}, types.NewInvariantError("signGaslessMessage requires message payload")
		}
		sig, err := signer.SignMessage(ctx, *req.Message)
		if err != nil {
			return WorkflowStepResult{}, err
		}
		return WorkflowStepResult{Signature: sig}, nil

	case WorkflowKindSendErc20ApprovalTransaction,
		WorkflowKindSendErc1155ApprovalForAllTransaction,
		WorkflowKindSendErc20TransferTransaction,
		WorkflowKindSendPerpsDepositTransaction,
		WorkflowKindSendMergePositionsTransaction,
		WorkflowKindSendRedeemPositionsTransaction,
		WorkflowKindSendConvertTransaction,
		WorkflowKindSendHorizontalSplitTransaction,
		WorkflowKindSendHorizontalMergeTransaction,
		WorkflowKindSendSplitPositionTransaction:
		if req.Transaction == nil {
			return WorkflowStepResult{}, types.NewInvariantError(fmt.Sprintf("%s requires transaction request", req.Kind))
		}
		handle, err := signer.SendTransaction(ctx, *req.Transaction)
		if err != nil {
			return WorkflowStepResult{}, err
		}
		return WorkflowStepResult{Transaction: handle}, nil

	default:
		return WorkflowStepResult{}, types.NewInvariantError(fmt.Sprintf("unsupported workflow request kind: %q", req.Kind))
	}
}

// RequestAddress constructs a requestAddress WorkflowRequest.
func RequestAddress() WorkflowRequest {
	return WorkflowRequest{Kind: WorkflowKindRequestAddress}
}

// SignAuthMessage constructs a signAuthMessage WorkflowRequest.
func SignAuthMessage(payload TypedDataPayload) WorkflowRequest {
	p := payload
	return WorkflowRequest{Kind: WorkflowKindSignAuthMessage, TypedData: &p}
}

// SignOrder constructs a signOrder WorkflowRequest.
func SignOrder(payload TypedDataPayload) WorkflowRequest {
	p := payload
	return WorkflowRequest{Kind: WorkflowKindSignOrder, TypedData: &p}
}

// SignGaslessTypedData constructs a signGaslessTypedData WorkflowRequest.
func SignGaslessTypedData(payload TypedDataPayload) WorkflowRequest {
	p := payload
	return WorkflowRequest{Kind: WorkflowKindSignGaslessTypedData, TypedData: &p}
}

// SignGaslessMessage constructs a signGaslessMessage WorkflowRequest.
func SignGaslessMessage(payload types.HexString) WorkflowRequest {
	p := payload
	return WorkflowRequest{Kind: WorkflowKindSignGaslessMessage, Message: &p}
}

// NewTransactionWorkflowRequest constructs a transaction WorkflowRequest with the specified kind.
func NewTransactionWorkflowRequest(kind WorkflowRequestKind, req SignerTransactionRequest) WorkflowRequest {
	r := req
	return WorkflowRequest{Kind: kind, Transaction: &r}
}

// NewSignerTransactionRequest builds a SignerTransactionRequest from a chainId and TransactionCall.
func NewSignerTransactionRequest(chainID int64, call TransactionCall) SignerTransactionRequest {
	data := call.Data
	return SignerTransactionRequest{
		ChainID: chainID,
		Data:    &data,
		To:      call.To,
		Value:   call.Value,
	}
}
