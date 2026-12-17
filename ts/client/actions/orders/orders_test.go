package orders

import (
	"bytes"
	"math/big"
	"strconv"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

func TestCreateUnsignedOrder(t *testing.T) {
	// Source: packages/client/src/actions/orders/orders.test.ts:45-166.
	const (
		signerAddr    = types.EvmAddress("0x0000000000000000000000000000000000000001")
		depositWallet = types.EvmAddress("0x57ffbc34de23124faeb8387fcd689d314e57accd")
		proxyWallet   = types.EvmAddress("0x7754536ecd85c00b2e0cf9c1aa679340d8550756")
		safeWallet    = types.EvmAddress("0x766b6851a199bf91ae3fa13b1cfac5187355118f")
		exchangeAddr  = types.EvmAddress("0x4bfb41d5b3570defd03c39a9a4d8de6bd8b8982e")
	)

	newDraft := func(assetID bindings.ClobAssetId, wallet types.EvmAddress) OrderDraft {
		return OrderDraft{
			AssetId:         assetID,
			ChainID:         137,
			ExchangeAddress: exchangeAddr,
			Expiration:      0,
			FunderAddress:   wallet,
			OfferedAmount:   big.NewInt(1_000_000),
			OrderType:       bindings.OrderTypeGTC,
			RequestedAmount: big.NewInt(500_000),
			Side:            bindings.OrderSideBuy,
			Signer:          signerAddr,
		}
	}

	t.Run("uses expected signer and signatureType per walletType", func(t *testing.T) {
		cases := []struct {
			wallet      types.EvmAddress
			walletType  gamma.WalletType
			wantSigType clob.SignatureType
			wantSigner  types.EvmAddress
		}{
			{signerAddr, gamma.WalletTypeEOA, clob.SignatureTypeEOA, signerAddr},
			{depositWallet, gamma.WalletTypeDepositWallet, clob.SignatureTypePoly1271, depositWallet},
			{proxyWallet, gamma.WalletTypePolyProxy, clob.SignatureTypePolyProxy, signerAddr},
			{safeWallet, gamma.WalletTypeGnosisSafe, clob.SignatureTypePolyGnosisSafe, signerAddr},
		}
		for _, tc := range cases {
			order, err := CreateUnsignedOrder(newDraft("1", tc.wallet), client.AccountIdentity{
				Signer:     signerAddr,
				SignerType: client.SignerTypeOwner,
				Wallet:     tc.wallet,
				WalletType: tc.walletType,
			})
			if err != nil {
				t.Fatalf("walletType %v: %v", tc.walletType, err)
			}
			if order.Maker != tc.wallet || order.SignatureType != tc.wantSigType || order.Signer != tc.wantSigner {
				t.Fatalf("walletType %v: got maker=%q sigType=%d signer=%q", tc.walletType, order.Maker, order.SignatureType, order.Signer)
			}
			if order.Metadata != client.Bytes32Zero || order.Builder != client.Bytes32Zero {
				t.Fatalf("expected zero metadata and builder, got metadata=%q builder=%q", order.Metadata, order.Builder)
			}
		}
	})

	t.Run("masks 0xff random bytes to 53-bit max safe integer and uses millisecond timestamp", func(t *testing.T) {
		allFF := bytes.Repeat([]byte{0xff}, 8)
		fixedNow := time.UnixMilli(1700000123456)
		order, err := CreateUnsignedOrder(newDraft("1", depositWallet), client.AccountIdentity{
			Signer:     signerAddr,
			SignerType: client.SignerTypeOwner,
			Wallet:     depositWallet,
			WalletType: gamma.WalletTypeDepositWallet,
		}, UnsignedOrderOptions{
			Rand: bytes.NewReader(allFF),
			Now:  func() time.Time { return fixedNow },
		})
		if err != nil {
			t.Fatalf("CreateUnsignedOrder: %v", err)
		}
		wantSalt := strconv.FormatUint((1<<53)-1, 10) // "9007199254740991"
		if order.Salt != wantSalt {
			t.Fatalf("salt = %q, want %q", order.Salt, wantSalt)
		}
		if order.Timestamp != "1700000123456" {
			t.Fatalf("timestamp = %q, want 1700000123456 (Unix milliseconds)", order.Timestamp)
		}
	})

	t.Run("preserves V2 position ID and selects V3 signing domain; CTF selects V2", func(t *testing.T) {
		v2Order, err := CreateUnsignedOrder(newDraft("2", depositWallet), client.AccountIdentity{
			Signer:     signerAddr,
			SignerType: client.SignerTypeOwner,
			Wallet:     depositWallet,
			WalletType: gamma.WalletTypeDepositWallet,
		}, UnsignedOrderOptions{Salt: "42", Timestamp: "1700000000000"})
		if err != nil {
			t.Fatalf("V2 order error: %v", err)
		}
		if v2Order.TokenId != "2" || v2Order.ProtocolVersion != client.ExchangeOrderProtocolVersionV3 {
			t.Fatalf("V2 order = tokenId:%q version:%q, want 2 and V3", v2Order.TokenId, v2Order.ProtocolVersion)
		}
		if v2Order.Salt != "42" || v2Order.Timestamp != "1700000000000" {
			t.Fatalf("explicit deterministic overrides ignored: salt=%q ts=%q", v2Order.Salt, v2Order.Timestamp)
		}

		ctfAsset := bindings.ClobAssetId(new(big.Int).Lsh(big.NewInt(1), 40).String())
		v1Order, err := CreateUnsignedOrder(newDraft(ctfAsset, signerAddr), client.AccountIdentity{
			Signer:     signerAddr,
			SignerType: client.SignerTypeOwner,
			Wallet:     signerAddr,
			WalletType: gamma.WalletTypeEOA,
		}, UnsignedOrderOptions{Salt: "1", Timestamp: "1700000000000"})
		if err != nil || v1Order.ProtocolVersion != client.ExchangeOrderProtocolVersionV2 {
			t.Fatalf("CTF order = (%v, %v), want V2", v1Order.ProtocolVersion, err)
		}
	})
}
