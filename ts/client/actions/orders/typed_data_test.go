package orders

import (
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

func TestCreateOrderTypedDataPayloadAndSignature(t *testing.T) {
	// Source: packages/client/src/actions/orders/typed-data.test.ts:13-140.
	const (
		exchangeAddress      = types.EvmAddress("0x4bfb41d5b3570defd03c39a9a4d8de6bd8b8982e")
		depositWalletAddress = types.EvmAddress("0x57ffbc34de23124faeb8387fcd689d314e57accd")
		evmSignature         = types.EvmSignature("0x111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111b")
	)

	fixture := func(sigType clob.SignatureType) UnsignedOrder {
		return UnsignedOrder{
			Builder:         client.Bytes32Zero,
			ChainID:         137,
			ExchangeAddress: exchangeAddress,
			Expiration:      0,
			Maker:           depositWalletAddress,
			MakerAmount:     "1000000",
			Metadata:        client.Bytes32Zero,
			OrderType:       bindings.OrderTypeGTC,
			ProtocolVersion: client.ExchangeOrderProtocolVersionV2,
			Salt:            "1",
			Side:            bindings.OrderSideBuy,
			SignatureType:   sigType,
			Signer:          depositWalletAddress,
			TakerAmount:     "500000",
			Timestamp:       "0",
			TokenId:         "1",
		}
	}

	t.Run("wraps POLY_1271 orders with TypedDataSign", func(t *testing.T) {
		payload, err := CreateOrderTypedDataPayload(fixture(clob.SignatureTypePoly1271))
		if err != nil {
			t.Fatalf("CreateOrderTypedDataPayload: %v", err)
		}
		if payload.PrimaryType != "TypedDataSign" ||
			payload.Domain.Name != "Polymarket CTF Exchange" ||
			payload.Domain.Version != "2" ||
			payload.Domain.ChainID == nil || *payload.Domain.ChainID != 137 ||
			payload.Domain.VerifyingContract == nil || *payload.Domain.VerifyingContract != exchangeAddress {
			t.Fatalf("unexpected POLY_1271 payload domain/primaryType: %+v", payload)
		}
		if payload.Message["name"] != "DepositWallet" ||
			payload.Message["version"] != "1" ||
			payload.Message["verifyingContract"] != depositWalletAddress {
			t.Fatalf("unexpected POLY_1271 payload message: %+v", payload.Message)
		}
	})

	t.Run("signs EOA directly with Order and respects V3 version", func(t *testing.T) {
		p2, err := CreateOrderTypedDataPayload(fixture(clob.SignatureTypeEOA))
		if err != nil || p2.PrimaryType != "Order" || p2.Domain.Version != "2" {
			t.Fatalf("EOA V2 payload = (%+v, %v)", p2, err)
		}

		v3 := fixture(clob.SignatureTypeEOA)
		v3.ProtocolVersion = client.ExchangeOrderProtocolVersionV3
		p3, err := CreateOrderTypedDataPayload(v3)
		if err != nil || p3.PrimaryType != "Order" || p3.Domain.Version != "3" {
			t.Fatalf("EOA V3 payload = (%+v, %v)", p3, err)
		}
	})

	t.Run("CreateOrderSignature passthrough vs ERC-7739 wrap", func(t *testing.T) {
		proxySig, err := CreateOrderSignature(fixture(clob.SignatureTypePolyProxy), evmSignature)
		if err != nil || proxySig != OrderSignature(evmSignature) {
			t.Fatalf("POLY_PROXY sig = (%q, %v), want %q", proxySig, err, evmSignature)
		}

		wrapped, err := CreateOrderSignature(fixture(clob.SignatureTypePoly1271), evmSignature)
		if err != nil {
			t.Fatalf("POLY_1271 sig error: %v", err)
		}
		contentsType := hex.EncodeToString([]byte(client.OrderTypeString))
		contentsTypeLen := fmt.Sprintf("%04x", len(client.OrderTypeString))
		wantLen := 2 + 65*2 + 32*2 + 32*2 + len(client.OrderTypeString)*2 + 2*2
		if !strings.HasPrefix(string(wrapped), string(evmSignature)) ||
			!strings.HasSuffix(string(wrapped), contentsType+contentsTypeLen) ||
			len(wrapped) != wantLen {
			t.Fatalf("unexpected POLY_1271 wrapped signature len=%d want=%d", len(wrapped), wantLen)
		}
	})
}
