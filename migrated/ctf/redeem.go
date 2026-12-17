package ctf

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

const ctfRedeemABI = `[{"inputs":[{"name":"collateralToken","type":"address"},{"name":"parentCollectionId","type":"bytes32"},{"name":"conditionId","type":"bytes32"},{"name":"indexSets","type":"uint256[]"}],"name":"redeemPositions","outputs":[],"stateMutability":"nonpayable","type":"function"}]`

const negRiskRedeemABI = `[{"inputs":[{"name":"_conditionId","type":"bytes32"},{"name":"_amounts","type":"uint256[]"}],"name":"redeemPositions","outputs":[],"stateMutability":"nonpayable","type":"function"}]`

const v2RedeemABI = `[{"inputs":[{"name":"conditionId","type":"bytes31"},{"name":"outcomeIndex","type":"uint256"},{"name":"amount","type":"uint256"}],"name":"redeem","outputs":[],"stateMutability":"nonpayable","type":"function"}]`

func parseHexToBytes32(s string) ([32]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "0x")
	s = strings.TrimPrefix(s, "0X")
	if s == "" {
		return [32]byte{}, fmt.Errorf("empty hex string")
	}
	if len(s) > 64 {
		return [32]byte{}, fmt.Errorf("hex string length %d exceeds 32 bytes", len(s))
	}
	if len(s) < 64 {
		s = strings.Repeat("0", 64-len(s)) + s
	}
	var result [32]byte
	bytes, err := hex.DecodeString(s)
	if err != nil {
		return result, err
	}
	copy(result[:], bytes)
	return result, nil
}

// BuildCTFRedeemCalldata encodes ConditionalTokens / CtfCollateralAdapter
// redeemPositions(collateralToken, parentCollectionId=0, conditionId, [1, 2]).
// ConditionalTokens redeems the caller's full ERC-1155 balance for both outcomes,
// so no explicit amount parameter exists.
func BuildCTFRedeemCalldata(conditionID string, collateralToken common.Address) ([]byte, error) {
	parsedABI, err := abi.JSON(strings.NewReader(ctfRedeemABI))
	if err != nil {
		return nil, fmt.Errorf("parse CTF ABI: %w", err)
	}

	cidBytes, err := parseHexToBytes32(conditionID)
	if err != nil {
		return nil, fmt.Errorf("invalid condition ID: %w", err)
	}

	return parsedABI.Pack(
		"redeemPositions",
		collateralToken,
		[32]byte{},
		cidBytes,
		[]*big.Int{big.NewInt(1), big.NewInt(2)},
	)
}

// BuildNegRiskRedeemCalldata encodes NegRiskAdapter.redeemPositions(_conditionId, _amounts).
//
// NegRiskAdapter transfers ERC-1155 conditional tokens from msg.sender via
// ctf.safeBatchTransferFrom(msg.sender, address(this), [yesPosId, noPosId], _amounts, "")
// before redeeming and unwrapping WrappedCollateral (USDC.e, 6 decimals).
// Accordingly:
//   - outcomeIndex must be 0 (YES) or 1 (NO);
//   - amount must be strictly positive in 6-decimal ERC-1155 base units (1 share = 10^6 units).
func BuildNegRiskRedeemCalldata(conditionID string, outcomeIndex int, amount *big.Int) ([]byte, error) {
	if outcomeIndex < 0 || outcomeIndex >= 2 {
		return nil, fmt.Errorf("outcome index %d out of range [0, 1]", outcomeIndex)
	}
	if amount == nil || amount.Sign() <= 0 {
		return nil, fmt.Errorf("redeem amount must be positive, got %v", amount)
	}

	parsedABI, err := abi.JSON(strings.NewReader(negRiskRedeemABI))
	if err != nil {
		return nil, fmt.Errorf("parse NegRisk ABI: %w", err)
	}

	cidBytes, err := parseHexToBytes32(conditionID)
	if err != nil {
		return nil, fmt.Errorf("invalid condition ID: %w", err)
	}

	amounts := []*big.Int{big.NewInt(0), big.NewInt(0)}
	amounts[outcomeIndex] = new(big.Int).Set(amount)

	return parsedABI.Pack("redeemPositions", cidBytes, amounts)
}

// BuildV2RedeemCalldata encodes Polymarket Protocol V2 Router.redeem(bytes31 conditionId,
// uint256 outcomeIndex, uint256 amount).
//
// Each call redeems a single outcome position:
//   - conditionID must be a 31-byte hex string or a 32-byte hex string with a 0x00 trailing byte;
//   - outcomeIndex must be 0 (YES) or 1 (NO);
//   - amount must be strictly positive in 6-decimal base units (1 share = 10^6 units).
func BuildV2RedeemCalldata(conditionID string, outcomeIndex int, amount *big.Int) ([]byte, error) {
	if outcomeIndex < 0 || outcomeIndex >= 2 {
		return nil, fmt.Errorf("outcome index %d out of range [0, 1]", outcomeIndex)
	}
	if amount == nil || amount.Sign() <= 0 {
		return nil, fmt.Errorf("redeem amount must be positive, got %v", amount)
	}

	cidBytes, err := parseHexToBytes31(conditionID)
	if err != nil {
		return nil, fmt.Errorf("invalid v2 condition ID: %w", err)
	}

	parsedABI, err := abi.JSON(strings.NewReader(v2RedeemABI))
	if err != nil {
		return nil, fmt.Errorf("parse V2 redeem ABI: %w", err)
	}

	return parsedABI.Pack(
		"redeem",
		cidBytes,
		big.NewInt(int64(outcomeIndex)),
		new(big.Int).Set(amount),
	)
}
