// 翻译自 packages/client/src/abis.ts
//
// 裁剪说明（按阶段 D1 任务范围与依赖闭包）：
//   - 保留 ERC-20 授权/额度/余额、ERC-1155 全权授权/查询/单笔与批量余额、CTF split/merge/redeem、
//     Protocol V2 Router split/merge/redeem/convert/horizontalSplit/horizontalMerge/splitDirectional/mergeDirectional、
//     CombinatorialModule prepareCondition、ProxyFactory proxy 与 Safe multiSend 全部编解码器
//   - 移除本阶段未翻译模块专用的编码器：erc20TransferCall（transfers.ts 未翻译）、
//     authorizeSessionSignerCall / revokeSessionSignerCall（session-keys.ts 未翻译）、
//     perpsDepositCall（perps.ts 未翻译）
package client

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/protocol"
	"github.com/Hermes8905/polymarket-go/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

const (
	bytes31HexLength = 64
	abiJSON          = `[
		{"type":"function","name":"approve","inputs":[{"name":"spender","type":"address"},{"name":"amount","type":"uint256"}],"outputs":[]},
		{"type":"function","name":"allowance","inputs":[{"name":"owner","type":"address"},{"name":"spender","type":"address"}],"outputs":[{"name":"","type":"uint256"}],"stateMutability":"view"},
		{"type":"function","name":"balanceOf","inputs":[{"name":"owner","type":"address"}],"outputs":[{"name":"","type":"uint256"}],"stateMutability":"view"},
		{"type":"function","name":"setApprovalForAll","inputs":[{"name":"operator","type":"address"},{"name":"approved","type":"bool"}],"outputs":[]},
		{"type":"function","name":"isApprovedForAll","inputs":[{"name":"account","type":"address"},{"name":"operator","type":"address"}],"outputs":[{"name":"","type":"bool"}],"stateMutability":"view"},
		{"type":"function","name":"balanceOfBatch","inputs":[{"name":"accounts","type":"address[]"},{"name":"ids","type":"uint256[]"}],"outputs":[{"name":"","type":"uint256[]"}],"stateMutability":"view"},
		{"type":"function","name":"splitPosition","inputs":[{"name":"collateralToken","type":"address"},{"name":"parentCollectionId","type":"bytes32"},{"name":"conditionId","type":"bytes32"},{"name":"partition","type":"uint256[]"},{"name":"amount","type":"uint256"}],"outputs":[]},
		{"type":"function","name":"mergePositions","inputs":[{"name":"collateralToken","type":"address"},{"name":"parentCollectionId","type":"bytes32"},{"name":"conditionId","type":"bytes32"},{"name":"partition","type":"uint256[]"},{"name":"amount","type":"uint256"}],"outputs":[]},
		{"type":"function","name":"redeemPositions","inputs":[{"name":"collateralToken","type":"address"},{"name":"parentCollectionId","type":"bytes32"},{"name":"conditionId","type":"bytes32"},{"name":"indexSets","type":"uint256[]"}],"outputs":[]},
		{"type":"function","name":"split","inputs":[{"name":"conditionId","type":"bytes31"},{"name":"amount","type":"uint256"}],"outputs":[]},
		{"type":"function","name":"convert","inputs":[{"name":"eventId","type":"bytes29"},{"name":"conditionIndex","type":"uint16"},{"name":"amount","type":"uint256"}],"outputs":[]},
		{"type":"function","name":"horizontalSplit","inputs":[{"name":"eventId","type":"bytes29"},{"name":"amount","type":"uint256"}],"outputs":[]},
		{"type":"function","name":"horizontalMerge","inputs":[{"name":"eventId","type":"bytes29"},{"name":"amount","type":"uint256"}],"outputs":[]},
		{"type":"function","name":"merge","inputs":[{"name":"conditionId","type":"bytes31"},{"name":"amount","type":"uint256"}],"outputs":[]},
		{"type":"function","name":"redeem","inputs":[{"name":"conditionId","type":"bytes31"},{"name":"outcomeIndex","type":"uint256"},{"name":"amount","type":"uint256"}],"outputs":[]},
		{"type":"function","name":"mergeDirectional","inputs":[{"name":"eventId","type":"bytes29"},{"name":"lowLine","type":"uint256"},{"name":"highLine","type":"uint256"},{"name":"amount","type":"uint256"}],"outputs":[]},
		{"type":"function","name":"splitDirectional","inputs":[{"name":"eventId","type":"bytes29"},{"name":"lowLine","type":"uint256"},{"name":"highLine","type":"uint256"},{"name":"amount","type":"uint256"}],"outputs":[]},
		{"type":"function","name":"prepareCondition","inputs":[{"name":"legs","type":"uint256[]"}],"outputs":[{"name":"","type":"bytes31"}]},
		{"type":"function","name":"multiSend","inputs":[{"name":"transactions","type":"bytes"}],"outputs":[]},
		{"type":"function","name":"proxy","inputs":[{"name":"calls","type":"tuple[]","components":[{"name":"typeCode","type":"uint8"},{"name":"to","type":"address"},{"name":"value","type":"uint256"},{"name":"data","type":"bytes"}]}],"outputs":[{"name":"","type":"bytes[]"}]}
	]`
	erc1155BalanceOfABIJSON = `[{"type":"function","name":"balanceOf","inputs":[{"name":"account","type":"address"},{"name":"id","type":"uint256"}],"outputs":[{"name":"","type":"uint256"}],"stateMutability":"view"}]`
)

