// 翻译自 packages/client/src/actions/positions.ts
package actions

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"strconv"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/bindings/protocol"
	"github.com/Hermes8905/polymarket-go/client"
	"github.com/Hermes8905/polymarket-go/types"
)

const balanceBatchSize = 200

var directionalPositionIDPattern = regexp.MustCompile(`^(?:0|[1-9][0-9]{0,77})$`)

// Error guards matching packages/client/src/actions/positions.ts.
var (
	PrepareSplitPositionErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	SplitPositionErrorGuard = client.MakeErrorGuard(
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

	PrepareMergePositionsErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	MergePositionsErrorGuard = client.MakeErrorGuard(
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

	PrepareRedeemPositionsErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	RedeemPositionsErrorGuard = client.MakeErrorGuard(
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

// Workflow aliases matching packages/client/src/actions/positions.ts.
type SplitPositionWorkflow = client.WorkflowFunc[client.TransactionHandle]
type MergePositionsWorkflow = client.WorkflowFunc[client.TransactionHandle]
type RedeemPositionsWorkflow = client.WorkflowFunc[client.TransactionHandle]

// PrepareSplitMarketPositionRequest specifies inputs for splitting collateral into market positions.
type PrepareSplitMarketPositionRequest struct {
	Amount      *big.Int
	ConditionID string
	Metadata    *string
}

// PrepareSplitComboPositionRequest specifies inputs for splitting collateral into combo positions.
type PrepareSplitComboPositionRequest struct {
	Amount   *big.Int
	Legs     []bindings.PositionId
	Metadata *string
}

// PrepareSplitDirectionalPositionRequest specifies inputs for splitting into a directional threshold pair.
type PrepareSplitDirectionalPositionRequest struct {
	AbovePositionID string
	BelowPositionID string
	Amount          *big.Int
	Metadata        *string
}

// PrepareSplitPositionRequest dispatches between market, combo, or directional threshold pair split.
type PrepareSplitPositionRequest struct {
	ConditionID     string
	Legs            []bindings.PositionId
	AbovePositionID string
	BelowPositionID string
	Amount          *big.Int
	Metadata        *string
}

// PrepareMergeMarketPositionRequest specifies inputs for merging complementary market positions back into collateral.
// Set MaxAmount = true to merge the maximum mergeable balance (equivalent to TS amount: 'max'),
// or set Amount to an explicit positive integer.
type PrepareMergeMarketPositionRequest struct {
	Amount      *big.Int
	MaxAmount   bool
	ConditionID string
	Metadata    *string
}

// PrepareMergeComboPositionRequest specifies inputs for merging complementary combo positions back into collateral.
type PrepareMergeComboPositionRequest struct {
	Amount    *big.Int
	MaxAmount bool
	Legs      []bindings.PositionId
	Metadata  *string
}

// PrepareMergeDirectionalPositionRequest specifies inputs for merging a directional threshold pair.
// When Amount is nil (or MaxAmount is true), merges the maximum available pairs.
type PrepareMergeDirectionalPositionRequest struct {
	AbovePositionID string
	BelowPositionID string
	Amount          *big.Int
	MaxAmount       bool
	Metadata        *string
}

// PrepareMergePositionsRequest dispatches between market, combo, or directional threshold pair merge.
type PrepareMergePositionsRequest struct {
	ConditionID     string
	Legs            []bindings.PositionId
	AbovePositionID string
	BelowPositionID string
	Amount          *big.Int
	MaxAmount       bool
	Metadata        *string
}

// PrepareRedeemMarketPositionsRequest specifies inputs for redeeming resolved market positions by conditionId or marketId.
type PrepareRedeemMarketPositionsRequest struct {
	ConditionID string
	MarketID    string
	Metadata    *string
}

// PrepareRedeemPositionRequest specifies inputs for redeeming a single resolved Protocol V2 position by positionId.
type PrepareRedeemPositionRequest struct {
	PositionID string
	Metadata   *string
}

// PrepareRedeemPositionsRequest dispatches between market redemption (by conditionId or marketId) and V2 position redemption (by positionId).
type PrepareRedeemPositionsRequest struct {
	ConditionID string
	MarketID    string
	PositionID  string
	Metadata    *string
}

// PrepareSplitMarketPosition starts a split workflow for a CTF or Protocol V2 market condition.
func PrepareSplitMarketPosition(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareSplitMarketPositionRequest,
) (SplitPositionWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	condID, err := parsePositionConditionID(request.ConditionID)
	if err != nil {
		return nil, err
	}
	if request.Amount == nil || request.Amount.Sign() < 0 {
		return nil, client.NewUserInputError("Split amount must be non-negative")
	}
	amount := new(big.Int).Set(request.Amount)

	var customMeta *string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		customMeta = &validated
	}

	mctx, err := resolveMarketPositionContext(ctx, c, resolveMarketPositionContextRequest{
		conditionID: condID,
	})
	if err != nil {
		return nil, err
	}

	var call client.TransactionCall
	if mctx.protocol == PositionProtocolCTF {
		call, err = client.CtfSplitPositionCall(
			mctx.adapterAddress,
			c.Environment().Contracts.CollateralToken,
			mctx.conditionID,
			amount,
		)
	} else {
		call, err = client.RouterSplitCall(
			c.Environment().Contracts.ProtocolV2Router,
			mctx.conditionID,
			amount,
		)
	}
	if err != nil {
		return nil, err
	}

	metadata := fmt.Sprintf("Split %s positions for %s", amount.String(), describePositionContext(mctx))
	if customMeta != nil {
		metadata = *customMeta
	}

	return func(stepCtx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			res, err := dispatch(stepCtx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendSplitPositionTransaction,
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
		return wf(stepCtx, dispatch)
	}, nil
}

// PrepareSplitComboPosition starts a split workflow for a Protocol V2 combo position from leg position IDs.
func PrepareSplitComboPosition(
	c *client.SecureClient,
	request PrepareSplitComboPositionRequest,
) (SplitPositionWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	if request.Amount == nil || request.Amount.Sign() <= 0 {
		return nil, client.NewUserInputError("Split amount must be positive")
	}
	amount := new(big.Int).Set(request.Amount)
	if len(request.Legs) == 0 || len(request.Legs) > 50 {
		return nil, client.NewUserInputError("Combo legs must include 1 to 50 position IDs")
	}

	var customMeta *string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		customMeta = &validated
	}

	legs, err := client.CanonicalizeComboLegs(request.Legs)
	if err != nil {
		return nil, err
	}
	prepareConditionCall, err := client.CombinatorialPrepareConditionCall(
		c.Environment().Contracts.CombinatorialModule,
		legs,
	)
	if err != nil {
		return nil, err
	}
	combo, err := client.DeriveComboPositionContext(legs)
	if err != nil {
		return nil, err
	}
	splitCall, err := client.RouterSplitCall(
		c.Environment().Contracts.ProtocolV2Router,
		combo.ConditionID,
		amount,
	)
	if err != nil {
		return nil, err
	}

	metadata := fmt.Sprintf("Split %s combo positions for condition %s", amount.String(), combo.ConditionID)
	if customMeta != nil {
		metadata = *customMeta
	}

	return func(stepCtx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			prepRes, err := dispatch(stepCtx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendSplitPositionTransaction,
				client.NewSignerTransactionRequest(c.Environment().ChainID, prepareConditionCall),
			))
			if err != nil {
				return nil, err
			}
			prepHandle, err := client.ExpectTransactionHandle(prepRes.Transaction)
			if err != nil {
				return nil, err
			}
			if _, err := prepHandle.Wait(stepCtx); err != nil {
				return nil, err
			}

			splitRes, err := dispatch(stepCtx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendSplitPositionTransaction,
				client.NewSignerTransactionRequest(c.Environment().ChainID, splitCall),
			))
			if err != nil {
				return nil, err
			}
			return client.ExpectTransactionHandle(splitRes.Transaction)
		}

		wf, err := PrepareGaslessTransaction(c, PrepareGaslessTransactionRequest{
			Calls:    []client.TransactionCall{prepareConditionCall, splitCall},
			Metadata: metadata,
		})
		if err != nil {
			return nil, err
		}
		return wf(stepCtx, dispatch)
	}, nil
}

