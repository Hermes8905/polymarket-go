package types

import (
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestIsHexString(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{name: "single digit", input: "0x0", want: true},
		{name: "mixed case", input: "0xAbCdEf0123456789", want: true},
		{name: "zero address", input: string(ZeroAddress), want: true},
		{name: "empty", input: "", want: false},
		{name: "prefix only", input: "0x", want: false},
		{name: "uppercase prefix", input: "0X1234", want: false},
		{name: "missing prefix", input: "1234abcd", want: false},
		{name: "invalid hex char", input: "0x123g", want: false},
		{name: "whitespace", input: "0x1234 ", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsHexString(tc.input); got != tc.want {
				t.Fatalf("IsHexString(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestIsSameEvmAddress(t *testing.T) {
	tests := []struct {
		name  string
		left  EvmAddress
		right EvmAddress
		want  bool
	}{
		{
			name:  "identical lowercase",
			left:  "0xabcdef0123456789abcdef0123456789abcdef01",
			right: "0xabcdef0123456789abcdef0123456789abcdef01",
			want:  true,
		},
		{
			name:  "different checksum casing",
			left:  "0xAbCdEf0123456789aBcDeF0123456789AbCdEf01",
			right: "0xabcdef0123456789abcdef0123456789abcdef01",
			want:  true,
		},
		{
			name:  "different addresses",
			left:  ZeroAddress,
			right: "0x0000000000000000000000000000000000000001",
			want:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsSameEvmAddress(tc.left, tc.right); got != tc.want {
				t.Fatalf("IsSameEvmAddress(%q, %q) = %v, want %v", tc.left, tc.right, got, tc.want)
			}
		})
	}
}

func TestIsPrivateKey(t *testing.T) {
	validKey := "0x" + strings.Repeat("a", 64)
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{name: "valid 32-byte key", input: validKey, want: true},
		{name: "too short", input: "0x" + strings.Repeat("a", 62), want: false},
		{name: "too long", input: "0x" + strings.Repeat("a", 66), want: false},
		{name: "missing prefix", input: strings.Repeat("a", 64), want: false},
		{name: "non-hex", input: "0x" + strings.Repeat("z", 64), want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsPrivateKey(tc.input); got != tc.want {
				t.Fatalf("IsPrivateKey(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestCommonInterop(t *testing.T) {
	addr := EvmAddress("0x1111111111111111111111111111111111111111")
	cAddr := addr.CommonAddress()
	if cAddr != common.HexToAddress(string(addr)) {
		t.Fatalf("CommonAddress mismatch: got %s", cAddr.Hex())
	}
	if !IsSameEvmAddress(EvmAddressFromCommon(cAddr), addr) {
		t.Fatalf("EvmAddressFromCommon roundtrip mismatch")
	}

	hash := TxHash("0x" + strings.Repeat("ab", 32))
	cHash := hash.CommonHash()
	if !strings.EqualFold(string(TxHashFromCommon(cHash)), string(hash)) {
		t.Fatalf("TxHash roundtrip mismatch: got %s", TxHashFromCommon(cHash))
	}
}
