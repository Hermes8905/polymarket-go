// 翻译自 packages/client/src/actions/gasless.ts
package actions

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/bindings/relayer"
	"github.com/Hermes8905/polymarket-go/client"
	"github.com/Hermes8905/polymarket-go/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const (
	depositWalletDomainName             = "DepositWallet"
	depositWalletDomainVersion          = "1"
	depositWalletDefaultDeadlineSeconds = 600
	gaslessSubmitRetryAttempts          = 10
	gaslessMetadataMaxLength            = 500

	safeDomainTypeString = "EIP712Domain(uint256 chainId,address verifyingContract)"
	safeTxTypeString     = "SafeTx(address to,uint256 value,bytes data,uint8 operation,uint256 safeTxGas,uint256 baseGas,uint256 gasPrice,address gasToken,address refundReceiver,uint256 nonce)"
)

var (
	safeEIP712DomainFields = []client.TypedDataField{
		{Name: "chainId", Type: "uint256"},
		{Name: "verifyingContract", Type: "address"},
	}

	safeTransactionFields = []client.TypedDataField{
		{Name: "to", Type: "address"},
		{Name: "value", Type: "uint256"},
		{Name: "data", Type: "bytes"},
		{Name: "operation", Type: "uint8"},
		{Name: "safeTxGas", Type: "uint256"},
		{Name: "baseGas", Type: "uint256"},
		{Name: "gasPrice", Type: "uint256"},
		{Name: "gasToken", Type: "address"},
		{Name: "refundReceiver", Type: "address"},
		{Name: "nonce", Type: "uint256"},
	}

	depositWalletCallFields = []client.TypedDataField{
		{Name: "target", Type: "address"},
		{Name: "value", Type: "uint256"},
		{Name: "data", Type: "bytes"},
	}

	depositWalletBatchFields = []client.TypedDataField{
		{Name: "wallet", Type: "address"},
		{Name: "nonce", Type: "uint256"},
		{Name: "deadline", Type: "uint256"},
		{Name: "calls", Type: "Call[]"},
	}

	walletBusyPattern      = regexp.MustCompile(`(?i)wallet busy`)
	activeActionPattern    = regexp.MustCompile(`(?i)active action`)
	inFlightActionPattern  = regexp.MustCompile(`(?i)wallet has in-flight action`)
	batchNonceErrorPattern = regexp.MustCompile(`(?i)batch nonce\s+(\d+)\s+does not match on-chain nonce\s+(\d+)`)
)

// Error guards matching packages/client/src/actions/gasless.ts.
var (
	FetchExecuteParamsErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	IsWalletDeployedErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	DeployDepositWalletErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	FetchGaslessTransactionErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	PrepareGaslessTransactionErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	WaitForGaslessTransactionErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
		client.IsErrorType[*client.TimeoutError](),
		client.IsErrorType[*client.TransactionFailedError](),
	)
)

// FetchExecuteParamsRequest specifies parameters for GET /v1/account/transactions/params.
type FetchExecuteParamsRequest struct {
	Address string
	Type    relayer.RelayerTransactionType
}

// FetchExecuteParams fetches the relayer address and next nonce needed to prepare a transaction submission.
func FetchExecuteParams(
	ctx context.Context,
	c client.Client,
	request FetchExecuteParamsRequest,
	options ...client.RequestOptions,
) (relayer.RelayerExecuteParams, error) {
	if c == nil {
		return relayer.RelayerExecuteParams{}, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return relayer.RelayerExecuteParams{}, err
	}
	if err := request.Type.Validate(); err != nil {
		return relayer.RelayerExecuteParams{}, client.NewUserInputError(err.Error(), err)
	}

	params := ToSearchParams(map[string]any{
		"address": request.Address,
		"type":    string(request.Type),
	}, SearchParamMappings{
		"address": "address",
		"type":    "type",
	})

	return client.GetJSON(
		c.Relayer(),
		"/v1/account/transactions/params",
		toServiceRequestOptions(ctx, reqOpts, params),
		relayer.ParseRelayerExecuteParams,
	)
}

// FetchGaslessTransactionRequest specifies parameters for GET /v1/account/transactions/{transactionId}.
type FetchGaslessTransactionRequest struct {
	TransactionID bindings.TransactionId
}

// FetchTransaction fetches the status of a submitted relayer transaction by ID.
func FetchTransaction(
	ctx context.Context,
	c client.Client,
	request FetchGaslessTransactionRequest,
	options ...client.RequestOptions,
) (relayer.GaslessTransaction, error) {
	if c == nil {
		return relayer.GaslessTransaction{}, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return relayer.GaslessTransaction{}, err
	}
	txID, err := bindings.ParseTransactionId(string(request.TransactionID))
	if err != nil {
		return relayer.GaslessTransaction{}, client.NewUserInputError(err.Error(), err)
	}

	return client.GetJSON(
		c.Relayer(),
		fmt.Sprintf("/v1/account/transactions/%s", txID),
		toServiceRequestOptions(ctx, reqOpts, nil),
		relayer.ParseGaslessTransaction,
	)
}

// IsWalletDeployedRequest specifies explicit wallet & type for GET /deployed.
type IsWalletDeployedRequest struct {
	Wallet string
	Type   gamma.WalletType
}

