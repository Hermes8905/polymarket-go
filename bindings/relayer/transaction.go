// 翻译自 packages/bindings/src/relayer/transaction.ts
//
// 裁剪说明：
//   - 完整翻译 packages/bindings/src/relayer/transaction.ts 全部枚举、请求/响应结构与校验器
//   - 同目录 session-signer.ts（仅被未翻译的 actions/session-keys.ts 引用）本阶段不翻译
package relayer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/types"
)

// RelayerTransactionType enumerates transaction submission types accepted by the Polymarket Relayer.
type RelayerTransactionType string

const (
	RelayerTransactionTypeSafe         RelayerTransactionType = "SAFE"
	RelayerTransactionTypeProxy        RelayerTransactionType = "PROXY"
	RelayerTransactionTypeSafeCreate   RelayerTransactionType = "SAFE-CREATE"
	RelayerTransactionTypeWallet       RelayerTransactionType = "WALLET"
	RelayerTransactionTypeWalletCreate RelayerTransactionType = "WALLET-CREATE"
)

// ParseRelayerTransactionType validates a RelayerTransactionType string.
func ParseRelayerTransactionType(value string) (RelayerTransactionType, error) {
	switch RelayerTransactionType(value) {
	case RelayerTransactionTypeSafe,
		RelayerTransactionTypeProxy,
		RelayerTransactionTypeSafeCreate,
		RelayerTransactionTypeWallet,
		RelayerTransactionTypeWalletCreate:
		return RelayerTransactionType(value), nil
	default:
		return "", fmt.Errorf("invalid RelayerTransactionType: %q", value)
	}
}

// Validate checks that t is a known RelayerTransactionType.
func (t RelayerTransactionType) Validate() error {
	_, err := ParseRelayerTransactionType(string(t))
	return err
}

// IsLegacy reports whether t is a legacy relayer transaction type (PROXY, SAFE, SAFE-CREATE).
func (t RelayerTransactionType) IsLegacy() bool {
	switch t {
	case RelayerTransactionTypeProxy, RelayerTransactionTypeSafe, RelayerTransactionTypeSafeCreate:
		return true
	default:
		return false
	}
}

// UnmarshalJSON decodes and validates a RelayerTransactionType.
func (t *RelayerTransactionType) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := ParseRelayerTransactionType(raw)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

// RelayerTransactionState enumerates lifecycle states reported by the Polymarket Relayer.
type RelayerTransactionState string

const (
	RelayerTransactionStateNew       RelayerTransactionState = "STATE_NEW"
	RelayerTransactionStateExecuted  RelayerTransactionState = "STATE_EXECUTED"
	RelayerTransactionStateMined     RelayerTransactionState = "STATE_MINED"
	RelayerTransactionStateConfirmed RelayerTransactionState = "STATE_CONFIRMED"
	RelayerTransactionStateInvalid   RelayerTransactionState = "STATE_INVALID"
	RelayerTransactionStateFailed    RelayerTransactionState = "STATE_FAILED"
)

// ParseRelayerTransactionState validates a RelayerTransactionState string.
func ParseRelayerTransactionState(value string) (RelayerTransactionState, error) {
	switch RelayerTransactionState(value) {
	case RelayerTransactionStateNew,
		RelayerTransactionStateExecuted,
		RelayerTransactionStateMined,
		RelayerTransactionStateConfirmed,
		RelayerTransactionStateInvalid,
		RelayerTransactionStateFailed:
		return RelayerTransactionState(value), nil
	default:
		return "", fmt.Errorf("invalid RelayerTransactionState: %q", value)
	}
}

// Validate checks that s is a known RelayerTransactionState.
func (s RelayerTransactionState) Validate() error {
	_, err := ParseRelayerTransactionState(string(s))
	return err
}

// UnmarshalJSON decodes and validates a RelayerTransactionState.
func (s *RelayerTransactionState) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := ParseRelayerTransactionState(raw)
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}