var (
	protocolV2ConditionIDBytes31Pattern = regexp.MustCompile(`^0x[0-9a-fA-F]{62}$`)
	protocolV2ConditionIDBytes32Pattern = regexp.MustCompile(`^0x[0-9a-fA-F]{64}$`)

	parsedOnchainABI        = mustParseABI(abiJSON)
	parsedERC1155BalanceABI = mustParseABI(erc1155BalanceOfABIJSON)
)

func mustParseABI(raw string) abi.ABI {
	parsed, err := abi.JSON(strings.NewReader(raw))
	if err != nil {
		panic(fmt.Sprintf("polymarket-go/client: invalid static ABI: %v", err))
	}
	return parsed
}

// MaxUint256 returns a fresh *big.Int equal to (1<<256) - 1.
func MaxUint256() *big.Int {
	return uint256Max()
}

// Error guards matching packages/client/src/abis.ts.
var (
	Erc20ApprovalCallErrorGuard               = MakeErrorGuard(IsErrorType[*UserInputError]())
	CtfSplitPositionCallErrorGuard            = MakeErrorGuard(IsErrorType[*UserInputError]())
	CtfMergePositionsCallErrorGuard           = MakeErrorGuard(IsErrorType[*UserInputError]())
	CtfRedeemPositionsCallErrorGuard          = MakeErrorGuard(IsErrorType[*UserInputError]())
	RouterConvertCallErrorGuard               = MakeErrorGuard(IsErrorType[*UserInputError]())
	RouterHorizontalSplitCallErrorGuard       = MakeErrorGuard(IsErrorType[*UserInputError]())
	RouterHorizontalMergeCallErrorGuard       = MakeErrorGuard(IsErrorType[*UserInputError]())
	RouterSplitCallErrorGuard                 = MakeErrorGuard(IsErrorType[*UserInputError]())
	RouterMergeCallErrorGuard                 = MakeErrorGuard(IsErrorType[*UserInputError]())
	RouterRedeemCallErrorGuard                = MakeErrorGuard(IsErrorType[*UserInputError]())
	CombinatorialPrepareConditionCallErrGuard = MakeErrorGuard(IsErrorType[*UserInputError]())
)

type proxyCallTuple struct {
	TypeCode uint8
	To       common.Address
	Value    *big.Int
	Data     []byte
}