// IsWalletDeployed checks whether a wallet is deployed for relayer-backed transactions.
// When request is nil, it infers the target wallet from a *client.SecureClient.
func IsWalletDeployed(
	ctx context.Context,
	c client.Client,
	request *IsWalletDeployedRequest,
	options ...client.RequestOptions,
) (bool, error) {
	if c == nil {
		return false, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return false, err
	}

	wallet, walletType, err := resolveWalletDeploymentTarget(ctx, c, request, reqOpts)
	if err != nil {
		return false, err
	}
	if walletType == gamma.WalletTypeEOA {
		return false, nil
	}

	paramMap := map[string]any{
		"address": string(wallet),
	}
	if walletType == gamma.WalletTypeDepositWallet {
		paramMap["type"] = string(relayer.RelayerTransactionTypeWallet)
	}

	params := ToSearchParams(paramMap, SearchParamMappings{
		"address": "address",
		"type":    "type",
	})

	resp, err := client.GetJSON(
		c.Relayer(),
		"/deployed",
		toServiceRequestOptions(ctx, reqOpts, params),
		relayer.ParseRelayerDeployedResponse,
	)
	if err != nil {
		return false, err
	}
	return resp.Deployed, nil
}

func resolveWalletDeploymentTarget(
	ctx context.Context,
	c client.Client,
	request *IsWalletDeployedRequest,
	reqOpts client.RequestOptions,
) (types.EvmAddress, gamma.WalletType, error) {
	if request != nil {
		wallet, err := bindings.ParseEvmAddress(request.Wallet)
		if err != nil {
			return "", 0, client.NewUserInputError(err.Error(), err)
		}
		if _, err := gamma.ParseWalletType(int(request.Type)); err != nil {
			return "", 0, client.NewUserInputError(err.Error(), err)
		}
		return wallet, request.Type, nil
	}

	sc, ok := c.(*client.SecureClient)
	if !ok || !c.IsSecureClient() {
		return "", 0, client.NewUserInputError(
			"Gasless readiness inference requires a secure client. Pass a wallet and type when using a public client.",
		)
	}

	acc := sc.Account()
	if acc.WalletType != gamma.WalletTypeEOA {
		return acc.Wallet, acc.WalletType, nil
	}

	derived, err := client.DeriveCurrentDepositWalletAddress(
		ctx,
		sc.Rpc(),
		acc.Signer,
		sc.Environment().WalletDerivation,
		reqOpts,
	)
	if err != nil {
		return "", 0, err
	}
	return derived, gamma.WalletTypeDepositWallet, nil
}

// ValidateGaslessTransactionMetadata validates optional gasless transaction metadata (max 500 runes/chars).
func ValidateGaslessTransactionMetadata(metadata string) (string, error) {
	if len([]rune(metadata)) > gaslessMetadataMaxLength {
		return "", client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "too_big",
				Message: fmt.Sprintf("Metadata must be at most %d characters", gaslessMetadataMaxLength),
				Path:    []any{"metadata"},
			}},
		})
	}
	return metadata, nil
}

// DeployDepositWallet deploys a Deposit Wallet for the authenticated signer via POST /submit (WALLET-CREATE).
func DeployDepositWallet(
	ctx context.Context,
	c *client.SecureClient,
) (client.TransactionHandle, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	if err := types.Invariant(
		c.SupportsGasless(),
		"Deposit Wallet deployment requires a Relayer API Key or Builder API Key in the client configuration.",
	); err != nil {
		return nil, err
	}

	meta := "Deploy Deposit Wallet"
	return executeGasless(ctx, c, relayer.RelayerDepositWalletCreateRequest{
		From:     c.Account().Signer,
		Metadata: &meta,
		To:       c.Environment().WalletDerivation.DepositWalletFactory,
		Type:     relayer.RelayerTransactionTypeWalletCreate,
	})
}

// PrepareGaslessTransactionRequest specifies one or more contract calls and metadata for relayer submission.
type PrepareGaslessTransactionRequest struct {
	Calls    []client.TransactionCall
	Metadata string
}

// GaslessWorkflow represents a signing workflow returning a TransactionHandle.
type GaslessWorkflow = client.WorkflowFunc[client.TransactionHandle]

