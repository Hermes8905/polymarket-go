package ctf

import (
	"encoding/hex"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

func TestBuildV2MergeCalldataGoldenAndRoundTrip(t *testing.T) {
	t.Parallel()

	// Golden calldata observed on Polygon mainnet tx
	// 0x91bf462c7788072a7141a9e6c1673748154e7db942fa33c2a1233a7b32087fbd
	// merging 9.09 shares (9,090,000 = 0x8ab3d0 base units).
	const (
		cid32      = "0x02aae516179133fb83c6cc60512c7c3e0c000700000000000000000000000100"
		cid31      = "0x02aae516179133fb83c6cc60512c7c3e0c0007000000000000000000000001"
		wantGolden = "5b63685e" +
			"02aae516179133fb83c6cc60512c7c3e0c000700000000000000000000000100" +
			"00000000000000000000000000000000000000000000000000000000008ab3d0"
	)

	parsedABI, err := abi.JSON(strings.NewReader(v2MergeABI))
	if err != nil {
		t.Fatalf("parse ABI: %v", err)
	}
	method := parsedABI.Methods["merge"]

	for _, tc := range []struct {
		name string
		cid  string
	}{
		{name: "32_byte_padded_clob_cid", cid: cid32},
		{name: "31_byte_cid", cid: cid31},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			target, data, err := BuildMergeTransaction(tc.cid, "v2", false, big.NewInt(9_090_000))
			if err != nil {
				t.Fatalf("BuildMergeTransaction: %v", err)
			}
			if target != RouterAddress {
				t.Fatalf("target = %s, want %s", target, RouterAddress)
			}
			if got := hex.EncodeToString(data); got != wantGolden {
				t.Fatalf("calldata mismatch:\n got: %s\nwant: %s", got, wantGolden)
			}
			decoded, err := method.Inputs.Unpack(data[4:])
			if err != nil {
				t.Fatalf("Unpack: %v", err)
			}
			gotAmt, ok := decoded[1].(*big.Int)
			if !ok || gotAmt.Cmp(big.NewInt(9_090_000)) != 0 {
				t.Fatalf("decoded amount = %v, want 9090000", decoded[1])
			}
		})
	}
}

func TestBuildCTFMergeCalldataGoldenAndTargetSelection(t *testing.T) {
	t.Parallel()

	// Golden calldata observed on Polygon mainnet tx
	// 0x1e39ec06bf81d85dd078e1a96fb141cbc20922066b1969ee5293e61150e3b415
	// merging 50.0 shares (50,000,000 = 0x02faf080 base units) into pUSD.
	const (
		cid        = "0x8473649eee1da24c9f13e479cce8c69a36b2d96b0833016579f7bab963cd7445"
		wantGolden = "9e7212ad" +
			"000000000000000000000000c011a7e12a19f7b1f670d46f03b03f3342e82dfb" +
			"0000000000000000000000000000000000000000000000000000000000000000" +
			"8473649eee1da24c9f13e479cce8c69a36b2d96b0833016579f7bab963cd7445" +
			"00000000000000000000000000000000000000000000000000000000000000a0" +
			"0000000000000000000000000000000000000000000000000000000002faf080" +
			"0000000000000000000000000000000000000000000000000000000000000002" +
			"0000000000000000000000000000000000000000000000000000000000000001" +
			"0000000000000000000000000000000000000000000000000000000000000002"
	)

	cases := []struct {
		name       string
		version    string
		negRisk    bool
		wantTarget common.Address
	}{
		{name: "v1_standard", version: "v1", negRisk: false, wantTarget: CtfCollateralAdapterAddress},
		{name: "v1_negrisk", version: "v1", negRisk: true, wantTarget: NegRiskCtfCollateralAdapterAddress},
		{name: "empty_version_defaults_ctf", version: "", negRisk: false, wantTarget: CtfCollateralAdapterAddress},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			target, data, err := BuildMergeTransaction(cid, tc.version, tc.negRisk, big.NewInt(50_000_000))
			if err != nil {
				t.Fatalf("BuildMergeTransaction: %v", err)
			}
			if target != tc.wantTarget {
				t.Fatalf("target = %s, want %s", target, tc.wantTarget)
			}
			if got := hex.EncodeToString(data); got != wantGolden {
				t.Fatalf("calldata mismatch:\n got: %s\nwant: %s", got, wantGolden)
			}
		})
	}
}

func TestBuildMergeCalldataRejectsInvalidInputs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		cid     string
		version string
		amount  *big.Int
	}{
		{"v2_zero_amount", "0x02aae516179133fb83c6cc60512c7c3e0c000700000000000000000000000100", "v2", big.NewInt(0)},
		{"v2_nil_amount", "0x02aae516179133fb83c6cc60512c7c3e0c000700000000000000000000000100", "v2", nil},
		{"v2_nonzero_trailing_byte", "0x02aae516179133fb83c6cc60512c7c3e0c0007000000000000000000000001ff", "v2", big.NewInt(1_000_000)},
		{"v2_wrong_length", "0x1234", "v2", big.NewInt(1_000_000)},
		{"v1_zero_amount", "0x8473649eee1da24c9f13e479cce8c69a36b2d96b0833016579f7bab963cd7445", "v1", big.NewInt(0)},
		{"v1_empty_cid", "", "v1", big.NewInt(1_000_000)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, _, err := BuildMergeTransaction(tc.cid, tc.version, false, tc.amount); err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}