// Erc20ApprovalCall creates a TransactionCall for ERC-20 approve(address,uint256).
func Erc20ApprovalCall(
	tokenAddress types.EvmAddress,
	spender types.EvmAddress,
	amount *big.Int,
) (TransactionCall, error) {
	validated, err := expectUint256(amount, "Approval amount")
	if err != nil {
		return TransactionCall{}, err
	}
	data, err := packABI(parsedOnchainABI, "approve", spender.CommonAddress(), validated)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   tokenAddress,
	}, nil
}

// Erc20AllowanceCall creates a TransactionCall for ERC-20 allowance(address,address).
func Erc20AllowanceCall(
	tokenAddress types.EvmAddress,
	owner types.EvmAddress,
	spender types.EvmAddress,
) (TransactionCall, error) {
	data, err := packABI(parsedOnchainABI, "allowance", owner.CommonAddress(), spender.CommonAddress())
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   tokenAddress,
	}, nil
}

// DecodeErc20AllowanceResult decodes ABI-encoded uint256 return data from ERC-20 allowance().
func DecodeErc20AllowanceResult(data types.HexString) (*big.Int, error) {
	return decodeSingleUint256(parsedOnchainABI, "allowance", data)
}

// Erc20BalanceOfCall creates a TransactionCall for ERC-20 balanceOf(address).
func Erc20BalanceOfCall(
	tokenAddress types.EvmAddress,
	owner types.EvmAddress,
) (TransactionCall, error) {
	data, err := packABI(parsedOnchainABI, "balanceOf", owner.CommonAddress())
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   tokenAddress,
	}, nil
}

// DecodeErc20BalanceOfResult decodes ABI-encoded uint256 return data from ERC-20 balanceOf().
func DecodeErc20BalanceOfResult(data types.HexString) (*big.Int, error) {
	return decodeSingleUint256(parsedOnchainABI, "balanceOf", data)
}

// Erc1155ApprovalForAllCall creates a TransactionCall for ERC-1155 setApprovalForAll(address,bool).
func Erc1155ApprovalForAllCall(
	tokenAddress types.EvmAddress,
	operator types.EvmAddress,
	approved bool,
) (TransactionCall, error) {
	data, err := packABI(parsedOnchainABI, "setApprovalForAll", operator.CommonAddress(), approved)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   tokenAddress,
	}, nil
}

// Erc1155IsApprovedForAllCall creates a TransactionCall for ERC-1155 isApprovedForAll(address,address).
func Erc1155IsApprovedForAllCall(
	tokenAddress types.EvmAddress,
	owner types.EvmAddress,
	operator types.EvmAddress,
) (TransactionCall, error) {
	data, err := packABI(parsedOnchainABI, "isApprovedForAll", owner.CommonAddress(), operator.CommonAddress())
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   tokenAddress,
	}, nil
}

// DecodeErc1155IsApprovedForAllResult decodes ABI-encoded bool return data from ERC-1155 isApprovedForAll().
func DecodeErc1155IsApprovedForAllResult(data types.HexString) (bool, error) {
	raw, err := decodeHexBytes(data)
	if err != nil {
		return false, err
	}
	values, err := parsedOnchainABI.Unpack("isApprovedForAll", raw)
	if err != nil {
		return false, err
	}
	if len(values) != 1 {
		return false, fmt.Errorf("unexpected isApprovedForAll return count: %d", len(values))
	}
	approved, ok := values[0].(bool)
	if !ok {
		return false, fmt.Errorf("unexpected isApprovedForAll return type: %T", values[0])
	}
	return approved, nil
}

// Erc1155BalanceOfCall creates a TransactionCall for ERC-1155 balanceOf(address,uint256).
func Erc1155BalanceOfCall(
	tokenAddress types.EvmAddress,
	owner types.EvmAddress,
	id bindings.PositionId,
) (TransactionCall, error) {
	parsedID, err := parseJSBigInt(string(id))
	if err != nil {
		return TransactionCall{}, NewUserInputError("Position ID must be a uint256 value", err)
	}
	validatedID, err := expectUint256(parsedID, "Position ID")
	if err != nil {
		return TransactionCall{}, err
	}
	data, err := packABI(parsedERC1155BalanceABI, "balanceOf", owner.CommonAddress(), validatedID)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   tokenAddress,
	}, nil
}