// PrepareGaslessTransaction prepares a relayer submission workflow for Safe, Proxy, or Deposit Wallet accounts.
func PrepareGaslessTransaction(
	c *client.SecureClient,
	request PrepareGaslessTransactionRequest,
) (GaslessWorkflow, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	calls, metadata, err := validatePrepareGaslessTransactionRequest(request)
	if err != nil {
		return nil, err
	}

	if err := types.Invariant(
		c.SupportsGasless(),
		"Gasless transactions require a Relayer API Key or Builder API Key in the client configuration.",
	); err != nil {
		return nil, err
	}

	walletType := c.Account().WalletType
	if err := types.Invariant(
		walletType == gamma.WalletTypeGnosisSafe ||
			walletType == gamma.WalletTypePolyProxy ||
			walletType == gamma.WalletTypeDepositWallet,
		"Gasless transaction preparation supports Deposit Wallet, Safe-backed, and proxy-backed accounts",
	); err != nil {
		return nil, err
	}

	return func(ctx context.Context, dispatch client.WorkflowDispatch) (client.TransactionHandle, error) {
		addrRes, err := dispatch(ctx, client.RequestAddress())
		if err != nil {
			return nil, err
		}
		signer, err := types.ExpectEvmAddress(string(addrRes.Address))
		if err != nil {
			return nil, err
		}
		if err := types.Invariant(
			types.IsSameEvmAddress(signer, c.Account().Signer),
			"Wallet client address does not match the authenticated signer",
		); err != nil {
			return nil, err
		}

		for attempt := 0; attempt <= gaslessSubmitRetryAttempts; attempt++ {
			var (
				handle client.TransactionHandle
				err    error
			)
			switch walletType {
			case gamma.WalletTypePolyProxy:
				handle, err = prepareProxyWalletGaslessTransaction(ctx, c, calls, metadata, dispatch)
			case gamma.WalletTypeDepositWallet:
				handle, err = prepareDepositWalletGaslessTransaction(ctx, c, calls, metadata, dispatch)
			case gamma.WalletTypeGnosisSafe:
				handle, err = prepareSafeWalletGaslessTransaction(ctx, c, calls, metadata, dispatch)
			default:
				return nil, types.NewInvariantError("Unsupported wallet type for gasless transaction")
			}

			if err == nil {
				return handle, nil
			}
			if !IsRetryableGaslessSubmitError(err) || attempt == gaslessSubmitRetryAttempts {
				return nil, err
			}

			pollDelay := time.Duration(c.Environment().RelayerPollFrequencyMs) * time.Millisecond
			if delayErr := types.Delay(ctx, pollDelay); delayErr != nil {
				return nil, client.NewRequestAbortedError("Request aborted", context.Cause(ctx))
			}
		}

		return nil, types.NewInvariantError("Expected gasless transaction retry loop to return")
	}, nil
}

func validatePrepareGaslessTransactionRequest(
	request PrepareGaslessTransactionRequest,
) (types.NonEmptyArray[client.TransactionCall], string, error) {
	if len(request.Calls) == 0 {
		return nil, "", client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "too_small",
				Message: "calls must contain at least one transaction call",
				Path:    []any{"calls"},
			}},
		})
	}
	validatedCalls := make([]client.TransactionCall, len(request.Calls))
	for i, call := range request.Calls {
		if !types.IsHexString(string(call.Data)) && call.Data != "0x" {
			return nil, "", client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: "Expected a hex string",
					Path:    []any{"calls", i, "data"},
				}},
			})
		}
		if _, err := bindings.ParseEvmAddress(string(call.To)); err != nil {
			return nil, "", client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: "Expected an EVM address",
					Path:    []any{"calls", i, "to"},
				}},
			})
		}
		validatedCalls[i] = call
	}
	meta, err := ValidateGaslessTransactionMetadata(request.Metadata)
	if err != nil {
		return nil, "", err
	}
	nonEmpty, err := types.ExpectNonEmptyArray(validatedCalls)
	if err != nil {
		return nil, "", client.NewUserInputError(err.Error(), err)
	}
	return nonEmpty, meta, nil
}

func prepareProxyWalletGaslessTransaction(
	ctx context.Context,
	c *client.SecureClient,
	calls types.NonEmptyArray[client.TransactionCall],
	metadata string,
	dispatch client.WorkflowDispatch,
) (client.TransactionHandle, error) {
	payload, err := BuildProxyWalletExecuteRequest(ctx, c, calls, &metadata, dispatch)
	if err != nil {
		return nil, err
	}
	return executeGasless(ctx, c, payload)
}

// BuildProxyWalletExecuteRequest builds and signs a Proxy Wallet relay request without submitting it.
func BuildProxyWalletExecuteRequest(
	ctx context.Context,
	c *client.SecureClient,
	calls types.NonEmptyArray[client.TransactionCall],
	metadata *string,
	dispatch client.WorkflowDispatch,
) (relayer.RelayerLegacyExecuteRequest, error) {
	executeParams, err := FetchExecuteParams(ctx, c, FetchExecuteParamsRequest{
		Address: string(c.Account().Signer),
		Type:    relayer.RelayerTransactionTypeProxy,
	})
	if err != nil {
		return relayer.RelayerLegacyExecuteRequest{}, err
	}

	env := c.Environment()
	to := env.WalletDerivation.ProxyFactory
	data, err := client.EncodeProxyCall(calls)
	if err != nil {
		return relayer.RelayerLegacyExecuteRequest{}, err
	}
	relayerFee := "0"
	gasPrice := "0"

	signerAddr := c.Account().Signer
	gasLimitBig, err := c.Rpc().EthEstimateGas(ctx, client.EthEstimateGasRequest{
		Data: &data,
		From: &signerAddr,
		To:   to,
	})
	if err != nil {
		return relayer.RelayerLegacyExecuteRequest{}, err
	}
	gasLimit := gasLimitBig.String()
	relayHub := env.Contracts.RelayHub
	relay := executeParams.Address

	hash, err := buildProxyTransactionHash(
		signerAddr,
		to,
		data,
		relayerFee,
		gasPrice,
		gasLimit,
		executeParams.Nonce,
		relayHub,
		relay,
	)
	if err != nil {
		return relayer.RelayerLegacyExecuteRequest{}, err
	}

	sigRes, err := dispatch(ctx, client.SignGaslessMessage(hash))
	if err != nil {
		return relayer.RelayerLegacyExecuteRequest{}, err
	}
	sig, err := types.ExpectEvmSignature(string(sigRes.Signature))
	if err != nil {
		return relayer.RelayerLegacyExecuteRequest{}, err
	}

	nonce := executeParams.Nonce
	return relayer.RelayerLegacyExecuteRequest{
		Data:        string(data),
		From:        signerAddr,
		Metadata:    cloneOptionalString(metadata),
		Nonce:       &nonce,
		ProxyWallet: c.Account().Wallet,
		Signature:   string(sig),
		SignatureParams: relayer.RelayerSignatureParams{
			GasLimit:   &gasLimit,
			GasPrice:   &gasPrice,
			Relay:      &relay,
			RelayHub:   &relayHub,
			RelayerFee: &relayerFee,
		},
		To:   to,
		Type: relayer.RelayerTransactionTypeProxy,
	}, nil
}

