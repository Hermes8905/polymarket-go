// 翻译自 packages/bindings/src/data/approvals.ts
package data

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/types"
)

// ApprovalStandard enumerates token standards evaluated by the SDK in indexed approval snapshots.
type ApprovalStandard string

const (
	ApprovalStandardErc20   ApprovalStandard = "ERC20"
	ApprovalStandardErc1155 ApprovalStandard = "ERC1155"
)

// ParseApprovalStandard validates an ApprovalStandard value ("ERC20" or "ERC1155").
func ParseApprovalStandard(value string) (ApprovalStandard, error) {
	switch ApprovalStandard(value) {
	case ApprovalStandardErc20, ApprovalStandardErc1155:
		return ApprovalStandard(value), nil
	default:
		return "", fmt.Errorf("invalid ApprovalStandard: %q", value)
	}
}

// ApprovalAmount represents an indexed ERC-20 allowance: either "max" (IsMax == true)
// or an exact uint256 value (Value).
type ApprovalAmount struct {
	IsMax bool
	Value *big.Int
}

var (
	approvalAmountDigitsRegex = regexp.MustCompile(`^(?:0|[1-9][0-9]{0,77})$`)
	approvalMaxUint256        = func() *big.Int {
		v := new(big.Int).Lsh(big.NewInt(1), 256)
		return v.Sub(v, big.NewInt(1))
	}()
)

// ParseApprovalAmount parses either the literal "max" or a canonical unsigned decimal uint256 string.
func ParseApprovalAmount(raw string) (ApprovalAmount, error) {
	if raw == "max" {
		return ApprovalAmount{IsMax: true}, nil
	}
	if !approvalAmountDigitsRegex.MatchString(raw) {
		return ApprovalAmount{}, fmt.Errorf("invalid approval amount: %q", raw)
	}
	val, ok := new(big.Int).SetString(raw, 10)
	if !ok || val.Cmp(approvalMaxUint256) > 0 {
		return ApprovalAmount{}, errors.New("Expected a uint256 amount")
	}
	return ApprovalAmount{Value: val}, nil
}

// ApprovalContract represents one row in an indexed approvals snapshot.
// Known ERC-20 and ERC-1155 rows populate Standard (and Approved, plus Amount for ERC-20).
// Unknown or malformed rows degrade to Standard == nil while keeping Token and Spender so
// catalog growth cannot break unrelated snapshot reads (approvals.ts:39-59).
type ApprovalContract struct {
	Token    string
	Spender  string
	Standard *ApprovalStandard
	Amount   *ApprovalAmount
	Approved *bool
}

// ParseApprovalContract decodes one contract approval row with Known -> Unknown fallback semantics.
func ParseApprovalContract(data []byte) (ApprovalContract, error) {
	raw, err := decodeObject(data, "approval contract")
	if err != nil {
		return ApprovalContract{}, err
	}

	// Try KnownApprovalContractSchema first.
	if known, ok := tryParseKnownApprovalContract(raw); ok {
		return known, nil
	}

	// Fall back to UnknownApprovalContractSchema: requires string token and spender only.
	token, err := reqString(raw, "token")
	if err != nil {
		return ApprovalContract{}, fmt.Errorf("approval contract: %w", err)
	}
	spender, err := reqString(raw, "spender")
	if err != nil {
		return ApprovalContract{}, fmt.Errorf("approval contract: %w", err)
	}

	return ApprovalContract{
		Token:    token,
		Spender:  spender,
		Standard: nil,
	}, nil
}

