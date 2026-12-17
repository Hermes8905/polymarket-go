// 翻译自 packages/client/src/protocol.ts
package client

import (
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/protocol"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/crypto"
)

const (
	uint256ByteLength = 32
	binaryModuleID    = 1
	negRiskModuleID   = 2
	comboModuleID     = 3
	directionalModID  = 4
	maxComboLegs      = 50

	thresholdFlag      = 0x8000
	thresholdIndexMask = 0x7fff
)

// V2ReservedBitsMask returns a fresh *big.Int equal to ((1<<64)-1)<<40 (bits 40..103).
// Returning a new value ensures callers cannot mutate shared package state.
func V2ReservedBitsMask() *big.Int {
	mask := new(big.Int).Lsh(big.NewInt(1), 64)
	mask.Sub(mask, big.NewInt(1))
	mask.Lsh(mask, 40)
	return mask
}

func uint256Max() *big.Int {
	m := new(big.Int).Lsh(big.NewInt(1), 256)
	m.Sub(m, big.NewInt(1))
	return m
}

// CanonicalComboLegs represents validated, ascending-sorted combo leg position IDs.
type CanonicalComboLegs []*big.Int

// ComboPositionContext holds the derived combo condition ID and YES/NO position IDs.
type ComboPositionContext struct {
	ConditionID bindings.ComboConditionId
	PositionIDs [2]bindings.PositionId
}

// DeriveComboPositionContext derives a combo condition ID and its complementary YES/NO position IDs
// from canonical combo legs.
func DeriveComboPositionContext(legs CanonicalComboLegs) (ComboPositionContext, error) {
	uint256SliceType, err := abi.NewType("uint256[]", "", nil)
	if err != nil {
		return ComboPositionContext{}, err
	}
	uint256Type, err := abi.NewType("uint256", "", nil)
	if err != nil {
		return ComboPositionContext{}, err
	}
	bytesType, err := abi.NewType("bytes", "", nil)
	if err != nil {
		return ComboPositionContext{}, err
	}

	legsCopy := make([]*big.Int, len(legs))
	for i, leg := range legs {
		if leg == nil || leg.Sign() < 0 || leg.Cmp(uint256Max()) > 0 {
			return ComboPositionContext{}, NewUserInputError("Position ID must be a uint256 value")
		}
		legsCopy[i] = new(big.Int).Set(leg)
	}

	encodedLegs, err := (abi.Arguments{{Name: "legs", Type: uint256SliceType}}).Pack(legsCopy)
	if err != nil {
		return ComboPositionContext{}, err
	}

	packedOuter, err := (abi.Arguments{
		{Name: "moduleId", Type: uint256Type},
		{Name: "data", Type: bytesType},
	}).Pack(big.NewInt(comboModuleID), encodedLegs)
	if err != nil {
		return ComboPositionContext{}, err
	}

	baseHashHex := crypto.Keccak256Hash(packedOuter).Hex()
	// baseHashHex is "0x" + 64 hex chars (len 66); slice[34:] takes the lower 16 bytes (32 hex chars).
	conditionID, err := bindings.ToComboConditionId("0x03" + baseHashHex[34:] + "0000000000000000000000000000")
	if err != nil {
		return ComboPositionContext{}, err
	}

	yesPos, err := parseJSBigInt(string(conditionID) + "00")
	if err != nil {
		return ComboPositionContext{}, err
	}
	noPos, err := parseJSBigInt(string(conditionID) + "01")
	if err != nil {
		return ComboPositionContext{}, err
	}

	return ComboPositionContext{
		ConditionID: conditionID,
		PositionIDs: [2]bindings.PositionId{
			bindings.ToPositionId(yesPos.String()),
			bindings.ToPositionId(noPos.String()),
		},
	}, nil
}