// DecodeErc1155BalanceOfResult decodes ABI-encoded uint256 return data from ERC-1155 balanceOf().
func DecodeErc1155BalanceOfResult(data types.HexString) (*big.Int, error) {
	return decodeSingleUint256(parsedERC1155BalanceABI, "balanceOf", data)
}

// Erc1155BalanceOfBatchCall creates a TransactionCall for ERC-1155 balanceOfBatch(address[],uint256[]).
func Erc1155BalanceOfBatchCall[T ~string](
	tokenAddress types.EvmAddress,
	owner types.EvmAddress,
	ids []T,
) (TransactionCall, error) {
	ownerAddr := owner.CommonAddress()
	accounts := make([]common.Address, len(ids))
	bigIDs := make([]*big.Int, len(ids))
	for i, id := range ids {
		accounts[i] = ownerAddr
		parsedID, err := parseJSBigInt(string(id))
		if err != nil {
			return TransactionCall{}, NewUserInputError("id must be a uint256 value", err)
		}
		validatedID, err := expectUint256(parsedID, "id")
		if err != nil {
			return TransactionCall{}, err
		}
		bigIDs[i] = validatedID
	}
	data, err := packABI(parsedOnchainABI, "balanceOfBatch", accounts, bigIDs)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   tokenAddress,
	}, nil
}

// DecodeErc1155BalanceOfBatchResult decodes ABI-encoded uint256[] return data from ERC-1155 balanceOfBatch().
func DecodeErc1155BalanceOfBatchResult(data types.HexString) ([]*big.Int, error) {
	raw, err := decodeHexBytes(data)
	if err != nil {
		return nil, err
	}
	values, err := parsedOnchainABI.Unpack("balanceOfBatch", raw)
	if err != nil {
		return nil, err
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("unexpected balanceOfBatch return count: %d", len(values))
	}
	balances, ok := values[0].([]*big.Int)
	if !ok {
		return nil, fmt.Errorf("unexpected balanceOfBatch return type: %T", values[0])
	}
	out := make([]*big.Int, len(balances))
	for i, b := range balances {
		if b == nil {
			out[i] = big.NewInt(0)
		} else {
			out[i] = new(big.Int).Set(b)
		}
	}
	return out, nil
}

// CtfSplitPositionCall creates a TransactionCall for splitPosition(address,bytes32,bytes32,uint256[],uint256).
// Works with both the standard and neg-risk collateral adapters.
func CtfSplitPositionCall(
	targetAddress types.EvmAddress,
	collateralTokenAddress types.EvmAddress,
	conditionID bindings.ConditionId,
	amount *big.Int,
) (TransactionCall, error) {
	condBytes, err := parseBytes32ConditionID(conditionID)
	if err != nil {
		return TransactionCall{}, err
	}
	validatedAmount, err := expectUint256(amount, "Split amount")
	if err != nil {
		return TransactionCall{}, err
	}
	data, err := packABI(
		parsedOnchainABI,
		"splitPosition",
		collateralTokenAddress.CommonAddress(),
		[32]byte{},
		condBytes,
		[]*big.Int{big.NewInt(1), big.NewInt(2)},
		validatedAmount,
	)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   targetAddress,
	}, nil
}

// CtfMergePositionsCall creates a TransactionCall for mergePositions(address,bytes32,bytes32,uint256[],uint256).
// Works with both the standard and neg-risk collateral adapters.
func CtfMergePositionsCall(
	targetAddress types.EvmAddress,
	collateralTokenAddress types.EvmAddress,
	conditionID bindings.ConditionId,
	amount *big.Int,
) (TransactionCall, error) {
	condBytes, err := parseBytes32ConditionID(conditionID)
	if err != nil {
		return TransactionCall{}, err
	}
	validatedAmount, err := expectUint256(amount, "Merge amount")
	if err != nil {
		return TransactionCall{}, err
	}
	data, err := packABI(
		parsedOnchainABI,
		"mergePositions",
		collateralTokenAddress.CommonAddress(),
		[32]byte{},
		condBytes,
		[]*big.Int{big.NewInt(1), big.NewInt(2)},
		validatedAmount,
	)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   targetAddress,
	}, nil
}

