package relayer

import (
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/Hermes8905/evm-go/gnosis_safe"
	"github.com/Hermes8905/evm-go/multisend"
)

// Deterministic test-only private key (Hardhat account #0); never holds real funds.
const testPrivateKeyHex = "0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"

func TestNewClientValidationAndSignerResolution(t *testing.T) {
	t.Parallel()

	pk, err := crypto.HexToECDSA(strings.TrimPrefix(testPrivateKeyHex, "0x"))
	if err != nil {
		t.Fatalf("parse test key: %v", err)
	}
	signerAddr := crypto.PubkeyToAddress(pk.PublicKey)
	derivedSafe, err := gnosis_safe.DeriveSafeAddress(signerAddr, DefaultChainID)
	if err != nil {
		t.Fatalf("DeriveSafeAddress: %v", err)
	}

	t.Run("private_key_hex_defaults_and_funder_match", func(t *testing.T) {
		t.Parallel()
		c, err := NewClient(Config{
			PrivateKeyHex: testPrivateKeyHex,
			APIKey:        "test-api-key",
			APIOwner:      signerAddr.Hex(),
			Funder:        strings.ToLower(derivedSafe.Hex()),
		})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		if c.host != DefaultHost || c.chainID != DefaultChainID {
			t.Fatalf("defaults = (host=%q, chainID=%d), want (%q, %d)", c.host, c.chainID, DefaultHost, DefaultChainID)
		}
		if c.signer.Address() != signerAddr {
			t.Fatalf("signer address = %s, want %s", c.signer.Address(), signerAddr)
		}
	})

	t.Run("private_key_pointer", func(t *testing.T) {
		t.Parallel()
		c, err := NewClient(Config{
			ChainID:    80002,
			PrivateKey: pk,
			APIKey:     "key",
			APIOwner:   "owner",
			Host:       "https://relayer.example.invalid/",
		})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		if c.host != "https://relayer.example.invalid" || c.chainID != 80002 {
			t.Fatalf("unexpected client config: host=%q chainID=%d", c.host, c.chainID)
		}
	})

	t.Run("explicit_signer", func(t *testing.T) {
		t.Parallel()
		signer := gnosis_safe.NewPrivateKeySigner(pk, big.NewInt(137))
		c, err := NewClient(Config{
			Signer:   signer,
			APIKey:   "key",
			APIOwner: "owner",
		})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		if c.signer.Address() != signerAddr {
			t.Fatalf("signer = %s, want %s", c.signer.Address(), signerAddr)
		}
	})

	errorCases := []struct {
		name string
		cfg  Config
	}{
		{
			name: "missing_api_key",
			cfg:  Config{PrivateKeyHex: testPrivateKeyHex, APIOwner: "owner"},
		},
		{
			name: "missing_api_owner",
			cfg:  Config{PrivateKeyHex: testPrivateKeyHex, APIKey: "key"},
		},
		{
			name: "missing_signer_and_key",
			cfg:  Config{APIKey: "key", APIOwner: "owner"},
		},
		{
			name: "invalid_private_key_hex",
			cfg:  Config{PrivateKeyHex: "not-hex", APIKey: "key", APIOwner: "owner"},
		},
		{
			name: "mismatched_funder",
			cfg: Config{
				PrivateKeyHex: testPrivateKeyHex,
				APIKey:        "key",
				APIOwner:      "owner",
				Funder:        "0x000000000000000000000000000000000000dead",
			},
		},
		{
			name: "unsupported_chain_for_funder_derivation",
			cfg: Config{
				ChainID:       999999,
				PrivateKeyHex: testPrivateKeyHex,
				APIKey:        "key",
				APIOwner:      "owner",
				Funder:        derivedSafe.Hex(),
			},
		},
	}
	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := NewClient(tc.cfg); err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestClientExecuteSingleAndBatchSigningPayload(t *testing.T) {
	t.Parallel()

	pk, err := crypto.HexToECDSA(strings.TrimPrefix(testPrivateKeyHex, "0x"))
	if err != nil {
		t.Fatalf("parse test key: %v", err)
	}
	signer := gnosis_safe.NewPrivateKeySigner(pk, big.NewInt(137))
	signerAddr := signer.Address()
	safeAddr, err := gnosis_safe.DeriveSafeAddress(signerAddr, 137)
	if err != nil {
		t.Fatalf("DeriveSafeAddress: %v", err)
	}

	targetA := common.HexToAddress("0x12121212006e4CD160D18e3f00711DA5c3372600")
	targetB := common.HexToAddress("0x4D97DCd97eC945f40cF65F87097ACe5EA0476045")

	cases := []struct {
		name          string
		txs           []Transaction
		nonce         string
		wantTo        common.Address
		wantOperation string
		wantPrefix    string
	}{
		{
			name: "single_call_tx",
			txs: []Transaction{
				{To: targetA.Hex(), Data: "0x5b63685e01020304", Value: "0"},
			},
			nonce:         "7",
			wantTo:        targetA,
			wantOperation: "0",
			wantPrefix:    "0x5b63685e01020304",
		},
		{
			name: "multi_tx_uses_multisend_delegatecall",
			txs: []Transaction{
				{To: targetA.Hex(), Data: "0x5b63685e01020304", Value: "0"},
				{To: targetB.Hex(), Data: "0xd217a3ccdeadbeef", Value: "0"},
			},
			nonce:         "42",
			wantTo:        multisend.Address(),
			wantOperation: "1",
			wantPrefix:    "0x8d80ff0a",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var gotNonceQuery string
			var gotSubmit SubmitRequest
			var gotAPIKey, gotAPIOwner string

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotAPIKey = r.Header.Get("RELAYER_API_KEY")
				gotAPIOwner = r.Header.Get("RELAYER_API_KEY_ADDRESS")

				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/nonce":
					gotNonceQuery = r.URL.RawQuery
					_, _ = w.Write([]byte(`{"nonce":"` + tc.nonce + `"}`))
				case r.Method == http.MethodPost && r.URL.Path == "/submit":
					if ct := r.Header.Get("Content-Type"); ct != "application/json" {
						t.Errorf("Content-Type = %q, want application/json", ct)
					}
					if err := json.NewDecoder(r.Body).Decode(&gotSubmit); err != nil {
						t.Errorf("decode submit body: %v", err)
						http.Error(w, "bad json", http.StatusBadRequest)
						return
					}
					_, _ = w.Write([]byte(`{"transactionID":"tx-relayer-001","state":"STATE_NEW"}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			client, err := NewClient(Config{
				Host:       srv.URL,
				ChainID:    137,
				Signer:     signer,
				APIKey:     "relayer-secret-key",
				APIOwner:   signerAddr.Hex(),
				HTTPClient: srv.Client(),
			})
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}

			res, err := client.Execute(tc.txs, "test batch")
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if res.TransactionID != "tx-relayer-001" || res.State != "STATE_NEW" {
				t.Fatalf("result = %+v, want id=tx-relayer-001 state=STATE_NEW", res)
			}
			if gotAPIKey != "relayer-secret-key" || gotAPIOwner != signerAddr.Hex() {
				t.Fatalf("auth headers = (%q, %q)", gotAPIKey, gotAPIOwner)
			}
			wantNonceQuery := "address=" + signerAddr.Hex() + "&type=SAFE"
			if gotNonceQuery != wantNonceQuery {
				t.Fatalf("nonce query = %q, want %q", gotNonceQuery, wantNonceQuery)
			}

			// Verify SubmitRequest fields.
			if gotSubmit.From != signerAddr.Hex() {
				t.Errorf("submit.From = %q, want %q", gotSubmit.From, signerAddr.Hex())
			}
			if gotSubmit.To != tc.wantTo.Hex() {
				t.Errorf("submit.To = %q, want %q", gotSubmit.To, tc.wantTo.Hex())
			}
			if gotSubmit.ProxyWallet != safeAddr.Hex() {
				t.Errorf("submit.ProxyWallet = %q, want %q", gotSubmit.ProxyWallet, safeAddr.Hex())
			}
			if !strings.HasPrefix(gotSubmit.Data, tc.wantPrefix) {
				t.Errorf("submit.Data = %q, want prefix %q", gotSubmit.Data, tc.wantPrefix)
			}
			if gotSubmit.Nonce != tc.nonce || gotSubmit.Type != string(TxTypeSafe) {
				t.Errorf("submit nonce/type = (%q, %q), want (%q, SAFE)", gotSubmit.Nonce, gotSubmit.Type, tc.nonce)
			}
			sp := gotSubmit.SignatureParams
			if sp.GasPrice != "0" || sp.Operation != tc.wantOperation || sp.SafeTxnGas != "0" || sp.BaseGas != "0" ||
				sp.GasToken != "0x0000000000000000000000000000000000000000" ||
				sp.RefundReceiver != "0x0000000000000000000000000000000000000000" {
				t.Errorf("unexpected signatureParams: %+v", sp)
			}

			// Verify Safe signature bytes match direct gnosis_safe signing (v in {31,32}).
			sigBytes, err := hexutil.Decode(gotSubmit.Signature)
			if err != nil {
				t.Fatalf("decode signature hex: %v", err)
			}
			if len(sigBytes) != 65 {
				t.Fatalf("signature length = %d, want 65", len(sigBytes))
			}
			if sigBytes[64] != 31 && sigBytes[64] != 32 {
				t.Fatalf("packed Safe v = %d, want 31 or 32", sigBytes[64])
			}

			safe, err := gnosis_safe.NewSafe(safeAddr, 137)
			if err != nil {
				t.Fatalf("NewSafe: %v", err)
			}
			gsTxs := make([]gnosis_safe.Transaction, len(tc.txs))
			for i, tx := range tc.txs {
				gsTxs[i] = gnosis_safe.Transaction(tx)
			}
			nonceBig, _ := new(big.Int).SetString(tc.nonce, 10)
			expectedSafeTx, err := safe.CreateTransaction(gsTxs, nonceBig)
			if err != nil {
				t.Fatalf("CreateTransaction: %v", err)
			}
			expectedSig, err := safe.SignTransaction(expectedSafeTx, signer)
			if err != nil {
				t.Fatalf("SignTransaction: %v", err)
			}
			if gotSubmit.Signature != hexutil.Encode(expectedSig) {
				t.Fatalf("signature mismatch:\n got: %s\nwant: %s", gotSubmit.Signature, hexutil.Encode(expectedSig))
			}
		})
	}
}

func TestClientExecuteAndWaitAndErrorCases(t *testing.T) {
	t.Parallel()

	pk, _ := crypto.HexToECDSA(strings.TrimPrefix(testPrivateKeyHex, "0x"))
	signer := gnosis_safe.NewPrivateKeySigner(pk, big.NewInt(137))

	t.Run("execute_and_wait_polls_until_confirmed", func(t *testing.T) {
		t.Parallel()
		var polls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/nonce":
				_, _ = w.Write([]byte(`{"nonce":"1"}`))
			case "/submit":
				_, _ = w.Write([]byte(`{"transactionID":"tx-poll-1","state":"STATE_NEW"}`))
			case "/transaction":
				if gotID := r.URL.Query().Get("id"); gotID != "tx-poll-1" {
					t.Errorf("tx query id = %q, want tx-poll-1", gotID)
				}
				n := polls.Add(1)
				if n < 3 {
					_, _ = w.Write([]byte(`[{"transactionHash":"","state":"STATE_EXECUTED"}]`))
					return
				}
				_, _ = w.Write([]byte(`[{"transactionHash":"0xabcdef1234","state":"STATE_CONFIRMED"}]`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		c := NewRelayerClient(137, signer, "k", "o")
		c.host = srv.URL
		c.http = srv.Client()
		c.pollInterval = 5 * time.Millisecond

		res, err := c.ExecuteAndWait([]Transaction{
			{To: "0x12121212006e4CD160D18e3f00711DA5c3372600", Data: "0x1234", Value: "0"},
		}, "redeem", time.Second)
		if err != nil {
			t.Fatalf("ExecuteAndWait: %v", err)
		}
		if res.TransactionID != "tx-poll-1" || res.State != StateConfirmed || res.TransactionHash != "0xabcdef1234" {
			t.Fatalf("unexpected result: %+v", res)
		}
		if polls.Load() != 3 {
			t.Errorf("polls = %d, want 3", polls.Load())
		}
	})

	t.Run("wait_returns_failed_and_timeout", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("id") {
			case "tx-failed":
				_, _ = w.Write([]byte(`[{"transactionHash":"0xdead","state":"STATE_FAILED"}]`))
			case "tx-stuck":
				_, _ = w.Write([]byte(`[{"transactionHash":"","state":"STATE_NEW"}]`))
			case "tx-empty":
				_, _ = w.Write([]byte(`[]`))
			}
		}))
		defer srv.Close()

		c := NewRelayerClient(137, signer, "k", "o")
		c.host = srv.URL
		c.http = srv.Client()
		c.pollInterval = 5 * time.Millisecond

		st, err := c.Wait("tx-failed", time.Second)
		if err != nil {
			t.Fatalf("Wait(tx-failed): %v", err)
		}
		if st.State != StateFailed || st.TransactionHash != "0xdead" {
			t.Fatalf("unexpected failed status: %+v", st)
		}

		if _, err := c.Wait("tx-stuck", 30*time.Millisecond); err == nil {
			t.Fatal("expected timeout error for stuck tx")
		}
		if _, err := c.GetTransaction("tx-empty"); err == nil {
			t.Fatal("expected error for empty transaction list")
		}
	})

	t.Run("execute_validation_and_malformed_responses", func(t *testing.T) {
		t.Parallel()
		c := NewRelayerClient(137, signer, "k", "o")
		if _, err := c.Execute(nil, "empty"); err == nil {
			t.Fatal("expected error for empty txs")
		}

		for _, tc := range []struct {
			name       string
			nonceBody  string
			submitBody string
		}{
			{"empty_nonce", `{"nonce":""}`, `{}`},
			{"non_numeric_nonce", `{"nonce":"abc"}`, `{}`},
			{"empty_tx_id", `{"nonce":"1"}`, `{"transactionID":"","state":"STATE_NEW"}`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/nonce" {
						_, _ = w.Write([]byte(tc.nonceBody))
						return
					}
					_, _ = w.Write([]byte(tc.submitBody))
				}))
				defer srv.Close()

				cl := NewRelayerClient(137, signer, "k", "o")
				cl.host = srv.URL
				cl.http = srv.Client()
				if _, err := cl.Execute([]Transaction{
					{To: "0x12121212006e4CD160D18e3f00711DA5c3372600", Data: "0x", Value: "0"},
				}, "desc"); err == nil {
					t.Fatal("expected error, got nil")
				}
			})
		}
	})
}
