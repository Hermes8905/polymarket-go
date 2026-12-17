package ctf

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

func TestBuildSetApprovalForAllCalldataGoldenAndRoundTrip(t *testing.T) {
	t.Parallel()

	parsedABI, err := abi.JSON(strings.NewReader(setApprovalForAllABI))
	if err != nil {
		t.Fatalf("parse setApprovalForAll ABI: %v", err)
	}
	method := parsedABI.Methods["setApprovalForAll"]
	if gotSel := hex.EncodeToString(method.ID); gotSel != "a22cb465" {
		t.Fatalf("setApprovalForAll selector = %s, want a22cb465", gotSel)
	}

	cases := []struct {
		name       string
		operator   common.Address
		approved   bool
		wantGolden string
	}{
		{
			name:     "approve_ctf_collateral_adapter",
			operator: CtfCollateralAdapterAddress,
			approved: true,
			wantGolden: "a22cb465" +
				"000000000000000000000000ada100db00ca00073811820692005400218fce1f" +
				"0000000000000000000000000000000000000000000000000000000000000001",
		},
		{
			name:     "revoke_ctf_collateral_adapter",
			operator: CtfCollateralAdapterAddress,
			approved: false,
			wantGolden: "a22cb465" +
				"000000000000000000000000ada100db00ca00073811820692005400218fce1f" +
				"0000000000000000000000000000000000000000000000000000000000000000",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			calldata, err := BuildSetApprovalForAllCalldata(tc.operator, tc.approved)
			if err != nil {
				t.Fatalf("BuildSetApprovalForAllCalldata() error: %v", err)
			}

			if gotHex := hex.EncodeToString(calldata); gotHex != tc.wantGolden {
				t.Fatalf("calldata mismatch:\n got: %s\nwant: %s", gotHex, tc.wantGolden)
			}

			decoded, err := method.Inputs.Unpack(calldata[4:])
			if err != nil {
				t.Fatalf("Unpack() error: %v", err)
			}
			if len(decoded) != 2 {
				t.Fatalf("expected 2 decoded args, got %d", len(decoded))
			}

			gotOp, ok := decoded[0].(common.Address)
			if !ok || gotOp != tc.operator {
				t.Fatalf("decoded operator = %v, want %s", decoded[0], tc.operator.Hex())
			}

			gotApproved, ok := decoded[1].(bool)
			if !ok || gotApproved != tc.approved {
				t.Fatalf("decoded approved = %v, want %t", decoded[1], tc.approved)
			}
		})
	}
}

func TestBuildSetApprovalForAllCalldataRejectsZeroOperator(t *testing.T) {
	t.Parallel()

	calldata, err := BuildSetApprovalForAllCalldata(common.Address{}, true)
	if err == nil {
		t.Fatalf("expected error for zero operator, got calldata %x", calldata)
	}
}
