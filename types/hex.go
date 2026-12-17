// 翻译自 packages/types/src/hex.ts
package types

import (
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

// HexString is a string encoded as hexadecimal and prefixed with "0x".
type HexString string

// PrivateKey is a hex-encoded 32-byte private key prefixed with "0x".
type PrivateKey string

// EvmAddress is an EVM account or contract address.
type EvmAddress string

// EvmSignature is a hex-encoded EVM signature.
type EvmSignature string

// Erc1271Signature is a hex-encoded ERC-1271 contract signature payload.
type Erc1271Signature string

// SessionSignerSignature is a hex-encoded signature envelope produced by a Deposit Wallet session signer.
type SessionSignerSignature string

// TxHash is a transaction hash returned by an EVM-compatible network.
type TxHash string

// IsHexString checks whether value is a hex string prefixed with "0x" followed by one or more hex digits.
func IsHexString(value string) bool {
	if len(value) < 3 || value[0] != '0' || value[1] != 'x' {
		return false
	}
	for i := 2; i < len(value); i++ {
		c := value[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

// IsSameEvmAddress returns true when two EVM addresses are equal, ignoring checksum casing.
func IsSameEvmAddress(left, right EvmAddress) bool {
	return strings.EqualFold(string(left), string(right))
}

// IsPrivateKey checks whether value is a hex-encoded 32-byte private key.
func IsPrivateKey(value string) bool {
	return IsHexString(value) && len(value) == 66
}

// CommonAddress converts EvmAddress to go-ethereum's common.Address.
func (a EvmAddress) CommonAddress() common.Address {
	return common.HexToAddress(string(a))
}

// EvmAddressFromCommon converts go-ethereum's common.Address to EvmAddress (EIP-55 checksummed).
func EvmAddressFromCommon(addr common.Address) EvmAddress {
	return EvmAddress(addr.Hex())
}

// CommonHash converts TxHash to go-ethereum's common.Hash.
func (h TxHash) CommonHash() common.Hash {
	return common.HexToHash(string(h))
}

// TxHashFromCommon converts go-ethereum's common.Hash to TxHash.
func TxHashFromCommon(h common.Hash) TxHash {
	return TxHash(h.Hex())
}
