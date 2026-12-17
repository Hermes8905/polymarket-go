package actions

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// Hardhat #0 well-known test private key (used across TS SDK and ts/client tests; never real funds).
const testHardhat0PrivKeyHex = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"

type localL1TestSigner struct {
	key  *ecdsa.PrivateKey
	addr types.EvmAddress
}

func newLocalL1TestSigner(t *testing.T) *localL1TestSigner {
	t.Helper()
	key, err := crypto.HexToECDSA(testHardhat0PrivKeyHex)
	if err != nil {
		t.Fatalf("HexToECDSA: %v", err)
	}
	addr, err := types.ExpectEvmAddress(crypto.PubkeyToAddress(key.PublicKey).Hex())
	if err != nil {
		t.Fatalf("ExpectEvmAddress: %v", err)
	}
	return &localL1TestSigner{key: key, addr: addr}
}

func (s *localL1TestSigner) GetAddress(context.Context) (types.EvmAddress, error) {
	return s.addr, nil
}

func (s *localL1TestSigner) SignTypedData(_ context.Context, payload client.TypedDataPayload) (types.EvmSignature, error) {
	tsStr, _ := payload.Message["timestamp"].(string)
	var ts int64
	if tsStr != "" {
		var parsed int64
		for i := 0; i < len(tsStr); i++ {
			parsed = parsed*10 + int64(tsStr[i]-'0')
		}
		ts = parsed
	}
	nonce, _ := payload.Message["nonce"].(uint64)
	var chainID int64
	if payload.Domain.ChainID != nil {
		chainID = *payload.Domain.ChainID
	}
	return client.SignApiKeyAuthTypedData(client.CreateApiKeyAuthTypedDataPayloadRequest{
		Address:   s.addr,
		ChainID:   chainID,
		Nonce:     &nonce,
		Timestamp: ts,
	}, s.key)
}

func (s *localL1TestSigner) SignMessage(context.Context, types.HexString) (types.EvmSignature, error) {
	return "", errors.New("unexpected SignMessage")
}

func (s *localL1TestSigner) SendTransaction(context.Context, client.SignerTransactionRequest) (client.TransactionHandle, error) {
	return nil, errors.New("unexpected SendTransaction")
}

func newTestPublicClient(clobURL, gammaURL string, fixedTime time.Time) *client.PublicClient {
	env := client.ForkEnvironmentConfig(client.EnvironmentConfigFork{
		Name:  "test",
		Clob:  &client.ClobEndpointsFork{Rest: &clobURL},
		Gamma: &client.RestEndpointFork{Rest: &gammaURL},
	})
	return client.NewPublicClient(client.PublicClientOptions{
		Environment: &env,
		Now:         func() time.Time { return fixedTime },
		Sleep:       func(context.Context, time.Duration) error { return nil },
	})
}

func TestCreateOrDeriveApiKeyFallbackAndL1Headers(t *testing.T) {
	// Source: packages/client/src/actions/auth.ts:59-144,338-345.
	const testSig = types.EvmSignature("0x111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111b")
	const testAddr = types.EvmAddress("0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266")

	req := ApiKeyAuthRequest{
		Address:   testAddr,
		Nonce:     7,
		Signature: testSig,
		Timestamp: 1700000000,
	}

	t.Run("POST 400 falls back to GET /auth/derive-api-key with identical L1 headers", func(t *testing.T) {
		var postCalls, getCalls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("POLY_ADDRESS") != string(testAddr) ||
				r.Header.Get("POLY_NONCE") != "7" ||
				r.Header.Get("POLY_SIGNATURE") != string(testSig) ||
				r.Header.Get("POLY_TIMESTAMP") != "1700000000" {
				t.Errorf("unexpected L1 headers: %+v", r.Header)
			}
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/auth/api-key":
				postCalls.Add(1)
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"Could not create api key"}`))
			case r.Method == http.MethodGet && r.URL.Path == "/auth/derive-api-key":
				getCalls.Add(1)
				_, _ = w.Write([]byte(`{"apiKey":"derived-key","secret":"dGVzdA==","passphrase":"pass"}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		pub := newTestPublicClient(srv.URL, srv.URL, time.Unix(1700000000, 0))
		creds, err := CreateOrDeriveApiKey(context.Background(), pub, req)
		if err != nil {
			t.Fatalf("CreateOrDeriveApiKey error: %v", err)
		}
		if creds.Key != "derived-key" || creds.Secret != "dGVzdA==" || creds.Passphrase != "pass" {
			t.Fatalf("unexpected creds: %+v", creds)
		}
		if postCalls.Load() != 1 || getCalls.Load() != 1 {
			t.Fatalf("postCalls=%d getCalls=%d, want 1 and 1", postCalls.Load(), getCalls.Load())
		}
	})

	t.Run("non-400 POST error does not fall back to GET", func(t *testing.T) {
		var getCalls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPost && r.URL.Path == "/auth/api-key" {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":"server error"}`))
				return
			}
			getCalls.Add(1)
		}))
		defer srv.Close()

		pub := newTestPublicClient(srv.URL, srv.URL, time.Unix(1700000000, 0))
		_, err := CreateOrDeriveApiKey(context.Background(), pub, req)
		var rejected *client.RequestRejectedError
		if !errors.As(err, &rejected) || rejected.Status != http.StatusInternalServerError {
			t.Fatalf("expected 500 RequestRejectedError, got %v", err)
		}
		if getCalls.Load() != 0 {
			t.Fatalf("expected no GET fallback on 500, got %d calls", getCalls.Load())
		}
	})
}