// CtfRedeemPositionsCall creates a TransactionCall for redeemPositions(address,bytes32,bytes32,uint256[])
// on Conditional Tokens-compatible contracts, including both standard and neg-risk collateral adapters.
func CtfRedeemPositionsCall(
	conditionalTokensAddress types.EvmAddress,
	collateralTokenAddress types.EvmAddress,
	conditionID bindings.ConditionId,
) (TransactionCall, error) {
	condBytes, err := parseBytes32ConditionID(conditionID)
	if err != nil {
		return TransactionCall{}, err
	}
	data, err := packABI(
		parsedOnchainABI,
		"redeemPositions",
		collateralTokenAddress.CommonAddress(),
		[32]byte{},
		condBytes,
		[]*big.Int{big.NewInt(1), big.NewInt(2)},
	)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   conditionalTokensAddress,
	}, nil
}

// RouterConvertCall encodes Router.convert(bytes29 eventId, uint16 conditionIndex, uint256 amount).
func RouterConvertCall(
	routerAddress types.EvmAddress,
	protocolEventID string,
	conditionIndex int,
	amount *big.Int,
) (TransactionCall, error) {
	params, err := ParseUserInput(
		struct {
			eventID string
			idx     int
			amount  *big.Int
		}{protocolEventID, conditionIndex, amount},
		func(in struct {
			eventID string
			idx     int
			amount  *big.Int
		}) (ConvertInput, error) {
			return ParseConvertInput(in.eventID, in.idx, in.amount)
		},
	)
	if err != nil {
		return TransactionCall{}, err
	}
	eventBytes, err := parseBytes29Hex(string(params.ProtocolEventID))
	if err != nil {
		return TransactionCall{}, NewUserInputError(err.Error(), err)
	}
	data, err := packABI(parsedOnchainABI, "convert", eventBytes, params.ConditionIndex, params.Amount)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   routerAddress,
	}, nil
}

// RouterHorizontalSplitCall encodes Router.horizontalSplit(bytes29 eventId, uint256 amount).
func RouterHorizontalSplitCall(
	routerAddress types.EvmAddress,
	protocolEventID string,
	amount *big.Int,
) (TransactionCall, error) {
	params, err := ParseUserInput(
		struct {
			eventID string
			amount  *big.Int
		}{protocolEventID, amount},
		func(in struct {
			eventID string
			amount  *big.Int
		}) (HorizontalOperationInput, error) {
			return ParseHorizontalOperationInput(in.eventID, in.amount)
		},
	)
	if err != nil {
		return TransactionCall{}, err
	}
	eventBytes, err := parseBytes29Hex(string(params.ProtocolEventID))
	if err != nil {
		return TransactionCall{}, NewUserInputError(err.Error(), err)
	}
	data, err := packABI(parsedOnchainABI, "horizontalSplit", eventBytes, params.Amount)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   routerAddress,
	}, nil
}

// RouterHorizontalMergeCall encodes Router.horizontalMerge(bytes29 eventId, uint256 amount).
func RouterHorizontalMergeCall(
	routerAddress types.EvmAddress,
	protocolEventID string,
	amount *big.Int,
) (TransactionCall, error) {
	params, err := ParseUserInput(
		struct {
			eventID string
			amount  *big.Int
		}{protocolEventID, amount},
		func(in struct {
			eventID string
			amount  *big.Int
		}) (HorizontalOperationInput, error) {
			return ParseHorizontalOperationInput(in.eventID, in.amount)
		},
	)
	if err != nil {
		return TransactionCall{}, err
	}
	eventBytes, err := parseBytes29Hex(string(params.ProtocolEventID))
	if err != nil {
		return TransactionCall{}, NewUserInputError(err.Error(), err)
	}
	data, err := packABI(parsedOnchainABI, "horizontalMerge", eventBytes, params.Amount)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   routerAddress,
	}, nil
}

