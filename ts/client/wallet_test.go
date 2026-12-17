package client

import (
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

func TestToSignatureTypeAndResolveOrderIdentity(t *testing.T) {
	// Source: packages/client/src/wallet.test.ts:32-43 & wallet.ts:60-92.
	signer := types.EvmAddress("0x0000000000000000000000000000000000000001")
	wallet := types.EvmAddress("0x766b6851a199bf91ae3fa13b1cfac5187355118f")

	tests := []struct {
		walletType gamma.WalletType
		wantSig    clob.SignatureType
		wantSigner types.EvmAddress
	}{
		{walletType: gamma.WalletTypeEOA, wantSig: clob.SignatureTypeEOA, wantSigner: signer},
		{walletType: gamma.WalletTypePolyProxy, wantSig: clob.SignatureTypePolyProxy, wantSigner: signer},
		{walletType: gamma.WalletTypeGnosisSafe, wantSig: clob.SignatureTypePolyGnosisSafe, wantSigner: signer},
		{walletType: gamma.WalletTypeDepositWallet, wantSig: clob.SignatureTypePoly1271, wantSigner: wallet},
	}

	for _, tc := range tests {
		sigType, err := ToSignatureType(tc.walletType)
		if err != nil || sigType != tc.wantSig {
			t.Fatalf("ToSignatureType(%d) = (%d, %v), want (%d, nil)", tc.walletType, sigType, err, tc.wantSig)
		}
		orderID, err := ResolveOrderIdentity(AccountIdentity{
			Signer:     signer,
			SignerType: SignerTypeOwner,
			Wallet:     wallet,
			WalletType: tc.walletType,
		})
		if err != nil {
			t.Fatalf("ResolveOrderIdentity(%d) error: %v", tc.walletType, err)
		}
		if orderID.Maker != wallet || orderID.SignatureType != tc.wantSig || orderID.Signer != tc.wantSigner {
			t.Fatalf("ResolveOrderIdentity(%d) = %+v, want maker=%s sig=%d signer=%s",
				tc.walletType, orderID, wallet, tc.wantSig, tc.wantSigner)
		}
	}
}

func TestWalletDerivationAndClassification(t *testing.T) {
	// Source: packages/client/src/wallet.test.ts:30,45-115 (exact expected addresses).
	env := Production()
	signer := types.EvmAddress("0x0000000000000000000000000000000000000001")

	tests := []struct {
		name           string
		derive         func(types.EvmAddress, WalletDerivationConfig) (types.EvmAddress, error)
		expectedWallet types.EvmAddress
		walletType     gamma.WalletType
	}{
		{
			name: "EOA",
			derive: func(s types.EvmAddress, _ WalletDerivationConfig) (types.EvmAddress, error) {
				return s, nil
			},
			expectedWallet: signer,
			walletType:     gamma.WalletTypeEOA,
		},
		{
			name:           "Beacon Deposit Wallet",
			derive:         DeriveBeaconDepositWalletAddress,
			expectedWallet: "0x94bf330955a0b957662feaf878de77bf25f76cd9",
			walletType:     gamma.WalletTypeDepositWallet,
		},
		{
			name:           "UUPS Deposit Wallet",
			derive:         DeriveUupsDepositWalletAddress,
			expectedWallet: "0x57ffbc34de23124faeb8387fcd689d314e57accd",
			walletType:     gamma.WalletTypeDepositWallet,
		},
		{
			name:           "Poly Proxy",
			derive:         DeriveProxyWalletAddress,
			expectedWallet: "0x7754536ecd85c00b2e0cf9c1aa679340d8550756",
			walletType:     gamma.WalletTypePolyProxy,
		},
		{
			name:           "Gnosis Safe",
			derive:         DeriveSafeWalletAddress,
			expectedWallet: "0x766b6851a199bf91ae3fa13b1cfac5187355118f",
			walletType:     gamma.WalletTypeGnosisSafe,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			wallet, err := tc.derive(signer, env.WalletDerivation)
			if err != nil {
				t.Fatalf("derive error: %v", err)
			}
			if wallet != tc.expectedWallet {
				t.Fatalf("derived wallet = %s, want %s", wallet, tc.expectedWallet)
			}
			id := ResolveAccountIdentity(env, signer, wallet)
			if id.Signer != signer || id.SignerType != SignerTypeOwner || id.Wallet != wallet || id.WalletType != tc.walletType {
				t.Fatalf("ResolveAccountIdentity = %+v", id)
			}
		})
	}

	t.Run("matches deterministic wallets case-insensitively", func(t *testing.T) {
		derived, err := DeriveBeaconDepositWalletAddress(signer, env.WalletDerivation)
		if err != nil {
			t.Fatalf("derive error: %v", err)
		}
		upper := types.EvmAddress("0x" + strings.ToUpper(string(derived)[2:]))
		id := ResolveAccountIdentity(env, signer, upper)
		if id.SignerType != SignerTypeOwner || id.WalletType != gamma.WalletTypeDepositWallet || id.Wallet != upper {
			t.Fatalf("unexpected identity: %+v", id)
		}
	})

	t.Run("defaults unknown wallet to Deposit Wallet session key", func(t *testing.T) {
		unknown := types.EvmAddress("0x0000000000000000000000000000000000000002")
		id := ResolveAccountIdentity(env, signer, unknown)
		if id.SignerType != SignerTypeSessionKey || id.WalletType != gamma.WalletTypeDepositWallet || id.Wallet != unknown {
			t.Fatalf("unexpected identity: %+v", id)
		}
	})

	t.Run("wraps session-signer signatures and preserves owner signatures", func(t *testing.T) {
		sig := types.HexString("0x" + strings.Repeat("11", 65))
		derived, _ := DeriveBeaconDepositWalletAddress(signer, env.WalletDerivation)
		owner := ResolveAccountIdentity(env, signer, derived)
		session := ResolveAccountIdentity(env, signer, "0x0000000000000000000000000000000000000002")

		ownerOut, err := WrapDepositWalletSignature(owner, sig)
		if err != nil || ownerOut != sig {
			t.Fatalf("owner wrap = (%s, %v), want (%s, nil)", ownerOut, err, sig)
		}

		wrapped, err := WrapDepositWalletSignature(session, sig)
		if err != nil {
			t.Fatalf("session wrap error: %v", err)
		}
		if wrapped == sig {
			t.Fatalf("expected wrapped session signature")
		}
		paddedSigner := strings.Repeat("0", 24) + string(signer)[2:]
		if !strings.Contains(string(wrapped), paddedSigner) {
			t.Fatalf("wrapped signature missing padded signer %s", paddedSigner)
		}
		if !strings.HasSuffix(string(wrapped), strings.Repeat("6492", 16)) {
			t.Fatalf("wrapped signature missing 6492 magic suffix")
		}
	})

	t.Run("Hardhat #0 Safe and Proxy derivation matches rs-clob-client-v2 lib.rs:388-412", func(t *testing.T) {
		hardhatEOA := types.EvmAddress("0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266")
		safe, err := DeriveSafeWalletAddress(hardhatEOA, env.WalletDerivation)
		if err != nil {
			t.Fatalf("DeriveSafeWalletAddress: %v", err)
		}
		if !types.IsSameEvmAddress(safe, "0xd93b25Cb943D14d0d34FBAf01fc93a0F8b5f6e47") {
			t.Fatalf("Hardhat #0 Safe = %s, want 0xd93b25Cb943D14d0d34FBAf01fc93a0F8b5f6e47", safe)
		}
		proxy, err := DeriveProxyWalletAddress(hardhatEOA, env.WalletDerivation)
		if err != nil {
			t.Fatalf("DeriveProxyWalletAddress: %v", err)
		}
		if !types.IsSameEvmAddress(proxy, "0x365f0cA36ae1F641E02Fe3b7743673DA42A13a70") {
			t.Fatalf("Hardhat #0 Proxy = %s, want 0x365f0cA36ae1F641E02Fe3b7743673DA42A13a70", proxy)
		}
	})
}
