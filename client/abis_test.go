package client

import (
	"encoding/hex"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/types"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestRouterNegRiskABIHelpers(t *testing.T) {
	router := ProductionProtocolV2Router
	eventID := "0x0211111111111111111111111111111111000300000000000000000000"
	amount := big.NewInt(1_000_000)

	convertCall, err := RouterConvertCall(router, eventID, 3, amount)
	if err != nil {
		t.Fatalf("RouterConvertCall: %v", err)
	}
	if convertCall.To != router {
		t.Fatalf("got to=%s, want %s", convertCall.To, router)
	}
	paddedConvertCall, err := RouterConvertCall(router, eventID+"000000", 3, amount)
	if err != nil {
		t.Fatalf("RouterConvertCall(padded): %v", err)
	}
	if paddedConvertCall != convertCall {
		t.Fatalf("padded eventId call mismatch:\ngot:  %s\nwant: %s", paddedConvertCall.Data, convertCall.Data)
	}

	hSplit, err := RouterHorizontalSplitCall(router, eventID, amount)
	if err != nil {
		t.Fatalf("RouterHorizontalSplitCall: %v", err)
	}
	hSplitPadded, err := RouterHorizontalSplitCall(router, eventID+"000000", amount)
	if err != nil || hSplitPadded != hSplit {
		t.Fatalf("RouterHorizontalSplitCall padded mismatch: err=%v", err)
	}

	hMerge, err := RouterHorizontalMergeCall(router, eventID, amount)
	if err != nil {
		t.Fatalf("RouterHorizontalMergeCall: %v", err)
	}
	hMergePadded, err := RouterHorizontalMergeCall(router, eventID+"000000", amount)
	if err != nil || hMergePadded != hMerge {
		t.Fatalf("RouterHorizontalMergeCall padded mismatch: err=%v", err)
	}

	// Reject invalid neg-risk event IDs.
	invalidIDs := []string{
		"123",
		eventID + "000001",
		eventID + "000100",
		eventID + "010000",
		strings.Replace(eventID, "0x02", "0x01", 1),
		"0x0211111111111111111111111111111111000300000000000000010000",
		"0x0211111111111111111111111111111111000100000000000000000000",
	}
	for _, bad := range invalidIDs {
		if _, err := RouterConvertCall(router, bad, 0, big.NewInt(1)); !RouterConvertCallErrorGuard.IsError(err) {
			t.Fatalf("expected UserInputError for convert(%q), got %v", bad, err)
		}
		if _, err := RouterHorizontalSplitCall(router, bad, big.NewInt(1)); !RouterHorizontalSplitCallErrorGuard.IsError(err) {
			t.Fatalf("expected UserInputError for horizontalSplit(%q), got %v", bad, err)
		}
		if _, err := RouterHorizontalMergeCall(router, bad, big.NewInt(1)); !RouterHorizontalMergeCallErrorGuard.IsError(err) {
			t.Fatalf("expected UserInputError for horizontalMerge(%q), got %v", bad, err)
		}
	}

	// Condition index boundary checks (arity = 3 -> 0..3 allowed, -1 / 4 / 65536 rejected).
	for _, idx := range []int{-1, 4, 65536} {
		if _, err := RouterConvertCall(router, eventID, idx, big.NewInt(1)); !RouterConvertCallErrorGuard.IsError(err) {
			t.Fatalf("expected UserInputError for index %d, got %v", idx, err)
		}
	}

	// Max uint16 index & max uint256 amount.
	largestEventID := "0x0211111111111111111111111111111111ffff000000000000000000ff"
	if _, err := RouterConvertCall(router, largestEventID, 65535, MaxUint256()); err != nil {
		t.Fatalf("expected max uint16/uint256 convert to succeed: %v", err)
	}

	// Reject 0, negative, and 2^256 amounts.
	overflow := new(big.Int).Lsh(big.NewInt(1), 256)
	for _, badAmt := range []*big.Int{nil, big.NewInt(0), big.NewInt(-1), overflow} {
		if _, err := RouterConvertCall(router, eventID, 0, badAmt); !RouterConvertCallErrorGuard.IsError(err) {
			t.Fatalf("expected UserInputError for convert amount=%v", badAmt)
		}
	}
}

