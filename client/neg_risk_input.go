// 翻译自 packages/client/src/neg-risk-input.ts
package client

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"github.com/Hermes8905/polymarket-go/bindings"
)

var negRiskConditionInputPattern = regexp.MustCompile(`^0x02[0-9a-fA-F]{60}(?:00)?$`)

// NegRiskOperationInput holds a validated protocol V2 neg-risk condition ID and explicit positive amount.
type NegRiskOperationInput struct {
	ConditionID string
	Amount      *big.Int
}

// HorizontalOperationInput holds a validated protocol V2 neg-risk event ID (bytes29) and explicit positive amount.
type HorizontalOperationInput struct {
	ProtocolEventID bindings.NegRiskEventId
	Amount          *big.Int
}

// ConvertInput holds a validated protocol V2 neg-risk event ID, condition index, and explicit positive amount.
type ConvertInput struct {
	ProtocolEventID bindings.NegRiskEventId
	ConditionIndex  uint16
	Amount          *big.Int
}

// ParseExplicitAmount validates that amount is a positive uint256 (1 <= amount <= 2^256 - 1).
func ParseExplicitAmount(amount *big.Int) (*big.Int, error) {
	if amount == nil || amount.Sign() <= 0 {
		return nil, &ValidationError{
			Issues: []ValidationIssue{{
				Code:    "too_small",
				Message: "Expected a positive uint256 amount",
				Path:    []any{"amount"},
			}},
		}
	}
	if amount.Cmp(uint256Max()) > 0 {
		return nil, &ValidationError{
			Issues: []ValidationIssue{{
				Code:    "too_big",
				Message: "Amount exceeds uint256 range",
				Path:    []any{"amount"},
			}},
		}
	}
	return new(big.Int).Set(amount), nil
}

// ParseNegRiskConditionInput validates a protocol V2 neg-risk condition ID (bytes31 or zero-padded bytes32),
// verifies the embedded neg-risk event ID and arity bound, and normalizes to lowercase bytes31.
func ParseNegRiskConditionInput(value string) (string, error) {
	if !negRiskConditionInputPattern.MatchString(value) {
		return "", &ValidationError{
			Issues: []ValidationIssue{{
				Code:    "invalid_format",
				Message: "Expected a protocol V2 neg-risk condition ID (bytes31 or zero-padded bytes32)",
				Path:    []any{"conditionId"},
			}},
		}
	}
	if _, err := bindings.ParseNegRiskEventId(value[:60]); err != nil {
		return "", &ValidationError{
			Issues: []ValidationIssue{{
				Code:    "custom",
				Message: "Condition ID must encode a valid neg-risk event",
				Path:    []any{"conditionId"},
			}},
		}
	}
	condIdx, err := strconv.ParseUint(value[60:64], 16, 16)
	if err != nil {
		return "", &ValidationError{
			Issues: []ValidationIssue{{
				Code:    "custom",
				Message: "Condition index must be at most the event arity (the Other index)",
				Path:    []any{"conditionId"},
			}},
		}
	}
	arity, err := strconv.ParseUint(value[36:40], 16, 16)
	if err != nil || condIdx > arity {
		return "", &ValidationError{
			Issues: []ValidationIssue{{
				Code:    "custom",
				Message: "Condition index must be at most the event arity (the Other index)",
				Path:    []any{"conditionId"},
			}},
		}
	}
	return strings.ToLower(value[:64]), nil
}

// ParseNegRiskOperationInput validates conditionId and explicit positive uint256 amount.
func ParseNegRiskOperationInput(conditionID string, amount *big.Int) (NegRiskOperationInput, error) {
	var issues []ValidationIssue

	normalizedCond, err := ParseNegRiskConditionInput(conditionID)
	if err != nil {
		if ve, ok := err.(*ValidationError); ok {
			issues = append(issues, ve.Issues...)
		} else {
			issues = append(issues, ValidationIssue{Code: "custom", Message: err.Error(), Path: []any{"conditionId"}})
		}
	}
	parsedAmount, err := ParseExplicitAmount(amount)
	if err != nil {
		if ve, ok := err.(*ValidationError); ok {
			issues = append(issues, ve.Issues...)
		} else {
			issues = append(issues, ValidationIssue{Code: "custom", Message: err.Error(), Path: []any{"amount"}})
		}
	}
	if len(issues) > 0 {
		return NegRiskOperationInput{}, &ValidationError{Issues: issues}
	}
	return NegRiskOperationInput{
		ConditionID: normalizedCond,
		Amount:      parsedAmount,
	}, nil
}

// ParseHorizontalOperationInput validates a neg-risk protocol event ID and explicit positive uint256 amount.
func ParseHorizontalOperationInput(protocolEventID string, amount *big.Int) (HorizontalOperationInput, error) {
	var issues []ValidationIssue

	eventID, err := bindings.ParseNegRiskEventId(protocolEventID)
	if err != nil {
		issues = append(issues, ValidationIssue{
			Code:    "custom",
			Message: err.Error(),
			Path:    []any{"protocolEventId"},
		})
	}
	parsedAmount, err := ParseExplicitAmount(amount)
	if err != nil {
		if ve, ok := err.(*ValidationError); ok {
			issues = append(issues, ve.Issues...)
		} else {
			issues = append(issues, ValidationIssue{Code: "custom", Message: err.Error(), Path: []any{"amount"}})
		}
	}
	if len(issues) > 0 {
		return HorizontalOperationInput{}, &ValidationError{Issues: issues}
	}
	return HorizontalOperationInput{
		ProtocolEventID: eventID,
		Amount:          parsedAmount,
	}, nil
}

// ParseConvertInput validates a neg-risk protocol event ID, conditionIndex (0..65535 and <= event arity),
// and explicit positive uint256 amount.
func ParseConvertInput(protocolEventID string, conditionIndex int, amount *big.Int) (ConvertInput, error) {
	var issues []ValidationIssue

	eventID, err := bindings.ParseNegRiskEventId(protocolEventID)
	if err != nil {
		issues = append(issues, ValidationIssue{
			Code:    "custom",
			Message: err.Error(),
			Path:    []any{"protocolEventId"},
		})
	}
	if conditionIndex < 0 || conditionIndex > 65535 {
		issues = append(issues, ValidationIssue{
			Code:    "invalid_value",
			Message: "Condition index must be an integer between 0 and 65535",
			Path:    []any{"conditionIndex"},
		})
	}
	parsedAmount, err := ParseExplicitAmount(amount)
	if err != nil {
		if ve, ok := err.(*ValidationError); ok {
			issues = append(issues, ve.Issues...)
		} else {
			issues = append(issues, ValidationIssue{Code: "custom", Message: err.Error(), Path: []any{"amount"}})
		}
	}
	if len(issues) > 0 {
		return ConvertInput{}, &ValidationError{Issues: issues}
	}

	arity, err := strconv.ParseUint(string(eventID)[36:40], 16, 16)
	if err != nil || uint64(conditionIndex) > arity {
		return ConvertInput{}, &ValidationError{
			Issues: []ValidationIssue{{
				Code:    "custom",
				Message: "Condition index must be at most the event arity (the Other index)",
				Path:    []any{"conditionIndex"},
			}},
		}
	}

	return ConvertInput{
		ProtocolEventID: eventID,
		ConditionIndex:  uint16(conditionIndex),
		Amount:          parsedAmount,
	}, nil
}
