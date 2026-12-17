// 翻译自 packages/client/src/actions/neg-risk.ts
package actions

import (
	"context"
	"fmt"
	"math/big"
	"strconv"

	"github.com/Hermes8905/polymarket-go/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/client"
)

// Error guards matching packages/client/src/actions/neg-risk.ts.
var (
	PrepareConvertErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	ConvertErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.CancelledSigningError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	PrepareHorizontalSplitErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	HorizontalSplitErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.CancelledSigningError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	PrepareHorizontalMergeErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	HorizontalMergeErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.CancelledSigningError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)
)

// NegRiskWorkflow represents a signing workflow for neg-risk operations returning a TransactionHandle.
type NegRiskWorkflow = client.WorkflowFunc[client.TransactionHandle]

// ConvertWorkflow represents signing steps for a neg-risk conversion.
type ConvertWorkflow = NegRiskWorkflow

// HorizontalSplitWorkflow represents signing steps for a horizontal split.
type HorizontalSplitWorkflow = NegRiskWorkflow

// HorizontalMergeWorkflow represents signing steps for a horizontal merge.
type HorizontalMergeWorkflow = NegRiskWorkflow

// PrepareConvertRequest specifies inputs for converting NO into YES for all other conditions in a V2 neg-risk event.
type PrepareConvertRequest struct {
	ConditionID string
	Amount      *big.Int
	Metadata    *string
}

// PrepareHorizontalSplitRequest specifies inputs for splitting pUSD into YES for every condition in a V2 neg-risk event.
type PrepareHorizontalSplitRequest struct {
	ConditionID string
	Amount      *big.Int
	Metadata    *string
}

// PrepareHorizontalMergeRequest specifies inputs for merging YES across every condition into pUSD.
type PrepareHorizontalMergeRequest struct {
	ConditionID string
	Amount      *big.Int
	Metadata    *string
}

// PrepareConvert prepares a workflow that converts NO into YES for all other conditions.
func PrepareConvert(
	c *client.SecureClient,
	request PrepareConvertRequest,
) (ConvertWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	parsed, err := client.ParseUserInput(request, func(req PrepareConvertRequest) (client.NegRiskOperationInput, error) {
		return client.ParseNegRiskOperationInput(req.ConditionID, req.Amount)
	})
	if err != nil {
		return nil, err
	}

	var metadata string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		metadata = validated
	} else {
		metadata = fmt.Sprintf("Convert %s for condition %s", parsed.Amount.String(), parsed.ConditionID)
	}

	protocolEventID := parsed.ConditionID[:60]
	condIndex, err := strconv.ParseUint(parsed.ConditionID[60:64], 16, 16)
	if err != nil {
		return nil, client.NewUserInputError(err.Error(), err)
	}
	call, err := client.RouterConvertCall(
		c.Environment().Contracts.ProtocolV2Router,
		protocolEventID,
		int(condIndex),
		parsed.Amount,
	)
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			res, err := dispatch(ctx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendConvertTransaction,
				client.NewSignerTransactionRequest(c.Environment().ChainID, call),
			))
			if err != nil {
				return nil, err
			}
			return client.ExpectTransactionHandle(res.Transaction)
		}

		wf, err := PrepareGaslessTransaction(c, PrepareGaslessTransactionRequest{
			Calls:    []client.TransactionCall{call},
			Metadata: metadata,
		})
		if err != nil {
			return nil, err
		}
		return wf(ctx, dispatch)
	}, nil
}

// Convert converts NO into YES for all other conditions using the authenticated signer.
func Convert(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareConvertRequest,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	wf, err := PrepareConvert(c, request)
	if err != nil {
		return nil, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

// PrepareHorizontalSplit prepares a workflow that splits pUSD into YES for every condition, including Other.
func PrepareHorizontalSplit(
	c *client.SecureClient,
	request PrepareHorizontalSplitRequest,
) (HorizontalSplitWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	parsed, err := client.ParseUserInput(request, func(req PrepareHorizontalSplitRequest) (client.NegRiskOperationInput, error) {
		return client.ParseNegRiskOperationInput(req.ConditionID, req.Amount)
	})
	if err != nil {
		return nil, err
	}

	protocolEventID := parsed.ConditionID[:60]
	var metadata string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		metadata = validated
	} else {
		metadata = fmt.Sprintf("HorizontalSplit %s for event %s", parsed.Amount.String(), protocolEventID)
	}

	call, err := client.RouterHorizontalSplitCall(
		c.Environment().Contracts.ProtocolV2Router,
		protocolEventID,
		parsed.Amount,
	)
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			res, err := dispatch(ctx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendHorizontalSplitTransaction,
				client.NewSignerTransactionRequest(c.Environment().ChainID, call),
			))
			if err != nil {
				return nil, err
			}
			return client.ExpectTransactionHandle(res.Transaction)
		}

		wf, err := PrepareGaslessTransaction(c, PrepareGaslessTransactionRequest{
			Calls:    []client.TransactionCall{call},
			Metadata: metadata,
		})
		if err != nil {
			return nil, err
		}
		return wf(ctx, dispatch)
	}, nil
}

// HorizontalSplit splits pUSD into YES for every condition, including Other, using the authenticated signer.
func HorizontalSplit(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareHorizontalSplitRequest,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	wf, err := PrepareHorizontalSplit(c, request)
	if err != nil {
		return nil, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

// PrepareHorizontalMerge prepares a workflow that merges equal YES amounts from every condition into pUSD.
func PrepareHorizontalMerge(
	c *client.SecureClient,
	request PrepareHorizontalMergeRequest,
) (HorizontalMergeWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	parsed, err := client.ParseUserInput(request, func(req PrepareHorizontalMergeRequest) (client.NegRiskOperationInput, error) {
		return client.ParseNegRiskOperationInput(req.ConditionID, req.Amount)
	})
	if err != nil {
		return nil, err
	}

	protocolEventID := parsed.ConditionID[:60]
	var metadata string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		metadata = validated
	} else {
		metadata = fmt.Sprintf("HorizontalMerge %s for event %s", parsed.Amount.String(), protocolEventID)
	}

	call, err := client.RouterHorizontalMergeCall(
		c.Environment().Contracts.ProtocolV2Router,
		protocolEventID,
		parsed.Amount,
	)
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			res, err := dispatch(ctx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendHorizontalMergeTransaction,
				client.NewSignerTransactionRequest(c.Environment().ChainID, call),
			))
			if err != nil {
				return nil, err
			}
			return client.ExpectTransactionHandle(res.Transaction)
		}

		wf, err := PrepareGaslessTransaction(c, PrepareGaslessTransactionRequest{
			Calls:    []client.TransactionCall{call},
			Metadata: metadata,
		})
		if err != nil {
			return nil, err
		}
		return wf(ctx, dispatch)
	}, nil
}

// HorizontalMerge merges equal YES amounts from every condition into pUSD using the authenticated signer.
func HorizontalMerge(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareHorizontalMergeRequest,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	wf, err := PrepareHorizontalMerge(c, request)
	if err != nil {
		return nil, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}
