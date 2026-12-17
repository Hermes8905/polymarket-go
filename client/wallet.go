// 翻译自 packages/client/src/wallet.ts
package client

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"

	"github.com/Hermes8905/polymarket-go/bindings/clob"
	"github.com/Hermes8905/polymarket-go/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/crypto"
)

// SignerType describes the relationship between the authenticated signer and the active account wallet.
type SignerType string

const (
	// SignerTypeOwner indicates the signer owns or deterministically controls the active account wallet.
	SignerTypeOwner SignerType = "OWNER"
	// SignerTypeSessionKey indicates the signer uses the Deposit Wallet session-signature path.
	SignerTypeSessionKey SignerType = "SESSION_KEY"
)

// AccountIdentity captures the authenticated signer, account/funder wallet, and wallet classification.
type AccountIdentity struct {
	Signer     types.EvmAddress
	SignerType SignerType
	Wallet     types.EvmAddress
	WalletType gamma.WalletType
}

// OrderIdentity captures the maker, signer, and signature type placed on signed orders.
type OrderIdentity struct {
	Maker         types.EvmAddress
	SignatureType clob.SignatureType
	Signer        types.EvmAddress
}

const (
	sessionSignerMagicHex = "6492649264926492649264926492649264926492649264926492649264926492"

	proxyBytecodeTemplate = "3d3d606380380380913d393d73%s5af4602a57600080fd5b602d8060366000396000f3363d3d373d3d3d363d73%s5af43d82803e903d91602b57fd5bf352e831dd00000000000000000000000000000000000000000000000000000000000000200000000000000000000000000000000000000000000000000000000000000000"

	erc1967Const1Hex = "cc3735a920a3ca505d382bbc545af43d6000803e6038573d6000fd5b3d6000f3"
	erc1967Const2Hex = "5155f3363d3d373d3d363d7f360894a13ba1a3210667c828492db98dca3e2076"
	erc1967PrefixHex = "61003d3d8160233d3973"

	erc1967BeaconConst1Hex = "b3582b35133d50545afa5036515af43d6000803e604d573d6000fd5b3d6000f3"
	erc1967BeaconConst2Hex = "1b60e01b36527fa3f0ad74e5423aebfd80d3ef4346578335a9a72aeaee59ff6c"
	erc1967BeaconConst3Hex = "60195155f3363d3d373d3d363d602036600436635c60da"
	erc1967BeaconPrefixHex = "6100523d8160233d3973"
	factoryBeaconSelector  = types.HexString("0x49493a4d")
)

// ResolveAccountIdentity classifies wallet relative to signer using deterministic derivation rules.
func ResolveAccountIdentity(environment EnvironmentConfig, signer, wallet types.EvmAddress) AccountIdentity {
	signerType, walletType := classifyAccount(environment, signer, wallet)
	return AccountIdentity{
		Signer:     signer,
		SignerType: signerType,
		Wallet:     wallet,
		WalletType: walletType,
	}
}

// ToSignatureType maps a Gamma WalletType to its corresponding CLOB order SignatureType.
func ToSignatureType(walletType gamma.WalletType) (clob.SignatureType, error) {
	switch walletType {
	case gamma.WalletTypeEOA:
		return clob.SignatureTypeEOA, nil
	case gamma.WalletTypePolyProxy:
		return clob.SignatureTypePolyProxy, nil
	case gamma.WalletTypeGnosisSafe:
		return clob.SignatureTypePolyGnosisSafe, nil
	case gamma.WalletTypeDepositWallet:
		return clob.SignatureTypePoly1271, nil
	default:
		return 0, fmt.Errorf("unsupported wallet type: %d", int(walletType))
	}
}

// ResolveOrderIdentity derives order maker, signer, and signatureType from an AccountIdentity.
func ResolveOrderIdentity(account AccountIdentity) (OrderIdentity, error) {
	sigType, err := ToSignatureType(account.WalletType)
	if err != nil {
		return OrderIdentity{}, err
	}
	orderSigner := account.Signer
	if sigType == clob.SignatureTypePoly1271 {
		orderSigner = account.Wallet
	}
	return OrderIdentity{
		Maker:         account.Wallet,
		SignatureType: sigType,
		Signer:        orderSigner,
	}, nil
}

