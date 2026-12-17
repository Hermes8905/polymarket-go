// Package parity contains test-only cross-zone parity tests comparing the
// official TypeScript SDK Go translation (client, client/actions, bindings/relayer)
// against legacy hand-written packages (migrated/ctf, migrated/relayer).
// This package intentionally contains no production Go files.
package parity_test

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/clob"
	relayerbindings "github.com/Hermes8905/polymarket-go/bindings/relayer"
	"github.com/Hermes8905/polymarket-go/client"
	"github.com/Hermes8905/polymarket-go/client/actions"
	"github.com/Hermes8905/polymarket-go/migrated/ctf"
	legacyrelayer "github.com/Hermes8905/polymarket-go/migrated/relayer"
	"github.com/Hermes8905/polymarket-go/types"
	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// Public Hardhat test account #0 private key (offline testing only).
const hardhatTestPrivKeyHex = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"

func TestContractAddressConstantsParity(t *testing.T) {
	contracts := client.Production().Contracts
	cases := []struct {
		name     string
		official types.EvmAddress
		legacy   common.Address
	}{
		{"CollateralToken / PUSDAddress", contracts.CollateralToken, ctf.PUSDAddress},
		{"ConditionalTokens / CTFAddress", contracts.ConditionalTokens, ctf.CTFAddress},
		{"NegRiskAdapter", contracts.NegRiskAdapter, ctf.NegRiskAdapterAddress},
		{"ProtocolV2Router / RouterAddress", contracts.ProtocolV2Router, ctf.RouterAddress},
		{"CollateralAdapter / CtfCollateralAdapterAddress", contracts.CollateralAdapter, ctf.CtfCollateralAdapterAddress},
		{"NegRiskCollateralAdapter / NegRiskCtfCollateralAdapterAddress", contracts.NegRiskCollateralAdapter, ctf.NegRiskCtfCollateralAdapterAddress},
	}
	for _, tc := range cases {
		if tc.official.CommonAddress() != tc.legacy {
			t.Fatalf("%s mismatch: official=%s legacy=%s", tc.name, tc.official, tc.legacy.Hex())
		}
	}
}