// RelayerSignatureParams holds optional signature metadata for legacy relayer submissions (Safe / Proxy).
type RelayerSignatureParams struct {
	BaseGas         *string           `json:"baseGas,omitempty"`
	GasLimit        *string           `json:"gasLimit,omitempty"`
	GasPrice        *string           `json:"gasPrice,omitempty"`
	GasToken        *types.EvmAddress `json:"gasToken,omitempty"`
	Operation       *string           `json:"operation,omitempty"`
	Payment         *string           `json:"payment,omitempty"`
	PaymentReceiver *types.EvmAddress `json:"paymentReceiver,omitempty"`
	PaymentToken    *types.EvmAddress `json:"paymentToken,omitempty"`
	RefundReceiver  *types.EvmAddress `json:"refundReceiver,omitempty"`
	Relay           *types.EvmAddress `json:"relay,omitempty"`
	RelayHub        *types.EvmAddress `json:"relayHub,omitempty"`
	RelayerFee      *string           `json:"relayerFee,omitempty"`
	SafeTxnGas      *string           `json:"safeTxnGas,omitempty"`
}

// Validate validates optional EVM address fields on RelayerSignatureParams.
func (p RelayerSignatureParams) Validate() error {
	for _, pair := range []struct {
		name string
		addr *types.EvmAddress
	}{
		{"gasToken", p.GasToken},
		{"paymentReceiver", p.PaymentReceiver},
		{"paymentToken", p.PaymentToken},
		{"refundReceiver", p.RefundReceiver},
		{"relay", p.Relay},
		{"relayHub", p.RelayHub},
	} {
		if pair.addr != nil {
			if _, err := bindings.ParseEvmAddress(string(*pair.addr)); err != nil {
				return fmt.Errorf("signatureParams.%s: %w", pair.name, err)
			}
		}
	}
	return nil
}

// RelayerExecuteParams is the response from GET /v1/account/transactions/params.
type RelayerExecuteParams struct {
	Address types.EvmAddress `json:"address"`
	Nonce   string           `json:"nonce"`
}

// ParseRelayerExecuteParams decodes and validates a RelayerExecuteParams JSON object.
func ParseRelayerExecuteParams(data []byte) (RelayerExecuteParams, error) {
	raw, err := decodeObject(data, "relayer execute params")
	if err != nil {
		return RelayerExecuteParams{}, err
	}
	addrStr, err := reqString(raw, "address")
	if err != nil {
		return RelayerExecuteParams{}, fmt.Errorf("relayer execute params: %w", err)
	}
	addr, err := bindings.ParseEvmAddress(addrStr)
	if err != nil {
		return RelayerExecuteParams{}, fmt.Errorf("relayer execute params: field address: %w", err)
	}
	nonce, err := reqNonEmptyString(raw, "nonce")
	if err != nil {
		return RelayerExecuteParams{}, fmt.Errorf("relayer execute params: %w", err)
	}
	return RelayerExecuteParams{
		Address: addr,
		Nonce:   nonce,
	}, nil
}

// UnmarshalJSON decodes and validates RelayerExecuteParams.
func (p *RelayerExecuteParams) UnmarshalJSON(data []byte) error {
	parsed, err := ParseRelayerExecuteParams(data)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}

// RelayerExecuteRequest represents the union of POST /submit payload variants
// (RelayerLegacyExecuteRequest | RelayerDepositWalletExecuteRequest | RelayerDepositWalletCreateRequest).
type RelayerExecuteRequest interface {
	TransactionType() RelayerTransactionType
	Validate() error
	isRelayerExecuteRequest()
}

// RelayerLegacyExecuteRequest is a POST /submit payload for SAFE, PROXY, or SAFE-CREATE wallets.
type RelayerLegacyExecuteRequest struct {
	Data            string                 `json:"data"`
	From            types.EvmAddress       `json:"from"`
	Metadata        *string                `json:"metadata,omitempty"`
	Nonce           *string                `json:"nonce,omitempty"`
	ProxyWallet     types.EvmAddress       `json:"proxyWallet"`
	Signature       string                 `json:"signature"`
	SignatureParams RelayerSignatureParams `json:"signatureParams"`
	To              types.EvmAddress       `json:"to"`
	Type            RelayerTransactionType `json:"type"`
	Value           *string                `json:"value,omitempty"`
}

func (RelayerLegacyExecuteRequest) isRelayerExecuteRequest() {}

// TransactionType returns the relayer transaction type.
func (r RelayerLegacyExecuteRequest) TransactionType() RelayerTransactionType { return r.Type }

