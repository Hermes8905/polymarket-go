// 翻译自 packages/client/src/types.ts
// 裁剪说明：按计划裁剪点 ③ 移除对 ./actions（WaitForGaslessTransactionError）的引用，
// 保持 WaitForTransactionErrorGuard 覆盖相同的 7 个客户端错误类型且零循环依赖。
package client

import (
	"context"
	"math/big"
	"net/http"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

// TypedDataField defines a single field in an EIP-712 struct definition.
type TypedDataField struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// TypedData maps EIP-712 type names to their ordered field definitions.
type TypedData map[string][]TypedDataField

// TypedDataDomain holds optional EIP-712 domain separator parameters.
type TypedDataDomain struct {
	ChainID           *int64            `json:"chainId,omitempty"`
	Name              string            `json:"name,omitempty"`
	Salt              *types.HexString  `json:"salt,omitempty"`
	VerifyingContract *types.EvmAddress `json:"verifyingContract,omitempty"`
	Version           string            `json:"version,omitempty"`
}

// TypedDataPayload holds an EIP-712 typed-data signing request.
type TypedDataPayload struct {
	Domain      TypedDataDomain `json:"domain"`
	Message     map[string]any  `json:"message"`
	PrimaryType string          `json:"primaryType"`
	Types       TypedData       `json:"types"`
}

// ExtractEIP712DomainTypes derives the ordered EIP712Domain field list present in domain,
// matching ox/TypedData.extractEip712DomainTypes.
func ExtractEIP712DomainTypes(domain TypedDataDomain) []TypedDataField {
	fields := make([]TypedDataField, 0, 5)
	if domain.Name != "" {
		fields = append(fields, TypedDataField{Name: "name", Type: "string"})
	}
	if domain.Version != "" {
		fields = append(fields, TypedDataField{Name: "version", Type: "string"})
	}
	if domain.ChainID != nil {
		fields = append(fields, TypedDataField{Name: "chainId", Type: "uint256"})
	}
	if domain.VerifyingContract != nil {
		fields = append(fields, TypedDataField{Name: "verifyingContract", Type: "address"})
	}
	if domain.Salt != nil {
		fields = append(fields, TypedDataField{Name: "salt", Type: "bytes32"})
	}
	return fields
}

// TransactionCall represents an EVM contract call payload.
type TransactionCall struct {
	Data  types.HexString
	To    types.EvmAddress
	Value *big.Int
}

// SignerTransactionRequest represents a transaction dispatched through a Signer.
type SignerTransactionRequest struct {
	ChainID int64
	Data    *types.HexString
	To      types.EvmAddress
	Value   *big.Int
}

// ApiKeyAuthorizationRequest carries request fields passed to ApiKeyAuthorization.Authorize.
type ApiKeyAuthorizationRequest struct {
	Method ServiceRequestMethod
	Path   string
	Body   *string
}

// ApiKeyAuthorizationOptions supplies HTTP controls for one authorization request.
type ApiKeyAuthorizationOptions struct {
	Context context.Context
	Fetch   Fetch
}

// ApiKeyAuthorization authorizes builder or relayer requests with dynamic headers.
type ApiKeyAuthorization interface {
	IsBuilderKey() bool
	SupportGasless() bool
	Authorize(request ApiKeyAuthorizationRequest, options *ApiKeyAuthorizationOptions) (http.Header, error)
}

// TransactionOutcome describes a settled EVM transaction.
type TransactionOutcome struct {
	TransactionHash types.TxHash
	TransactionID   *bindings.TransactionId
}

// WaitForTransactionErrorGuard matches errors that may be returned by TransactionHandle.Wait.
var WaitForTransactionErrorGuard = MakeErrorGuard(
	IsErrorType[*RateLimitError](),
	IsErrorType[*RequestRejectedError](),
	IsErrorType[*TimeoutError](),
	IsErrorType[*TransactionFailedError](),
	IsErrorType[*TransportError](),
	IsErrorType[*UnexpectedResponseError](),
	IsErrorType[*UserInputError](),
)

// TransactionHandle tracks a submitted transaction until settlement.
type TransactionHandle interface {
	TransactionHash() *types.TxHash
	TransactionID() *bindings.TransactionId
	Wait(ctx context.Context) (TransactionOutcome, error)
}

// Signer signs authentication payloads, orders, messages, and transactions.
type Signer interface {
	GetAddress(ctx context.Context) (types.EvmAddress, error)
	SignTypedData(ctx context.Context, payload TypedDataPayload) (types.EvmSignature, error)
	SignMessage(ctx context.Context, message types.HexString) (types.EvmSignature, error)
	SendTransaction(ctx context.Context, request SignerTransactionRequest) (TransactionHandle, error)
}

// ExpectTransactionHandle asserts that value is a non-nil TransactionHandle,
// returning *types.InvariantError otherwise.
func ExpectTransactionHandle(value any, message ...string) (TransactionHandle, error) {
	msg := "Expected a TransactionHandle"
	if len(message) > 0 && message[0] != "" {
		msg = message[0]
	}
	handle, ok := value.(TransactionHandle)
	if err := types.Invariant(ok && handle != nil, msg); err != nil {
		return nil, err
	}
	return handle, nil
}
