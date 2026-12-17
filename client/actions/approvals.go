// 翻译自 packages/client/src/actions/approvals.ts
package actions

import (
	"context"
	"fmt"
	"math/big"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/data"
	"github.com/Hermes8905/polymarket-go/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/client"
	"github.com/Hermes8905/polymarket-go/types"
)

// Error guards matching packages/client/src/actions/approvals.ts.
var (
	PrepareErc20ApprovalErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.UserInputError](),
	)

	ApproveErc20ErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.CancelledSigningError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	PrepareErc1155ApprovalForAllErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.UserInputError](),
	)

	ApproveErc1155ForAllErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.CancelledSigningError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	PrepareTradingApprovalsErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	FetchTradingApprovalsStateErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	SetupTradingApprovalsErrorGuard = client.MakeErrorGuard(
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

// Erc20ApprovalWorkflow represents an ERC-20 approval workflow returning a TransactionHandle.
type Erc20ApprovalWorkflow = client.WorkflowFunc[client.TransactionHandle]

// PrepareErc20ApprovalRequest specifies inputs for ERC-20 approval.
// Set MaxAmount = true to approve MaxUint256 (equivalent to TS amount: 'max'); otherwise set Amount.
type PrepareErc20ApprovalRequest struct {
	Amount         *big.Int
	MaxAmount      bool
	Metadata       *string
	SpenderAddress string
	TokenAddress   string
}

// PrepareErc20Approval prepares an ERC-20 approve(spender, amount) workflow.
func PrepareErc20Approval(
	c *client.SecureClient,
	request PrepareErc20ApprovalRequest,
) (Erc20ApprovalWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	spender, err := bindings.ParseEvmAddress(request.SpenderAddress)
	if err != nil {
		return nil, client.NewUserInputError(err.Error(), err)
	}
	token, err := bindings.ParseEvmAddress(request.TokenAddress)
	if err != nil {
		return nil, client.NewUserInputError(err.Error(), err)
	}
	var amount *big.Int
	var amountLabel string
	if request.MaxAmount {
		amount = client.MaxUint256()
		amountLabel = "max"
	} else {
		if request.Amount == nil {
			return nil, client.NewUserInputError("Approval amount is required")
		}
		amount = new(big.Int).Set(request.Amount)
		amountLabel = amount.String()
	}

	var metadata string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		metadata = validated
	} else {
		metadata = fmt.Sprintf("Approve %s of %s to %s", amountLabel, token, spender)
	}

	call, err := client.Erc20ApprovalCall(token, spender, amount)
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			res, err := dispatch(ctx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendErc20ApprovalTransaction,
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

// ApproveErc20 approves ERC-20 token spending for the authenticated account.
func ApproveErc20(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareErc20ApprovalRequest,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	wf, err := PrepareErc20Approval(c, request)
	if err != nil {
		return nil, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

// Erc1155ApprovalForAllWorkflow represents an ERC-1155 approval-for-all workflow returning a TransactionHandle.
type Erc1155ApprovalForAllWorkflow = client.WorkflowFunc[client.TransactionHandle]

// PrepareErc1155ApprovalForAllRequest specifies inputs for ERC-1155 setApprovalForAll.
// Approved defaults to true when nil.
type PrepareErc1155ApprovalForAllRequest struct {
	Approved        *bool
	Metadata        *string
	OperatorAddress string
	TokenAddress    string
}

// PrepareErc1155ApprovalForAll prepares an ERC-1155 setApprovalForAll(operator, approved) workflow.
func PrepareErc1155ApprovalForAll(
	c *client.SecureClient,
	request PrepareErc1155ApprovalForAllRequest,
) (Erc1155ApprovalForAllWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	operator, err := bindings.ParseEvmAddress(request.OperatorAddress)
	if err != nil {
		return nil, client.NewUserInputError(err.Error(), err)
	}
	token, err := bindings.ParseEvmAddress(request.TokenAddress)
	if err != nil {
		return nil, client.NewUserInputError(err.Error(), err)
	}
	approved := true
	if request.Approved != nil {
		approved = *request.Approved
	}

	var metadata string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		metadata = validated
	} else {
		verb := "Revoke"
		if approved {
			verb = "Approve"
		}
		metadata = fmt.Sprintf("%s %s on %s", verb, operator, token)
	}

	call, err := client.Erc1155ApprovalForAllCall(token, operator, approved)
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			res, err := dispatch(ctx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendErc1155ApprovalForAllTransaction,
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

// ApproveErc1155ForAll approves or revokes ERC-1155 operator access for the authenticated account.
func ApproveErc1155ForAll(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareErc1155ApprovalForAllRequest,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	wf, err := PrepareErc1155ApprovalForAll(c, request)
	if err != nil {
		return nil, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

// Erc20TradingApproval describes an ERC-20 allowance required for trading.
type Erc20TradingApproval struct {
	Amount         *big.Int
	SpenderAddress types.EvmAddress
	TokenAddress   types.EvmAddress
}

// Erc1155TradingApproval describes an ERC-1155 operator approval required for trading.
type Erc1155TradingApproval struct {
	OperatorAddress types.EvmAddress
	TokenAddress    types.EvmAddress
}

// TradingApprovalRequirements groups required ERC-20 and ERC-1155 approvals.
type TradingApprovalRequirements struct {
	Erc20   []Erc20TradingApproval
	Erc1155 []Erc1155TradingApproval
}

// FetchTradingApprovalsStateRequest specifies the wallet address to inspect via GET /v2/approvals.
type FetchTradingApprovalsStateRequest struct {
	User string
}

// TradingApprovalsState summarizes whether a wallet satisfies every required trading approval.
type TradingApprovalsState struct {
	IsFullyApproved bool
	Missing         TradingApprovalRequirements
}

// FetchTradingApprovalsState reads indexed trading approval state via Data API GET /v2/approvals.
func FetchTradingApprovalsState(
	ctx context.Context,
	c client.Client,
	request FetchTradingApprovalsStateRequest,
	options ...client.RequestOptions,
) (TradingApprovalsState, error) {
	if c == nil {
		return TradingApprovalsState{}, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return TradingApprovalsState{}, err
	}
	user, err := bindings.ParseEvmAddress(request.User)
	if err != nil {
		return TradingApprovalsState{}, client.NewUserInputError(err.Error(), err)
	}

	snapshot, err := client.GetJSON(
		c.Data(),
		"/v2/approvals",
		toServiceRequestOptions(ctx, reqOpts, ToDataSearchParams(map[string]any{"user": string(user)})),
		data.ParseFetchApprovalsResponse,
	)
	if err != nil {
		return TradingApprovalsState{}, err
	}

	missing, err := ResolveIndexedTradingApprovals(
		snapshot,
		user,
		c.Environment().ChainID,
		getRequiredTradingApprovals(c),
	)
	if err != nil {
		return TradingApprovalsState{}, err
	}

	return TradingApprovalsState{
		IsFullyApproved: len(missing.Erc20) == 0 && len(missing.Erc1155) == 0,
		Missing:         missing,
	}, nil
}

// TradingApprovalsWorkflow represents a trading-setup approval workflow.
type TradingApprovalsWorkflow = client.WorkflowFunc[struct{}]

// PrepareTradingApprovals checks on-chain allowances via RPC eth_call batch and prepares
// only the missing ERC-20 / ERC-1155 approval transactions.
func PrepareTradingApprovals(
	ctx context.Context,
	c *client.SecureClient,
) (TradingApprovalsWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	missing, err := resolveMissingTradingApprovals(ctx, c, c.Account().Wallet)
	if err != nil {
		return nil, err
	}

	erc20Calls := make([]client.TransactionCall, len(missing.Erc20))
	for i, approval := range missing.Erc20 {
		call, err := client.Erc20ApprovalCall(approval.TokenAddress, approval.SpenderAddress, approval.Amount)
		if err != nil {
			return nil, err
		}
		erc20Calls[i] = call
	}

	erc1155Calls := make([]client.TransactionCall, len(missing.Erc1155))
	for i, approval := range missing.Erc1155 {
		call, err := client.Erc1155ApprovalForAllCall(approval.TokenAddress, approval.OperatorAddress, true)
		if err != nil {
			return nil, err
		}
		erc1155Calls[i] = call
	}

	return func(stepCtx context.Context, dispatch client.WorkflowDispatch) (struct{}, error) {
		if len(erc20Calls) == 0 && len(erc1155Calls) == 0 {
			return struct{}{}, nil
		}

		if c.Account().WalletType == gamma.WalletTypeEOA {
			for _, call := range erc20Calls {
				res, err := dispatch(stepCtx, client.NewTransactionWorkflowRequest(
					client.WorkflowKindSendErc20ApprovalTransaction,
					client.NewSignerTransactionRequest(c.Environment().ChainID, call),
				))
				if err != nil {
					return struct{}{}, err
				}
				handle, err := client.ExpectTransactionHandle(res.Transaction)
				if err != nil {
					return struct{}{}, err
				}
				if _, err := handle.Wait(stepCtx); err != nil {
					return struct{}{}, err
				}
			}

			for _, call := range erc1155Calls {
				res, err := dispatch(stepCtx, client.NewTransactionWorkflowRequest(
					client.WorkflowKindSendErc1155ApprovalForAllTransaction,
					client.NewSignerTransactionRequest(c.Environment().ChainID, call),
				))
				if err != nil {
					return struct{}{}, err
				}
				handle, err := client.ExpectTransactionHandle(res.Transaction)
				if err != nil {
					return struct{}{}, err
				}
				if _, err := handle.Wait(stepCtx); err != nil {
					return struct{}{}, err
				}
			}

			return struct{}{}, nil
		}

		allCalls := make([]client.TransactionCall, 0, len(erc20Calls)+len(erc1155Calls))
		allCalls = append(allCalls, erc20Calls...)
		allCalls = append(allCalls, erc1155Calls...)

		wf, err := PrepareGaslessTransaction(c, PrepareGaslessTransactionRequest{
			Calls:    allCalls,
			Metadata: "Trading setup approvals",
		})
		if err != nil {
			return struct{}{}, err
		}
		handle, err := wf(stepCtx, dispatch)
		if err != nil {
			return struct{}{}, err
		}
		if _, err := handle.Wait(stepCtx); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, nil
	}, nil
}

// SetupTradingApprovals checks on-chain approval state, submits any missing approvals, and waits for confirmation.
func SetupTradingApprovals(ctx context.Context, c *client.SecureClient) error {
	if c == nil {
		return client.NewUserInputError("client is required")
	}
	wf, err := PrepareTradingApprovals(ctx, c)
	if err != nil {
		return err
	}
	_, err = client.CompleteWith(ctx, c.Signer(), wf)
	return err
}

func resolveMissingTradingApprovals(
	ctx context.Context,
	c client.Client,
	wallet types.EvmAddress,
) (TradingApprovalRequirements, error) {
	required := getRequiredTradingApprovals(c)
	checkCalls := make([]client.EthCallRequest, 0, len(required.Erc20)+len(required.Erc1155))
	for _, approval := range required.Erc20 {
		call, err := client.Erc20AllowanceCall(approval.TokenAddress, wallet, approval.SpenderAddress)
		if err != nil {
			return TradingApprovalRequirements{}, err
		}
		checkCalls = append(checkCalls, client.EthCallRequest{To: call.To, Data: call.Data})
	}
	for _, approval := range required.Erc1155 {
		call, err := client.Erc1155IsApprovedForAllCall(approval.TokenAddress, wallet, approval.OperatorAddress)
		if err != nil {
			return TradingApprovalRequirements{}, err
		}
		checkCalls = append(checkCalls, client.EthCallRequest{To: call.To, Data: call.Data})
	}

	results, err := c.Rpc().EthCallBatch(ctx, checkCalls)
	if err != nil {
		return TradingApprovalRequirements{}, err
	}
	erc20Results := results[:len(required.Erc20)]
	erc1155Results := results[len(required.Erc20):]

	missingErc20 := make([]Erc20TradingApproval, 0)
	for i, approval := range required.Erc20 {
		allowance, err := client.DecodeErc20AllowanceResult(erc20Results[i])
		if err != nil {
			return TradingApprovalRequirements{}, client.NewUnexpectedResponseError(
				"Expected JSON-RPC approval checks to return ABI-encoded values",
				err,
			)
		}
		if allowance.Cmp(approval.Amount) < 0 {
			missingErc20 = append(missingErc20, approval)
		}
	}

	missingErc1155 := make([]Erc1155TradingApproval, 0)
	for i, approval := range required.Erc1155 {
		approved, err := client.DecodeErc1155IsApprovedForAllResult(erc1155Results[i])
		if err != nil {
			return TradingApprovalRequirements{}, client.NewUnexpectedResponseError(
				"Expected JSON-RPC approval checks to return ABI-encoded values",
				err,
			)
		}
		if !approved {
			missingErc1155 = append(missingErc1155, approval)
		}
	}

	return TradingApprovalRequirements{
		Erc20:   missingErc20,
		Erc1155: missingErc1155,
	}, nil
}

func getRequiredTradingApprovals(c client.Client) TradingApprovalRequirements {
	contracts := c.Environment().Contracts
	maxAmount := client.MaxUint256()

	return TradingApprovalRequirements{
		Erc20: []Erc20TradingApproval{
			{Amount: new(big.Int).Set(maxAmount), SpenderAddress: contracts.StandardExchange, TokenAddress: contracts.CollateralToken},
			{Amount: new(big.Int).Set(maxAmount), SpenderAddress: contracts.NegRiskExchange, TokenAddress: contracts.CollateralToken},
			{Amount: new(big.Int).Set(maxAmount), SpenderAddress: contracts.CollateralAdapter, TokenAddress: contracts.CollateralToken},
			{Amount: new(big.Int).Set(maxAmount), SpenderAddress: contracts.NegRiskCollateralAdapter, TokenAddress: contracts.CollateralToken},
			{Amount: new(big.Int).Set(maxAmount), SpenderAddress: contracts.ProtocolV2Router, TokenAddress: contracts.CollateralToken},
			{Amount: new(big.Int).Set(maxAmount), SpenderAddress: contracts.ExchangeV3, TokenAddress: contracts.CollateralToken},
			{Amount: new(big.Int).Set(maxAmount), SpenderAddress: contracts.PerpsDepositContract, TokenAddress: contracts.CollateralToken},
		},
		Erc1155: []Erc1155TradingApproval{
			{OperatorAddress: contracts.StandardExchange, TokenAddress: contracts.ConditionalTokens},
			{OperatorAddress: contracts.NegRiskExchange, TokenAddress: contracts.ConditionalTokens},
			{OperatorAddress: contracts.CollateralAdapter, TokenAddress: contracts.ConditionalTokens},
			{OperatorAddress: contracts.NegRiskCollateralAdapter, TokenAddress: contracts.ConditionalTokens},
			{OperatorAddress: contracts.AutoRedeemOperator, TokenAddress: contracts.ConditionalTokens},
			{OperatorAddress: contracts.BinaryModule, TokenAddress: contracts.ConditionalTokens},
			{OperatorAddress: contracts.NegRiskModule, TokenAddress: contracts.ConditionalTokens},
			{OperatorAddress: contracts.ProtocolV2Router, TokenAddress: contracts.PositionManager},
			{OperatorAddress: contracts.ExchangeV3, TokenAddress: contracts.PositionManager},
			{OperatorAddress: contracts.AutoRedeemOperator, TokenAddress: contracts.PositionManager},
		},
	}
}
