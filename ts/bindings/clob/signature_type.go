// 翻译自 packages/bindings/src/clob/signature-type.ts
package clob

import (
	"fmt"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// SignatureType identifies how an order signature is verified on-chain.
type SignatureType int

const (
	// SignatureTypeEOA represents ECDSA EIP-712 signatures signed by EOAs.
	SignatureTypeEOA SignatureType = 0

	// SignatureTypePolyProxy represents EIP-712 signatures signed by EOAs that own Polymarket Proxy wallets.
	SignatureTypePolyProxy SignatureType = 1

	// SignatureTypePolyGnosisSafe represents EIP-712 signatures signed by EOAs that own Polymarket Gnosis Safes.
	SignatureTypePolyGnosisSafe SignatureType = 2

	// SignatureTypePoly1271 represents EIP-1271 signatures signed by smart contracts.
	SignatureTypePoly1271 SignatureType = 3
)

// IsValid reports whether s is a defined SignatureType (0, 1, 2, or 3).
func (s SignatureType) IsValid() bool {
	switch s {
	case SignatureTypeEOA, SignatureTypePolyProxy, SignatureTypePolyGnosisSafe, SignatureTypePoly1271:
		return true
	default:
		return false
	}
}

// Validate checks that s is a defined SignatureType.
func (s SignatureType) Validate() error {
	if !s.IsValid() {
		return fmt.Errorf("invalid SignatureType: %d", int(s))
	}
	return nil
}

// ParseSignatureType validates an integer signature type value.
func ParseSignatureType(value int) (SignatureType, error) {
	st := SignatureType(value)
	if err := st.Validate(); err != nil {
		return 0, err
	}
	return st, nil
}

// UnmarshalJSON decodes and validates a numeric SignatureType.
func (s *SignatureType) UnmarshalJSON(data []byte) error {
	n, err := bindings.ParseJSONInt64(data)
	if err != nil {
		return fmt.Errorf("invalid SignatureType: %w", err)
	}
	parsed, err := ParseSignatureType(int(n))
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}