// ExtractOnChainNonceFromSubmitError extracts the on-chain nonce reported by a HTTP 400
// Deposit Wallet batch nonce mismatch rejection, when present.
func ExtractOnChainNonceFromSubmitError(err error) (string, bool) {
	if err == nil {
		return "", false
	}
	var rejected *client.RequestRejectedError
	if !errors.As(err, &rejected) || rejected.Status != http.StatusBadRequest {
		return "", false
	}
	match := batchNonceErrorPattern.FindStringSubmatch(rejected.Message)
	if len(match) < 3 {
		return "", false
	}
	return match[2], true
}

func prepareDepositWalletGaslessTransaction(
	ctx context.Context,
	c *client.SecureClient,
	calls types.NonEmptyArray[client.TransactionCall],
	metadata string,
	dispatch client.WorkflowDispatch,
) (client.TransactionHandle, error) {
	payload, err := BuildDepositWalletExecuteRequest(ctx, c, calls, &metadata, dispatch)
	if err != nil {
		return nil, err
	}

	handle, err := executeGasless(ctx, c, payload)
	if err == nil {
		return handle, nil
	}

	onChainNonce, ok := ExtractOnChainNonceFromSubmitError(err)
	if !ok {
		return nil, err
	}

	resigned, resignErr := ResignDepositWalletExecuteRequest(ctx, c, payload, calls, onChainNonce, dispatch)
	if resignErr != nil {
		return nil, resignErr
	}
	return executeGasless(ctx, c, resigned)
}

// BuildDepositWalletExecuteRequest builds and signs a Deposit Wallet batch execution request without submitting it.
func BuildDepositWalletExecuteRequest(
	ctx context.Context,
	c *client.SecureClient,
	calls types.NonEmptyArray[client.TransactionCall],
	metadata *string,
	dispatch client.WorkflowDispatch,
) (relayer.RelayerDepositWalletExecuteRequest, error) {
	executeParams, err := FetchExecuteParams(ctx, c, FetchExecuteParamsRequest{
		Address: string(c.Account().Signer),
		Type:    relayer.RelayerTransactionTypeWallet,
	})
	if err != nil {
		return relayer.RelayerDepositWalletExecuteRequest{}, err
	}

	dwCalls := make([]relayer.DepositWalletCall, len(calls))
	for i, call := range calls {
		dwCalls[i] = toDepositWalletCall(call)
	}
	deadline := strconv.FormatInt(time.Now().Unix()+depositWalletDefaultDeadlineSeconds, 10)

	typedPayload, err := createDepositWalletBatchTypedDataPayload(
		dwCalls,
		c.Environment().ChainID,
		deadline,
		executeParams.Nonce,
		c.Account().Wallet,
	)
	if err != nil {
		return relayer.RelayerDepositWalletExecuteRequest{}, err
	}

	sigRes, err := dispatch(ctx, client.SignGaslessTypedData(typedPayload))
	if err != nil {
		return relayer.RelayerDepositWalletExecuteRequest{}, err
	}
	rawSig, err := types.ExpectEvmSignature(string(sigRes.Signature))
	if err != nil {
		return relayer.RelayerDepositWalletExecuteRequest{}, err
	}
	wrappedSig, err := client.WrapDepositWalletSignature(c.Account(), types.HexString(rawSig))
	if err != nil {
		return relayer.RelayerDepositWalletExecuteRequest{}, err
	}

	return relayer.RelayerDepositWalletExecuteRequest{
		DepositWalletParams: relayer.DepositWalletParams{
			Calls:         dwCalls,
			Deadline:      deadline,
			DepositWallet: c.Account().Wallet,
		},
		From:      c.Account().Signer,
		Metadata:  cloneOptionalString(metadata),
		Nonce:     executeParams.Nonce,
		Signature: string(wrappedSig),
		To:        c.Environment().WalletDerivation.DepositWalletFactory,
		Type:      relayer.RelayerTransactionTypeWallet,
	}, nil
}

