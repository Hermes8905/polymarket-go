// 翻译自 packages/client/src/authentication.ts
package client

import (
	"crypto/ecdsa"
	"fmt"
	"math/big"
	"strconv"

	"github.com/Hermes8905/polymarket-go/ts/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const (
	// ClobAuthDomainName is the EIP-712 domain name for CLOB L1 authentication.
	ClobAuthDomainName = "ClobAuthDomain"
	// ClobAuthDomainVersion is the EIP-712 domain version for CLOB L1 authentication.
	ClobAuthDomainVersion = "1"
	// ClobAuthMessageText is the fixed attestation message signed in ClobAuth payloads.
	ClobAuthMessageText = "This message attests that I control the given wallet"

	clobAuthDomainTypeString = "EIP712Domain(string name,string version,uint256 chainId)"
	clobAuthTypeString       = "ClobAuth(address address,string timestamp,uint256 nonce,string message)"
)

// CreateApiKeyAuthTypedDataPayloadRequest defines inputs for creating a ClobAuth EIP-712 payload.
// All dynamic values (Timestamp, Nonce) are passed explicitly for determinism.
type CreateApiKeyAuthTypedDataPayloadRequest struct {
	Address   types.EvmAddress
	ChainID   int64
	Nonce     *uint64
	Timestamp int64
}

// CreateApiKeyAuthTypedDataPayload constructs the EIP-712 TypedDataPayload for CLOB L1 authentication.
// Domain contains only {name: "ClobAuthDomain", version: "1", chainId} with no verifyingContract.
func CreateApiKeyAuthTypedDataPayload(request CreateApiKeyAuthTypedDataPayloadRequest) TypedDataPayload {
	chainID := request.ChainID
	domain := TypedDataDomain{
		ChainID: &chainID,
		Name:    ClobAuthDomainName,
		Version: ClobAuthDomainVersion,
	}

	var nonce uint64
	if request.Nonce != nil {
		nonce = *request.Nonce
	}

	return TypedDataPayload{
		Domain: domain,
		Message: map[string]any{
			"address":   request.Address,
			"message":   ClobAuthMessageText,
			"nonce":     nonce,
			"timestamp": strconv.FormatInt(request.Timestamp, 10),
		},
		PrimaryType: "ClobAuth",
		Types: TypedData{
			"EIP712Domain": ExtractEIP712DomainTypes(domain),
			"ClobAuth": {
				{Name: "address", Type: "address"},
				{Name: "timestamp", Type: "string"},
				{Name: "nonce", Type: "uint256"},
				{Name: "message", Type: "string"},
			},
		},
	}
}

// CreateApiKeyAuthDomainSeparator computes the EIP-712 domain separator for ClobAuthDomain
// (name="ClobAuthDomain", version="1", chainId, without verifyingContract).
func CreateApiKeyAuthDomainSeparator(chainID int64) (common.Hash, error) {
	if chainID < 0 {
		return common.Hash{}, fmt.Errorf("invalid chainId: %d", chainID)
	}

	bytes32Type, err := abi.NewType("bytes32", "", nil)
	if err != nil {
		return common.Hash{}, err
	}
	uint256Type, err := abi.NewType("uint256", "", nil)
	if err != nil {
		return common.Hash{}, err
	}

	domainTypeHash := crypto.Keccak256Hash([]byte(clobAuthDomainTypeString))
	nameHash := crypto.Keccak256Hash([]byte(ClobAuthDomainName))
	versionHash := crypto.Keccak256Hash([]byte(ClobAuthDomainVersion))

	encoded, err := (abi.Arguments{
		{Type: bytes32Type},
		{Type: bytes32Type},
		{Type: bytes32Type},
		{Type: uint256Type},
	}).Pack(domainTypeHash, nameHash, versionHash, big.NewInt(chainID))
	if err != nil {
		return common.Hash{}, err
	}
	return crypto.Keccak256Hash(encoded), nil
}

// CreateApiKeyAuthStructHash computes the EIP-712 struct hash of ClobAuth.
func CreateApiKeyAuthStructHash(request CreateApiKeyAuthTypedDataPayloadRequest) (common.Hash, error) {
	if _, err := types.ExpectEvmAddress(string(request.Address)); err != nil {
		return common.Hash{}, err
	}

	bytes32Type, err := abi.NewType("bytes32", "", nil)
	if err != nil {
		return common.Hash{}, err
	}
	addressType, err := abi.NewType("address", "", nil)
	if err != nil {
		return common.Hash{}, err
	}
	uint256Type, err := abi.NewType("uint256", "", nil)
	if err != nil {
		return common.Hash{}, err
	}

	var nonce uint64
	if request.Nonce != nil {
		nonce = *request.Nonce
	}

	clobAuthTypeHash := crypto.Keccak256Hash([]byte(clobAuthTypeString))
	timestampHash := crypto.Keccak256Hash([]byte(strconv.FormatInt(request.Timestamp, 10)))
	messageHash := crypto.Keccak256Hash([]byte(ClobAuthMessageText))

	encoded, err := (abi.Arguments{
		{Type: bytes32Type},
		{Type: addressType},
		{Type: bytes32Type},
		{Type: uint256Type},
		{Type: bytes32Type},
	}).Pack(
		clobAuthTypeHash,
		request.Address.CommonAddress(),
		timestampHash,
		new(big.Int).SetUint64(nonce),
		messageHash,
	)
	if err != nil {
		return common.Hash{}, err
	}
	return crypto.Keccak256Hash(encoded), nil
}

// HashApiKeyAuthTypedData computes the final EIP-712 digest keccak256("\x19\x01" || domainSeparator || structHash)
// for a ClobAuth L1 authentication request.
func HashApiKeyAuthTypedData(request CreateApiKeyAuthTypedDataPayloadRequest) (common.Hash, error) {
	domainSeparator, err := CreateApiKeyAuthDomainSeparator(request.ChainID)
	if err != nil {
		return common.Hash{}, err
	}
	structHash, err := CreateApiKeyAuthStructHash(request)
	if err != nil {
		return common.Hash{}, err
	}
	return eip712Digest(domainSeparator, structHash), nil
}

// SignApiKeyAuthTypedData deterministically signs a ClobAuth EIP-712 payload with privKey (ECDSA with v+27).
func SignApiKeyAuthTypedData(request CreateApiKeyAuthTypedDataPayloadRequest, privKey *ecdsa.PrivateKey) (types.EvmSignature, error) {
	digest, err := HashApiKeyAuthTypedData(request)
	if err != nil {
		return "", err
	}
	return SignDigest(digest, privKey)
}

func eip712Digest(domainSeparator, structHash common.Hash) common.Hash {
	buf := make([]byte, 2+common.HashLength*2)
	buf[0] = 0x19
	buf[1] = 0x01
	copy(buf[2:2+common.HashLength], domainSeparator.Bytes())
	copy(buf[2+common.HashLength:], structHash.Bytes())
	return crypto.Keccak256Hash(buf)
}
