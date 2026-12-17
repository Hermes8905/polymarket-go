package types

import (
	"errors"
	"strings"
	"testing"
)

func TestExpectPresent(t *testing.T) {
	v := 42
	got, err := ExpectPresent(&v)
	if err != nil || got != 42 {
		t.Fatalf("ExpectPresent(&42) = (%d, %v), want (42, nil)", got, err)
	}

	_, err = ExpectPresent[int](nil)
	var inv *InvariantError
	if !errors.As(err, &inv) || inv.Message != "Expected value to be present" {
		t.Fatalf("ExpectPresent(nil) err = %v, want InvariantError with default message", err)
	}

	_, err = ExpectPresent[int](nil, "custom missing")
	if !errors.As(err, &inv) || inv.Message != "custom missing" {
		t.Fatalf("ExpectPresent(nil, custom) err = %v, want custom message", err)
	}
}

func TestExpectNonEmptyArray(t *testing.T) {
	arr, err := ExpectNonEmptyArray([]string{"a", "b"})
	if err != nil || len(arr) != 2 || !arr.IsValid() {
		t.Fatalf("ExpectNonEmptyArray valid failed: (%v, %v)", arr, err)
	}

	_, err = ExpectNonEmptyArray([]string{})
	var inv *InvariantError
	if !errors.As(err, &inv) || inv.Message != "Expected a non-empty array" {
		t.Fatalf("ExpectNonEmptyArray empty err = %v", err)
	}
}

func TestExpectRefinements(t *testing.T) {
	validAddr := "0x" + strings.Repeat("1", 40)
	validKey := "0x" + strings.Repeat("2", 64)
	validSig := "0x" + strings.Repeat("3", 130)
	validTx := "0x" + strings.Repeat("4", 64)

	tests := []struct {
		name    string
		fn      func() error
		wantErr bool
		wantMsg string
	}{
		{
			name: "ExpectHexString valid",
			fn:   func() error { _, err := ExpectHexString("0x1a"); return err },
		},
		{
			name:    "ExpectHexString invalid",
			fn:      func() error { _, err := ExpectHexString("1a"); return err },
			wantErr: true,
			wantMsg: "Expected a hex string",
		},
		{
			name: "ExpectPrivateKey valid",
			fn:   func() error { _, err := ExpectPrivateKey(validKey); return err },
		},
		{
			name:    "ExpectPrivateKey invalid length",
			fn:      func() error { _, err := ExpectPrivateKey(validAddr); return err },
			wantErr: true,
			wantMsg: "Expected a private key",
		},
		{
			name: "ExpectEvmAddress valid",
			fn:   func() error { _, err := ExpectEvmAddress(validAddr); return err },
		},
		{
			name:    "ExpectEvmAddress missing 0x rejected",
			fn:      func() error { _, err := ExpectEvmAddress(strings.Repeat("1", 40)); return err },
			wantErr: true,
			wantMsg: "Expected an EVM address",
		},
		{
			name:    "ExpectEvmAddress wrong length",
			fn:      func() error { _, err := ExpectEvmAddress("0x1234"); return err },
			wantErr: true,
			wantMsg: "Expected an EVM address",
		},
		{
			name: "ExpectEvmSignature valid",
			fn:   func() error { _, err := ExpectEvmSignature(validSig); return err },
		},
		{
			name:    "ExpectEvmSignature wrong length",
			fn:      func() error { _, err := ExpectEvmSignature("0x" + strings.Repeat("3", 128)); return err },
			wantErr: true,
			wantMsg: "Expected an EVM signature",
		},
		{
			name: "ExpectErc1271Signature arbitrary hex valid",
			fn:   func() error { _, err := ExpectErc1271Signature("0xdeadbeef"); return err },
		},
		{
			name:    "ExpectErc1271Signature invalid",
			fn:      func() error { _, err := ExpectErc1271Signature("0x"); return err },
			wantErr: true,
			wantMsg: "Expected an ERC-1271 signature payload",
		},
		{
			name: "ExpectSessionSignerSignature valid",
			fn:   func() error { _, err := ExpectSessionSignerSignature("0xabcd"); return err },
		},
		{
			name:    "ExpectSessionSignerSignature invalid",
			fn:      func() error { _, err := ExpectSessionSignerSignature("abcd"); return err },
			wantErr: true,
			wantMsg: "Expected a session-signer signature envelope",
		},
		{
			name: "ExpectTxHash valid",
			fn:   func() error { _, err := ExpectTxHash(validTx); return err },
		},
		{
			name:    "ExpectTxHash wrong length",
			fn:      func() error { _, err := ExpectTxHash(validAddr); return err },
			wantErr: true,
			wantMsg: "Expected a transaction hash",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.fn()
			if !tc.wantErr {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			var inv *InvariantError
			if !errors.As(err, &inv) {
				t.Fatalf("expected *InvariantError, got %T (%v)", err, err)
			}
			if !IsPolymarketError(err) {
				t.Fatalf("expected IsPolymarketError(err) == true")
			}
			if inv.Message != tc.wantMsg {
				t.Fatalf("got message %q, want %q", inv.Message, tc.wantMsg)
			}
		})
	}
}