// ResignDepositWalletExecuteRequest re-signs a previously built Deposit Wallet batch request with a corrected nonce.
func ResignDepositWalletExecuteRequest(
	ctx context.Context,
	c *client.SecureClient,
	request relayer.RelayerDepositWalletExecuteRequest,
	calls types.NonEmptyArray[client.TransactionCall],
	nonce string,
	dispatch client.WorkflowDispatch,
) (relayer.RelayerDepositWalletExecuteRequest, error) {
	dwCalls := make([]relayer.DepositWalletCall, len(calls))
	for i, call := range calls {
		dwCalls[i] = toDepositWalletCall(call)
	}
	typedPayload, err := createDepositWalletBatchTypedDataPayload(
		dwCalls,
		c.Environment().ChainID,
		request.DepositWalletParams.Deadline,
		nonce,
		c.Account().Wallet,
	)
	if err != nil {
		return relayer.RelayerDepositWalletExecuteRequest{}, err
	}

	sigRes, err := dispatch(ctx, client.SignGaslessTypedData(typedPayload))
	if err != nil {
		return relayer.RelayerDepositWalletExecuteRequest{}, err
	}
	rawSig, err := types.ExpectEvmSignature(string(sigRes.Signature))
	if err != nil {
		return relayer.RelayerDepositWalletExecuteRequest{}, err
	}
	wrappedSig, err := client.WrapDepositWalletSignature(c.Account(), types.HexString(rawSig))
	if err != nil {
		return relayer.RelayerDepositWalletExecuteRequest{}, err
	}

	out := request
	out.Nonce = nonce
	out.Signature = string(wrappedSig)
	return out, nil
}

func prepareSafeWalletGaslessTransaction(
	ctx context.Context,
	c *client.SecureClient,
	calls types.NonEmptyArray[client.TransactionCall],
	metadata string,
	dispatch client.WorkflowDispatch,
) (client.TransactionHandle, error) {
	payload, err := BuildSafeWalletExecuteRequest(ctx, c, calls, &metadata, dispatch)
	if err != nil {
		return nil, err
	}
	return executeGasless(ctx, c, payload)
}

// BuildSafeWalletExecuteRequest builds and signs a Gnosis Safe transaction relay request without submitting it.
// An optional safeMultisend override defaults to c.Environment().Contracts.SafeMultisend.
func BuildSafeWalletExecuteRequest(
	ctx context.Context,
	c *client.SecureClient,
	calls types.NonEmptyArray[client.TransactionCall],
	metadata *string,
	dispatch client.WorkflowDispatch,
	safeMultisendOverride ...types.EvmAddress,
) (relayer.RelayerLegacyExecuteRequest, error) {
	executeParams, err := FetchExecuteParams(ctx, c, FetchExecuteParamsRequest{
		Address: string(c.Account().Signer),
		Type:    relayer.RelayerTransactionTypeSafe,
	})
	if err != nil {
		return relayer.RelayerLegacyExecuteRequest{}, err
	}

	safeMultisend := c.Environment().Contracts.SafeMultisend
	if len(safeMultisendOverride) > 0 && safeMultisendOverride[0] != "" {
		safeMultisend = safeMultisendOverride[0]
	}

	tx, err := aggregateSafeTransactionCalls(calls, safeMultisend)
	if err != nil {
		return relayer.RelayerLegacyExecuteRequest{}, err
	}

	signPayload, err := hashSafeTypedData(safeTypedDataInput{
		chainID:     c.Environment().ChainID,
		data:        tx.data,
		nonce:       executeParams.Nonce,
		operation:   tx.operation,
		safeAddress: c.Account().Wallet,
		to:          tx.to,
		value:       tx.value,
	})
	if err != nil {
		return relayer.RelayerLegacyExecuteRequest{}, err
	}

	sigRes, err := dispatch(ctx, client.SignGaslessMessage(signPayload))
	if err != nil {
		return relayer.RelayerLegacyExecuteRequest{}, err
	}
	sig, err := types.ExpectEvmSignature(string(sigRes.Signature))
	if err != nil {
		return relayer.RelayerLegacyExecuteRequest{}, err
	}
	packedSig, err := packSafeSignature(sig)
	if err != nil {
		return relayer.RelayerLegacyExecuteRequest{}, err
	}

	nonce := executeParams.Nonce
	var valueStr *string
	if tx.value != nil && tx.value.Sign() > 0 {
		v := tx.value.String()
		valueStr = &v
	}

	return relayer.RelayerLegacyExecuteRequest{
		Data:            string(tx.data),
		From:            c.Account().Signer,
		Metadata:        cloneOptionalString(metadata),
		Nonce:           &nonce,
		ProxyWallet:     c.Account().Wallet,
		Signature:       string(packedSig),
		SignatureParams: createSafeSignatureParams(tx.operation),
		To:              tx.to,
		Type:            relayer.RelayerTransactionTypeSafe,
		Value:           valueStr,
	}, nil
}

func executeGasless(
	ctx context.Context,
	c client.Client,
	request relayer.RelayerExecuteRequest,
) (*GaslessTransactionHandle, error) {
	if request == nil {
		return nil, client.NewUserInputError("relayer execute request is required")
	}
	if err := request.Validate(); err != nil {
		return nil, client.NewUserInputError(err.Error(), err)
	}

	resp, err := client.PostJSON(
		c.Relayer(),
		"/submit",
		&client.ServiceClientPostOptions{
			Context: ctx,
			JSON:    request,
		},
		relayer.ParseRelayerExecuteResponse,
	)
	if err != nil {
		return nil, err
	}

	return NewGaslessTransactionHandle(c, resp), nil
}

