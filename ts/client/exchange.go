// 翻译自 packages/client/src/exchange.ts
package client

import (
	"crypto/ecdsa"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const (
	// ExchangeProtocolName is the EIP-712 domain name for Polymarket CTF Exchange orders.
	ExchangeProtocolName = "Polymarket CTF Exchange"
	// DepositWalletDomainName is the nested ERC-7739 domain name for Deposit Wallet orders.
	DepositWalletDomainName = "DepositWallet"
	// DepositWalletDomainVersion is the nested ERC-7739 domain version for Deposit Wallet orders.
	DepositWalletDomainVersion = "1"
	// Bytes32Zero is the 32-byte all-zero hex constant used for empty metadata/builder/salt fields.
	Bytes32Zero types.HexString = "0x0000000000000000000000000000000000000000000000000000000000000000"

	// OrderTypeString is the canonical 11-field EIP-712 type string for Exchange V2/V3 orders.
	OrderTypeString = "Order(uint256 salt,address maker,address signer,uint256 tokenId,uint256 makerAmount,uint256 takerAmount,uint8 side,uint8 signatureType,uint256 timestamp,bytes32 metadata,bytes32 builder)"

	exchangeDomainTypeString = "EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"
	typedDataSignTypeString  = "TypedDataSign(Order contents,string name,string version,uint256 chainId,address verifyingContract,bytes32 salt)" + OrderTypeString
)

func exchangeEIP712DomainFields() []TypedDataField {
	return []TypedDataField{
		{Name: "name", Type: "string"},
		{Name: "version", Type: "string"},
		{Name: "chainId", Type: "uint256"},
		{Name: "verifyingContract", Type: "address"},
	}
}

func exchangeOrderFields() []TypedDataField {
	return []TypedDataField{
		{Name: "salt", Type: "uint256"},
		{Name: "maker", Type: "address"},
		{Name: "signer", Type: "address"},
		{Name: "tokenId", Type: "uint256"},
		{Name: "makerAmount", Type: "uint256"},
		{Name: "takerAmount", Type: "uint256"},
		{Name: "side", Type: "uint8"},
		{Name: "signatureType", Type: "uint8"},
		{Name: "timestamp", Type: "uint256"},
		{Name: "metadata", Type: "bytes32"},
		{Name: "builder", Type: "bytes32"},
	}
}

func exchangeTypedDataSignFields() []TypedDataField {
	return []TypedDataField{
		{Name: "contents", Type: "Order"},
		{Name: "name", Type: "string"},
		{Name: "version", Type: "string"},
		{Name: "chainId", Type: "uint256"},
		{Name: "verifyingContract", Type: "address"},
		{Name: "salt", Type: "bytes32"},
	}
}

// ExchangeOrderProtocolVersion selects the EIP-712 domain version ("2" for Exchange V2, "3" for Exchange V3).
type ExchangeOrderProtocolVersion string

const (
	ExchangeOrderProtocolVersionV2 ExchangeOrderProtocolVersion = "2"
	ExchangeOrderProtocolVersionV3 ExchangeOrderProtocolVersion = "3"
)

// ExchangeOrderDomain identifies the exchange contract and EIP-712 domain version for order signing.
type ExchangeOrderDomain struct {
	ChainID         int64
	Exchange        types.EvmAddress
	ProtocolVersion ExchangeOrderProtocolVersion
}

// ExchangeOrderInput holds the 11 order fields prior to EIP-712 encoding.
// Salt and Timestamp must be provided explicitly by the caller for determinism.
type ExchangeOrderInput struct {
	Builder       *types.HexString
	Maker         types.EvmAddress
	MakerAmount   string
	Metadata      *types.HexString
	Salt          string
	Side          bindings.OrderSide
	SignatureType clob.SignatureType
	Signer        types.EvmAddress
	TakerAmount   string
	Timestamp     string
	TokenID       bindings.ClobAssetId
}

// ExchangeOrderMessage holds the normalized EIP-712 typed-data message values for an Order.
type ExchangeOrderMessage struct {
	Builder       types.HexString
	Maker         types.EvmAddress
	MakerAmount   *big.Int
	Metadata      types.HexString
	Salt          *big.Int
	Side          uint8
	SignatureType clob.SignatureType
	Signer        types.EvmAddress
	TakerAmount   *big.Int
	Timestamp     *big.Int
	TokenID       *big.Int
}

// CreateExchangeOrderTypedDataPayloadParams groups domain and order for payload generation.
type CreateExchangeOrderTypedDataPayloadParams struct {
	Domain ExchangeOrderDomain
	Order  ExchangeOrderInput
}

// CreateExchangeOrderSignatureParams groups domain, order, and raw ECDSA signature for formatting.
type CreateExchangeOrderSignatureParams struct {
	Domain    ExchangeOrderDomain
	Order     ExchangeOrderInput
	Signature types.EvmSignature
}

// CreateExchangeV3OrderDomainParams defines chainId and exchange contract for an Exchange V3 domain.
type CreateExchangeV3OrderDomainParams struct {
	ChainID  int64
	Exchange types.EvmAddress
}

// CreateExchangeV3OrderDomain constructs an ExchangeOrderDomain with ProtocolVersion V3 ("3").
func CreateExchangeV3OrderDomain(params CreateExchangeV3OrderDomainParams) ExchangeOrderDomain {
	return ExchangeOrderDomain{
		ChainID:         params.ChainID,
		Exchange:        params.Exchange,
		ProtocolVersion: ExchangeOrderProtocolVersionV3,
	}
}

// CreateExchangeOrderTypedDataPayload constructs the EIP-712 TypedDataPayload for an order.
// Non-POLY_1271 orders sign directly as primaryType "Order"; POLY_1271 orders wrap in ERC-7739 "TypedDataSign".
func CreateExchangeOrderTypedDataPayload(params CreateExchangeOrderTypedDataPayloadParams) (TypedDataPayload, error) {
	orderPayload, err := createLegacyExchangeOrderTypedDataPayload(params.Domain, params.Order)
	if err != nil {
		return TypedDataPayload{}, err
	}

	if params.Order.SignatureType != clob.SignatureTypePoly1271 {
		return orderPayload, nil
	}

	return TypedDataPayload{
		Domain: createExchangeOrderTypedDataDomain(params.Domain),
		Message: map[string]any{
			"chainId":           params.Domain.ChainID,
			"contents":          orderPayload.Message,
			"name":              DepositWalletDomainName,
			"salt":              Bytes32Zero,
			"verifyingContract": params.Order.Signer,
			"version":           DepositWalletDomainVersion,
		},
		PrimaryType: "TypedDataSign",
		Types: TypedData{
			"EIP712Domain":  exchangeEIP712DomainFields(),
			"Order":         exchangeOrderFields(),
			"TypedDataSign": exchangeTypedDataSignFields(),
		},
	}, nil
}

// CreateExchangeOrderSignature returns the signature unchanged for non-POLY_1271 orders, or wraps it
// into the ERC-7739 contract-signature envelope for POLY_1271 orders.
func CreateExchangeOrderSignature(params CreateExchangeOrderSignatureParams) (types.HexString, error) {
	if _, err := types.ExpectEvmSignature(string(params.Signature)); err != nil {
		return "", err
	}

	if params.Order.SignatureType != clob.SignatureTypePoly1271 {
		return types.HexString(params.Signature), nil
	}

	domainSep, err := CreateExchangeOrderDomainSeparator(params.Domain)
	if err != nil {
		return "", err
	}
	contentsHash, err := CreateExchangeOrderContentsHash(params.Order)
	if err != nil {
		return "", err
	}

	contentsType := hex.EncodeToString([]byte(OrderTypeString))
	contentsTypeLength := fmt.Sprintf("%04x", len(OrderTypeString))

	wrapped := "0x" +
		string(params.Signature)[2:] +
		string(domainSep)[2:] +
		string(contentsHash)[2:] +
		contentsType +
		contentsTypeLength

	sig, err := types.ExpectErc1271Signature(wrapped)
	if err != nil {
		return "", err
	}
	return types.HexString(sig), nil
}

// CalculateExchangeOrderMakerAmount computes the e6 base-unit amount the order owner gives:
// `price * size` rounded up for BUY, or `size` for SELL.
func CalculateExchangeOrderMakerAmount(side bindings.OrderSide, price, size *big.Int) (string, error) {
	if price == nil || size == nil {
		return "", errors.New("price and size must not be nil")
	}
	if err := side.Validate(); err != nil {
		return "", err
	}
	if side == bindings.OrderSideSell {
		return size.String(), nil
	}
	prod := new(big.Int).Mul(price, size)
	prod.Add(prod, big.NewInt(999_999))
	prod.Quo(prod, big.NewInt(1_000_000))
	return prod.String(), nil
}

// CalculateExchangeOrderTakerAmount computes the e6 base-unit amount the order owner receives:
// `size` for BUY, or `price * size` rounded down for SELL.
func CalculateExchangeOrderTakerAmount(side bindings.OrderSide, price, size *big.Int) (string, error) {
	if price == nil || size == nil {
		return "", errors.New("price and size must not be nil")
	}
	if err := side.Validate(); err != nil {
		return "", err
	}
	if side == bindings.OrderSideSell {
		prod := new(big.Int).Mul(price, size)
		prod.Quo(prod, big.NewInt(1_000_000))
		return prod.String(), nil
	}
	return size.String(), nil
}

// CreateExchangeOrderMessage normalizes ExchangeOrderInput into an ExchangeOrderMessage.
func CreateExchangeOrderMessage(order ExchangeOrderInput) (ExchangeOrderMessage, error) {
	if _, err := types.ExpectEvmAddress(string(order.Maker)); err != nil {
		return ExchangeOrderMessage{}, fmt.Errorf("maker: %w", err)
	}
	if _, err := types.ExpectEvmAddress(string(order.Signer)); err != nil {
		return ExchangeOrderMessage{}, fmt.Errorf("signer: %w", err)
	}
	if err := order.SignatureType.Validate(); err != nil {
		return ExchangeOrderMessage{}, err
	}

	side, err := EncodeExchangeOrderSide(order.Side)
	if err != nil {
		return ExchangeOrderMessage{}, err
	}

	salt, err := parseUint256String("salt", order.Salt)
	if err != nil {
		return ExchangeOrderMessage{}, err
	}
	tokenID, err := parseUint256String("tokenId", string(order.TokenID))
	if err != nil {
		return ExchangeOrderMessage{}, err
	}
	makerAmount, err := parseUint256String("makerAmount", order.MakerAmount)
	if err != nil {
		return ExchangeOrderMessage{}, err
	}
	takerAmount, err := parseUint256String("takerAmount", order.TakerAmount)
	if err != nil {
		return ExchangeOrderMessage{}, err
	}
	timestamp, err := parseUint256String("timestamp", order.Timestamp)
	if err != nil {
		return ExchangeOrderMessage{}, err
	}

	metadata := Bytes32Zero
	if order.Metadata != nil {
		metadata = *order.Metadata
	}
	if _, err := parseBytes32Hex("metadata", metadata); err != nil {
		return ExchangeOrderMessage{}, err
	}

	builder := Bytes32Zero
	if order.Builder != nil {
		builder = *order.Builder
	}
	if _, err := parseBytes32Hex("builder", builder); err != nil {
		return ExchangeOrderMessage{}, err
	}

	return ExchangeOrderMessage{
		Builder:       builder,
		Maker:         order.Maker,
		MakerAmount:   makerAmount,
		Metadata:      metadata,
		Salt:          salt,
		Side:          side,
		SignatureType: order.SignatureType,
		Signer:        order.Signer,
		TakerAmount:   takerAmount,
		Timestamp:     timestamp,
		TokenID:       tokenID,
	}, nil
}

// CreateExchangeOrderDomainSeparator computes the EIP-712 domain separator for Exchange V2 ("2") or V3 ("3").
func CreateExchangeOrderDomainSeparator(domain ExchangeOrderDomain) (types.HexString, error) {
	if domain.ChainID < 0 {
		return "", fmt.Errorf("invalid chainId: %d", domain.ChainID)
	}
	if domain.ProtocolVersion != ExchangeOrderProtocolVersionV2 &&
		domain.ProtocolVersion != ExchangeOrderProtocolVersionV3 {
		return "", fmt.Errorf("unsupported exchange protocol version: %q", domain.ProtocolVersion)
	}
	if _, err := types.ExpectEvmAddress(string(domain.Exchange)); err != nil {
		return "", fmt.Errorf("exchange: %w", err)
	}

	bytes32Type, err := abi.NewType("bytes32", "", nil)
	if err != nil {
		return "", err
	}
	uint256Type, err := abi.NewType("uint256", "", nil)
	if err != nil {
		return "", err
	}
	addressType, err := abi.NewType("address", "", nil)
	if err != nil {
		return "", err
	}

	domainTypeHash := crypto.Keccak256Hash([]byte(exchangeDomainTypeString))
	protocolNameHash := crypto.Keccak256Hash([]byte(ExchangeProtocolName))
	versionHash := crypto.Keccak256Hash([]byte(string(domain.ProtocolVersion)))

	encoded, err := (abi.Arguments{
		{Type: bytes32Type},
		{Type: bytes32Type},
		{Type: bytes32Type},
		{Type: uint256Type},
		{Type: addressType},
	}).Pack(
		domainTypeHash,
		protocolNameHash,
		versionHash,
		big.NewInt(domain.ChainID),
		domain.Exchange.CommonAddress(),
	)
	if err != nil {
		return "", err
	}

	return types.ExpectHexString(strings.ToLower(crypto.Keccak256Hash(encoded).Hex()))
}

// CreateExchangeOrderContentsHash computes the EIP-712 struct hash of the 11-field Order message.
func CreateExchangeOrderContentsHash(order ExchangeOrderInput) (types.HexString, error) {
	msg, err := CreateExchangeOrderMessage(order)
	if err != nil {
		return "", err
	}

	bytes32Type, err := abi.NewType("bytes32", "", nil)
	if err != nil {
		return "", err
	}
	uint256Type, err := abi.NewType("uint256", "", nil)
	if err != nil {
		return "", err
	}
	addressType, err := abi.NewType("address", "", nil)
	if err != nil {
		return "", err
	}
	uint8Type, err := abi.NewType("uint8", "", nil)
	if err != nil {
		return "", err
	}

	orderTypeHash := crypto.Keccak256Hash([]byte(OrderTypeString))
	metadataBytes, err := parseBytes32Hex("metadata", msg.Metadata)
	if err != nil {
		return "", err
	}
	builderBytes, err := parseBytes32Hex("builder", msg.Builder)
	if err != nil {
		return "", err
	}

	encoded, err := (abi.Arguments{
		{Type: bytes32Type},
		{Type: uint256Type},
		{Type: addressType},
		{Type: addressType},
		{Type: uint256Type},
		{Type: uint256Type},
		{Type: uint256Type},
		{Type: uint8Type},
		{Type: uint8Type},
		{Type: uint256Type},
		{Type: bytes32Type},
		{Type: bytes32Type},
	}).Pack(
		orderTypeHash,
		msg.Salt,
		msg.Maker.CommonAddress(),
		msg.Signer.CommonAddress(),
		msg.TokenID,
		msg.MakerAmount,
		msg.TakerAmount,
		msg.Side,
		uint8(msg.SignatureType),
		msg.Timestamp,
		metadataBytes,
		builderBytes,
	)
	if err != nil {
		return "", err
	}

	return types.ExpectHexString(strings.ToLower(crypto.Keccak256Hash(encoded).Hex()))
}

// HashExchangeOrderTypedData computes the exact EIP-712 digest to sign for an exchange order
// (supporting both direct Order signing and POLY_1271 ERC-7739 TypedDataSign wrapping).
func HashExchangeOrderTypedData(params CreateExchangeOrderTypedDataPayloadParams) (common.Hash, error) {
	domainSepHex, err := CreateExchangeOrderDomainSeparator(params.Domain)
	if err != nil {
		return common.Hash{}, err
	}
	contentsHashHex, err := CreateExchangeOrderContentsHash(params.Order)
	if err != nil {
		return common.Hash{}, err
	}

	domainSep := common.HexToHash(string(domainSepHex))
	contentsHash := common.HexToHash(string(contentsHashHex))

	if params.Order.SignatureType != clob.SignatureTypePoly1271 {
		return eip712Digest(domainSep, contentsHash), nil
	}

	bytes32Type, err := abi.NewType("bytes32", "", nil)
	if err != nil {
		return common.Hash{}, err
	}
	uint256Type, err := abi.NewType("uint256", "", nil)
	if err != nil {
		return common.Hash{}, err
	}
	addressType, err := abi.NewType("address", "", nil)
	if err != nil {
		return common.Hash{}, err
	}

	typedDataSignTypeHash := crypto.Keccak256Hash([]byte(typedDataSignTypeString))
	walletNameHash := crypto.Keccak256Hash([]byte(DepositWalletDomainName))
	walletVersionHash := crypto.Keccak256Hash([]byte(DepositWalletDomainVersion))
	var zeroSalt [32]byte

	encoded, err := (abi.Arguments{
		{Type: bytes32Type},
		{Type: bytes32Type},
		{Type: bytes32Type},
		{Type: bytes32Type},
		{Type: uint256Type},
		{Type: addressType},
		{Type: bytes32Type},
	}).Pack(
		typedDataSignTypeHash,
		contentsHash,
		walletNameHash,
		walletVersionHash,
		big.NewInt(params.Domain.ChainID),
		params.Order.Signer.CommonAddress(),
		zeroSalt,
	)
	if err != nil {
		return common.Hash{}, err
	}

	structHash := crypto.Keccak256Hash(encoded)
	return eip712Digest(domainSep, structHash), nil
}

// SignDigest produces a deterministic 65-byte ECDSA signature [R || S || V] over a 32-byte digest
// with Ethereum recovery ID convention (v + 27, so v is 27 or 28).
func SignDigest(digest common.Hash, privKey *ecdsa.PrivateKey) (types.EvmSignature, error) {
	if privKey == nil {
		return "", errors.New("private key must not be nil")
	}
	sig, err := crypto.Sign(digest.Bytes(), privKey)
	if err != nil {
		return "", err
	}
	if len(sig) != 65 {
		return "", fmt.Errorf("unexpected signature length: %d", len(sig))
	}
	if sig[64] < 27 {
		sig[64] += 27
	}
	return types.ExpectEvmSignature("0x" + hex.EncodeToString(sig))
}

// SignExchangeOrder hashes, ECDSA-signs (with v+27), and formats an exchange order signature.
func SignExchangeOrder(params CreateExchangeOrderTypedDataPayloadParams, privKey *ecdsa.PrivateKey) (types.HexString, error) {
	digest, err := HashExchangeOrderTypedData(params)
	if err != nil {
		return "", err
	}
	rawSig, err := SignDigest(digest, privKey)
	if err != nil {
		return "", err
	}
	return CreateExchangeOrderSignature(CreateExchangeOrderSignatureParams{
		Domain:    params.Domain,
		Order:     params.Order,
		Signature: rawSig,
	})
}

// EncodeExchangeOrderSide encodes OrderSide into the EIP-712 uint8 representation (BUY=0, SELL=1).
func EncodeExchangeOrderSide(side bindings.OrderSide) (uint8, error) {
	switch side {
	case bindings.OrderSideBuy:
		return 0, nil
	case bindings.OrderSideSell:
		return 1, nil
	default:
		return 0, fmt.Errorf("invalid exchange order side: %q", side)
	}
}

// EncodeExchangeOrderSideUint8 validates an already numeric order side (0 or 1).
func EncodeExchangeOrderSideUint8(side uint8) (uint8, error) {
	if side != 0 && side != 1 {
		return 0, fmt.Errorf("invalid numeric exchange order side: %d", side)
	}
	return side, nil
}

func createLegacyExchangeOrderTypedDataPayload(domain ExchangeOrderDomain, order ExchangeOrderInput) (TypedDataPayload, error) {
	msg, err := CreateExchangeOrderMessage(order)
	if err != nil {
		return TypedDataPayload{}, err
	}

	return TypedDataPayload{
		Domain: createExchangeOrderTypedDataDomain(domain),
		Message: map[string]any{
			"builder":       msg.Builder,
			"maker":         msg.Maker,
			"makerAmount":   msg.MakerAmount,
			"metadata":      msg.Metadata,
			"salt":          msg.Salt,
			"side":          msg.Side,
			"signatureType": uint8(msg.SignatureType),
			"signer":        msg.Signer,
			"takerAmount":   msg.TakerAmount,
			"timestamp":     msg.Timestamp,
			"tokenId":       msg.TokenID,
		},
		PrimaryType: "Order",
		Types: TypedData{
			"EIP712Domain": exchangeEIP712DomainFields(),
			"Order":        exchangeOrderFields(),
		},
	}, nil
}

func createExchangeOrderTypedDataDomain(domain ExchangeOrderDomain) TypedDataDomain {
	chainID := domain.ChainID
	exchange := domain.Exchange
	return TypedDataDomain{
		ChainID:           &chainID,
		Name:              ExchangeProtocolName,
		VerifyingContract: &exchange,
		Version:           string(domain.ProtocolVersion),
	}
}

func parseUint256String(field, raw string) (*big.Int, error) {
	v, err := parseJSBigInt(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	if v.Sign() < 0 || v.Cmp(uint256Max()) > 0 {
		return nil, fmt.Errorf("%s: out of uint256 range", field)
	}
	return v, nil
}

func parseBytes32Hex(field string, value types.HexString) ([32]byte, error) {
	var out [32]byte
	s := string(value)
	if !types.IsHexString(s) || len(s) != 66 {
		return out, fmt.Errorf("%s: expected 32-byte hex string, got %q", field, s)
	}
	b, err := hex.DecodeString(s[2:])
	if err != nil {
		return out, fmt.Errorf("%s: %w", field, err)
	}
	copy(out[:], b)
	return out, nil
}
