package ctf

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

const (
	v2MergeABI  = `[{"inputs":[{"name":"conditionId","type":"bytes31"},{"name":"amount","type":"uint256"}],"name":"merge","outputs":[],"stateMutability":"nonpayable","type":"function"}]`
	ctfMergeABI = `[{"inputs":[{"name":"collateralToken","type":"address"},{"name":"parentCollectionId","type":"bytes32"},{"name":"conditionId","type":"bytes32"},{"name":"partition","type":"uint256[]"},{"name":"amount","type":"uint256"}],"name":"mergePositions","outputs":[],"stateMutability":"nonpayable","type":"function"}]`
)

// parseHexToBytes31 parses a Polymarket V2 condition ID into a 31-byte array.
// It accepts either a 31-byte hex string (62 hex chars) or a 32-byte hex string
// (64 hex chars, as returned by CLOB /sampling-markets) whose trailing byte is
// 0x00, matching Solidity's right-padded bytes31 encoding.
func parseHexToBytes31(s string) ([31]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "0x")
	s = strings.TrimPrefix(s, "0X")
	if s == "" {
		return [31]byte{}, fmt.Errorf("empty hex string")
	}
	raw, err := hex.DecodeString(s)
	if err != nil {
		return [31]byte{}, err
	}
	var out [31]byte
	switch len(raw) {
	case 31:
		copy(out[:], raw)
		return out, nil
	case 32:
		if raw[31] != 0 {
			return [31]byte{}, fmt.Errorf("32-byte v2 condition ID has non-zero trailing byte 0x%02x", raw[31])
		}
		copy(out[:], raw[:31])
		return out, nil
	default:
		return [31]byte{}, fmt.Errorf("v2 condition ID length %d bytes, want 31 or 32", len(raw))
	}
}

// BuildV2MergeCalldata encodes Polymarket V2 Router.merge(bytes31 conditionId, uint256 amount).
// amount is in 6-decimal pUSD/share base units (1 share = 10^6 units).
func BuildV2MergeCalldata(conditionID string, amount *big.Int) ([]byte, error) {
	if amount == nil || amount.Sign() <= 0 {
		return nil, fmt.Errorf("merge amount must be positive, got %v", amount)
	}
	cidBytes, err := parseHexToBytes31(conditionID)
	if err != nil {
		return nil, fmt.Errorf("invalid v2 condition ID: %w", err)
	}
	parsedABI, err := abi.JSON(strings.NewReader(v2MergeABI))
	if err != nil {
		return nil, fmt.Errorf("parse V2 merge ABI: %w", err)
	}
	return parsedABI.Pack("merge", cidBytes, new(big.Int).Set(amount))
}

// BuildCTFMergeCalldata encodes CtfCollateralAdapter / NegRiskCtfCollateralAdapter
// mergePositions(collateralToken, parentCollectionId=0, conditionId, [1, 2], amount).
// amount is in 6-decimal base units (1 share = 10^6 units).
func BuildCTFMergeCalldata(conditionID string, collateralToken common.Address, amount *big.Int) ([]byte, error) {
	if amount == nil || amount.Sign() <= 0 {
		return nil, fmt.Errorf("merge amount must be positive, got %v", amount)
	}
	cidBytes, err := parseHexToBytes32(conditionID)
	if err != nil {
		return nil, fmt.Errorf("invalid condition ID: %w", err)
	}
	parsedABI, err := abi.JSON(strings.NewReader(ctfMergeABI))
	if err != nil {
		return nil, fmt.Errorf("parse CTF merge ABI: %w", err)
	}
	return parsedABI.Pack(
		"mergePositions",
		collateralToken,
		[32]byte{},
		cidBytes,
		[]*big.Int{big.NewInt(1), big.NewInt(2)},
		new(big.Int).Set(amount),
	)
}

// BuildMergeTransaction selects the target contract and encodes merge calldata for
// either Polymarket V2 (version == "v2" -> Router) or CTF v1 (CtfCollateralAdapter
// or NegRiskCtfCollateralAdapter, settling into pUSD).
func BuildMergeTransaction(conditionID, version string, negRisk bool, amount *big.Int) (common.Address, []byte, error) {
	if strings.EqualFold(strings.TrimSpace(version), "v2") {
		data, err := BuildV2MergeCalldata(conditionID, amount)
		if err != nil {
			return common.Address{}, nil, err
		}
		return RouterAddress, data, nil
	}
	target := CtfCollateralAdapterAddress
	if negRisk {
		target = NegRiskCtfCollateralAdapterAddress
	}
	data, err := BuildCTFMergeCalldata(conditionID, PUSDAddress, amount)
	if err != nil {
		return common.Address{}, nil, err
	}
	return target, data, nil
}