// IsRetryableGaslessSubmitError reports whether err is a transient relayer submission failure
// (rate limit, wallet busy / in-flight race, or stale batch nonce < on-chain nonce).
func IsRetryableGaslessSubmitError(err error) bool {
	if err == nil {
		return false
	}
	var rateLimitErr *client.RateLimitError
	if errors.As(err, &rateLimitErr) {
		return true
	}

	var rejected *client.RequestRejectedError
	if !errors.As(err, &rejected) || rejected.Status != http.StatusBadRequest {
		return false
	}

	if (walletBusyPattern.MatchString(rejected.Message) && activeActionPattern.MatchString(rejected.Message)) ||
		inFlightActionPattern.MatchString(rejected.Message) {
		return true
	}

	match := batchNonceErrorPattern.FindStringSubmatch(rejected.Message)
	if len(match) < 3 {
		return false
	}
	submitted, ok1 := new(big.Int).SetString(match[1], 10)
	onChain, ok2 := new(big.Int).SetString(match[2], 10)
	if !ok1 || !ok2 {
		return false
	}
	return submitted.Cmp(onChain) < 0
}

type safeTransaction struct {
	data      types.HexString
	operation uint8
	to        types.EvmAddress
	value     *big.Int
}

type safeTypedDataInput struct {
	chainID     int64
	data        types.HexString
	nonce       string
	operation   uint8
	safeAddress types.EvmAddress
	to          types.EvmAddress
	value       *big.Int
}

func aggregateSafeTransactionCalls(
	calls types.NonEmptyArray[client.TransactionCall],
	safeMultisend types.EvmAddress,
) (safeTransaction, error) {
	if len(calls) == 1 {
		call := calls[0]
		val := big.NewInt(0)
		if call.Value != nil {
			val = new(big.Int).Set(call.Value)
		}
		return safeTransaction{
			data:      call.Data,
			operation: 0,
			to:        call.To,
			value:     val,
		}, nil
	}

	multisendData, err := client.EncodeSafeMultisendCall(calls)
	if err != nil {
		return safeTransaction{}, err
	}
	return safeTransaction{
		data:      multisendData,
		operation: 1,
		to:        safeMultisend,
		value:     big.NewInt(0),
	}, nil
}

func createSafeSignatureParams(operation uint8) relayer.RelayerSignatureParams {
	zero := "0"
	op := strconv.Itoa(int(operation))
	zeroAddr := types.ZeroAddress
	return relayer.RelayerSignatureParams{
		BaseGas:        &zero,
		GasPrice:       &zero,
		GasToken:       &zeroAddr,
		Operation:      &op,
		RefundReceiver: &zeroAddr,
		SafeTxnGas:     &zero,
	}
}

// CreateSafeTypedDataPayload builds the EIP-712 SafeTx typed data payload matching gasless.ts:931-957.
func CreateSafeTypedDataPayload(
	chainID int64,
	safeAddress types.EvmAddress,
	to types.EvmAddress,
	value *big.Int,
	data types.HexString,
	operation uint8,
	nonce string,
) (client.TypedDataPayload, error) {
	nonceBig, ok := new(big.Int).SetString(nonce, 10)
	if !ok || nonceBig.Sign() < 0 {
		return client.TypedDataPayload{}, client.NewUserInputError(fmt.Sprintf("invalid Safe nonce: %q", nonce))
	}
	val := big.NewInt(0)
	if value != nil {
		val = new(big.Int).Set(value)
	}
	cid := chainID
	vc := safeAddress
	return client.TypedDataPayload{
		Domain: client.TypedDataDomain{
			ChainID:           &cid,
			VerifyingContract: &vc,
		},
		Message: map[string]any{
			"baseGas":        big.NewInt(0),
			"data":           data,
			"gasPrice":       big.NewInt(0),
			"gasToken":       types.ZeroAddress,
			"nonce":          nonceBig,
			"operation":      operation,
			"refundReceiver": types.ZeroAddress,
			"safeTxGas":      big.NewInt(0),
			"to":             to,
			"value":          val,
		},
		PrimaryType: "SafeTx",
		Types: client.TypedData{
			"EIP712Domain": safeEIP712DomainFields,
			"SafeTx":       safeTransactionFields,
		},
	}, nil
}

// HashSafeTypedData computes the EIP-712 digest keccak256("\x19\x01" || domainSeparator || hashStruct(SafeTx)),
// matching OxTypedData.getSignPayload(createSafeTypedDataPayload(...)).
func HashSafeTypedData(
	chainID int64,
	safeAddress types.EvmAddress,
	to types.EvmAddress,
	value *big.Int,
	data types.HexString,
	operation uint8,
	nonce string,
) (types.HexString, error) {
	return hashSafeTypedData(safeTypedDataInput{
		chainID:     chainID,
		data:        data,
		nonce:       nonce,
		operation:   operation,
		safeAddress: safeAddress,
		to:          to,
		value:       value,
	})
}