// RouterSplitCall encodes protocol V2 Router.split(bytes31 conditionId, uint256 amount).
func RouterSplitCall[T ~string](
	routerAddress types.EvmAddress,
	conditionID T,
	amount *big.Int,
) (TransactionCall, error) {
	normalized, err := normalizeProtocolV2ConditionID(string(conditionID))
	if err != nil {
		return TransactionCall{}, err
	}
	condBytes, err := parseBytes31Hex(string(normalized))
	if err != nil {
		return TransactionCall{}, NewUserInputError(err.Error(), err)
	}
	validatedAmount, err := expectUint256(amount, "Split amount")
	if err != nil {
		return TransactionCall{}, err
	}
	data, err := packABI(parsedOnchainABI, "split", condBytes, validatedAmount)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   routerAddress,
	}, nil
}

// RouterMergeCall encodes protocol V2 Router.merge(bytes31 conditionId, uint256 amount).
func RouterMergeCall[T ~string](
	routerAddress types.EvmAddress,
	conditionID T,
	amount *big.Int,
) (TransactionCall, error) {
	normalized, err := normalizeProtocolV2ConditionID(string(conditionID))
	if err != nil {
		return TransactionCall{}, err
	}
	condBytes, err := parseBytes31Hex(string(normalized))
	if err != nil {
		return TransactionCall{}, NewUserInputError(err.Error(), err)
	}
	validatedAmount, err := expectUint256(amount, "Merge amount")
	if err != nil {
		return TransactionCall{}, err
	}
	data, err := packABI(parsedOnchainABI, "merge", condBytes, validatedAmount)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   routerAddress,
	}, nil
}

// RouterRedeemCall encodes protocol V2 Router.redeem(bytes31 conditionId, uint256 outcomeIndex, uint256 amount).
func RouterRedeemCall[T ~string](
	routerAddress types.EvmAddress,
	conditionID T,
	outcomeIndex uint8,
	amount *big.Int,
) (TransactionCall, error) {
	normalized, err := normalizeProtocolV2ConditionID(string(conditionID))
	if err != nil {
		return TransactionCall{}, err
	}
	condBytes, err := parseBytes31Hex(string(normalized))
	if err != nil {
		return TransactionCall{}, NewUserInputError(err.Error(), err)
	}
	if outcomeIndex != 0 && outcomeIndex != 1 {
		return TransactionCall{}, NewUserInputError("Protocol v2 outcome index must be 0 or 1")
	}
	validatedAmount, err := expectUint256(amount, "Redeem amount")
	if err != nil {
		return TransactionCall{}, err
	}
	data, err := packABI(parsedOnchainABI, "redeem", condBytes, big.NewInt(int64(outcomeIndex)), validatedAmount)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   routerAddress,
	}, nil
}

// RouterMergeDirectionalCall encodes Router.mergeDirectional(bytes29 eventId, uint256 lowLine, uint256 highLine, uint256 amount).
func RouterMergeDirectionalCall(
	routerAddress types.EvmAddress,
	eventID protocol.DirectionalEventId,
	lowLine uint16,
	highLine uint16,
	amount *big.Int,
) (TransactionCall, error) {
	eventBytes, err := parseBytes29Hex(string(eventID))
	if err != nil {
		return TransactionCall{}, NewUserInputError(err.Error(), err)
	}
	validatedAmount, err := expectUint256(amount, "Merge amount")
	if err != nil {
		return TransactionCall{}, err
	}
	data, err := packABI(
		parsedOnchainABI,
		"mergeDirectional",
		eventBytes,
		big.NewInt(int64(lowLine)),
		big.NewInt(int64(highLine)),
		validatedAmount,
	)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   routerAddress,
	}, nil
}