func TestRouterV2ConditionNormalization(t *testing.T) {
	router := ProductionProtocolV2Router
	for _, base := range []string{
		"0x012def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000",
		"0x022def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000",
		"0x032def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000",
	} {
		for _, suffix := range []string{"00", "01"} {
			c1, err := RouterSplitCall(router, bindings.ConditionId(base), big.NewInt(1))
			if err != nil {
				t.Fatalf("RouterSplitCall(%s): %v", base, err)
			}
			c2, err := RouterSplitCall(router, bindings.ConditionId(base+suffix), big.NewInt(1))
			if err != nil || c1 != c2 {
				t.Fatalf("RouterSplitCall normalization failed for suffix %s: err=%v", suffix, err)
			}

			m1, err := RouterMergeCall(router, bindings.ConditionId(base), big.NewInt(1))
			if err != nil {
				t.Fatalf("RouterMergeCall(%s): %v", base, err)
			}
			m2, err := RouterMergeCall(router, bindings.ConditionId(base+suffix), big.NewInt(1))
			if err != nil || m1 != m2 {
				t.Fatalf("RouterMergeCall normalization failed for suffix %s: err=%v", suffix, err)
			}

			r1, err := RouterRedeemCall(router, bindings.ConditionId(base), 1, big.NewInt(1))
			if err != nil {
				t.Fatalf("RouterRedeemCall(%s): %v", base, err)
			}
			r2, err := RouterRedeemCall(router, bindings.ConditionId(base+suffix), 1, big.NewInt(1))
			if err != nil || r1 != r2 {
				t.Fatalf("RouterRedeemCall normalization failed for suffix %s: err=%v", suffix, err)
			}
		}

		// Non-binary trailing byte 0x02 must fail.
		if _, err := RouterMergeCall(router, bindings.ConditionId(base+"02"), big.NewInt(1)); err == nil {
			t.Fatalf("expected error for non-binary outcome byte 0x02")
		}
	}

	// Outcome index other than 0 or 1 must fail.
	if _, err := RouterRedeemCall(router, bindings.ConditionId("0x012def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000"), 2, big.NewInt(1)); err == nil {
		t.Fatal("expected error for outcomeIndex=2")
	}
}

func TestERC20AndERC1155EncodersDecoders(t *testing.T) {
	token := ProductionCollateralToken
	owner := types.EvmAddress("0x1111111111111111111111111111111111111111")
	spender := ProductionStandardExchange

	approveCall, err := Erc20ApprovalCall(token, spender, MaxUint256())
	if err != nil {
		t.Fatalf("Erc20ApprovalCall: %v", err)
	}
	if !strings.HasPrefix(string(approveCall.Data), "0x095ea7b3") {
		t.Fatalf("unexpected approve selector: %s", approveCall.Data[:10])
	}
	if _, err := Erc20ApprovalCall(token, spender, big.NewInt(-1)); err == nil {
		t.Fatal("expected error for negative approval amount")
	}

	// Decode ERC-20 allowance & balanceOf return values.
	encodedAmt := make([]byte, 32)
	big.NewInt(123456789).FillBytes(encodedAmt)
	amtHex := types.HexString("0x" + hex.EncodeToString(encodedAmt))
	gotAllow, err := DecodeErc20AllowanceResult(amtHex)
	if err != nil || gotAllow.Cmp(big.NewInt(123456789)) != 0 {
		t.Fatalf("DecodeErc20AllowanceResult = (%v, %v)", gotAllow, err)
	}
	gotBal, err := DecodeErc20BalanceOfResult(amtHex)
	if err != nil || gotBal.Cmp(big.NewInt(123456789)) != 0 {
		t.Fatalf("DecodeErc20BalanceOfResult = (%v, %v)", gotBal, err)
	}

	// ERC-1155 setApprovalForAll selector 0xa22cb465.
	setApp, err := Erc1155ApprovalForAllCall(ProductionConditionalTokens, spender, true)
	if err != nil || !strings.HasPrefix(string(setApp.Data), "0xa22cb465") {
		t.Fatalf("unexpected setApprovalForAll: %+v, err=%v", setApp, err)
	}

	// Decode ERC-1155 isApprovedForAll bool.
	trueWord := make([]byte, 32)
	trueWord[31] = 1
	approved, err := DecodeErc1155IsApprovedForAllResult(types.HexString("0x" + hex.EncodeToString(trueWord)))
	if err != nil || !approved {
		t.Fatalf("DecodeErc1155IsApprovedForAllResult = (%v, %v)", approved, err)
	}

	// ERC-1155 balanceOf & balanceOfBatch round-trip decode.
	if _, err := Erc1155BalanceOfCall(ProductionPositionManager, owner, bindings.ToPositionId("42")); err != nil {
		t.Fatalf("Erc1155BalanceOfCall: %v", err)
	}
	gotSingle, err := DecodeErc1155BalanceOfResult(amtHex)
	if err != nil || gotSingle.Cmp(big.NewInt(123456789)) != 0 {
		t.Fatalf("DecodeErc1155BalanceOfResult = (%v, %v)", gotSingle, err)
	}

	batchCall, err := Erc1155BalanceOfBatchCall(ProductionConditionalTokens, owner, []bindings.TokenId{"100", "200"})
	if err != nil || !strings.HasPrefix(string(batchCall.Data), "0x4e1273f4") {
		t.Fatalf("unexpected balanceOfBatch: %+v, err=%v", batchCall, err)
	}
	packedBatchOut, err := parsedOnchainABI.Methods["balanceOfBatch"].Outputs.Pack([]*big.Int{big.NewInt(500), big.NewInt(750)})
	if err != nil {
		t.Fatalf("pack batch outputs: %v", err)
	}
	gotBatch, err := DecodeErc1155BalanceOfBatchResult(types.HexString("0x" + hex.EncodeToString(packedBatchOut)))
	if err != nil || len(gotBatch) != 2 || gotBatch[0].Cmp(big.NewInt(500)) != 0 || gotBatch[1].Cmp(big.NewInt(750)) != 0 {
		t.Fatalf("DecodeErc1155BalanceOfBatchResult = (%v, %v)", gotBatch, err)
	}
}