func hashSafeTypedData(in safeTypedDataInput) (types.HexString, error) {
	nonceBig, ok := new(big.Int).SetString(in.nonce, 10)
	if !ok || nonceBig.Sign() < 0 {
		return "", client.NewUserInputError(fmt.Sprintf("invalid Safe nonce: %q", in.nonce))
	}
	val := big.NewInt(0)
	if in.value != nil {
		val = new(big.Int).Set(in.value)
	}
	dataBytes, err := decodeCallHexBytes(in.data)
	if err != nil {
		return "", err
	}

	bytes32Type, err := abi.NewType("bytes32", "", nil)
	if err != nil {
		return "", err
	}
	uint256Type, err := abi.NewType("uint256", "", nil)
	if err != nil {
		return "", err
	}
	addressType, err := abi.NewType("address", "", nil)
	if err != nil {
		return "", err
	}
	uint8Type, err := abi.NewType("uint8", "", nil)
	if err != nil {
		return "", err
	}

	domainTypeHash := crypto.Keccak256Hash([]byte(safeDomainTypeString))
	domainEncoded, err := (abi.Arguments{
		{Type: bytes32Type},
		{Type: uint256Type},
		{Type: addressType},
	}).Pack(domainTypeHash, big.NewInt(in.chainID), in.safeAddress.CommonAddress())
	if err != nil {
		return "", err
	}
	domainSeparator := crypto.Keccak256Hash(domainEncoded)

	safeTxTypeHash := crypto.Keccak256Hash([]byte(safeTxTypeString))
	dataHash := crypto.Keccak256Hash(dataBytes)
	zeroAddr := common.Address{}
	zeroBig := big.NewInt(0)

	structEncoded, err := (abi.Arguments{
		{Type: bytes32Type},
		{Type: addressType},
		{Type: uint256Type},
		{Type: bytes32Type},
		{Type: uint8Type},
		{Type: uint256Type},
		{Type: uint256Type},
		{Type: uint256Type},
		{Type: addressType},
		{Type: addressType},
		{Type: uint256Type},
	}).Pack(
		safeTxTypeHash,
		in.to.CommonAddress(),
		val,
		dataHash,
		in.operation,
		zeroBig,
		zeroBig,
		zeroBig,
		zeroAddr,
		zeroAddr,
		nonceBig,
	)
	if err != nil {
		return "", err
	}
	structHash := crypto.Keccak256Hash(structEncoded)

	digestBuf := make([]byte, 2+common.HashLength*2)
	digestBuf[0] = 0x19
	digestBuf[1] = 0x01
	copy(digestBuf[2:2+common.HashLength], domainSeparator.Bytes())
	copy(digestBuf[2+common.HashLength:], structHash.Bytes())
	digest := crypto.Keccak256Hash(digestBuf)

	return types.ExpectHexString(strings.ToLower(digest.Hex()))
}

func toDepositWalletCall(call client.TransactionCall) relayer.DepositWalletCall {
	val := "0"
	if call.Value != nil {
		val = call.Value.String()
	}
	return relayer.DepositWalletCall{
		Data:   string(call.Data),
		Target: call.To,
		Value:  val,
	}
}

func createDepositWalletBatchTypedDataPayload(
	calls []relayer.DepositWalletCall,
	chainID int64,
	deadline string,
	nonce string,
	wallet types.EvmAddress,
) (client.TypedDataPayload, error) {
	deadlineBig, ok := new(big.Int).SetString(deadline, 10)
	if !ok || deadlineBig.Sign() < 0 {
		return client.TypedDataPayload{}, client.NewUserInputError(fmt.Sprintf("invalid deposit wallet deadline: %q", deadline))
	}
	nonceBig, ok := new(big.Int).SetString(nonce, 10)
	if !ok || nonceBig.Sign() < 0 {
		return client.TypedDataPayload{}, client.NewUserInputError(fmt.Sprintf("invalid deposit wallet nonce: %q", nonce))
	}

	msgCalls := make([]map[string]any, len(calls))
	for i, call := range calls {
		callVal, ok := new(big.Int).SetString(call.Value, 10)
		if !ok || callVal.Sign() < 0 {
			return client.TypedDataPayload{}, client.NewUserInputError(fmt.Sprintf("invalid deposit wallet call[%d] value: %q", i, call.Value))
		}
		msgCalls[i] = map[string]any{
			"data":   types.HexString(call.Data),
			"target": call.Target,
			"value":  callVal,
		}
	}

	cid := chainID
	vc := wallet
	domain := client.TypedDataDomain{
		ChainID:           &cid,
		Name:              depositWalletDomainName,
		VerifyingContract: &vc,
		Version:           depositWalletDomainVersion,
	}
	return client.TypedDataPayload{
		Domain: domain,
		Message: map[string]any{
			"calls":    msgCalls,
			"deadline": deadlineBig,
			"nonce":    nonceBig,
			"wallet":   wallet,
		},
		PrimaryType: "Batch",
		Types: client.TypedData{
			"Batch":        depositWalletBatchFields,
			"Call":         depositWalletCallFields,
			"EIP712Domain": client.ExtractEIP712DomainTypes(domain),
		},
	}, nil
}

func buildProxyTransactionHash(
	from types.EvmAddress,
	to types.EvmAddress,
	data types.HexString,
	relayerFee string,
	gasPrice string,
	gasLimit string,
	nonce string,
	relayHub types.EvmAddress,
	relay types.EvmAddress,
) (types.HexString, error) {
	dataBytes, err := decodeCallHexBytes(data)
	if err != nil {
		return "", err
	}
	feeBytes, err := decimalStringToBytes32(relayerFee)
	if err != nil {
		return "", err
	}
	gasPriceBytes, err := decimalStringToBytes32(gasPrice)
	if err != nil {
		return "", err
	}
	gasLimitBytes, err := decimalStringToBytes32(gasLimit)
	if err != nil {
		return "", err
	}
	nonceBytes, err := decimalStringToBytes32(nonce)
	if err != nil {
		return "", err
	}

	buf := make([]byte, 0, 4+20+20+len(dataBytes)+32*4+20+20)
	buf = append(buf, []byte("rlx:")...)
	buf = append(buf, from.CommonAddress().Bytes()...)
	buf = append(buf, to.CommonAddress().Bytes()...)
	buf = append(buf, dataBytes...)
	buf = append(buf, feeBytes[:]...)
	buf = append(buf, gasPriceBytes[:]...)
	buf = append(buf, gasLimitBytes[:]...)
	buf = append(buf, nonceBytes[:]...)
	buf = append(buf, relayHub.CommonAddress().Bytes()...)
	buf = append(buf, relay.CommonAddress().Bytes()...)

	return types.ExpectHexString(strings.ToLower(crypto.Keccak256Hash(buf).Hex()))
}

