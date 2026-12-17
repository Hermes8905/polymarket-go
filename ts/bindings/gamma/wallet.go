// 翻译自 packages/bindings/src/gamma/wallet.ts
package gamma

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// WalletType enumerates wallet classifications returned by Gamma.
type WalletType int

const (
	WalletTypeEOA           WalletType = 0
	WalletTypePolyProxy     WalletType = 1
	WalletTypeGnosisSafe    WalletType = 2
	WalletTypeDepositWallet WalletType = 3
)

// IsValid reports whether w is a defined WalletType.
func (w WalletType) IsValid() bool {
	switch w {
	case WalletTypeEOA, WalletTypePolyProxy, WalletTypeGnosisSafe, WalletTypeDepositWallet:
		return true
	default:
		return false
	}
}

// ParseWalletType validates an integer WalletType value.
func ParseWalletType(value int) (WalletType, error) {
	wt := WalletType(value)
	if !wt.IsValid() {
		return 0, fmt.Errorf("invalid WalletType: %d", value)
	}
	return wt, nil
}

// UnmarshalJSON decodes and validates a numeric WalletType.
func (w *WalletType) UnmarshalJSON(data []byte) error {
	n, err := bindings.ParseJSONInt64(data)
	if err != nil {
		return fmt.Errorf("invalid WalletType: %w", err)
	}
	parsed, err := ParseWalletType(int(n))
	if err != nil {
		return err
	}
	*w = parsed
	return nil
}

// WalletTypeName enumerates string names paired with WalletType in WalletTypeInfo.
type WalletTypeName string

const (
	WalletTypeNameEOA           WalletTypeName = "EOA"
	WalletTypeNamePolyProxy     WalletTypeName = "POLY_PROXY"
	WalletTypeNameGnosisSafe    WalletTypeName = "GNOSIS_SAFE"
	WalletTypeNameDepositWallet WalletTypeName = "DEPOSIT_WALLET"
)

// ParseWalletTypeName validates a WalletTypeName string.
func ParseWalletTypeName(value string) (WalletTypeName, error) {
	switch WalletTypeName(value) {
	case WalletTypeNameEOA, WalletTypeNamePolyProxy, WalletTypeNameGnosisSafe, WalletTypeNameDepositWallet:
		return WalletTypeName(value), nil
	default:
		return "", fmt.Errorf("invalid WalletTypeName: %q", value)
	}
}

// WalletTypeInfo mirrors WalletTypeSchema ({type, typeName}).
type WalletTypeInfo struct {
	Type     WalletType     `json:"type"`
	TypeName WalletTypeName `json:"typeName"`
}

// ParseWalletTypeInfo decodes and validates WalletTypeSchema wire JSON.
func ParseWalletTypeInfo(data []byte) (WalletTypeInfo, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return WalletTypeInfo{}, fmt.Errorf("wallet type: %w", err)
	}
	if raw == nil {
		return WalletTypeInfo{}, errors.New("wallet type: expected JSON object")
	}
	typeRaw, ok := raw["type"]
	if !ok {
		return WalletTypeInfo{}, errors.New("wallet type: missing required field type")
	}
	var wt WalletType
	if err := json.Unmarshal(typeRaw, &wt); err != nil {
		return WalletTypeInfo{}, fmt.Errorf("wallet type: type: %w", err)
	}

	nameRaw, ok := raw["typeName"]
	if !ok {
		return WalletTypeInfo{}, errors.New("wallet type: missing required field typeName")
	}
	var nameStr string
	if err := json.Unmarshal(nameRaw, &nameStr); err != nil {
		return WalletTypeInfo{}, fmt.Errorf("wallet type: typeName: %w", err)
	}
	typeName, err := ParseWalletTypeName(nameStr)
	if err != nil {
		return WalletTypeInfo{}, fmt.Errorf("wallet type: %w", err)
	}

	return WalletTypeInfo{
		Type:     wt,
		TypeName: typeName,
	}, nil
}

// UnmarshalJSON decodes wire JSON into WalletTypeInfo.
func (w *WalletTypeInfo) UnmarshalJSON(data []byte) error {
	parsed, err := ParseWalletTypeInfo(data)
	if err != nil {
		return err
	}
	*w = parsed
	return nil
}
