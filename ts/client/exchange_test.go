package client

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/types"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// Fixture constants from packages/client/src/actions/orders/typed-data.test.ts:13-20.
const (
	testExchangeAddress      = types.EvmAddress("0x4bfb41d5b3570defd03c39a9a4d8de6bd8b8982e")
	testDepositWalletAddress = types.EvmAddress("0x57ffbc34de23124faeb8387fcd689d314e57accd")
	testEvmSignature         = types.EvmSignature("0x111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111b")
)

func createTestExchangeOrderInput(sigType clob.SignatureType) ExchangeOrderInput {
	zero := Bytes32Zero
	return ExchangeOrderInput{
		Builder:       &zero,
		Maker:         testDepositWalletAddress,
		MakerAmount:   "1000000",
		Metadata:      &zero,
		Salt:          "1",
		Side:          bindings.OrderSideBuy,
		SignatureType: sigType,
		Signer:        testDepositWalletAddress,
		TakerAmount:   "500000",
		Timestamp:     "0",
		TokenID:       bindings.ClobAssetId("1"),
	}
}

func TestCreateExchangeOrderTypedDataPayload(t *testing.T) {
	// Source: packages/client/src/actions/orders/typed-data.test.ts:22-84.
	t.Run("signs non-POLY_1271 orders directly against V2 domain", func(t *testing.T) {
		payload, err := CreateExchangeOrderTypedDataPayload(CreateExchangeOrderTypedDataPayloadParams{
			Domain: ExchangeOrderDomain{
				ChainID:         137,
				Exchange:        testExchangeAddress,
				ProtocolVersion: ExchangeOrderProtocolVersionV2,
			},
			Order: createTestExchangeOrderInput(clob.SignatureTypeEOA),
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if payload.Domain.Name != ExchangeProtocolName || payload.Domain.Version != "2" {
			t.Fatalf("unexpected domain: %+v", payload.Domain)
		}
		if payload.Domain.ChainID == nil || *payload.Domain.ChainID != 137 {
			t.Fatalf("unexpected chainId: %+v", payload.Domain.ChainID)
		}
		if payload.Domain.VerifyingContract == nil || *payload.Domain.VerifyingContract != testExchangeAddress {
			t.Fatalf("unexpected verifyingContract: %+v", payload.Domain.VerifyingContract)
		}
		if payload.PrimaryType != "Order" {
			t.Fatalf("PrimaryType = %q, want Order", payload.PrimaryType)
		}
		if len(payload.Types["Order"]) != 11 {
			t.Fatalf("Order fields count = %d, want 11", len(payload.Types["Order"]))
		}
		if payload.Message["side"] != uint8(0) {
			t.Fatalf("Message[side] = %#v, want uint8(0)", payload.Message["side"])
		}
	})

	t.Run("uses V3 domain version 3", func(t *testing.T) {
		domain := CreateExchangeV3OrderDomain(CreateExchangeV3OrderDomainParams{
			ChainID:  137,
			Exchange: testExchangeAddress,
		})
		payload, err := CreateExchangeOrderTypedDataPayload(CreateExchangeOrderTypedDataPayloadParams{
			Domain: domain,
			Order:  createTestExchangeOrderInput(clob.SignatureTypeEOA),
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if payload.Domain.Version != "3" {
			t.Fatalf("Domain.Version = %q, want 3", payload.Domain.Version)
		}
	})

	t.Run("wraps POLY_1271 orders with ERC-7739 TypedDataSign", func(t *testing.T) {
		payload, err := CreateExchangeOrderTypedDataPayload(CreateExchangeOrderTypedDataPayloadParams{
			Domain: ExchangeOrderDomain{
				ChainID:         137,
				Exchange:        testExchangeAddress,
				ProtocolVersion: ExchangeOrderProtocolVersionV2,
			},
			Order: createTestExchangeOrderInput(clob.SignatureTypePoly1271),
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if payload.PrimaryType != "TypedDataSign" {
			t.Fatalf("PrimaryType = %q, want TypedDataSign", payload.PrimaryType)
		}
		if payload.Message["name"] != "DepositWallet" || payload.Message["version"] != "1" {
			t.Fatalf("unexpected message domain: %+v", payload.Message)
		}
		if payload.Message["verifyingContract"] != testDepositWalletAddress {
			t.Fatalf("verifyingContract = %v, want %v", payload.Message["verifyingContract"], testDepositWalletAddress)
		}
		if payload.Message["salt"] != Bytes32Zero {
			t.Fatalf("salt = %v, want %v", payload.Message["salt"], Bytes32Zero)
		}
		wantDomainTypes := []TypedDataField{
			{Name: "name", Type: "string"},
			{Name: "version", Type: "string"},
			{Name: "chainId", Type: "uint256"},
			{Name: "verifyingContract", Type: "address"},
		}
		if !reflect.DeepEqual(payload.Types["EIP712Domain"], wantDomainTypes) {
			t.Fatalf("EIP712Domain = %+v, want %+v", payload.Types["EIP712Domain"], wantDomainTypes)
		}
	})
}

func TestExchangeEIP712HashesAndECDSASigning(t *testing.T) {
	// Independent EIP-712 vectors derived via PyCryptodome Keccak-256 directly from exchange.ts
	// and typed-data.test.ts:117-140 fixtures.
	const (
		wantOrderTypeHash        = "0xbb86318a2138f5fa8ae32fbe8e659f8fcf13cc6ae4014a707893055433818589"
		wantV2DomainSep          = "0xdf32864c97f6cdcb1823d5197ae11b39e229d94ef4beba15803ebbce9f6365c3"
		wantV3DomainSep          = "0xf7928044de86c8ed21cfa86de2322973b2a0549e70ab23b413399475e34d5113"
		wantContentsEOABuy       = "0x4ce87ea374e0b869dca61d8ce7be59ca935390153570f3d5f61cf4f1a4aa061d"
		wantV2DigestEOABuy       = "0xa511aa6ff25ecfc36227717b080802396f686a8cf012fe38b4c30153b91be7a5"
		wantV3DigestEOABuy       = "0xf44df69dcb74a707d9df1afee38ef40f963ec3a6b9458d71825601e739168937"
		wantContents1271Buy      = "0xfca95afd8be6199fbb0189b64e56dcb699ff65de2c0537634ea75429c10a1369"
		wantV2Digest1271Buy      = "0x1b9566eedd9589a73275df23a3a9d9e2e9897e76d31cd46d436f1b824d161b33"
		wantProdV3DomainSep      = "0x466c63910185bbd55e8679264200c4e0abdcbb0c6264eb3d41d13326022e095b"
		wantContentsSafeSell     = "0x8ecfe4659782f220916df4ac7dc4e9622b36432f57d4996db637e0ff5fb03854"
		wantProdV3DigestSafeSell = "0x114c0a66e5843ff8ff98e4fe23c83b59816c262ec5dd7fa8d7ad97e8b721908d"
	)

	if got := crypto.Keccak256Hash([]byte(OrderTypeString)); got != common.HexToHash(wantOrderTypeHash) {
		t.Fatalf("OrderTypeHash = %s, want %s", got.Hex(), wantOrderTypeHash)
	}

	v2Domain := ExchangeOrderDomain{ChainID: 137, Exchange: testExchangeAddress, ProtocolVersion: ExchangeOrderProtocolVersionV2}
	v3Domain := CreateExchangeV3OrderDomain(CreateExchangeV3OrderDomainParams{ChainID: 137, Exchange: testExchangeAddress})
	prodStdV2Domain := ExchangeOrderDomain{ChainID: 137, Exchange: ProductionStandardExchange, ProtocolVersion: ExchangeOrderProtocolVersionV2}
	prodNegV2Domain := ExchangeOrderDomain{ChainID: 137, Exchange: ProductionNegRiskExchange, ProtocolVersion: ExchangeOrderProtocolVersionV2}
	prodV3Domain := CreateExchangeV3OrderDomain(CreateExchangeV3OrderDomainParams{ChainID: 137, Exchange: ProductionExchangeV3})

	// Independent production domain separators derived via PyCryptodome Keccak-256 and cross-verified with Rust FFI.
	const (
		wantProdStdV2DomainSep = "0x3264e159346253e26a64e00b69032db0e7d32f94628de3e6eecb50304d7af3d2"
		wantProdNegV2DomainSep = "0x9b858f53327b0bd13af8ec14cfb35234fb9eb7b0504d1a4e61f433840d30e81a"
	)

	domainCases := []struct {
		name   string
		domain ExchangeOrderDomain
		want   string
	}{
		{name: "V2 test exchange", domain: v2Domain, want: wantV2DomainSep},
		{name: "V3 test exchange", domain: v3Domain, want: wantV3DomainSep},
		{name: "V2 production standard exchange", domain: prodStdV2Domain, want: wantProdStdV2DomainSep},
		{name: "V2 production negRisk exchange", domain: prodNegV2Domain, want: wantProdNegV2DomainSep},
		{name: "V3 production exchange", domain: prodV3Domain, want: wantProdV3DomainSep},
	}
	for _, tc := range domainCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CreateExchangeOrderDomainSeparator(tc.domain)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("domainSeparator = %s, want %s", got, tc.want)
			}
		})
	}

	eoaOrder := createTestExchangeOrderInput(clob.SignatureTypeEOA)
	poly1271Order := createTestExchangeOrderInput(clob.SignatureTypePoly1271)
	safeSellOrder := ExchangeOrderInput{
		Maker:         types.EvmAddress("0x766b6851a199bf91ae3fa13b1cfac5187355118f"),
		Signer:        testSignerAddress,
		TokenID:       bindings.ClobAssetId("1234567890"),
		MakerAmount:   "2500000",
		TakerAmount:   "1250000",
		Side:          bindings.OrderSideSell,
		SignatureType: clob.SignatureTypePolyGnosisSafe,
		Salt:          "9007199254740991",
		Timestamp:     "1739491200000",
	}

	digestCases := []struct {
		name         string
		domain       ExchangeOrderDomain
		order        ExchangeOrderInput
		wantContents string
		wantDigest   string
	}{
		{name: "V2 EOA BUY", domain: v2Domain, order: eoaOrder, wantContents: wantContentsEOABuy, wantDigest: wantV2DigestEOABuy},
		{name: "V3 EOA BUY", domain: v3Domain, order: eoaOrder, wantContents: wantContentsEOABuy, wantDigest: wantV3DigestEOABuy},
		{name: "V2 POLY_1271 BUY", domain: v2Domain, order: poly1271Order, wantContents: wantContents1271Buy, wantDigest: wantV2Digest1271Buy},
		{name: "Prod V3 Safe SELL", domain: prodV3Domain, order: safeSellOrder, wantContents: wantContentsSafeSell, wantDigest: wantProdV3DigestSafeSell},
	}

	privKey, err := crypto.HexToECDSA(testPrivateKeyHex)
	if err != nil {
		t.Fatalf("HexToECDSA: %v", err)
	}

	for _, tc := range digestCases {
		t.Run(tc.name, func(t *testing.T) {
			contents, err := CreateExchangeOrderContentsHash(tc.order)
			if err != nil {
				t.Fatalf("CreateExchangeOrderContentsHash() error: %v", err)
			}
			if string(contents) != tc.wantContents {
				t.Fatalf("contentsHash = %s, want %s", contents, tc.wantContents)
			}

			params := CreateExchangeOrderTypedDataPayloadParams{Domain: tc.domain, Order: tc.order}
			digest, err := HashExchangeOrderTypedData(params)
			if err != nil {
				t.Fatalf("HashExchangeOrderTypedData() error: %v", err)
			}
			if digest != common.HexToHash(tc.wantDigest) {
				t.Fatalf("digest = %s, want %s", digest.Hex(), tc.wantDigest)
			}

			rawSig, err := SignDigest(digest, privKey)
			if err != nil {
				t.Fatalf("SignDigest() error: %v", err)
			}
			sigBytes, err := hex.DecodeString(string(rawSig)[2:])
			if err != nil {
				t.Fatalf("decode rawSig: %v", err)
			}
			if len(sigBytes) != 65 {
				t.Fatalf("len(sigBytes) = %d, want 65", len(sigBytes))
			}
			if sigBytes[64] != 27 && sigBytes[64] != 28 {
				t.Fatalf("v = %d, want 27 or 28", sigBytes[64])
			}

			// Verify ECDSA recovery with v-27 matches testSignerAddress.
			rec := make([]byte, 65)
			copy(rec, sigBytes)
			rec[64] -= 27
			pub, err := crypto.SigToPub(digest.Bytes(), rec)
			if err != nil {
				t.Fatalf("SigToPub: %v", err)
			}
			if addr := crypto.PubkeyToAddress(*pub); addr != testSignerAddress.CommonAddress() {
				t.Fatalf("recovered = %s, want %s", addr.Hex(), testSignerAddress)
			}

			// Verify SignExchangeOrder determinism.
			signed1, err := SignExchangeOrder(params, privKey)
			if err != nil {
				t.Fatalf("SignExchangeOrder: %v", err)
			}
			signed2, err := SignExchangeOrder(params, privKey)
			if err != nil {
				t.Fatalf("SignExchangeOrder second call: %v", err)
			}
			if signed1 != signed2 {
				t.Fatalf("SignExchangeOrder is not deterministic: %s != %s", signed1, signed2)
			}
		})
	}
}

func TestCreateExchangeOrderSignature(t *testing.T) {
	// Source: packages/client/src/actions/orders/typed-data.test.ts:86-115.
	domain := ExchangeOrderDomain{
		ChainID:         137,
		Exchange:        testExchangeAddress,
		ProtocolVersion: ExchangeOrderProtocolVersionV2,
	}

	t.Run("returns non-POLY_1271 signature unchanged", func(t *testing.T) {
		got, err := CreateExchangeOrderSignature(CreateExchangeOrderSignatureParams{
			Domain:    domain,
			Order:     createTestExchangeOrderInput(clob.SignatureTypePolyProxy),
			Signature: testEvmSignature,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if string(got) != string(testEvmSignature) {
			t.Fatalf("got %s, want %s", got, testEvmSignature)
		}
	})

	t.Run("wraps POLY_1271 signature for ERC-7739 validation", func(t *testing.T) {
		got, err := CreateExchangeOrderSignature(CreateExchangeOrderSignatureParams{
			Domain:    domain,
			Order:     createTestExchangeOrderInput(clob.SignatureTypePoly1271),
			Signature: testEvmSignature,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		contentsTypeHex := hex.EncodeToString([]byte(OrderTypeString))
		contentsTypeLenHex := fmt.Sprintf("%04x", len(OrderTypeString))

		if string(got) == string(testEvmSignature) {
			t.Fatalf("expected wrapped ERC-7739 signature, got raw signature")
		}
		if !strings.HasPrefix(string(got), string(testEvmSignature)) {
			t.Fatalf("wrapped signature does not start with raw signature")
		}
		if !strings.HasSuffix(string(got), contentsTypeHex+contentsTypeLenHex) {
			t.Fatalf("wrapped signature does not end with contentsType || contentsTypeLength")
		}
		wantLen := 2 + 65*2 + 32*2 + 32*2 + len(OrderTypeString)*2 + 2*2
		if len(got) != wantLen {
			t.Fatalf("len(signature) = %d, want %d", len(got), wantLen)
		}
	})
}

func TestEncodeExchangeOrderSideAndAmounts(t *testing.T) {
	// Source: packages/client/src/exchange.ts:193-221,341-345.
	sideCases := []struct {
		side    bindings.OrderSide
		want    uint8
		wantErr bool
	}{
		{side: bindings.OrderSideBuy, want: 0},
		{side: bindings.OrderSideSell, want: 1},
		{side: bindings.OrderSide("INVALID"), wantErr: true},
	}
	for _, tc := range sideCases {
		got, err := EncodeExchangeOrderSide(tc.side)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("EncodeExchangeOrderSide(%q) expected error", tc.side)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("EncodeExchangeOrderSide(%q) = (%d, %v), want (%d, nil)", tc.side, got, err, tc.want)
		}
	}

	amountCases := []struct {
		name      string
		side      bindings.OrderSide
		price     int64
		size      int64
		wantMaker string
		wantTaker string
	}{
		// BUY: maker = ceil(price*size / 1e6), taker = size
		{name: "BUY exact", side: bindings.OrderSideBuy, price: 500_000, size: 2_000_000, wantMaker: "1000000", wantTaker: "2000000"},
		{name: "BUY rounds up", side: bindings.OrderSideBuy, price: 333_333, size: 1_000_001, wantMaker: "333334", wantTaker: "1000001"},
		// SELL: maker = size, taker = floor(price*size / 1e6)
		{name: "SELL exact", side: bindings.OrderSideSell, price: 500_000, size: 2_000_000, wantMaker: "2000000", wantTaker: "1000000"},
		{name: "SELL rounds down", side: bindings.OrderSideSell, price: 333_333, size: 1_000_001, wantMaker: "1000001", wantTaker: "333333"},
	}
	for _, tc := range amountCases {
		t.Run(tc.name, func(t *testing.T) {
			maker, err := CalculateExchangeOrderMakerAmount(tc.side, big.NewInt(tc.price), big.NewInt(tc.size))
			if err != nil || maker != tc.wantMaker {
				t.Fatalf("maker = (%q, %v), want (%q, nil)", maker, err, tc.wantMaker)
			}
			taker, err := CalculateExchangeOrderTakerAmount(tc.side, big.NewInt(tc.price), big.NewInt(tc.size))
			if err != nil || taker != tc.wantTaker {
				t.Fatalf("taker = (%q, %v), want (%q, nil)", taker, err, tc.wantTaker)
			}
		})
	}
}