func packSafeSignature(signature types.EvmSignature) (types.HexString, error) {
	prefixless := string(signature)[2:]
	if len(prefixless) != 130 {
		return "", fmt.Errorf("expected 65-byte signature, got %d hex chars", len(prefixless))
	}
	vVal, err := strconv.ParseUint(prefixless[128:130], 16, 8)
	if err != nil {
		return "", err
	}
	packedV := vVal
	switch vVal {
	case 0, 1:
		packedV = vVal + 31
	case 27, 28:
		packedV = vVal + 4
	}
	return types.ExpectHexString(fmt.Sprintf("0x%s%02x", prefixless[:128], packedV))
}

func decodeCallHexBytes(value types.HexString) ([]byte, error) {
	s := string(value)
	if !strings.HasPrefix(s, "0x") {
		return nil, client.NewUserInputError(fmt.Sprintf("expected 0x-prefixed hex string, got %q", s))
	}
	if len(s) == 2 {
		return []byte{}, nil
	}
	if len(s)%2 != 0 {
		return nil, client.NewUserInputError(fmt.Sprintf("hex string must have even length: %q", s))
	}
	b, err := hex.DecodeString(s[2:])
	if err != nil {
		return nil, client.NewUserInputError(err.Error(), err)
	}
	return b, nil
}

func decimalStringToBytes32(value string) ([32]byte, error) {
	var out [32]byte
	v, ok := new(big.Int).SetString(value, 10)
	if !ok || v.Sign() < 0 || v.BitLen() > 256 {
		return out, client.NewUserInputError(fmt.Sprintf("invalid uint256 decimal string: %q", value))
	}
	v.FillBytes(out[:])
	return out, nil
}

func cloneOptionalString(v *string) *string {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

// GaslessTransactionHandle tracks a relayer-submitted transaction and polls until terminal state.
type GaslessTransactionHandle struct {
	client          client.Client
	transactionHash *types.TxHash
	transactionID   bindings.TransactionId
}

// NewGaslessTransactionHandle constructs a GaslessTransactionHandle from a POST /submit response.
func NewGaslessTransactionHandle(
	c client.Client,
	response relayer.RelayerExecuteResponse,
) *GaslessTransactionHandle {
	var hashCopy *types.TxHash
	if response.TransactionHash != nil {
		h := *response.TransactionHash
		hashCopy = &h
	}
	return &GaslessTransactionHandle{
		client:          c,
		transactionHash: hashCopy,
		transactionID:   response.TransactionID,
	}
}

// TransactionHash returns the initial transaction hash if already available upon submission.
func (h *GaslessTransactionHandle) TransactionHash() *types.TxHash {
	if h.transactionHash == nil {
		return nil
	}
	cp := *h.transactionHash
	return &cp
}

// TransactionID returns the relayer transaction identifier used for polling.
func (h *GaslessTransactionHandle) TransactionID() *bindings.TransactionId {
	cp := h.transactionID
	return &cp
}

// Wait polls GET /v1/account/transactions/{id} until STATE_CONFIRMED, STATE_FAILED/STATE_INVALID, or timeout.
func (h *GaslessTransactionHandle) Wait(ctx context.Context) (client.TransactionOutcome, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	env := h.client.Environment()
	maxPolls := env.RelayerMaxPolls
	pollFreq := time.Duration(env.RelayerPollFrequencyMs) * time.Millisecond

	for pollCount := 0; pollCount < maxPolls; pollCount++ {
		tx, err := FetchTransaction(ctx, h.client, FetchGaslessTransactionRequest{
			TransactionID: h.transactionID,
		})
		if err != nil {
			return client.TransactionOutcome{}, err
		}

		if tx.State == relayer.RelayerTransactionStateConfirmed {
			txHash := tx.TransactionHash
			if txHash == nil {
				txHash = h.transactionHash
			}
			if txHash == nil {
				return client.TransactionOutcome{}, client.NewUnexpectedResponseError(
					"Expected submitted transaction to have a transaction hash once settled",
				)
			}
			id := tx.TransactionID
			return client.TransactionOutcome{
				TransactionHash: *txHash,
				TransactionID:   &id,
			}, nil
		}

		if tx.State == relayer.RelayerTransactionStateFailed || tx.State == relayer.RelayerTransactionStateInvalid {
			msg := fmt.Sprintf("Transaction %s reached terminal state %s", tx.TransactionID, tx.State)
			if tx.ErrorMsg != nil {
				msg = *tx.ErrorMsg
			}
			return client.TransactionOutcome{}, client.NewTransactionFailedError(msg)
		}

		if err := types.Delay(ctx, pollFreq); err != nil {
			return client.TransactionOutcome{}, client.NewRequestAbortedError("Request aborted", context.Cause(ctx))
		}
	}

	return client.TransactionOutcome{}, client.NewTimeoutError(
		fmt.Sprintf("Timed out waiting for transaction %s to settle", h.transactionID),
	)
}