func prepareSplitDirectionalPosition(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareSplitDirectionalPositionRequest,
) (SplitPositionWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	pair, err := parseDirectionalThresholdPair(request.AbovePositionID, request.BelowPositionID)
	if err != nil {
		return nil, err
	}
	reqAmount, err := validateDirectionalPairAmount(request.Amount)
	if err != nil {
		return nil, err
	}
	var customMeta *string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		customMeta = &validated
	}

	if err := AssertSplitSigner(c); err != nil {
		return nil, err
	}

	bucketIDs := make([]bindings.PositionId, 0, int(pair.highLine-pair.lowLine))
	for idx := pair.lowLine; idx < pair.highLine; idx++ {
		pid, err := client.DeriveBucketYesPositionID(pair.eventID, idx)
		if err != nil {
			return nil, err
		}
		bucketIDs = append(bucketIDs, pid)
	}

	balCall, err := client.Erc20BalanceOfCall(
		c.Environment().Contracts.CollateralToken,
		c.Account().Wallet,
	)
	if err != nil {
		return nil, err
	}
	collateralHex, err := c.Rpc().EthCall(ctx, client.EthCallRequest{To: balCall.To, Data: balCall.Data})
	if err != nil {
		return nil, err
	}
	collateral, err := client.DecodeErc20BalanceOfResult(collateralHex)
	if err != nil {
		return nil, client.NewUnexpectedResponseError("Expected ABI-encoded ERC-20 balance", err)
	}

	bucketBalances, err := readPositionBalances(ctx, c, bucketIDs)
	if err != nil {
		return nil, err
	}

	assets := make([]assetBalance, 0, 1+len(bucketBalances))
	assets = append(assets, assetBalance{asset: "pUSD", balance: collateral})
	for offset, bal := range bucketBalances {
		assets = append(assets, assetBalance{
			asset:   fmt.Sprintf("bucket %d YES", int(pair.lowLine)+offset),
			balance: bal,
		})
	}

	amount, err := resolveDirectionalAmount(assets, reqAmount, false)
	if err != nil {
		return nil, err
	}

	call, err := client.RouterSplitDirectionalCall(
		c.Environment().Contracts.ProtocolV2Router,
		pair.eventID,
		pair.lowLine,
		pair.highLine,
		amount,
	)
	if err != nil {
		return nil, err
	}

	metadata := fmt.Sprintf(
		"Split %s directional pairs between lines %d and %d of event %s",
		amount.String(),
		pair.lowLine,
		pair.highLine,
		pair.eventID,
	)
	if customMeta != nil {
		metadata = *customMeta
	}

	return func(stepCtx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			res, err := dispatch(stepCtx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendSplitPositionTransaction,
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
		return wf(stepCtx, dispatch)
	}, nil
}