// Validate checks all schema invariants of RelayerLegacyExecuteRequest.
func (r RelayerLegacyExecuteRequest) Validate() error {
	if len(r.Data) == 0 {
		return errors.New("relayer legacy execute request: data must be non-empty")
	}
	if _, err := bindings.ParseEvmAddress(string(r.From)); err != nil {
		return fmt.Errorf("relayer legacy execute request: from: %w", err)
	}
	if r.Nonce != nil && len(*r.Nonce) == 0 {
		return errors.New("relayer legacy execute request: nonce must be non-empty when present")
	}
	if _, err := bindings.ParseEvmAddress(string(r.ProxyWallet)); err != nil {
		return fmt.Errorf("relayer legacy execute request: proxyWallet: %w", err)
	}
	if len(r.Signature) == 0 {
		return errors.New("relayer legacy execute request: signature must be non-empty")
	}
	if err := r.SignatureParams.Validate(); err != nil {
		return fmt.Errorf("relayer legacy execute request: %w", err)
	}
	if _, err := bindings.ParseEvmAddress(string(r.To)); err != nil {
		return fmt.Errorf("relayer legacy execute request: to: %w", err)
	}
	if !r.Type.IsLegacy() {
		return fmt.Errorf("relayer legacy execute request: invalid legacy type %q", r.Type)
	}
	return nil
}

// ParseRelayerLegacyExecuteRequest decodes and validates a RelayerLegacyExecuteRequest from JSON.
func ParseRelayerLegacyExecuteRequest(data []byte) (RelayerLegacyExecuteRequest, error) {
	raw, err := decodeObject(data, "relayer legacy execute request")
	if err != nil {
		return RelayerLegacyExecuteRequest{}, err
	}
	if _, ok := raw["signatureParams"]; !ok {
		return RelayerLegacyExecuteRequest{}, errors.New("relayer legacy execute request: missing required field signatureParams")
	}
	var req RelayerLegacyExecuteRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return RelayerLegacyExecuteRequest{}, fmt.Errorf("relayer legacy execute request: %w", err)
	}
	if err := req.Validate(); err != nil {
		return RelayerLegacyExecuteRequest{}, err
	}
	return req, nil
}

// DepositWalletCall describes a single call inside a Deposit Wallet batch request.
type DepositWalletCall struct {
	Data   string           `json:"data"`
	Target types.EvmAddress `json:"target"`
	Value  string           `json:"value"`
}

// Validate checks all schema invariants of DepositWalletCall.
func (c DepositWalletCall) Validate() error {
	if len(c.Data) == 0 {
		return errors.New("deposit wallet call: data must be non-empty")
	}
	if _, err := bindings.ParseEvmAddress(string(c.Target)); err != nil {
		return fmt.Errorf("deposit wallet call: target: %w", err)
	}
	if len(c.Value) == 0 {
		return errors.New("deposit wallet call: value must be non-empty")
	}
	return nil
}

// DepositWalletParams holds batch call parameters for a Deposit Wallet relayer execution.
type DepositWalletParams struct {
	Calls         []DepositWalletCall `json:"calls"`
	Deadline      string              `json:"deadline"`
	DepositWallet types.EvmAddress    `json:"depositWallet"`
}

// Validate checks all schema invariants of DepositWalletParams.
func (p DepositWalletParams) Validate() error {
	if len(p.Calls) == 0 {
		return errors.New("depositWalletParams: calls must contain at least 1 call")
	}
	for i, c := range p.Calls {
		if err := c.Validate(); err != nil {
			return fmt.Errorf("depositWalletParams: calls[%d]: %w", i, err)
		}
	}
	if len(p.Deadline) == 0 {
		return errors.New("depositWalletParams: deadline must be non-empty")
	}
	if _, err := bindings.ParseEvmAddress(string(p.DepositWallet)); err != nil {
		return fmt.Errorf("depositWalletParams: depositWallet: %w", err)
	}
	return nil
}

// RelayerDepositWalletExecuteRequest is a POST /submit payload for Deposit Wallet execution (WALLET).
type RelayerDepositWalletExecuteRequest struct {
	DepositWalletParams DepositWalletParams    `json:"depositWalletParams"`
	From                types.EvmAddress       `json:"from"`
	Metadata            *string                `json:"metadata,omitempty"`
	Nonce               string                 `json:"nonce"`
	Signature           string                 `json:"signature"`
	To                  types.EvmAddress       `json:"to"`
	Type                RelayerTransactionType `json:"type"`
}

func (RelayerDepositWalletExecuteRequest) isRelayerExecuteRequest() {}