// CanonicalizeComboLegs validates and canonicalizes combo leg position IDs.
func CanonicalizeComboLegs(legs []bindings.PositionId) (CanonicalComboLegs, error) {
	if len(legs) == 0 || len(legs) > maxComboLegs {
		return nil, NewUserInputError(fmt.Sprintf("Combo legs must include 1 to %d position IDs", maxComboLegs))
	}

	type parsedLeg struct {
		value       *big.Int
		conditionID string
	}

	positions := make([]parsedLeg, len(legs))
	for i, leg := range legs {
		value, err := parsePositionID(string(leg))
		if err != nil {
			return nil, err
		}
		hexStr := padUint256Hex(value)
		moduleID, err := strconv.ParseUint(hexStr[:2], 16, 8)
		if err != nil {
			return nil, NewUserInputError("Position ID must be a uint256 value")
		}
		outcomeIndex, err := strconv.ParseUint(hexStr[len(hexStr)-2:], 16, 8)
		if err != nil {
			return nil, NewUserInputError("Position ID must be a uint256 value")
		}
		if (moduleID != binaryModuleID && moduleID != negRiskModuleID) || outcomeIndex > 1 {
			return nil, NewUserInputError("Combo legs must be binary or neg-risk YES/NO position IDs")
		}
		positions[i] = parsedLeg{
			value:       value,
			conditionID: hexStr[:len(hexStr)-2],
		}
	}

	sort.Slice(positions, func(i, j int) bool {
		return positions[i].value.Cmp(positions[j].value) < 0
	})

	for i := 1; i < len(positions); i++ {
		prev := positions[i-1]
		curr := positions[i]
		if prev.value.Cmp(curr.value) == 0 {
			return nil, NewUserInputError("Combo legs must not contain duplicate position IDs")
		}
		if prev.conditionID == curr.conditionID {
			return nil, NewUserInputError("Combo legs must not contain both outcomes for the same condition")
		}
	}

	out := make(CanonicalComboLegs, len(positions))
	for i, p := range positions {
		out[i] = p.value
	}
	return out, nil
}

// DecodedV2OutcomePositionID holds the decoded condition ID and binary outcome index (0 or 1).
type DecodedV2OutcomePositionID struct {
	ConditionID  bindings.ConditionId
	OutcomeIndex uint8
}

// IsV2PositionID classifies whether an identifier occupies the protocol v2 position-ID
// namespace based on its reserved bits (((1<<64)-1)<<40).
func IsV2PositionID[T ~string](assetID T) bool {
	value, err := parsePositionID(string(assetID))
	if err != nil {
		return false
	}
	masked := new(big.Int).And(value, V2ReservedBitsMask())
	return masked.Sign() == 0
}

// DecodeV2OutcomePositionID decodes a protocol v2 YES/NO position ID into its condition ID and outcome index.
func DecodeV2OutcomePositionID(positionID bindings.PositionId) (DecodedV2OutcomePositionID, error) {
	value, err := parsePositionID(string(positionID))
	if err != nil {
		return DecodedV2OutcomePositionID{}, err
	}
	hexStr := padUint256Hex(value)
	moduleID, err := strconv.ParseUint(hexStr[:2], 16, 8)
	if err != nil {
		return DecodedV2OutcomePositionID{}, NewUserInputError("Position ID must be a uint256 value")
	}
	outcomeIndex, err := strconv.ParseUint(hexStr[len(hexStr)-2:], 16, 8)
	if err != nil {
		return DecodedV2OutcomePositionID{}, NewUserInputError("Position ID must be a uint256 value")
	}

	if moduleID != binaryModuleID &&
		moduleID != negRiskModuleID &&
		moduleID != comboModuleID &&
		moduleID != directionalModID {
		return DecodedV2OutcomePositionID{}, NewUserInputError("Position ID must use a supported protocol v2 module")
	}

	if outcomeIndex != 0 && outcomeIndex != 1 {
		return DecodedV2OutcomePositionID{}, NewUserInputError("Protocol v2 position ID must be a YES/NO position ID")
	}

	condHex := "0x" + hexStr[:len(hexStr)-2]
	if moduleID == directionalModID && !protocol.IsDirectionalConditionId(condHex) {
		return DecodedV2OutcomePositionID{}, NewUserInputError("Position ID must use a supported directional condition descriptor")
	}

	condID, err := bindings.ToConditionId(condHex)
	if err != nil {
		return DecodedV2OutcomePositionID{}, NewUserInputError(err.Error(), err)
	}

	return DecodedV2OutcomePositionID{
		ConditionID:  condID,
		OutcomeIndex: uint8(outcomeIndex),
	}, nil
}

// DecodedDirectionalPositionID holds the decoded directional event, condition, optional threshold line, and outcome.
type DecodedDirectionalPositionID struct {
	EventID      protocol.DirectionalEventId
	ConditionID  bindings.ConditionId
	Line         *uint16
	OutcomeIndex uint8
}

// DecodeDirectionalPositionID decodes a directional bucket, Void, or threshold position ID.
func DecodeDirectionalPositionID(positionID bindings.PositionId) (DecodedDirectionalPositionID, error) {
	decoded, err := DecodeV2OutcomePositionID(positionID)
	if err != nil {
		return DecodedDirectionalPositionID{}, err
	}
	if !protocol.IsDirectionalConditionId(string(decoded.ConditionID)) {
		return DecodedDirectionalPositionID{}, NewUserInputError("Expected a directional position ID")
	}
	condStr := string(decoded.ConditionID)
	descriptor, err := strconv.ParseUint(condStr[len(condStr)-4:], 16, 16)
	if err != nil {
		return DecodedDirectionalPositionID{}, NewUserInputError("Expected a directional position ID")
	}

	out := DecodedDirectionalPositionID{
		EventID:      DirectionalEventIDOf(decoded.ConditionID),
		ConditionID:  decoded.ConditionID,
		OutcomeIndex: decoded.OutcomeIndex,
	}
	if (descriptor & thresholdFlag) != 0 {
		line := uint16(descriptor & thresholdIndexMask)
		out.Line = &line
	}
	return out, nil
}