// RouterSplitDirectionalCall encodes Router.splitDirectional(bytes29 eventId, uint256 lowLine, uint256 highLine, uint256 amount).
func RouterSplitDirectionalCall(
	routerAddress types.EvmAddress,
	eventID protocol.DirectionalEventId,
	lowLine uint16,
	highLine uint16,
	amount *big.Int,
) (TransactionCall, error) {
	eventBytes, err := parseBytes29Hex(string(eventID))
	if err != nil {
		return TransactionCall{}, NewUserInputError(err.Error(), err)
	}
	validatedAmount, err := expectUint256(amount, "Split amount")
	if err != nil {
		return TransactionCall{}, err
	}
	data, err := packABI(
		parsedOnchainABI,
		"splitDirectional",
		eventBytes,
		big.NewInt(int64(lowLine)),
		big.NewInt(int64(highLine)),
		validatedAmount,
	)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   routerAddress,
	}, nil
}

// CombinatorialPrepareConditionCall encodes CombinatorialModule.prepareCondition(uint256[] legs).
func CombinatorialPrepareConditionCall(
	combinatorialModuleAddress types.EvmAddress,
	legs CanonicalComboLegs,
) (TransactionCall, error) {
	validatedLegs := make([]*big.Int, len(legs))
	for i, leg := range legs {
		v, err := expectUint256(leg, "Leg position ID")
		if err != nil {
			return TransactionCall{}, err
		}
		validatedLegs[i] = v
	}
	data, err := packABI(parsedOnchainABI, "prepareCondition", validatedLegs)
	if err != nil {
		return TransactionCall{}, err
	}
	return TransactionCall{
		Data: data,
		To:   combinatorialModuleAddress,
	}, nil
}

// EncodeProxyCall encodes ProxyFactory.proxy((uint8 typeCode, address to, uint256 value, bytes data)[] calls)
// with typeCode = 1 (Call).
func EncodeProxyCall(calls []TransactionCall) (types.HexString, error) {
	tuples := make([]proxyCallTuple, len(calls))
	for i, call := range calls {
		rawData, err := decodeHexBytes(call.Data)
		if err != nil {
			return "", NewUserInputError(fmt.Sprintf("invalid call[%d] data: %v", i, err), err)
		}
		val := big.NewInt(0)
		if call.Value != nil {
			val, err = expectUint256(call.Value, "Call value")
			if err != nil {
				return "", err
			}
		}
		tuples[i] = proxyCallTuple{
			TypeCode: 1,
			To:       call.To.CommonAddress(),
			Value:    val,
			Data:     rawData,
		}
	}
	return packABI(parsedOnchainABI, "proxy", tuples)
}

// EncodeSafeMultisendCall packs calls into Gnosis Safe MultiSend format and ABI-encodes multiSend(bytes).
func EncodeSafeMultisendCall(calls []TransactionCall) (types.HexString, error) {
	var packed []byte
	for i, call := range calls {
		entry, err := encodeSafeMultisendTransaction(call)
		if err != nil {
			return "", fmt.Errorf("encode multisend call[%d]: %w", i, err)
		}
		packed = append(packed, entry...)
	}
	if packed == nil {
		packed = []byte{}
	}
	return packABI(parsedOnchainABI, "multiSend", packed)
}

func encodeSafeMultisendTransaction(call TransactionCall) ([]byte, error) {
	rawData, err := decodeHexBytes(call.Data)
	if err != nil {
		return nil, err
	}
	val := big.NewInt(0)
	if call.Value != nil {
		val, err = expectUint256(call.Value, "Call value")
		if err != nil {
			return nil, err
		}
	}

	// Packed layout: uint8(0) || address(20B) || uint256(value, 32B) || uint256(len(data), 32B) || data
	buf := make([]byte, 0, 1+20+32+32+len(rawData))
	buf = append(buf, 0)
	buf = append(buf, call.To.CommonAddress().Bytes()...)

	var valBytes [32]byte
	val.FillBytes(valBytes[:])
	buf = append(buf, valBytes[:]...)

	var lenBytes [32]byte
	big.NewInt(int64(len(rawData))).FillBytes(lenBytes[:])
	buf = append(buf, lenBytes[:]...)

	buf = append(buf, rawData...)
	return buf, nil
}