// TransactionType returns the relayer transaction type.
func (r RelayerDepositWalletExecuteRequest) TransactionType() RelayerTransactionType { return r.Type }

// Validate checks all schema invariants of RelayerDepositWalletExecuteRequest.
func (r RelayerDepositWalletExecuteRequest) Validate() error {
	if err := r.DepositWalletParams.Validate(); err != nil {
		return fmt.Errorf("relayer deposit wallet execute request: %w", err)
	}
	if _, err := bindings.ParseEvmAddress(string(r.From)); err != nil {
		return fmt.Errorf("relayer deposit wallet execute request: from: %w", err)
	}
	if len(r.Nonce) == 0 {
		return errors.New("relayer deposit wallet execute request: nonce must be non-empty")
	}
	if len(r.Signature) == 0 {
		return errors.New("relayer deposit wallet execute request: signature must be non-empty")
	}
	if _, err := bindings.ParseEvmAddress(string(r.To)); err != nil {
		return fmt.Errorf("relayer deposit wallet execute request: to: %w", err)
	}
	if r.Type != RelayerTransactionTypeWallet {
		return fmt.Errorf("relayer deposit wallet execute request: expected type %q, got %q", RelayerTransactionTypeWallet, r.Type)
	}
	return nil
}

// ParseRelayerDepositWalletExecuteRequest decodes and validates a RelayerDepositWalletExecuteRequest from JSON.
func ParseRelayerDepositWalletExecuteRequest(data []byte) (RelayerDepositWalletExecuteRequest, error) {
	raw, err := decodeObject(data, "relayer deposit wallet execute request")
	if err != nil {
		return RelayerDepositWalletExecuteRequest{}, err
	}
	if _, ok := raw["depositWalletParams"]; !ok {
		return RelayerDepositWalletExecuteRequest{}, errors.New("relayer deposit wallet execute request: missing required field depositWalletParams")
	}
	var req RelayerDepositWalletExecuteRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return RelayerDepositWalletExecuteRequest{}, fmt.Errorf("relayer deposit wallet execute request: %w", err)
	}
	if err := req.Validate(); err != nil {
		return RelayerDepositWalletExecuteRequest{}, err
	}
	return req, nil
}

// RelayerDepositWalletCreateRequest is a POST /submit payload for deploying a Deposit Wallet (WALLET-CREATE).
type RelayerDepositWalletCreateRequest struct {
	From     types.EvmAddress       `json:"from"`
	Metadata *string                `json:"metadata,omitempty"`
	To       types.EvmAddress       `json:"to"`
	Type     RelayerTransactionType `json:"type"`
}

func (RelayerDepositWalletCreateRequest) isRelayerExecuteRequest() {}

// TransactionType returns the relayer transaction type.
func (r RelayerDepositWalletCreateRequest) TransactionType() RelayerTransactionType { return r.Type }

// Validate checks all schema invariants of RelayerDepositWalletCreateRequest.
func (r RelayerDepositWalletCreateRequest) Validate() error {
	if _, err := bindings.ParseEvmAddress(string(r.From)); err != nil {
		return fmt.Errorf("relayer deposit wallet create request: from: %w", err)
	}
	if _, err := bindings.ParseEvmAddress(string(r.To)); err != nil {
		return fmt.Errorf("relayer deposit wallet create request: to: %w", err)
	}
	if r.Type != RelayerTransactionTypeWalletCreate {
		return fmt.Errorf("relayer deposit wallet create request: expected type %q, got %q", RelayerTransactionTypeWalletCreate, r.Type)
	}
	return nil
}

// ParseRelayerDepositWalletCreateRequest decodes and validates a RelayerDepositWalletCreateRequest from JSON.
func ParseRelayerDepositWalletCreateRequest(data []byte) (RelayerDepositWalletCreateRequest, error) {
	if _, err := decodeObject(data, "relayer deposit wallet create request"); err != nil {
		return RelayerDepositWalletCreateRequest{}, err
	}
	var req RelayerDepositWalletCreateRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return RelayerDepositWalletCreateRequest{}, fmt.Errorf("relayer deposit wallet create request: %w", err)
	}
	if err := req.Validate(); err != nil {
		return RelayerDepositWalletCreateRequest{}, err
	}
	return req, nil
}

