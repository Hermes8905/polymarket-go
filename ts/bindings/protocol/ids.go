// 翻译自 packages/bindings/src/protocol/ids.ts
package protocol

import (
	"errors"
	"math/big"
	"regexp"
	"strings"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// DirectionalEventId is the canonical bytes29 protocol event ID of a directional event.
type DirectionalEventId string

const (
	// Protocol module ID of directional events, in the top byte of their IDs.
	directionalModuleID = 4
	thresholdFlag       = 0x8000
	thresholdIndexMask  = 0x7fff
	maxBucketCount      = 0x7fff
)

var (
	uint16Mask       = big.NewInt(0xffff)
	reservedBitsMask = func() *big.Int {
		m := new(big.Int).Lsh(big.NewInt(1), 64)
		m.Sub(m, big.NewInt(1))
		m.Lsh(m, 40)
		return m
	}()
	directionalEventIDPattern     = regexp.MustCompile(`^0x(?:[0-9a-fA-F]{58}|[0-9a-fA-F]{64})$`)
	directionalConditionIDPattern = regexp.MustCompile(`^0x(?:[0-9a-fA-F]{62}|[0-9a-fA-F]{64})$`)
)

func bucketCountOf(value *big.Int) uint64 {
	shifted := new(big.Int).Rsh(value, 104)
	shifted.And(shifted, uint16Mask)
	return shifted.Uint64()
}

func conditionIndexOf(value *big.Int) uint64 {
	shifted := new(big.Int).Rsh(value, 8)
	shifted.And(shifted, uint16Mask)
	return shifted.Uint64()
}

// value is the 32-byte position-ID layout. Reserved bits 40-103 must be zero.
func isDirectionalIdentity(value *big.Int) bool {
	bucketCount := bucketCountOf(value)
	topByte := new(big.Int).Rsh(value, 248).Uint64()
	reserved := new(big.Int).And(value, reservedBitsMask)
	return topByte == directionalModuleID &&
		reserved.Sign() == 0 &&
		bucketCount >= 2 &&
		bucketCount <= maxBucketCount
}

func hasDirectionalConditionDescriptor(value *big.Int) bool {
	if !isDirectionalIdentity(value) {
		return false
	}
	bucketCount := bucketCountOf(value)
	conditionIndex := conditionIndexOf(value)
	if (conditionIndex & thresholdFlag) == 0 {
		return conditionIndex <= bucketCount
	}
	line := conditionIndex & thresholdIndexMask
	return line >= 1 && line < bucketCount
}

// ParseDirectionalEventId validates a directional event ID and normalizes it to bytes29.
// A bytes32 representation is accepted only when its final three bytes are zero.
func ParseDirectionalEventId(value string) (DirectionalEventId, error) {
	if !directionalEventIDPattern.MatchString(value) {
		return "", errors.New("Expected a directional event ID")
	}
	if len(value) != 60 && !strings.HasSuffix(value, "000000") {
		return "", errors.New("Expected a canonical event ID")
	}
	eventID := strings.ToLower(value[:60])
	padded, ok := new(big.Int).SetString(eventID[2:]+"000000", 16)
	if !ok || !isDirectionalIdentity(padded) {
		return "", errors.New("Expected a directional event ID")
	}
	return DirectionalEventId(eventID), nil
}

// ParseDirectionalConditionId validates a directional bucket, Void, or threshold condition
// and normalizes it to bytes31. Padded bytes32 inputs must have a zero outcome byte.
func ParseDirectionalConditionId(value string) (bindings.ConditionId, error) {
	if !directionalConditionIDPattern.MatchString(value) {
		return "", errors.New("Expected a directional condition ID")
	}
	if len(value) != 64 && !strings.HasSuffix(value, "00") {
		return "", errors.New("Expected a canonical condition ID")
	}
	conditionID, err := bindings.ToConditionId(strings.ToLower(value[:64]))
	if err != nil {
		return "", err
	}
	padded, ok := new(big.Int).SetString(string(conditionID)[2:]+"00", 16)
	if !ok || !hasDirectionalConditionDescriptor(padded) {
		return "", errors.New("Expected a directional condition ID")
	}
	return conditionID, nil
}

// IsDirectionalConditionId returns whether value is a valid directional condition ID.
func IsDirectionalConditionId(value string) bool {
	_, err := ParseDirectionalConditionId(value)
	return err == nil
}
