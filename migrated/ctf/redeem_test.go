package ctf

import (
	"encoding/hex"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

func TestBuildCTFRedeemCalldataGoldenAndRoundTrip(t *testing.T) {
	t.Parallel()

	parsedABI, err := abi.JSON(strings.NewReader(ctfRedeemABI))
	if err != nil {
		t.Fatalf("parse CTF redeem ABI: %v", err)
	}
	method := parsedABI.Methods["redeemPositions"]
	if gotSel := hex.EncodeToString(method.ID); gotSel != "01b7037c" {
		t.Fatalf("redeemPositions selector = %s, want 01b7037c", gotSel)
	}

	const cid = "0xf98ad3984e5895f055bb7ad61b809bef651a7a0bd7fbe087c1c5479e0c24cb46"
	usdcAddr := common.HexToAddress("0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174")

	cases := []struct {
		name            string
		collateralToken common.Address
		wantGolden      string
	}{
		{
			name:            "usdc_direct_ctf",
			collateralToken: usdcAddr,
			wantGolden: "01b7037c" +
				"0000000000000000000000002791bca1f2de4661ed88a30c99a7a9449aa84174" +
				"0000000000000000000000000000000000000000000000000000000000000000" +
				"f98ad3984e5895f055bb7ad61b809bef651a7a0bd7fbe087c1c5479e0c24cb46" +
				"0000000000000000000000000000000000000000000000000000000000000080" +
				"0000000000000000000000000000000000000000000000000000000000000002" +
				"0000000000000000000000000000000000000000000000000000000000000001" +
				"0000000000000000000000000000000000000000000000000000000000000002",
		},
		{
			name:            "pusd_collateral_adapter",
			collateralToken: PUSDAddress,
			wantGolden: "01b7037c" +
				"000000000000000000000000c011a7e12a19f7b1f670d46f03b03f3342e82dfb" +
				"0000000000000000000000000000000000000000000000000000000000000000" +
				"f98ad3984e5895f055bb7ad61b809bef651a7a0bd7fbe087c1c5479e0c24cb46" +
				"0000000000000000000000000000000000000000000000000000000000000080" +
				"0000000000000000000000000000000000000000000000000000000000000002" +
				"0000000000000000000000000000000000000000000000000000000000000001" +
				"0000000000000000000000000000000000000000000000000000000000000002",
		},
	}

	wantCID, err := parseHexToBytes32(cid)
	if err != nil {
		t.Fatalf("parseHexToBytes32: %v", err)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			calldata, err := BuildCTFRedeemCalldata(cid, tc.collateralToken)
			if err != nil {
				t.Fatalf("BuildCTFRedeemCalldata() error: %v", err)
			}
			if gotHex := hex.EncodeToString(calldata); gotHex != tc.wantGolden {
				t.Fatalf("calldata mismatch:\n got: %s\nwant: %s", gotHex, tc.wantGolden)
			}

			decoded, err := method.Inputs.Unpack(calldata[4:])
			if err != nil {
				t.Fatalf("Unpack() error: %v", err)
			}
			if len(decoded) != 4 {
				t.Fatalf("expected 4 decoded args, got %d", len(decoded))
			}
			if gotToken, ok := decoded[0].(common.Address); !ok || gotToken != tc.collateralToken {
				t.Fatalf("decoded collateralToken = %v, want %s", decoded[0], tc.collateralToken.Hex())
			}
			if gotParent, ok := decoded[1].([32]byte); !ok || gotParent != ([32]byte{}) {
				t.Fatalf("decoded parentCollectionId = %x, want zero", decoded[1])
			}
			if gotCID, ok := decoded[2].([32]byte); !ok || gotCID != wantCID {
				t.Fatalf("decoded conditionId = %x, want %x", decoded[2], wantCID)
			}
			gotIndexSets, ok := decoded[3].([]*big.Int)
			if !ok || len(gotIndexSets) != 2 || gotIndexSets[0].Cmp(big.NewInt(1)) != 0 || gotIndexSets[1].Cmp(big.NewInt(2)) != 0 {
				t.Fatalf("decoded indexSets = %v, want [1, 2]", decoded[3])
			}
		})
	}
}