// WrapDepositWalletSignature preserves owner signatures and wraps session-key signatures with the
// ERC-6492-style session-signer envelope.
func WrapDepositWalletSignature(account AccountIdentity, signature types.HexString) (types.HexString, error) {
	if account.SignerType == SignerTypeOwner {
		return signature, nil
	}
	sig, err := createSessionSignerSignature(account.Signer, signature)
	if err != nil {
		return "", err
	}
	return types.HexString(sig), nil
}

func createSessionSignerSignature(sessionSigner types.EvmAddress, signature types.HexString) (types.SessionSignerSignature, error) {
	if _, err := types.ExpectEvmAddress(string(sessionSigner)); err != nil {
		return "", err
	}
	if _, err := types.ExpectHexString(string(signature)); err != nil {
		return "", err
	}

	var signerID [32]byte
	copy(signerID[12:], sessionSigner.CommonAddress().Bytes())

	sigHex := string(signature)[2:]
	if len(sigHex)%2 != 0 {
		return "", fmt.Errorf("signature hex must have even length")
	}
	sigBytes, err := hex.DecodeString(sigHex)
	if err != nil {
		return "", err
	}

	bytes32Type, err := abi.NewType("bytes32", "", nil)
	if err != nil {
		return "", err
	}
	bytesType, err := abi.NewType("bytes", "", nil)
	if err != nil {
		return "", err
	}

	var zeroBytes32 [32]byte
	payload, err := (abi.Arguments{
		{Type: bytes32Type},
		{Type: bytes32Type},
		{Type: bytesType},
	}).Pack(signerID, zeroBytes32, sigBytes)
	if err != nil {
		return "", err
	}

	return types.ExpectSessionSignerSignature("0x" + hex.EncodeToString(payload) + sessionSignerMagicHex)
}

func proxyWalletBytecodeHash(config WalletDerivationConfig) ([]byte, error) {
	factoryHex := strings.ToLower(strings.TrimPrefix(string(config.ProxyFactory), "0x"))
	implHex := strings.ToLower(strings.TrimPrefix(string(config.ProxyImplementation), "0x"))
	bytecodeHex := fmt.Sprintf(proxyBytecodeTemplate, factoryHex, implHex)
	bytecode, err := hex.DecodeString(bytecodeHex)
	if err != nil {
		return nil, err
	}
	return crypto.Keccak256(bytecode), nil
}

// DeriveProxyWalletAddress deterministically computes the Polymarket Proxy wallet address via CREATE2.
func DeriveProxyWalletAddress(signer types.EvmAddress, config WalletDerivationConfig) (types.EvmAddress, error) {
	initHash, err := proxyWalletBytecodeHash(config)
	if err != nil {
		return "", err
	}
	// Proxy factory uses keccak256(abi.encodePacked(signer)) = keccak256(20-byte address).
	salt := crypto.Keccak256Hash(signer.CommonAddress().Bytes())
	addr := crypto.CreateAddress2(config.ProxyFactory.CommonAddress(), salt, initHash)
	return types.ExpectEvmAddress(strings.ToLower(addr.Hex()))
}

// DeriveSafeWalletAddress deterministically computes the Polymarket Gnosis Safe wallet address via CREATE2.
func DeriveSafeWalletAddress(signer types.EvmAddress, config WalletDerivationConfig) (types.EvmAddress, error) {
	addressType, err := abi.NewType("address", "", nil)
	if err != nil {
		return "", err
	}
	encoded, err := (abi.Arguments{{Name: "address", Type: addressType}}).Pack(signer.CommonAddress())
	if err != nil {
		return "", err
	}
	salt := crypto.Keccak256Hash(encoded)
	initHash, err := parseBytes32Hex("safeInitCodeHash", config.SafeInitCodeHash)
	if err != nil {
		return "", err
	}
	addr := crypto.CreateAddress2(config.SafeFactory.CommonAddress(), salt, initHash[:])
	return types.ExpectEvmAddress(strings.ToLower(addr.Hex()))
}