// PrepareSplitPosition starts a position split workflow for a market, combo, or directional pair.
func PrepareSplitPosition(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareSplitPositionRequest,
) (SplitPositionWorkflow, error) {
	if request.AbovePositionID != "" || request.BelowPositionID != "" {
		if request.ConditionID != "" || len(request.Legs) > 0 {
			return nil, client.NewUserInputError("Directional pair split cannot be combined with conditionId or legs")
		}
		return prepareSplitDirectionalPosition(ctx, c, PrepareSplitDirectionalPositionRequest{
			AbovePositionID: request.AbovePositionID,
			BelowPositionID: request.BelowPositionID,
			Amount:          request.Amount,
			Metadata:        request.Metadata,
		})
	}
	if request.ConditionID != "" && len(request.Legs) > 0 {
		return nil, client.NewUserInputError("conditionId and legs are mutually exclusive")
	}
	if len(request.Legs) > 0 {
		return PrepareSplitComboPosition(c, PrepareSplitComboPositionRequest{
			Amount:   request.Amount,
			Legs:     request.Legs,
			Metadata: request.Metadata,
		})
	}
	return PrepareSplitMarketPosition(ctx, c, PrepareSplitMarketPositionRequest{
		Amount:      request.Amount,
		ConditionID: request.ConditionID,
		Metadata:    request.Metadata,
	})
}