// IsDirectionalPositionID reports whether value is a directional YES/NO position ID.
func IsDirectionalPositionID(value string) bool {
	_, err := DecodeDirectionalPositionID(bindings.ToPositionId(value))
	return err == nil
}

// DirectionalEventIDOf returns the bytes29 directional event ID containing conditionID.
func DirectionalEventIDOf(conditionID bindings.ConditionId) protocol.DirectionalEventId {
	s := string(conditionID)
	if len(s) < 60 {
		return protocol.DirectionalEventId(s)
	}
	return protocol.DirectionalEventId(s[:60])
}

// DeriveBucketYesPositionID derives the YES position of a real bucket at bucketIndex.
func DeriveBucketYesPositionID(eventID protocol.DirectionalEventId, bucketIndex uint16) (bindings.PositionId, error) {
	condID, err := bindings.ToConditionId(fmt.Sprintf("%s%04x", string(eventID), bucketIndex))
	if err != nil {
		return "", err
	}
	return DeriveOutcomePositionID(condID, 0)
}

// DeriveOutcomePositionID derives one outcome (0 = YES/ABOVE, 1 = NO/BELOW) of a validated bytes31 condition.
func DeriveOutcomePositionID(conditionID bindings.ConditionId, outcomeIndex uint8) (bindings.PositionId, error) {
	if outcomeIndex > 1 {
		return "", NewUserInputError("Outcome index must be 0 or 1")
	}
	base, err := parseJSBigInt(string(conditionID) + "00")
	if err != nil {
		return "", err
	}
	base.Or(base, big.NewInt(int64(outcomeIndex)))
	return bindings.ToPositionId(base.String()), nil
}

func parsePositionID(positionID string) (*big.Int, error) {
	value := strings.TrimSpace(positionID)
	if value == "" {
		return nil, NewUserInputError("Position ID must be a uint256 value")
	}
	parsed, err := parseJSBigInt(value)
	if err != nil {
		return nil, NewUserInputError("Position ID must be a uint256 value")
	}
	if parsed.Sign() < 0 || parsed.Cmp(uint256Max()) > 0 {
		return nil, NewUserInputError("Position ID must be a uint256 value")
	}
	return parsed, nil
}

// parseJSBigInt parses an integer string using JavaScript BigInt(...) syntax
// (base 10 by default, 0x/0X hex, 0b/0B binary, 0o/0O octal), rejecting signs when invalid.
func parseJSBigInt(raw string) (*big.Int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, fmt.Errorf("empty integer string")
	}

	negative := false
	switch s[0] {
	case '+':
		s = s[1:]
	case '-':
		negative = true
		s = s[1:]
	}
	if s == "" {
		return nil, fmt.Errorf("invalid integer string: %q", raw)
	}

	base := 10
	digits := s
	if len(s) >= 2 && s[0] == '0' {
		switch s[1] {
		case 'x', 'X':
			if negative {
				return nil, fmt.Errorf("invalid signed prefixed integer: %q", raw)
			}
			base = 16
			digits = s[2:]
		case 'b', 'B':
			if negative {
				return nil, fmt.Errorf("invalid signed prefixed integer: %q", raw)
			}
			base = 2
			digits = s[2:]
		case 'o', 'O':
			if negative {
				return nil, fmt.Errorf("invalid signed prefixed integer: %q", raw)
			}
			base = 8
			digits = s[2:]
		}
	}
	if digits == "" {
		return nil, fmt.Errorf("invalid integer string: %q", raw)
	}
	// Reject underscores or signs inside digits.
	for i := 0; i < len(digits); i++ {
		c := digits[i]
		if c == '_' || c == '+' || c == '-' {
			return nil, fmt.Errorf("invalid integer string: %q", raw)
		}
	}

	v, ok := new(big.Int).SetString(digits, base)
	if !ok {
		return nil, fmt.Errorf("invalid integer string: %q", raw)
	}
	if negative {
		v.Neg(v)
	}
	return v, nil
}

func padUint256Hex(v *big.Int) string {
	h := v.Text(16)
	const targetLen = uint256ByteLength * 2
	if len(h) >= targetLen {
		return h
	}
	return strings.Repeat("0", targetLen-len(h)) + h
}