func TestAuthenticateAndEndAuthenticationSeam(t *testing.T) {
	// Source: packages/client/src/clients.ts + actions/auth.ts seam integration.
	signer := newLocalL1TestSigner(t)
	var (
		apiKeysCalls int
		deleteCalls  int
		createCalls  int
		deriveCalls  int
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/auth/api-keys":
			apiKeysCalls++
			if r.Header.Get("POLY_API_KEY") == "stale-key" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"Unauthorized"}`))
				return
			}
			_, _ = w.Write([]byte(`{"apiKeys":["existing-key"]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/auth/api-key":
			createCalls++
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"already exists"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/auth/derive-api-key":
			deriveCalls++
			_, _ = w.Write([]byte(`{"apiKey":"fresh-key","secret":"dGVzdA==","passphrase":"fresh-pass"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/auth/api-key":
			deleteCalls++
			_, _ = w.Write([]byte(`"OK"`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	pub := newTestPublicClient(srv.URL, srv.URL, time.Unix(1700000000, 0))

	// 1. Existing valid credentials are verified via FetchApiKeys and reused without L1 signing.
	existing := clob.ApiKeyCreds{Key: bindings.ToApiKey("existing-key"), Secret: "dGVzdA==", Passphrase: "p"}
	scExisting, err := Authenticate(context.Background(), pub, client.BeginAuthenticationRequest{
		Wallet:      string(signer.addr),
		Credentials: &existing,
	}, signer, 1700000000)
	if err != nil {
		t.Fatalf("Authenticate existing creds error: %v", err)
	}
	if scExisting.Credentials().Key != "existing-key" || apiKeysCalls != 1 || createCalls != 0 || deriveCalls != 0 {
		t.Fatalf("unexpected existing auth state: key=%q apiKeys=%d create=%d derive=%d",
			scExisting.Credentials().Key, apiKeysCalls, createCalls, deriveCalls)
	}

	// 2. Stale credentials (401) fall back to L1 signing -> POST 400 -> GET /auth/derive-api-key.
	stale := clob.ApiKeyCreds{Key: bindings.ToApiKey("stale-key"), Secret: "dGVzdA==", Passphrase: "p"}
	scFresh, err := Authenticate(context.Background(), pub, client.BeginAuthenticationRequest{
		Wallet:      string(signer.addr),
		Credentials: &stale,
	}, signer, 1700000000)
	if err != nil {
		t.Fatalf("Authenticate fallback error: %v", err)
	}
	if scFresh.Credentials().Key != "fresh-key" || createCalls != 1 || deriveCalls != 1 {
		t.Fatalf("unexpected fresh auth state: creds=%+v create=%d derive=%d", scFresh.Credentials(), createCalls, deriveCalls)
	}

	// 3. EndAuthentication revokes key via DELETE /auth/api-key and invalidates SecureClient.
	nextPub, err := EndAuthentication(context.Background(), scFresh)
	if err != nil || nextPub == nil || !nextPub.IsPublicClient() {
		t.Fatalf("EndAuthentication = (%v, %v)", nextPub, err)
	}
	if deleteCalls != 1 || !scFresh.IsEnded() {
		t.Fatalf("deleteCalls=%d isEnded=%v, want 1 and true", deleteCalls, scFresh.IsEnded())
	}
}