func TestBuildCTFRedeemCalldataRejectsInvalidConditionID(t *testing.T) {
	t.Parallel()

	for _, cid := range []string{"", "0x" + strings.Repeat("aa", 33), "not-hex"} {
		if calldata, err := BuildCTFRedeemCalldata(cid, PUSDAddress); err == nil {
			t.Fatalf("BuildCTFRedeemCalldata(%q) expected error, got %x", cid, calldata)
		}
	}
}

func TestBuildNegRiskRedeemCalldataGoldenAndRoundTrip(t *testing.T) {
	t.Parallel()

	parsedABI, err := abi.JSON(strings.NewReader(negRiskRedeemABI))
	if err != nil {
		t.Fatalf("parse ABI: %v", err)
	}
	method := parsedABI.Methods["redeemPositions"]

	cases := []struct {
		name         string
		conditionID  string
		outcomeIndex int
		amount       *big.Int
		wantGolden   string
		wantAmounts  [2]*big.Int
	}{
		{
			name:         "outcome_0_yes_10.5_shares",
			conditionID:  "0x69aeb202063d522a2138eea4af2b246ded0b5f0a369e3533844d3c3a91126b7a",
			outcomeIndex: 0,
			amount:       big.NewInt(10_500_000),
			wantGolden: "dbeccb23" +
				"69aeb202063d522a2138eea4af2b246ded0b5f0a369e3533844d3c3a91126b7a" +
				"0000000000000000000000000000000000000000000000000000000000000040" +
				"0000000000000000000000000000000000000000000000000000000000000002" +
				"0000000000000000000000000000000000000000000000000000000000a037a0" +
				"0000000000000000000000000000000000000000000000000000000000000000",
			wantAmounts: [2]*big.Int{big.NewInt(10_500_000), big.NewInt(0)},
		},
		{
			name:         "outcome_1_no_29419.71_shares",
			conditionID:  "0x2717d2d6259b48059d6a329e83fb390fe6ebbfabcaa856ea322e29ad959480c1",
			outcomeIndex: 1,
			amount:       big.NewInt(29_419_710_000),
			wantGolden: "dbeccb23" +
				"2717d2d6259b48059d6a329e83fb390fe6ebbfabcaa856ea322e29ad959480c1" +
				"0000000000000000000000000000000000000000000000000000000000000040" +
				"0000000000000000000000000000000000000000000000000000000000000002" +
				"0000000000000000000000000000000000000000000000000000000000000000" +
				"00000000000000000000000000000000000000000000000000000006d98d2630",
			wantAmounts: [2]*big.Int{big.NewInt(0), big.NewInt(29_419_710_000)},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			calldata, err := BuildNegRiskRedeemCalldata(tc.conditionID, tc.outcomeIndex, tc.amount)
			if err != nil {
				t.Fatalf("BuildNegRiskRedeemCalldata() error: %v", err)
			}

			gotHex := hex.EncodeToString(calldata)
			if gotHex != tc.wantGolden {
				t.Fatalf("calldata mismatch:\n got: %s\nwant: %s", gotHex, tc.wantGolden)
			}

			if len(calldata) < 4 {
				t.Fatalf("calldata too short: %d bytes", len(calldata))
			}
			if hex.EncodeToString(calldata[:4]) != hex.EncodeToString(method.ID) {
				t.Fatalf("selector mismatch: got %x, want %x", calldata[:4], method.ID)
			}

			decoded, err := method.Inputs.Unpack(calldata[4:])
			if err != nil {
				t.Fatalf("Unpack() error: %v", err)
			}
			if len(decoded) != 2 {
				t.Fatalf("expected 2 decoded args, got %d", len(decoded))
			}

			gotCID, ok := decoded[0].([32]byte)
			if !ok {
				t.Fatalf("decoded arg 0 type = %T, want [32]byte", decoded[0])
			}
			wantCID, err := parseHexToBytes32(tc.conditionID)
			if err != nil {
				t.Fatalf("parseHexToBytes32: %v", err)
			}
			if gotCID != wantCID {
				t.Fatalf("decoded conditionId = %x, want %x", gotCID, wantCID)
			}

			gotAmounts, ok := decoded[1].([]*big.Int)
			if !ok {
				t.Fatalf("decoded arg 1 type = %T, want []*big.Int", decoded[1])
			}
			if len(gotAmounts) != 2 {
				t.Fatalf("expected 2 amounts, got %d", len(gotAmounts))
			}
			for i := range 2 {
				if gotAmounts[i].Cmp(tc.wantAmounts[i]) != 0 {
					t.Fatalf("decoded amounts[%d] = %s, want %s", i, gotAmounts[i], tc.wantAmounts[i])
				}
			}
		})
	}
}