// DeriveUupsDepositWalletAddress deterministically computes the legacy UUPS Deposit Wallet address via CREATE2.
func DeriveUupsDepositWalletAddress(signer types.EvmAddress, config WalletDerivationConfig) (types.EvmAddress, error) {
	args, err := encodeDepositWalletArgs(signer, config)
	if err != nil {
		return "", err
	}
	initHash, err := depositWalletInitCodeHash(config.DepositWalletImplementation, args)
	if err != nil {
		return "", err
	}
	salt := crypto.Keccak256Hash(args)
	addr := crypto.CreateAddress2(config.DepositWalletFactory.CommonAddress(), salt, initHash)
	return types.ExpectEvmAddress(strings.ToLower(addr.Hex()))
}

// DeriveBeaconDepositWalletAddress deterministically computes the beacon Deposit Wallet address via CREATE2.
func DeriveBeaconDepositWalletAddress(signer types.EvmAddress, config WalletDerivationConfig) (types.EvmAddress, error) {
	args, err := encodeDepositWalletArgs(signer, config)
	if err != nil {
		return "", err
	}
	initHash, err := depositWalletBeaconInitCodeHash(config.DepositWalletBeacon, args)
	if err != nil {
		return "", err
	}
	salt := crypto.Keccak256Hash(args)
	addr := crypto.CreateAddress2(config.DepositWalletFactory.CommonAddress(), salt, initHash)
	return types.ExpectEvmAddress(strings.ToLower(addr.Hex()))
}

func encodeDepositWalletArgs(signer types.EvmAddress, config WalletDerivationConfig) ([]byte, error) {
	addressType, err := abi.NewType("address", "", nil)
	if err != nil {
		return nil, err
	}
	bytes32Type, err := abi.NewType("bytes32", "", nil)
	if err != nil {
		return nil, err
	}
	var walletID [32]byte
	copy(walletID[12:], signer.CommonAddress().Bytes())

	return (abi.Arguments{
		{Type: addressType},
		{Type: bytes32Type},
	}).Pack(config.DepositWalletFactory.CommonAddress(), walletID)
}

func depositWalletInitCodeHash(implementation types.EvmAddress, args []byte) ([]byte, error) {
	prefixBytes, err := computeERC1967Prefix(erc1967PrefixHex, len(args))
	if err != nil {
		return nil, err
	}
	push6009, _ := hex.DecodeString("6009")
	const2, _ := hex.DecodeString(erc1967Const2Hex)
	const1, _ := hex.DecodeString(erc1967Const1Hex)

	buf := make([]byte, 0, len(prefixBytes)+20+len(push6009)+len(const2)+len(const1)+len(args))
	buf = append(buf, prefixBytes...)
	buf = append(buf, implementation.CommonAddress().Bytes()...)
	buf = append(buf, push6009...)
	buf = append(buf, const2...)
	buf = append(buf, const1...)
	buf = append(buf, args...)
	return crypto.Keccak256(buf), nil
}

func depositWalletBeaconInitCodeHash(beacon types.EvmAddress, args []byte) ([]byte, error) {
	prefixBytes, err := computeERC1967Prefix(erc1967BeaconPrefixHex, len(args))
	if err != nil {
		return nil, err
	}
	const3, _ := hex.DecodeString(erc1967BeaconConst3Hex)
	const2, _ := hex.DecodeString(erc1967BeaconConst2Hex)
	const1, _ := hex.DecodeString(erc1967BeaconConst1Hex)

	buf := make([]byte, 0, len(prefixBytes)+20+len(const3)+len(const2)+len(const1)+len(args))
	buf = append(buf, prefixBytes...)
	buf = append(buf, beacon.CommonAddress().Bytes()...)
	buf = append(buf, const3...)
	buf = append(buf, const2...)
	buf = append(buf, const1...)
	buf = append(buf, args...)
	return crypto.Keccak256(buf), nil
}