func TestEncodeProxyAndSafeMultisendCalls(t *testing.T) {
	c1 := TransactionCall{
		To:   types.EvmAddress("0x1111111111111111111111111111111111111111"),
		Data: types.HexString("0xdeadbeef"),
	}
	c2 := TransactionCall{
		To:    types.EvmAddress("0x2222222222222222222222222222222222222222"),
		Data:  types.HexString("0xabcdef"),
		Value: big.NewInt(42),
	}

	// Verify ProxyFactory.proxy selector matches keccak256("proxy((uint8,address,uint256,bytes)[])")[:4].
	wantProxySel := "0x" + hex.EncodeToString(crypto.Keccak256([]byte("proxy((uint8,address,uint256,bytes)[])"))[:4])
	proxyHex, err := EncodeProxyCall([]TransactionCall{c1, c2})
	if err != nil {
		t.Fatalf("EncodeProxyCall: %v", err)
	}
	if !strings.HasPrefix(string(proxyHex), wantProxySel) {
		t.Fatalf("proxy selector mismatch: got %s, want %s", proxyHex[:10], wantProxySel)
	}

	// Verify Safe multiSend selector 0x8d80ff0a and unpacked packed-transaction payload.
	multiHex, err := EncodeSafeMultisendCall([]TransactionCall{c1, c2})
	if err != nil {
		t.Fatalf("EncodeSafeMultisendCall: %v", err)
	}
	if !strings.HasPrefix(string(multiHex), "0x8d80ff0a") {
		t.Fatalf("multiSend selector mismatch: got %s", multiHex[:10])
	}
	rawBytes, err := hex.DecodeString(string(multiHex)[10:])
	if err != nil {
		t.Fatalf("decode multiSend args: %v", err)
	}
	unpacked, err := parsedOnchainABI.Methods["multiSend"].Inputs.Unpack(rawBytes)
	if err != nil || len(unpacked) != 1 {
		t.Fatalf("unpack multiSend: %v", err)
	}
	packedTxs, ok := unpacked[0].([]byte)
	if !ok {
		t.Fatalf("unexpected unpacked type %T", unpacked[0])
	}
	// Entry 1: 1 + 20 + 32 + 32 + 4 = 89 bytes; Entry 2: 1 + 20 + 32 + 32 + 3 = 88 bytes -> total 177 bytes.
	if len(packedTxs) != 177 {
		t.Fatalf("packed multiSend len = %d, want 177", len(packedTxs))
	}
	if packedTxs[0] != 0 || common.BytesToAddress(packedTxs[1:21]) != c1.To.CommonAddress() {
		t.Fatalf("unexpected first entry header")
	}
	if packedTxs[89] != 0 || common.BytesToAddress(packedTxs[90:110]) != c2.To.CommonAddress() {
		t.Fatalf("unexpected second entry header")
	}
	val2 := new(big.Int).SetBytes(packedTxs[110:142])
	if val2.Cmp(big.NewInt(42)) != 0 {
		t.Fatalf("entry 2 value = %v, want 42", val2)
	}

	// Empty multisend encodes empty bytes cleanly.
	emptyMulti, err := EncodeSafeMultisendCall(nil)
	if err != nil || !strings.HasPrefix(string(emptyMulti), "0x8d80ff0a") {
		t.Fatalf("empty EncodeSafeMultisendCall failed: %v", err)
	}

	// Negative call value returns UserInputError.
	badCall := TransactionCall{To: c1.To, Data: c1.Data, Value: big.NewInt(-1)}
	if _, err := EncodeProxyCall([]TransactionCall{badCall}); err == nil {
		t.Fatal("expected error for negative call value")
	} else {
		var uie *UserInputError
		if !errors.As(err, &uie) {
			t.Fatalf("expected *UserInputError, got %T", err)
		}
	}
}
