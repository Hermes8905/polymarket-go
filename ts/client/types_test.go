package client

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/types"
)

func TestExtractEIP712DomainTypesAndExpectTransactionHandle(t *testing.T) {
	chainID := int64(137)
	contract := ProductionExchangeV3
	salt := Bytes32Zero

	tests := []struct {
		name   string
		domain TypedDataDomain
		want   []TypedDataField
	}{
		{
			name:   "ClobAuthDomain without verifyingContract",
			domain: TypedDataDomain{Name: "ClobAuthDomain", Version: "1", ChainID: &chainID},
			want: []TypedDataField{
				{Name: "name", Type: "string"},
				{Name: "version", Type: "string"},
				{Name: "chainId", Type: "uint256"},
			},
		},
		{
			name:   "Exchange domain with verifyingContract",
			domain: TypedDataDomain{Name: ExchangeProtocolName, Version: "3", ChainID: &chainID, VerifyingContract: &contract},
			want: []TypedDataField{
				{Name: "name", Type: "string"},
				{Name: "version", Type: "string"},
				{Name: "chainId", Type: "uint256"},
				{Name: "verifyingContract", Type: "address"},
			},
		},
		{
			name:   "Full domain with salt",
			domain: TypedDataDomain{Name: "Full", Version: "1", ChainID: &chainID, VerifyingContract: &contract, Salt: &salt},
			want: []TypedDataField{
				{Name: "name", Type: "string"},
				{Name: "version", Type: "string"},
				{Name: "chainId", Type: "uint256"},
				{Name: "verifyingContract", Type: "address"},
				{Name: "salt", Type: "bytes32"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractEIP712DomainTypes(tc.domain); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ExtractEIP712DomainTypes = %+v, want %+v", got, tc.want)
			}
		})
	}

	handle := &stubTxHandle{}
	if got, err := ExpectTransactionHandle(handle); err != nil || got != handle {
		t.Fatalf("ExpectTransactionHandle(valid) = (%v, %v)", got, err)
	}
	if _, err := ExpectTransactionHandle(nil); !MakeErrorGuard(IsErrorType[*types.InvariantError]()).IsError(err) {
		t.Fatalf("expected InvariantError for nil handle, got %v", err)
	}
	if !WaitForTransactionErrorGuard.IsError(NewTransactionFailedError("reverted")) {
		t.Fatalf("WaitForTransactionErrorGuard should match TransactionFailedError")
	}
	if WaitForTransactionErrorGuard.IsError(errors.New("unrelated")) {
		t.Fatalf("WaitForTransactionErrorGuard should not match unrelated errors")
	}
}