func expectUint256(value *big.Int, label string) (*big.Int, error) {
	if value == nil || value.Sign() < 0 {
		return nil, NewUserInputError(fmt.Sprintf("%s must be non-negative", label))
	}
	if value.Cmp(uint256Max()) > 0 {
		return nil, NewUserInputError(fmt.Sprintf("%s exceeds uint256 range", label))
	}
	return new(big.Int).Set(value), nil
}

func normalizeProtocolV2ConditionID(conditionID string) (types.HexString, error) {
	if protocolV2ConditionIDBytes31Pattern.MatchString(conditionID) {
		return types.HexString(strings.ToLower(conditionID)), nil
	}
	if protocolV2ConditionIDBytes32Pattern.MatchString(conditionID) {
		normalized := strings.ToLower(conditionID)
		if strings.HasSuffix(normalized, "00") || strings.HasSuffix(normalized, "01") {
			return types.HexString(normalized[:bytes31HexLength]), nil
		}
	}
	return "", NewUserInputError("Protocol v2 condition ID must be bytes31, or bytes32 with a binary outcome byte")
}

func parseBytes32ConditionID(conditionID bindings.ConditionId) ([32]byte, error) {
	parsed, err := parseBytes32Hex("conditionId", types.HexString(conditionID))
	if err != nil {
		return [32]byte{}, NewUserInputError(err.Error(), err)
	}
	return parsed, nil
}

func parseBytes31Hex(value string) ([31]byte, error) {
	var out [31]byte
	if !types.IsHexString(value) || len(value) != 64 {
		return out, fmt.Errorf("expected 31-byte hex string, got %q", value)
	}
	b, err := hex.DecodeString(value[2:])
	if err != nil {
		return out, err
	}
	copy(out[:], b)
	return out, nil
}

func parseBytes29Hex(value string) ([29]byte, error) {
	var out [29]byte
	if !types.IsHexString(value) || len(value) != 60 {
		return out, fmt.Errorf("expected 29-byte hex string, got %q", value)
	}
	b, err := hex.DecodeString(value[2:])
	if err != nil {
		return out, err
	}
	copy(out[:], b)
	return out, nil
}

func decodeHexBytes(value types.HexString) ([]byte, error) {
	s := string(value)
	if !strings.HasPrefix(s, "0x") {
		return nil, fmt.Errorf("expected 0x-prefixed hex string, got %q", s)
	}
	hexPart := s[2:]
	if len(hexPart) == 0 {
		return []byte{}, nil
	}
	if len(hexPart)%2 != 0 {
		return nil, fmt.Errorf("hex string must have even length: %q", s)
	}
	return hex.DecodeString(hexPart)
}

func packABI(parsed abi.ABI, method string, args ...any) (types.HexString, error) {
	encoded, err := parsed.Pack(method, args...)
	if err != nil {
		return "", err
	}
	return types.HexString("0x" + hex.EncodeToString(encoded)), nil
}

func decodeSingleUint256(parsed abi.ABI, method string, data types.HexString) (*big.Int, error) {
	raw, err := decodeHexBytes(data)
	if err != nil {
		return nil, err
	}
	values, err := parsed.Unpack(method, raw)
	if err != nil {
		return nil, err
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("unexpected %s return count: %d", method, len(values))
	}
	val, ok := values[0].(*big.Int)
	if !ok {
		return nil, fmt.Errorf("unexpected %s return type: %T", method, values[0])
	}
	if val == nil {
		return big.NewInt(0), nil
	}
	return new(big.Int).Set(val), nil
}