func TestByteForByteCalldataParityVsMigratedCTF(t *testing.T) {
	contracts := client.Production().Contracts
	ctfCondID := "0x1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"
	v2Cond31 := "0x012def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000"
	v2Cond32Padded := v2Cond31 + "00"
	amount := big.NewInt(12_345_678)

	assertHexEqual := func(t *testing.T, label string, official types.HexString, legacy []byte) {
		t.Helper()
		legacyHex := "0x" + hex.EncodeToString(legacy)
		if !strings.EqualFold(string(official), legacyHex) {
			t.Fatalf("%s calldata mismatch:\nofficial: %s\nlegacy:   %s", label, official, legacyHex)
		}
	}

	t.Run("Protocol V2 merge (31-byte and zero-padded 32-byte conditionId)", func(t *testing.T) {
		for _, cid := range []string{v2Cond31, v2Cond32Padded} {
			offCall, err := client.RouterMergeCall(contracts.ProtocolV2Router, cid, amount)
			if err != nil {
				t.Fatalf("client.RouterMergeCall(%s): %v", cid, err)
			}
			legData, err := ctf.BuildV2MergeCalldata(cid, amount)
			if err != nil {
				t.Fatalf("ctf.BuildV2MergeCalldata(%s): %v", cid, err)
			}
			assertHexEqual(t, "V2 merge "+cid, offCall.Data, legData)

			legTarget, legTxData, err := ctf.BuildMergeTransaction(cid, "v2", false, amount)
			if err != nil {
				t.Fatalf("ctf.BuildMergeTransaction(v2): %v", err)
			}
			if offCall.To.CommonAddress() != legTarget {
				t.Fatalf("V2 merge target mismatch: official=%s legacy=%s", offCall.To, legTarget.Hex())
			}
			assertHexEqual(t, "V2 BuildMergeTransaction "+cid, offCall.Data, legTxData)
		}
	})

	t.Run("Protocol V2 redeem (outcome 0 and outcome 1, 31-byte and 32-byte conditionId)", func(t *testing.T) {
		for _, cid := range []string{v2Cond31, v2Cond32Padded} {
			for _, outcome := range []uint8{0, 1} {
				offCall, err := client.RouterRedeemCall(contracts.ProtocolV2Router, cid, outcome, amount)
				if err != nil {
					t.Fatalf("client.RouterRedeemCall(%s, %d): %v", cid, outcome, err)
				}
				legData, err := ctf.BuildV2RedeemCalldata(cid, int(outcome), amount)
				if err != nil {
					t.Fatalf("ctf.BuildV2RedeemCalldata(%s, %d): %v", cid, outcome, err)
				}
				assertHexEqual(t, "V2 redeem", offCall.Data, legData)
			}
		}
	})

	t.Run("CTF v1 standard and neg-risk merge", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			negRisk bool
			target  types.EvmAddress
		}{
			{"standard", false, contracts.CollateralAdapter},
			{"negRisk", true, contracts.NegRiskCollateralAdapter},
		} {
			offCall, err := client.CtfMergePositionsCall(tc.target, contracts.CollateralToken, bindings.ConditionId(ctfCondID), amount)
			if err != nil {
				t.Fatalf("client.CtfMergePositionsCall(%s): %v", tc.name, err)
			}
			legTarget, legData, err := ctf.BuildMergeTransaction(ctfCondID, "v1", tc.negRisk, amount)
			if err != nil {
				t.Fatalf("ctf.BuildMergeTransaction(%s): %v", tc.name, err)
			}
			if offCall.To.CommonAddress() != legTarget {
				t.Fatalf("CTF merge %s target mismatch: official=%s legacy=%s", tc.name, offCall.To, legTarget.Hex())
			}
			assertHexEqual(t, "CTF merge "+tc.name, offCall.Data, legData)

			legDirect, err := ctf.BuildCTFMergeCalldata(ctfCondID, ctf.PUSDAddress, amount)
			if err != nil {
				t.Fatalf("ctf.BuildCTFMergeCalldata: %v", err)
			}
			assertHexEqual(t, "CTF direct merge "+tc.name, offCall.Data, legDirect)
		}
	})

	t.Run("CTF v1 standard market redeem via CollateralAdapter", func(t *testing.T) {
		offCall, err := client.CtfRedeemPositionsCall(contracts.CollateralAdapter, contracts.CollateralToken, bindings.ConditionId(ctfCondID))
		if err != nil {
			t.Fatalf("client.CtfRedeemPositionsCall: %v", err)
		}
		legData, err := ctf.BuildCTFRedeemCalldata(ctfCondID, ctf.PUSDAddress)
		if err != nil {
			t.Fatalf("ctf.BuildCTFRedeemCalldata: %v", err)
		}
		assertHexEqual(t, "CTF standard redeem", offCall.Data, legData)
	})

	t.Run("ERC-1155 setApprovalForAll", func(t *testing.T) {
		for _, approved := range []bool{true, false} {
			offCall, err := client.Erc1155ApprovalForAllCall(contracts.ConditionalTokens, contracts.CollateralAdapter, approved)
			if err != nil {
				t.Fatalf("client.Erc1155ApprovalForAllCall(%v): %v", approved, err)
			}
			legData, err := ctf.BuildSetApprovalForAllCalldata(ctf.CtfCollateralAdapterAddress, approved)
			if err != nil {
				t.Fatalf("ctf.BuildSetApprovalForAllCalldata(%v): %v", approved, err)
			}
			assertHexEqual(t, "setApprovalForAll", offCall.Data, legData)
		}
	})

	t.Run("Documented intentional divergence: CTF NegRisk redeem target & ABI", func(t *testing.T) {
		// Official TS SDK redeems CTF NegRisk markets through NegRiskCollateralAdapter (0xadA2...eAab)
		// using the 4-argument CTF ABI redeemPositions(address,bytes32,bytes32,uint256[]) (selector 0x01b7037c).
		// Legacy migrated/ctf.BuildNegRiskRedeemCalldata targets the deprecated NegRiskAdapter (0xd91E...5296)
		// using the 2-argument ABI redeemPositions(bytes32,uint256[]) (selector 0xdbeccb23).
		// These intentionally do NOT match byte-for-byte.
		offCall, err := client.CtfRedeemPositionsCall(contracts.NegRiskCollateralAdapter, contracts.CollateralToken, bindings.ConditionId(ctfCondID))
		if err != nil {
			t.Fatalf("client.CtfRedeemPositionsCall(NegRiskCollateralAdapter): %v", err)
		}
		legData, err := ctf.BuildNegRiskRedeemCalldata(ctfCondID, 0, amount)
		if err != nil {
			t.Fatalf("ctf.BuildNegRiskRedeemCalldata: %v", err)
		}
		if offCall.To.CommonAddress() == ctf.NegRiskAdapterAddress {
			t.Fatal("official NegRisk redeem must NOT target deprecated NegRiskAdapter")
		}
		if !strings.HasPrefix(string(offCall.Data), "0x01b7037c") {
			t.Fatalf("unexpected official redeemPositions selector: %s", offCall.Data[:10])
		}
		legHex := "0x" + hex.EncodeToString(legData)
		if !strings.HasPrefix(legHex, "0xdbeccb23") {
			t.Fatalf("unexpected legacy NegRiskAdapter selector: %s", legHex[:10])
		}
	})
}