// SplitMarketPosition splits collateral into market positions using the authenticated signer.
func SplitMarketPosition(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareSplitMarketPositionRequest,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	wf, err := PrepareSplitMarketPosition(ctx, c, request)
	if err != nil {
		return nil, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

// SplitComboPosition splits collateral into combo positions using the authenticated signer.
func SplitComboPosition(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareSplitComboPositionRequest,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	wf, err := PrepareSplitComboPosition(c, request)
	if err != nil {
		return nil, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

// SplitPosition splits collateral into positions using the authenticated signer.
func SplitPosition(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareSplitPositionRequest,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	wf, err := PrepareSplitPosition(ctx, c, request)
	if err != nil {
		return nil, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

// PrepareMergeMarketPosition starts a workflow to merge complementary market positions back into collateral.
func PrepareMergeMarketPosition(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareMergeMarketPositionRequest,
) (MergePositionsWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	condID, err := parsePositionConditionID(request.ConditionID)
	if err != nil {
		return nil, err
	}
	requestedAmount, useMax, err := parseMergeRequestedAmount(request.Amount, request.MaxAmount)
	if err != nil {
		return nil, err
	}
	var customMeta *string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		customMeta = &validated
	}

	mctx, err := resolveMarketPositionContext(ctx, c, resolveMarketPositionContextRequest{
		conditionID: condID,
	})
	if err != nil {
		return nil, err
	}

	balCall, err := client.Erc1155BalanceOfBatchCall(
		mctx.positionErc1155Address,
		c.Account().Wallet,
		mctx.outcomeIDs(),
	)
	if err != nil {
		return nil, err
	}
	balHex, err := c.Rpc().EthCall(ctx, client.EthCallRequest{To: balCall.To, Data: balCall.Data})
	if err != nil {
		return nil, err
	}
	balances, err := client.DecodeErc1155BalanceOfBatchResult(balHex)
	if err != nil {
		return nil, client.NewUnexpectedResponseError("Expected ABI-encoded ERC-1155 batch balances", err)
	}

	amount, err := resolveMergeAmount(string(mctx.conditionID), balances, requestedAmount, useMax)
	if err != nil {
		return nil, err
	}

	var call client.TransactionCall
	if mctx.protocol == PositionProtocolCTF {
		call, err = client.CtfMergePositionsCall(
			mctx.adapterAddress,
			c.Environment().Contracts.CollateralToken,
			mctx.conditionID,
			amount,
		)
	} else {
		call, err = client.RouterMergeCall(
			c.Environment().Contracts.ProtocolV2Router,
			mctx.conditionID,
			amount,
		)
	}
	if err != nil {
		return nil, err
	}

	metadata := fmt.Sprintf("Merge %s positions for %s", amount.String(), describePositionContext(mctx))
	if customMeta != nil {
		metadata = *customMeta
	}

	return func(stepCtx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			res, err := dispatch(stepCtx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendMergePositionsTransaction,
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
		return wf(stepCtx, dispatch)
	}, nil
}

// PrepareMergeComboPosition starts a workflow to merge complementary combo positions back into collateral.
func PrepareMergeComboPosition(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareMergeComboPositionRequest,
) (MergePositionsWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	requestedAmount, useMax, err := parseMergeRequestedAmount(request.Amount, request.MaxAmount)
	if err != nil {
		return nil, err
	}
	if len(request.Legs) == 0 || len(request.Legs) > 50 {
		return nil, client.NewUserInputError("Combo legs must include 1 to 50 position IDs")
	}
	var customMeta *string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		customMeta = &validated
	}

	legs, err := client.CanonicalizeComboLegs(request.Legs)
	if err != nil {
		return nil, err
	}
	prepareConditionCall, err := client.CombinatorialPrepareConditionCall(
		c.Environment().Contracts.CombinatorialModule,
		legs,
	)
	if err != nil {
		return nil, err
	}
	combo, err := client.DeriveComboPositionContext(legs)
	if err != nil {
		return nil, err
	}

	balCall, err := client.Erc1155BalanceOfBatchCall(
		c.Environment().Contracts.PositionManager,
		c.Account().Wallet,
		combo.PositionIDs[:],
	)
	if err != nil {
		return nil, err
	}
	balHex, err := c.Rpc().EthCall(ctx, client.EthCallRequest{To: balCall.To, Data: balCall.Data})
	if err != nil {
		return nil, err
	}
	balances, err := client.DecodeErc1155BalanceOfBatchResult(balHex)
	if err != nil {
		return nil, client.NewUnexpectedResponseError("Expected ABI-encoded ERC-1155 batch balances", err)
	}

	amount, err := resolveMergeAmount(string(combo.ConditionID), balances, requestedAmount, useMax)
	if err != nil {
		return nil, err
	}

	mergeCall, err := client.RouterMergeCall(
		c.Environment().Contracts.ProtocolV2Router,
		combo.ConditionID,
		amount,
	)
	if err != nil {
		return nil, err
	}

	metadata := fmt.Sprintf("Merge %s combo positions for condition %s", amount.String(), combo.ConditionID)
	if customMeta != nil {
		metadata = *customMeta
	}

	return func(stepCtx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			prepRes, err := dispatch(stepCtx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendMergePositionsTransaction,
				client.NewSignerTransactionRequest(c.Environment().ChainID, prepareConditionCall),
			))
			if err != nil {
				return nil, err
			}
			prepHandle, err := client.ExpectTransactionHandle(prepRes.Transaction)
			if err != nil {
				return nil, err
			}
			if _, err := prepHandle.Wait(stepCtx); err != nil {
				return nil, err
			}

			mergeRes, err := dispatch(stepCtx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendMergePositionsTransaction,
				client.NewSignerTransactionRequest(c.Environment().ChainID, mergeCall),
			))
			if err != nil {
				return nil, err
			}
			return client.ExpectTransactionHandle(mergeRes.Transaction)
		}

		wf, err := PrepareGaslessTransaction(c, PrepareGaslessTransactionRequest{
			Calls:    []client.TransactionCall{prepareConditionCall, mergeCall},
			Metadata: metadata,
		})
		if err != nil {
			return nil, err
		}
		return wf(stepCtx, dispatch)
	}, nil
}

func prepareMergeDirectionalPosition(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareMergeDirectionalPositionRequest,
) (MergePositionsWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	pair, err := parseDirectionalThresholdPair(request.AbovePositionID, request.BelowPositionID)
	if err != nil {
		return nil, err
	}

	useMax := request.MaxAmount || request.Amount == nil
	var reqAmount *big.Int
	if !useMax {
		reqAmount, err = validateDirectionalPairAmount(request.Amount)
		if err != nil {
			return nil, err
		}
	}
	var customMeta *string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		customMeta = &validated
	}

	balances, err := readPositionBalances(ctx, c, []bindings.PositionId{pair.abovePositionID, pair.belowPositionID})
	if err != nil {
		return nil, err
	}
	aboveBalance := big.NewInt(0)
	belowBalance := big.NewInt(0)
	if len(balances) > 0 {
		aboveBalance = balances[0]
	}
	if len(balances) > 1 {
		belowBalance = balances[1]
	}

	amount, err := resolveDirectionalAmount(
		[]assetBalance{
			{asset: "ABOVE position", balance: aboveBalance},
			{asset: "BELOW position", balance: belowBalance},
		},
		reqAmount,
		useMax,
	)
	if err != nil {
		return nil, err
	}

	call, err := client.RouterMergeDirectionalCall(
		c.Environment().Contracts.ProtocolV2Router,
		pair.eventID,
		pair.lowLine,
		pair.highLine,
		amount,
	)
	if err != nil {
		return nil, err
	}

	metadata := fmt.Sprintf(
		"Merge %s directional pairs between lines %d and %d of event %s",
		amount.String(),
		pair.lowLine,
		pair.highLine,
		pair.eventID,
	)
	if customMeta != nil {
		metadata = *customMeta
	}

	return func(stepCtx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			res, err := dispatch(stepCtx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendMergePositionsTransaction,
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
		return wf(stepCtx, dispatch)
	}, nil
}

// PrepareMergePositions starts a position merge workflow for a market, combo, or directional threshold pair.
func PrepareMergePositions(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareMergePositionsRequest,
) (MergePositionsWorkflow, error) {
	if request.AbovePositionID != "" || request.BelowPositionID != "" {
		if request.ConditionID != "" || len(request.Legs) > 0 {
			return nil, client.NewUserInputError("Directional pair merge cannot be combined with conditionId or legs")
		}
		return prepareMergeDirectionalPosition(ctx, c, PrepareMergeDirectionalPositionRequest{
			AbovePositionID: request.AbovePositionID,
			BelowPositionID: request.BelowPositionID,
			Amount:          request.Amount,
			MaxAmount:       request.MaxAmount,
			Metadata:        request.Metadata,
		})
	}
	if request.ConditionID != "" && len(request.Legs) > 0 {
		return nil, client.NewUserInputError("conditionId and legs are mutually exclusive")
	}
	if len(request.Legs) > 0 {
		return PrepareMergeComboPosition(ctx, c, PrepareMergeComboPositionRequest{
			Amount:    request.Amount,
			MaxAmount: request.MaxAmount,
			Legs:      request.Legs,
			Metadata:  request.Metadata,
		})
	}
	return PrepareMergeMarketPosition(ctx, c, PrepareMergeMarketPositionRequest{
		Amount:      request.Amount,
		MaxAmount:   request.MaxAmount,
		ConditionID: request.ConditionID,
		Metadata:    request.Metadata,
	})
}

// MergeMarketPosition merges complementary market positions back into collateral using the authenticated signer.
func MergeMarketPosition(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareMergeMarketPositionRequest,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	wf, err := PrepareMergeMarketPosition(ctx, c, request)
	if err != nil {
		return nil, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

// MergeComboPosition merges complementary combo positions back into collateral using the authenticated signer.
func MergeComboPosition(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareMergeComboPositionRequest,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	wf, err := PrepareMergeComboPosition(ctx, c, request)
	if err != nil {
		return nil, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

// MergePositions merges complementary positions back into collateral using the authenticated signer.
func MergePositions(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareMergePositionsRequest,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	wf, err := PrepareMergePositions(ctx, c, request)
	if err != nil {
		return nil, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

// PrepareRedeemMarketPositions starts a redemption workflow for resolved market positions by conditionId or marketId.
func PrepareRedeemMarketPositions(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareRedeemMarketPositionsRequest,
) (RedeemPositionsWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	hasCond := request.ConditionID != ""
	hasMarket := request.MarketID != ""
	if hasCond == hasMarket {
		return nil, client.NewUserInputError("Specify exactly one of conditionId or marketId")
	}

	var customMeta *string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		customMeta = &validated
	}

	closed := true
	var resolveReq resolveMarketPositionContextRequest
	resolveReq.closed = &closed
	if hasCond {
		condID, err := parsePositionConditionID(request.ConditionID)
		if err != nil {
			return nil, err
		}
		resolveReq.conditionID = condID
	} else {
		resolveReq.marketID = bindings.ToMarketId(request.MarketID)
	}

	mctx, err := resolveMarketPositionContext(ctx, c, resolveReq)
	if err != nil {
		return nil, err
	}

	calls, err := prepareMarketRedemptionCalls(ctx, c, mctx)
	if err != nil {
		return nil, err
	}

	metadata := fmt.Sprintf("Redeem positions for %s", describePositionContext(mctx))
	if customMeta != nil {
		metadata = *customMeta
	}

	return func(stepCtx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			return sendRedeemPositionCalls(stepCtx, c, calls, dispatch)
		}

		wf, err := PrepareGaslessTransaction(c, PrepareGaslessTransactionRequest{
			Calls:    calls,
			Metadata: metadata,
		})
		if err != nil {
			return nil, err
		}
		return wf(stepCtx, dispatch)
	}, nil
}

// PrepareRedeemPosition starts a redemption workflow for a single resolved Polymarket V2 position by positionId.
func PrepareRedeemPosition(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareRedeemPositionRequest,
) (RedeemPositionsWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	if request.PositionID == "" {
		return nil, client.NewUserInputError("positionId is required")
	}
	var customMeta *string
	if request.Metadata != nil {
		validated, err := ValidateGaslessTransactionMetadata(*request.Metadata)
		if err != nil {
			return nil, err
		}
		customMeta = &validated
	}

	positionID := bindings.ToPositionId(request.PositionID)
	decoded, err := client.DecodeV2OutcomePositionID(positionID)
	if err != nil {
		return nil, err
	}

	balCall, err := client.Erc1155BalanceOfCall(
		c.Environment().Contracts.PositionManager,
		c.Account().Wallet,
		positionID,
	)
	if err != nil {
		return nil, err
	}
	balHex, err := c.Rpc().EthCall(ctx, client.EthCallRequest{To: balCall.To, Data: balCall.Data})
	if err != nil {
		return nil, err
	}
	balance, err := client.DecodeErc1155BalanceOfResult(balHex)
	if err != nil {
		return nil, client.NewUnexpectedResponseError("Expected ABI-encoded ERC-1155 balance", err)
	}
	if balance.Sign() == 0 {
		return nil, client.NewUserInputError("Position has no balance to redeem")
	}

	call, err := client.RouterRedeemCall(
		c.Environment().Contracts.ProtocolV2Router,
		decoded.ConditionID,
		decoded.OutcomeIndex,
		balance,
	)
	if err != nil {
		return nil, err
	}

	metadata := fmt.Sprintf("Redeem position %s", positionID)
	if customMeta != nil {
		metadata = *customMeta
	}

	return func(stepCtx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		if c.Account().WalletType == gamma.WalletTypeEOA {
			res, err := dispatch(stepCtx, client.NewTransactionWorkflowRequest(
				client.WorkflowKindSendRedeemPositionsTransaction,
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
		return wf(stepCtx, dispatch)
	}, nil
}

// PrepareRedeemPositions starts a redemption workflow for held positions in a market or a specific V2 position.
func PrepareRedeemPositions(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareRedeemPositionsRequest,
) (RedeemPositionsWorkflow, error) {
	count := 0
	if request.ConditionID != "" {
		count++
	}
	if request.MarketID != "" {
		count++
	}
	if request.PositionID != "" {
		count++
	}
	if count != 1 {
		return nil, client.NewUserInputError("Specify exactly one of conditionId, marketId, or positionId")
	}

	if request.PositionID != "" {
		return PrepareRedeemPosition(ctx, c, PrepareRedeemPositionRequest{
			PositionID: request.PositionID,
			Metadata:   request.Metadata,
		})
	}
	return PrepareRedeemMarketPositions(ctx, c, PrepareRedeemMarketPositionsRequest{
		ConditionID: request.ConditionID,
		MarketID:    request.MarketID,
		Metadata:    request.Metadata,
	})
}

// RedeemPositions redeems held positions for a market or specific V2 position using the authenticated signer.
func RedeemPositions(
	ctx context.Context,
	c *client.SecureClient,
	request PrepareRedeemPositionsRequest,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	wf, err := PrepareRedeemPositions(ctx, c, request)
	if err != nil {
		return nil, err
	}
	return client.CompleteWith(ctx, c.Signer(), wf)
}

func sendRedeemPositionCalls(
	ctx context.Context,
	c *client.SecureClient,
	calls []client.TransactionCall,
	dispatch client.WorkflowDispatch,
) (client.TransactionHandle, error) {
	if err := types.Invariant(len(calls) > 0, "Expected at least one redemption call"); err != nil {
		return nil, err
	}
	for i := 0; i < len(calls)-1; i++ {
		res, err := dispatch(ctx, client.NewTransactionWorkflowRequest(
			client.WorkflowKindSendRedeemPositionsTransaction,
			client.NewSignerTransactionRequest(c.Environment().ChainID, calls[i]),
		))
		if err != nil {
			return nil, err
		}
		handle, err := client.ExpectTransactionHandle(res.Transaction)
		if err != nil {
			return nil, err
		}
		if _, err := handle.Wait(ctx); err != nil {
			return nil, err
		}
	}

	lastRes, err := dispatch(ctx, client.NewTransactionWorkflowRequest(
		client.WorkflowKindSendRedeemPositionsTransaction,
		client.NewSignerTransactionRequest(c.Environment().ChainID, calls[len(calls)-1]),
	))
	if err != nil {
		return nil, err
	}
	return client.ExpectTransactionHandle(lastRes.Transaction)
}

type marketPositionContext struct {
	marketID               *bindings.MarketId
	conditionID            bindings.ConditionId
	protocol               PositionProtocol
	adapterAddress         types.EvmAddress
	positionErc1155Address types.EvmAddress
	ctfOutcomeIDs          [2]bindings.TokenId
	v2OutcomeIDs           [2]bindings.PositionId
}

func (m marketPositionContext) outcomeIDs() []string {
	if m.protocol == PositionProtocolV2 {
		return []string{string(m.v2OutcomeIDs[0]), string(m.v2OutcomeIDs[1])}
	}
	return []string{string(m.ctfOutcomeIDs[0]), string(m.ctfOutcomeIDs[1])}
}

type resolveMarketPositionContextRequest struct {
	conditionID bindings.ConditionId
	marketID    bindings.MarketId
	closed      *bool
}

func resolveMarketPositionContext(
	ctx context.Context,
	c *client.SecureClient,
	request resolveMarketPositionContextRequest,
) (marketPositionContext, error) {
	if request.conditionID != "" && protocol.IsDirectionalConditionId(string(request.conditionID)) {
		yesPos, err := client.DeriveOutcomePositionID(request.conditionID, 0)
		if err != nil {
			return marketPositionContext{}, err
		}
		noPos, err := client.DeriveOutcomePositionID(request.conditionID, 1)
		if err != nil {
			return marketPositionContext{}, err
		}
		return marketPositionContext{
			protocol:               PositionProtocolV2,
			conditionID:            request.conditionID,
			positionErc1155Address: c.Environment().Contracts.PositionManager,
			v2OutcomeIDs:           [2]bindings.PositionId{yesPos, noPos},
		}, nil
	}

	ctxLabel := fmt.Sprintf("market %s", request.marketID)
	pageSize := 1
	listReq := ListMarketsRequest{
		PageSize: &pageSize,
	}
	if request.closed != nil {
		listReq.Closed = ClosedFilterBool(*request.closed)
	}
	if request.conditionID != "" {
		ctxLabel = fmt.Sprintf("condition %s", request.conditionID)
		listReq.ConditionIds = []bindings.ConditionId{request.conditionID}
	} else {
		parsedID, err := parseMarketIDInt(request.marketID)
		if err != nil {
			return marketPositionContext{}, err
		}
		listReq.Ids = []int{parsedID}
	}

	paginated, err := ListMarkets(c, listReq)
	if err != nil {
		return marketPositionContext{}, err
	}
	page, err := paginated.FirstPage(ctx)
	if err != nil {
		return marketPositionContext{}, err
	}
	if len(page.Items) == 0 {
		return marketPositionContext{}, client.NewUserInputError(fmt.Sprintf("No market found for %s", ctxLabel))
	}

	marketCtx, err := NormalizeMarketPositionContext(page.Items[0], ctxLabel)
	if err != nil {
		return marketPositionContext{}, err
	}
	mID := marketCtx.MarketID
	contracts := c.Environment().Contracts

	if marketCtx.Protocol == PositionProtocolV2 {
		return marketPositionContext{
			marketID:               &mID,
			conditionID:            marketCtx.ConditionID,
			protocol:               PositionProtocolV2,
			positionErc1155Address: contracts.PositionManager,
			v2OutcomeIDs:           marketCtx.V2OutcomeIDs,
		}, nil
	}

	adapterAddr := contracts.CollateralAdapter
	posErc1155 := contracts.ConditionalTokens
	if marketCtx.NegRisk {
		adapterAddr = contracts.NegRiskCollateralAdapter
		posErc1155 = contracts.NegRiskAdapter
	}
	return marketPositionContext{
		marketID:               &mID,
		conditionID:            marketCtx.ConditionID,
		protocol:               PositionProtocolCTF,
		adapterAddress:         adapterAddr,
		positionErc1155Address: posErc1155,
		ctfOutcomeIDs:          marketCtx.CtfOutcomeIDs,
	}, nil
}

func describePositionContext(mctx marketPositionContext) string {
	if mctx.marketID == nil {
		return fmt.Sprintf("condition %s", mctx.conditionID)
	}
	return fmt.Sprintf("market %s (condition %s)", *mctx.marketID, mctx.conditionID)
}

func parseMarketIDInt(id bindings.MarketId) (int, error) {
	parsed, err := strconv.Atoi(string(id))
	if err != nil {
		return 0, client.NewUserInputError(fmt.Sprintf("Market ID must be an integer, received %s", id), err)
	}
	return parsed, nil
}

func prepareMarketRedemptionCalls(
	ctx context.Context,
	c *client.SecureClient,
	mctx marketPositionContext,
) ([]client.TransactionCall, error) {
	if mctx.protocol == PositionProtocolCTF {
		call, err := client.CtfRedeemPositionsCall(
			mctx.adapterAddress,
			c.Environment().Contracts.CollateralToken,
			mctx.conditionID,
		)
		if err != nil {
			return nil, err
		}
		return []client.TransactionCall{call}, nil
	}

	balCall, err := client.Erc1155BalanceOfBatchCall(
		mctx.positionErc1155Address,
		c.Account().Wallet,
		mctx.outcomeIDs(),
	)
	if err != nil {
		return nil, err
	}
	balHex, err := c.Rpc().EthCall(ctx, client.EthCallRequest{To: balCall.To, Data: balCall.Data})
	if err != nil {
		return nil, err
	}
	balances, err := client.DecodeErc1155BalanceOfBatchResult(balHex)
	if err != nil {
		return nil, client.NewUnexpectedResponseError("Expected ABI-encoded ERC-1155 batch balances", err)
	}
	if len(balances) != 2 {
		return nil, client.NewUnexpectedResponseError("Expected two position balances")
	}

	yesBalance := balances[0]
	noBalance := balances[1]
	calls := make([]client.TransactionCall, 0, 2)

	if yesBalance != nil && yesBalance.Sign() > 0 {
		call, err := client.RouterRedeemCall(
			c.Environment().Contracts.ProtocolV2Router,
			mctx.conditionID,
			0,
			yesBalance,
		)
		if err != nil {
			return nil, err
		}
		calls = append(calls, call)
	}
	if noBalance != nil && noBalance.Sign() > 0 {
		call, err := client.RouterRedeemCall(
			c.Environment().Contracts.ProtocolV2Router,
			mctx.conditionID,
			1,
			noBalance,
		)
		if err != nil {
			return nil, err
		}
		calls = append(calls, call)
	}
	if len(calls) == 0 {
		return nil, client.NewUserInputError(
			fmt.Sprintf("Market positions have no balance to redeem for condition %s", mctx.conditionID),
		)
	}
	return calls, nil
}

func resolveMergeAmount(
	conditionID string,
	balances []*big.Int,
	requestedAmount *big.Int,
	useMax bool,
) (*big.Int, error) {
	maxAmount, err := calculateMaxMergeAmount(balances)
	if err != nil {
		return nil, err
	}
	if maxAmount.Sign() == 0 {
		return nil, client.NewUserInputError(
			fmt.Sprintf("You have no complementary positions to merge for condition %s", conditionID),
		)
	}
	if useMax {
		return maxAmount, nil
	}
	if requestedAmount.Cmp(maxAmount) > 0 {
		return nil, client.NewUserInputError(
			fmt.Sprintf(
				"Requested merge amount %s exceeds the maximum mergeable amount %s for condition %s",
				requestedAmount.String(),
				maxAmount.String(),
				conditionID,
			),
		)
	}
	return new(big.Int).Set(requestedAmount), nil
}

func calculateMaxMergeAmount(balances []*big.Int) (*big.Int, error) {
	if len(balances) != 2 {
		return nil, client.NewUnexpectedResponseError("Expected two position balances")
	}
	yesAmount := balances[0]
	noAmount := balances[1]
	if yesAmount == nil || noAmount == nil {
		return nil, types.NewInvariantError("Expected YES and NO position balances")
	}
	if yesAmount.Cmp(noAmount) < 0 {
		return new(big.Int).Set(yesAmount), nil
	}
	return new(big.Int).Set(noAmount), nil
}

func parsePositionConditionID(value string) (bindings.ConditionId, error) {
	if cid, err := protocol.ParseDirectionalConditionId(value); err == nil {
		return cid, nil
	}
	cid, err := bindings.ParseConditionId(value)
	if err != nil {
		return "", client.NewUserInputError(err.Error(), err)
	}
	return cid, nil
}

func parseMergeRequestedAmount(amount *big.Int, maxAmount bool) (*big.Int, bool, error) {
	if maxAmount {
		if amount != nil {
			return nil, false, client.NewUserInputError("Amount and MaxAmount are mutually exclusive")
		}
		return nil, true, nil
	}
	if amount == nil || amount.Sign() <= 0 {
		return nil, false, client.NewUserInputError("Merge amount must be positive or MaxAmount must be true")
	}
	return new(big.Int).Set(amount), false, nil
}

func validateDirectionalPairAmount(amount *big.Int) (*big.Int, error) {
	if amount == nil || amount.Sign() <= 0 {
		return nil, client.NewUserInputError("Directional pair amount must be positive")
	}
	if amount.Cmp(client.MaxUint256()) > 0 {
		return nil, client.NewUserInputError("Directional pair amount exceeds uint256 range")
	}
	return new(big.Int).Set(amount), nil
}

type parsedDirectionalThresholdPair struct {
	abovePositionID bindings.PositionId
	belowPositionID bindings.PositionId
	eventID         protocol.DirectionalEventId
	lowLine         uint16
	highLine        uint16
}

func parseDirectionalThresholdPair(aboveRaw, belowRaw string) (parsedDirectionalThresholdPair, error) {
	var issues []client.ValidationIssue

	parseOne := func(raw, field string) (bindings.PositionId, *client.DecodedDirectionalPositionID) {
		if !directionalPositionIDPattern.MatchString(raw) || !client.IsDirectionalPositionID(raw) {
			issues = append(issues, client.ValidationIssue{
				Code:    "custom",
				Message: "Expected a directional position ID",
				Path:    []any{field},
			})
			return "", nil
		}
		pid := bindings.ToPositionId(raw)
		decoded, err := client.DecodeDirectionalPositionID(pid)
		if err != nil {
			issues = append(issues, client.ValidationIssue{
				Code:    "custom",
				Message: "Expected a directional position ID",
				Path:    []any{field},
			})
			return "", nil
		}
		return pid, &decoded
	}

	abovePID, aboveDec := parseOne(aboveRaw, "abovePositionId")
	belowPID, belowDec := parseOne(belowRaw, "belowPositionId")
	if len(issues) > 0 {
		return parsedDirectionalThresholdPair{}, client.NewUserInputErrorFromValidation(&client.ValidationError{Issues: issues})
	}

	if aboveDec.Line == nil || aboveDec.OutcomeIndex != 0 {
		issues = append(issues, client.ValidationIssue{
			Code:    "custom",
			Message: "Expected an ABOVE threshold position",
			Path:    []any{"abovePositionId"},
		})
	}
	if belowDec.Line == nil || belowDec.OutcomeIndex != 1 {
		issues = append(issues, client.ValidationIssue{
			Code:    "custom",
			Message: "Expected a BELOW threshold position",
			Path:    []any{"belowPositionId"},
		})
	}
	if len(issues) > 0 {
		return parsedDirectionalThresholdPair{}, client.NewUserInputErrorFromValidation(&client.ValidationError{Issues: issues})
	}

	if aboveDec.EventID != belowDec.EventID || *aboveDec.Line >= *belowDec.Line {
		return parsedDirectionalThresholdPair{}, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "Expected BELOW on a higher line than ABOVE in the same directional event",
				Path:    []any{"belowPositionId"},
			}},
		})
	}

	return parsedDirectionalThresholdPair{
		abovePositionID: abovePID,
		belowPositionID: belowPID,
		eventID:         aboveDec.EventID,
		lowLine:         *aboveDec.Line,
		highLine:        *belowDec.Line,
	}, nil
}

// AssertSplitSigner rejects session keys, which cannot spend the pUSD every directional split consumes.
func AssertSplitSigner(c *client.SecureClient) error {
	if c.Account().SignerType == client.SignerTypeSessionKey {
		return client.NewUserInputError("Directional splits require an owner signer.")
	}
	return nil
}

func readPositionBalances(
	ctx context.Context,
	c *client.SecureClient,
	positionIDs []bindings.PositionId,
) ([]*big.Int, error) {
	balances := make([]*big.Int, 0, len(positionIDs))
	for start := 0; start < len(positionIDs); start += balanceBatchSize {
		end := start + balanceBatchSize
		if end > len(positionIDs) {
			end = len(positionIDs)
		}
		chunk := positionIDs[start:end]
		call, err := client.Erc1155BalanceOfBatchCall(
			c.Environment().Contracts.PositionManager,
			c.Account().Wallet,
			chunk,
		)
		if err != nil {
			return nil, err
		}
		rawHex, err := c.Rpc().EthCall(ctx, client.EthCallRequest{To: call.To, Data: call.Data})
		if err != nil {
			return nil, err
		}
		chunkBalances, err := client.DecodeErc1155BalanceOfBatchResult(rawHex)
		if err != nil {
			return nil, client.NewUnexpectedResponseError("Expected ABI-encoded ERC-1155 batch balances", err)
		}
		if len(chunkBalances) != len(chunk) {
			return nil, client.NewUnexpectedResponseError("Expected one balance per position")
		}
		balances = append(balances, chunkBalances...)
	}
	return balances, nil
}

type assetBalance struct {
	asset   string
	balance *big.Int
}

func resolveDirectionalAmount(
	assets []assetBalance,
	requestedAmount *big.Int,
	useMax bool,
) (*big.Int, error) {
	if len(assets) == 0 {
		return nil, types.NewInvariantError("Expected at least one asset balance")
	}
	limiting := assets[0]
	for _, a := range assets[1:] {
		if a.balance.Cmp(limiting.balance) < 0 {
			limiting = a
		}
	}
	if limiting.balance.Sign() == 0 {
		return nil, client.NewUserInputError(fmt.Sprintf("You have no %s balance", limiting.asset))
	}
	if useMax {
		return new(big.Int).Set(limiting.balance), nil
	}
	if requestedAmount.Cmp(limiting.balance) > 0 {
		return nil, client.NewUserInputError(
			fmt.Sprintf(
				"Requested amount %s exceeds the available %s balance %s",
				requestedAmount.String(),
				limiting.asset,
				limiting.balance.String(),
			),
		)
	}
	return new(big.Int).Set(requestedAmount), nil
}