// ParseRelayerExecuteRequest decodes and validates any variant of RelayerExecuteRequest from JSON.
func ParseRelayerExecuteRequest(data []byte) (RelayerExecuteRequest, error) {
	raw, err := decodeObject(data, "relayer execute request")
	if err != nil {
		return nil, err
	}
	typeStr, err := reqString(raw, "type")
	if err != nil {
		return nil, fmt.Errorf("relayer execute request: %w", err)
	}
	txType, err := ParseRelayerTransactionType(typeStr)
	if err != nil {
		return nil, fmt.Errorf("relayer execute request: %w", err)
	}
	switch txType {
	case RelayerTransactionTypeProxy, RelayerTransactionTypeSafe, RelayerTransactionTypeSafeCreate:
		return ParseRelayerLegacyExecuteRequest(data)
	case RelayerTransactionTypeWallet:
		return ParseRelayerDepositWalletExecuteRequest(data)
	case RelayerTransactionTypeWalletCreate:
		return ParseRelayerDepositWalletCreateRequest(data)
	default:
		return nil, fmt.Errorf("relayer execute request: unsupported type %q", txType)
	}
}

// RelayerExecuteResponse is the normalized response from POST /submit.
// Wire JSON uses "transactionID"; normalized struct exposes TransactionID and nullable TransactionHash.
type RelayerExecuteResponse struct {
	State           RelayerTransactionState `json:"state"`
	TransactionHash *types.TxHash           `json:"transactionHash"`
	TransactionID   bindings.TransactionId  `json:"transactionId"`
}

// ParseRelayerExecuteResponse decodes and validates a POST /submit response JSON payload.
func ParseRelayerExecuteResponse(data []byte) (RelayerExecuteResponse, error) {
	raw, err := decodeObject(data, "relayer execute response")
	if err != nil {
		return RelayerExecuteResponse{}, err
	}
	stateStr, err := reqString(raw, "state")
	if err != nil {
		return RelayerExecuteResponse{}, fmt.Errorf("relayer execute response: %w", err)
	}
	state, err := ParseRelayerTransactionState(stateStr)
	if err != nil {
		return RelayerExecuteResponse{}, fmt.Errorf("relayer execute response: field state: %w", err)
	}
	txIDStr, err := reqString(raw, "transactionID")
	if err != nil {
		return RelayerExecuteResponse{}, fmt.Errorf("relayer execute response: %w", err)
	}
	txID, err := bindings.ParseTransactionId(txIDStr)
	if err != nil {
		return RelayerExecuteResponse{}, fmt.Errorf("relayer execute response: field transactionID: %w", err)
	}

	var txHash *types.TxHash
	if hashRaw, exists := raw["transactionHash"]; exists {
		trimmed := bytes.TrimSpace(hashRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			var hashStr string
			if err := json.Unmarshal(trimmed, &hashStr); err != nil {
				return RelayerExecuteResponse{}, fmt.Errorf("relayer execute response: field transactionHash must be string or null: %w", err)
			}
			parsedHash, err := bindings.ParseTxHash(hashStr)
			if err != nil {
				return RelayerExecuteResponse{}, fmt.Errorf("relayer execute response: field transactionHash: %w", err)
			}
			txHash = &parsedHash
		}
	}

	return RelayerExecuteResponse{
		State:           state,
		TransactionHash: txHash,
		TransactionID:   txID,
	}, nil
}

// UnmarshalJSON decodes and validates RelayerExecuteResponse.
func (r *RelayerExecuteResponse) UnmarshalJSON(data []byte) error {
	parsed, err := ParseRelayerExecuteResponse(data)
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}

// RelayerDeployedResponse is the response from GET /deployed.
type RelayerDeployedResponse struct {
	Deployed bool `json:"deployed"`
}

// ParseRelayerDeployedResponse decodes and validates a GET /deployed response JSON payload.
func ParseRelayerDeployedResponse(data []byte) (RelayerDeployedResponse, error) {
	raw, err := decodeObject(data, "relayer deployed response")
	if err != nil {
		return RelayerDeployedResponse{}, err
	}
	deployed, err := reqBool(raw, "deployed")
	if err != nil {
		return RelayerDeployedResponse{}, fmt.Errorf("relayer deployed response: %w", err)
	}
	return RelayerDeployedResponse{Deployed: deployed}, nil
}

// UnmarshalJSON decodes and validates RelayerDeployedResponse.
func (r *RelayerDeployedResponse) UnmarshalJSON(data []byte) error {
	parsed, err := ParseRelayerDeployedResponse(data)
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}