func TestBuildNegRiskRedeemCalldataRejectsInvalidInputs(t *testing.T) {
	t.Parallel()

	const validCID = "0x69aeb202063d522a2138eea4af2b246ded0b5f0a369e3533844d3c3a91126b7a"

	cases := []struct {
		name         string
		conditionID  string
		outcomeIndex int
		amount       *big.Int
	}{
		{
			name:         "zero_amount",
			conditionID:  validCID,
			outcomeIndex: 0,
			amount:       big.NewInt(0),
		},
		{
			name:         "negative_amount",
			conditionID:  validCID,
			outcomeIndex: 1,
			amount:       big.NewInt(-1_000_000),
		},
		{
			name:         "nil_amount",
			conditionID:  validCID,
			outcomeIndex: 0,
			amount:       nil,
		},
		{
			name:         "negative_outcome_index",
			conditionID:  validCID,
			outcomeIndex: -1,
			amount:       big.NewInt(1_000_000),
		},
		{
			name:         "outcome_index_two",
			conditionID:  validCID,
			outcomeIndex: 2,
			amount:       big.NewInt(1_000_000),
		},
		{
			name:         "unlabeled_outcome_index_999",
			conditionID:  validCID,
			outcomeIndex: 999,
			amount:       big.NewInt(1_000_000),
		},
		{
			name:         "empty_condition_id",
			conditionID:  "",
			outcomeIndex: 0,
			amount:       big.NewInt(1_000_000),
		},
		{
			name:         "overlong_condition_id",
			conditionID:  validCID + "00",
			outcomeIndex: 0,
			amount:       big.NewInt(1_000_000),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calldata, err := BuildNegRiskRedeemCalldata(tc.conditionID, tc.outcomeIndex, tc.amount)
			if err == nil {
				t.Fatalf("expected error, got calldata %x", calldata)
			}
		})
	}
}