func tryParseKnownApprovalContract(raw map[string]json.RawMessage) (ApprovalContract, bool) {
	tokenStr, err := reqString(raw, "token")
	if err != nil {
		return ApprovalContract{}, false
	}
	tokenAddr, err := bindings.ParseEvmAddress(tokenStr)
	if err != nil {
		return ApprovalContract{}, false
	}

	spenderStr, err := reqString(raw, "spender")
	if err != nil {
		return ApprovalContract{}, false
	}
	spenderAddr, err := bindings.ParseEvmAddress(spenderStr)
	if err != nil {
		return ApprovalContract{}, false
	}

	stdStr, err := reqString(raw, "standard")
	if err != nil {
		return ApprovalContract{}, false
	}
	std, err := ParseApprovalStandard(stdStr)
	if err != nil {
		return ApprovalContract{}, false
	}

	approved, err := reqBool(raw, "approved")
	if err != nil {
		return ApprovalContract{}, false
	}

	switch std {
	case ApprovalStandardErc20:
		amountStr, err := reqString(raw, "amount")
		if err != nil {
			return ApprovalContract{}, false
		}
		amount, err := ParseApprovalAmount(amountStr)
		if err != nil {
			return ApprovalContract{}, false
		}
		return ApprovalContract{
			Token:    string(tokenAddr),
			Spender:  string(spenderAddr),
			Standard: &std,
			Amount:   &amount,
			Approved: &approved,
		}, true

	case ApprovalStandardErc1155:
		return ApprovalContract{
			Token:    string(tokenAddr),
			Spender:  string(spenderAddr),
			Standard: &std,
			Approved: &approved,
		}, true

	default:
		return ApprovalContract{}, false
	}
}

// ApprovalsSnapshot is an indexed approval snapshot returned by GET /v2/approvals.
type ApprovalsSnapshot struct {
	Address   types.EvmAddress
	ChainID   int64
	Contracts []ApprovalContract
}

// ParseFetchApprovalsResponse parses the Data API v2 `{data: {address, chain_id, contracts}}`
// envelope into an ApprovalsSnapshot (matching FetchApprovalsResponseSchema in approvals.ts:64-77).
func ParseFetchApprovalsResponse(rawBytes []byte) (ApprovalsSnapshot, error) {
	return ParseDataEnvelope(rawBytes, parseApprovalsSnapshotPayload)
}

func parseApprovalsSnapshotPayload(payloadBytes []byte) (ApprovalsSnapshot, error) {
	raw, err := decodeObject(payloadBytes, "approvals snapshot")
	if err != nil {
		return ApprovalsSnapshot{}, err
	}

	addrStr, err := reqString(raw, "address")
	if err != nil {
		return ApprovalsSnapshot{}, fmt.Errorf("approvals snapshot: %w", err)
	}
	addr, err := bindings.ParseEvmAddress(addrStr)
	if err != nil {
		return ApprovalsSnapshot{}, fmt.Errorf("approvals snapshot: field address: %w", err)
	}

	chainID, err := reqInt64(raw, "chain_id")
	if err != nil {
		return ApprovalsSnapshot{}, fmt.Errorf("approvals snapshot: %w", err)
	}
	if chainID <= 0 {
		return ApprovalsSnapshot{}, fmt.Errorf("approvals snapshot: field chain_id must be positive, got %d", chainID)
	}

	contractsRaw, ok := raw["contracts"]
	if !ok {
		return ApprovalsSnapshot{}, errors.New("approvals snapshot: missing required field contracts")
	}
	if isNullOrEmpty(contractsRaw) {
		return ApprovalsSnapshot{}, errors.New("approvals snapshot: field contracts must be array")
	}
	var itemPayloads []json.RawMessage
	if err := json.Unmarshal(contractsRaw, &itemPayloads); err != nil {
		return ApprovalsSnapshot{}, fmt.Errorf("approvals snapshot: field contracts must be array: %w", err)
	}

	contracts := make([]ApprovalContract, len(itemPayloads))
	for i, item := range itemPayloads {
		c, err := ParseApprovalContract(item)
		if err != nil {
			return ApprovalsSnapshot{}, fmt.Errorf("approvals snapshot: contracts[%d]: %w", i, err)
		}
		contracts[i] = c
	}

	return ApprovalsSnapshot{
		Address:   addr,
		ChainID:   chainID,
		Contracts: contracts,
	}, nil
}

// UnmarshalJSON decodes a FetchApprovalsResponse envelope into ApprovalsSnapshot.
func (s *ApprovalsSnapshot) UnmarshalJSON(data []byte) error {
	parsed, err := ParseFetchApprovalsResponse(data)
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}