// GaslessTransaction is the normalized response from GET /v1/account/transactions/{id}.
// Wire JSON uses snake_case keys (error_msg, transaction_hash, transaction_id);
// an empty transaction_hash ("") normalizes to nil.
type GaslessTransaction struct {
	ErrorMsg        *string                 `json:"errorMsg"`
	State           RelayerTransactionState `json:"state"`
	TransactionHash *types.TxHash           `json:"transactionHash"`
	TransactionID   bindings.TransactionId  `json:"transactionId"`
}

// ParseGaslessTransaction decodes and validates a GET /v1/account/transactions/{id} JSON payload.
func ParseGaslessTransaction(data []byte) (GaslessTransaction, error) {
	raw, err := decodeObject(data, "gasless transaction")
	if err != nil {
		return GaslessTransaction{}, err
	}

	var errorMsg *string
	if msgRaw, exists := raw["error_msg"]; exists {
		trimmed := bytes.TrimSpace(msgRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			var s string
			if err := json.Unmarshal(trimmed, &s); err != nil {
				return GaslessTransaction{}, fmt.Errorf("gasless transaction: field error_msg must be string or null: %w", err)
			}
			errorMsg = &s
		}
	}

	stateStr, err := reqString(raw, "state")
	if err != nil {
		return GaslessTransaction{}, fmt.Errorf("gasless transaction: %w", err)
	}
	state, err := ParseRelayerTransactionState(stateStr)
	if err != nil {
		return GaslessTransaction{}, fmt.Errorf("gasless transaction: field state: %w", err)
	}

	txHashStr, err := reqString(raw, "transaction_hash")
	if err != nil {
		return GaslessTransaction{}, fmt.Errorf("gasless transaction: %w", err)
	}
	var txHash *types.TxHash
	if txHashStr != "" {
		parsedHash, err := bindings.ParseTxHash(txHashStr)
		if err != nil {
			return GaslessTransaction{}, fmt.Errorf("gasless transaction: field transaction_hash: %w", err)
		}
		txHash = &parsedHash
	}

	txIDStr, err := reqString(raw, "transaction_id")
	if err != nil {
		return GaslessTransaction{}, fmt.Errorf("gasless transaction: %w", err)
	}
	txID, err := bindings.ParseTransactionId(txIDStr)
	if err != nil {
		return GaslessTransaction{}, fmt.Errorf("gasless transaction: field transaction_id: %w", err)
	}

	return GaslessTransaction{
		ErrorMsg:        errorMsg,
		State:           state,
		TransactionHash: txHash,
		TransactionID:   txID,
	}, nil
}

// UnmarshalJSON decodes and validates GaslessTransaction.
func (t *GaslessTransaction) UnmarshalJSON(data []byte) error {
	parsed, err := ParseGaslessTransaction(data)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

func decodeObject(data []byte, ctx string) (map[string]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, fmt.Errorf("%s: expected JSON object", ctx)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", ctx, err)
	}
	if raw == nil {
		return nil, fmt.Errorf("%s: expected JSON object", ctx)
	}
	return raw, nil
}

func reqString(raw map[string]json.RawMessage, field string) (string, error) {
	v, ok := raw[field]
	if !ok {
		return "", fmt.Errorf("missing required field %s", field)
	}
	trimmed := bytes.TrimSpace(v)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", fmt.Errorf("field %s must be string", field)
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return "", fmt.Errorf("field %s must be string: %w", field, err)
	}
	return s, nil
}

func reqNonEmptyString(raw map[string]json.RawMessage, field string) (string, error) {
	s, err := reqString(raw, field)
	if err != nil {
		return "", err
	}
	if len(s) == 0 {
		return "", fmt.Errorf("field %s must be non-empty", field)
	}
	return s, nil
}

func reqBool(raw map[string]json.RawMessage, field string) (bool, error) {
	v, ok := raw[field]
	if !ok {
		return false, fmt.Errorf("missing required field %s", field)
	}
	trimmed := bytes.TrimSpace(v)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return false, fmt.Errorf("field %s must be boolean", field)
	}
	var b bool
	if err := json.Unmarshal(trimmed, &b); err != nil {
		return false, fmt.Errorf("field %s must be boolean: %w", field, err)
	}
	return b, nil
}
