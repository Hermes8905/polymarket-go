package gamma

import (
	"encoding/json"
	"testing"
)

func TestWalletType(t *testing.T) {
	valid := []struct {
		raw      string
		wantType WalletType
		wantName WalletTypeName
	}{
		{`{"type":0,"typeName":"EOA"}`, WalletTypeEOA, WalletTypeNameEOA},
		{`{"type":1,"typeName":"POLY_PROXY"}`, WalletTypePolyProxy, WalletTypeNamePolyProxy},
		{`{"type":2,"typeName":"GNOSIS_SAFE"}`, WalletTypeGnosisSafe, WalletTypeNameGnosisSafe},
		{`{"type":3,"typeName":"DEPOSIT_WALLET"}`, WalletTypeDepositWallet, WalletTypeNameDepositWallet},
	}

	for _, tc := range valid {
		var info WalletTypeInfo
		if err := json.Unmarshal([]byte(tc.raw), &info); err != nil {
			t.Fatalf("Unmarshal(%s) failed: %v", tc.raw, err)
		}
		if info.Type != tc.wantType || info.TypeName != tc.wantName {
			t.Fatalf("got %+v, want (%d, %q)", info, tc.wantType, tc.wantName)
		}
	}

	for _, bad := range []string{
		`{"type":4,"typeName":"EOA"}`,
		`{"type":0,"typeName":"UNKNOWN"}`,
		`{"type":"0","typeName":"EOA"}`,
	} {
		var info WalletTypeInfo
		if err := json.Unmarshal([]byte(bad), &info); err == nil {
			t.Fatalf("expected invalid payload %s to fail", bad)
		}
	}
}