func TestBuildV2RedeemCalldataGoldenAndRoundTrip(t *testing.T) {
	t.Parallel()

	parsedABI, err := abi.JSON(strings.NewReader(v2RedeemABI))
	if err != nil {
		t.Fatalf("parse V2 redeem ABI: %v", err)
	}
	method := parsedABI.Methods["redeem"]
	if gotSel := hex.EncodeToString(method.ID); gotSel != "d217a3cc" {
		t.Fatalf("redeem selector = %s, want d217a3cc", gotSel)
	}

	const (
		cid32 = "0x02aae516179133fb83c6cc60512c7c3e0c000700000000000000000000000100"
		cid31 = "0x02aae516179133fb83c6cc60512c7c3e0c0007000000000000000000000001"
	)

	cases := []struct {
		name         string
		conditionID  string
		outcomeIndex int
		amount       *big.Int
		wantGolden   string
	}{
		{
			name:         "outcome_0_yes_32_byte_padded_cid",
			conditionID:  cid32,
			outcomeIndex: 0,
			amount:       big.NewInt(10_500_000),
			wantGolden: "d217a3cc" +
				"02aae516179133fb83c6cc60512c7c3e0c000700000000000000000000000100" +
				"0000000000000000000000000000000000000000000000000000000000000000" +
				"0000000000000000000000000000000000000000000000000000000000a037a0",
		},
		{
			name:         "outcome_1_no_31_byte_cid",
			conditionID:  cid31,
			outcomeIndex: 1,
			amount:       big.NewInt(29_419_710_000),
			wantGolden: "d217a3cc" +
				"02aae516179133fb83c6cc60512c7c3e0c000700000000000000000000000100" +
				"0000000000000000000000000000000000000000000000000000000000000001" +
				"00000000000000000000000000000000000000000000000000000006d98d2630",
		},
	}

	wantCID, err := parseHexToBytes31(cid31)
	if err != nil {
		t.Fatalf("parseHexToBytes31: %v", err)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			calldata, err := BuildV2RedeemCalldata(tc.conditionID, tc.outcomeIndex, tc.amount)
			if err != nil {
				t.Fatalf("BuildV2RedeemCalldata() error: %v", err)
			}

			if gotHex := hex.EncodeToString(calldata); gotHex != tc.wantGolden {
				t.Fatalf("calldata mismatch:\n got: %s\nwant: %s", gotHex, tc.wantGolden)
			}
			if hex.EncodeToString(calldata[:4]) != hex.EncodeToString(method.ID) {
				t.Fatalf("selector mismatch: got %x, want %x", calldata[:4], method.ID)
			}

			decoded, err := method.Inputs.Unpack(calldata[4:])
			if err != nil {
				t.Fatalf("Unpack() error: %v", err)
			}
			if len(decoded) != 3 {
				t.Fatalf("expected 3 decoded args, got %d", len(decoded))
			}

			gotCID, ok := decoded[0].([31]byte)
			if !ok {
				t.Fatalf("decoded arg 0 type = %T, want [31]byte", decoded[0])
			}
			if gotCID != wantCID {
				t.Fatalf("decoded conditionId = %x, want %x", gotCID, wantCID)
			}

			gotOutcome, ok := decoded[1].(*big.Int)
			if !ok || gotOutcome.Cmp(big.NewInt(int64(tc.outcomeIndex))) != 0 {
				t.Fatalf("decoded outcomeIndex = %v, want %d", decoded[1], tc.outcomeIndex)
			}

			gotAmount, ok := decoded[2].(*big.Int)
			if !ok || gotAmount.Cmp(tc.amount) != 0 {
				t.Fatalf("decoded amount = %v, want %s", decoded[2], tc.amount)
			}
		})
	}
}

func TestBuildV2RedeemCalldataRejectsInvalidInputs(t *testing.T) {
	t.Parallel()

	const validCID = "0x02aae516179133fb83c6cc60512c7c3e0c000700000000000000000000000100"

	cases := []struct {
		name         string
		conditionID  string
		outcomeIndex int
		amount       *big.Int
	}{
		{
			name:         "nonzero_trailing_byte_32_bytes",
			conditionID:  "0x02aae516179133fb83c6cc60512c7c3e0c0007000000000000000000000001ff",
			outcomeIndex: 0,
			amount:       big.NewInt(1_000_000),
		},
		{
			name:         "wrong_length_condition_id",
			conditionID:  "0x1234",
			outcomeIndex: 0,
			amount:       big.NewInt(1_000_000),
		},
		{
			name:         "empty_condition_id",
			conditionID:  "",
			outcomeIndex: 0,
			amount:       big.NewInt(1_000_000),
		},
		{
			name:         "negative_outcome_index",
			conditionID:  validCID,
			outcomeIndex: -1,
			amount:       big.NewInt(1_000_000),
		},
		{
			name:         "outcome_index_two",
			conditionID:  validCID,
			outcomeIndex: 2,
			amount:       big.NewInt(1_000_000),
		},
		{
			name:         "zero_amount",
			conditionID:  validCID,
			outcomeIndex: 0,
			amount:       big.NewInt(0),
		},
		{
			name:         "negative_amount",
			conditionID:  validCID,
			outcomeIndex: 1,
			amount:       big.NewInt(-1_000_000),
		},
		{
			name:         "nil_amount",
			conditionID:  validCID,
			outcomeIndex: 0,
			amount:       nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calldata, err := BuildV2RedeemCalldata(tc.conditionID, tc.outcomeIndex, tc.amount)
			if err == nil {
				t.Fatalf("expected error, got calldata %x", calldata)
			}
		})
	}
}