func computeERC1967Prefix(baseHex string, argsByteLength int) ([]byte, error) {
	base, ok := new(big.Int).SetString(baseHex, 16)
	if !ok {
		return nil, fmt.Errorf("invalid ERC-1967 prefix hex: %q", baseHex)
	}
	shift := new(big.Int).Lsh(big.NewInt(int64(argsByteLength)), 56)
	prefix := new(big.Int).Add(base, shift)
	out := make([]byte, 10)
	prefix.FillBytes(out)
	return out, nil
}

// GetDepositWalletFactoryBeacon probes a deposit-wallet factory's beacon() getter via eth_call,
// returning types.ZeroAddress when the call reverts (legacy UUPS factory).
func GetDepositWalletFactoryBeacon(
	ctx context.Context,
	rpc *JsonRpcClient,
	factory types.EvmAddress,
	options ...RequestOptions,
) (types.EvmAddress, error) {
	if rpc == nil {
		return "", types.NewInvariantError("rpc client must not be nil")
	}
	data, err := rpc.EthCall(ctx, EthCallRequest{
		To:   factory,
		Data: factoryBeaconSelector,
	}, options...)
	if err != nil {
		if IsJsonRpcContractRevert(err) {
			return types.ZeroAddress, nil
		}
		return "", err
	}
	return decodeAddressReturnData(data)
}

// IsBeaconDepositWalletFactory reports whether factory exposes a non-zero beacon address.
func IsBeaconDepositWalletFactory(
	ctx context.Context,
	rpc *JsonRpcClient,
	factory types.EvmAddress,
	options ...RequestOptions,
) (bool, error) {
	beacon, err := GetDepositWalletFactoryBeacon(ctx, rpc, factory, options...)
	if err != nil {
		return false, err
	}
	return !types.IsSameEvmAddress(beacon, types.ZeroAddress), nil
}

// DeriveCurrentDepositWalletAddress queries the configured deposit-wallet factory on-chain
// to select beacon vs legacy UUPS deterministic wallet derivation.
func DeriveCurrentDepositWalletAddress(
	ctx context.Context,
	rpc *JsonRpcClient,
	signer types.EvmAddress,
	config WalletDerivationConfig,
	options ...RequestOptions,
) (types.EvmAddress, error) {
	isBeacon, err := IsBeaconDepositWalletFactory(ctx, rpc, config.DepositWalletFactory, options...)
	if err != nil {
		return "", err
	}
	if isBeacon {
		return DeriveBeaconDepositWalletAddress(signer, config)
	}
	return DeriveUupsDepositWalletAddress(signer, config)
}

func decodeAddressReturnData(data types.HexString) (types.EvmAddress, error) {
	s := string(data)
	if len(s) < 66 {
		return types.ZeroAddress, nil
	}
	return types.ExpectEvmAddress("0x" + s[len(s)-40:])
}

func classifyAccount(environment EnvironmentConfig, signer, wallet types.EvmAddress) (SignerType, gamma.WalletType) {
	if types.IsSameEvmAddress(wallet, signer) {
		return SignerTypeOwner, gamma.WalletTypeEOA
	}

	cfg := environment.WalletDerivation

	if derived, err := DeriveBeaconDepositWalletAddress(signer, cfg); err == nil && types.IsSameEvmAddress(wallet, derived) {
		return SignerTypeOwner, gamma.WalletTypeDepositWallet
	}

	if derived, err := DeriveUupsDepositWalletAddress(signer, cfg); err == nil && types.IsSameEvmAddress(wallet, derived) {
		return SignerTypeOwner, gamma.WalletTypeDepositWallet
	}

	if derived, err := DeriveSafeWalletAddress(signer, cfg); err == nil && types.IsSameEvmAddress(wallet, derived) {
		return SignerTypeOwner, gamma.WalletTypeGnosisSafe
	}

	if derived, err := DeriveProxyWalletAddress(signer, cfg); err == nil && types.IsSameEvmAddress(wallet, derived) {
		return SignerTypeOwner, gamma.WalletTypePolyProxy
	}

	// Default to a Deposit Wallet session key when the wallet cannot be derived from the signer.
	return SignerTypeSessionKey, gamma.WalletTypeDepositWallet
}