type paritySigner struct {
	key  *ecdsa.PrivateKey
	addr types.EvmAddress
}

func (s *paritySigner) GetAddress(context.Context) (types.EvmAddress, error) { return s.addr, nil }
func (s *paritySigner) SignTypedData(context.Context, client.TypedDataPayload) (types.EvmSignature, error) {
	return "", nil
}
func (s *paritySigner) SendTransaction(context.Context, client.SignerTransactionRequest) (client.TransactionHandle, error) {
	return nil, nil
}
func (s *paritySigner) SignMessage(_ context.Context, message types.HexString) (types.EvmSignature, error) {
	raw, err := hex.DecodeString(strings.TrimPrefix(string(message), "0x"))
	if err != nil {
		return "", err
	}
	return client.SignDigest(common.BytesToHash(accounts.TextHash(raw)), s.key)
}

func TestSafeRelayerSigningByteForByteParityVsMigratedRelayer(t *testing.T) {
	key, err := crypto.HexToECDSA(hardhatTestPrivKeyHex)
	if err != nil {
		t.Fatalf("parse test key: %v", err)
	}
	signerAddr := types.EvmAddressFromCommon(crypto.PubkeyToAddress(key.PublicKey))
	safeAddr, err := client.DeriveSafeWalletAddress(signerAddr, client.Production().WalletDerivation)
	if err != nil {
		t.Fatalf("DeriveSafeWalletAddress: %v", err)
	}

	call1, err := client.RouterMergeCall(
		client.ProductionProtocolV2Router,
		"0x012def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000",
		big.NewInt(1_000_000),
	)
	if err != nil {
		t.Fatalf("RouterMergeCall: %v", err)
	}
	call2, err := client.Erc1155ApprovalForAllCall(
		client.ProductionConditionalTokens,
		client.ProductionCollateralAdapter,
		true,
	)
	if err != nil {
		t.Fatalf("Erc1155ApprovalForAllCall: %v", err)
	}

	for _, tc := range []struct {
		name   string
		calls  []client.TransactionCall
		wantOp string
	}{
		{"single-call operation 0", []client.TransactionCall{call1}, "0"},
		{"multi-call SafeMultisend operation 1", []client.TransactionCall{call1, call2}, "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var officialReq relayerbindings.RelayerLegacyExecuteRequest
			var legacyReq legacyrelayer.SubmitRequest
			var sawOfficialParams, sawLegacyNonce bool

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/v1/account/transactions/params":
					sawOfficialParams = true
					_, _ = w.Write([]byte(`{"address":"0x3333333333333333333333333333333333333333","nonce":"42"}`))
				case "/nonce":
					sawLegacyNonce = true
					_, _ = w.Write([]byte(`{"nonce":"42"}`))
				case "/submit":
					body, _ := io.ReadAll(r.Body)
					if r.Header.Get("RELAYER_API_KEY") == "legacy-key" {
						_ = json.Unmarshal(body, &legacyReq)
					} else {
						parsed, err := relayerbindings.ParseRelayerLegacyExecuteRequest(body)
						if err != nil {
							t.Errorf("parse official submit: %v", err)
						}
						officialReq = parsed
					}
					_, _ = w.Write([]byte(`{"state":"STATE_NEW","transactionHash":null,"transactionID":"tx-parity"}`))
				default:
					http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
				}
			}))
			defer srv.Close()

			// Run official translated gasless Safe flow (using optional RelayerApiKey with distinct key).
			env := client.ForkEnvironmentConfig(client.EnvironmentConfigFork{
				Name:    "parity-test",
				Relayer: &client.RestEndpointFork{Rest: &srv.URL},
			})
			sc, err := client.NewSecureClient(client.SecureClientConfig{
				PublicClientOptions: client.PublicClientOptions{
					Environment: &env,
					APIKey:      client.RelayerApiKey(client.RelayerApiKeyConfig{Key: "official-key", Address: string(signerAddr)}),
				},
				Account: client.ResolveAccountIdentity(env, signerAddr, safeAddr),
				Credentials: clob.ApiKeyCreds{
					Key:        bindings.ToApiKey("k"),
					Secret:     "dGVzdA==",
					Passphrase: "p",
				},
				Signer: &paritySigner{key: key, addr: signerAddr},
			})
			if err != nil {
				t.Fatalf("NewSecureClient: %v", err)
			}
			wf, err := actions.PrepareGaslessTransaction(sc, actions.PrepareGaslessTransactionRequest{
				Calls:    tc.calls,
				Metadata: "parity-safe",
			})
			if err != nil {
				t.Fatalf("PrepareGaslessTransaction: %v", err)
			}
			if _, err := client.CompleteWith(context.Background(), sc.Signer(), wf); err != nil {
				t.Fatalf("CompleteWith: %v", err)
			}

			// Run legacy migrated/relayer Safe flow (which uses evm-go/gnosis_safe).
			legClient, err := legacyrelayer.NewClient(legacyrelayer.Config{
				Host:       srv.URL,
				ChainID:    137,
				PrivateKey: key,
				APIKey:     "legacy-key",
				APIOwner:   string(signerAddr),
				Funder:     string(safeAddr),
			})
			if err != nil {
				t.Fatalf("legacyrelayer.NewClient: %v", err)
			}
			legTxs := make([]legacyrelayer.Transaction, len(tc.calls))
			for i, c := range tc.calls {
				legTxs[i] = legacyrelayer.Transaction{
					To:    string(c.To),
					Data:  string(c.Data),
					Value: "0",
				}
			}
			if _, err := legClient.Execute(legTxs, "parity-safe"); err != nil {
				t.Fatalf("legacy Execute: %v", err)
			}

			if !sawOfficialParams || !sawLegacyNonce {
				t.Fatalf("expected endpoint divergence: official /v1/account/transactions/params=%v, legacy /nonce=%v", sawOfficialParams, sawLegacyNonce)
			}
			if !strings.EqualFold(string(officialReq.ProxyWallet), legacyReq.ProxyWallet) {
				t.Fatalf("Safe address mismatch: official=%s legacy=%s", officialReq.ProxyWallet, legacyReq.ProxyWallet)
			}
			if !strings.EqualFold(string(officialReq.To), legacyReq.To) {
				t.Fatalf("to mismatch: official=%s legacy=%s", officialReq.To, legacyReq.To)
			}
			if !strings.EqualFold(officialReq.Data, legacyReq.Data) {
				t.Fatalf("data mismatch:\nofficial: %s\nlegacy:   %s", officialReq.Data, legacyReq.Data)
			}
			if officialReq.SignatureParams.Operation == nil || *officialReq.SignatureParams.Operation != tc.wantOp || legacyReq.SignatureParams.Operation != tc.wantOp {
				t.Fatalf("operation mismatch: official=%v legacy=%q want=%q", officialReq.SignatureParams.Operation, legacyReq.SignatureParams.Operation, tc.wantOp)
			}
			if !strings.EqualFold(officialReq.Signature, legacyReq.Signature) {
				t.Fatalf("Safe packed signature mismatch:\nofficial: %s\nlegacy:   %s", officialReq.Signature, legacyReq.Signature)
			}
		})
	}
}
