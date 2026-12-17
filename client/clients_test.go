package client

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/clob"
	"github.com/Hermes8905/polymarket-go/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/client/websockets"
	"github.com/Hermes8905/polymarket-go/types"
)

func TestPublicClientMetadataHeaderAndServices(t *testing.T) {
	// Source: packages/client/src/clients.test.ts:109-178.
	expectedMeta := CreateClientMetadata()
	stagingURL := "https://api-defi-staging.polymarket.dev"
	env := ForkEnvironmentConfig(EnvironmentConfigFork{
		Name: "metadata",
		Predictions: &RestEndpointFork{
			Rest: &stagingURL,
			Headers: map[string]string{
				"polymarket_client": "environment override",
				"x-environment":     "retained",
			},
		},
	})

	var observed []*http.Request
	sentinel := errors.New("request headers observed")
	pub := NewPublicClient(PublicClientOptions{
		Environment: &env,
		Fetch: func(req *http.Request) (*http.Response, error) {
			observed = append(observed, req)
			return nil, sentinel
		},
	})

	if !pub.IsPublicClient() || pub.IsSecureClient() {
		t.Fatalf("unexpected client classification")
	}

	r0 := 0
	reqHeaders := http.Header{
		"POLYMARKET_CLIENT": {"request override"},
		"x-request":         {"retained"},
	}
	if _, err := pub.Predictions().Get("/metadata", &ServiceClientGetOptions{Headers: reqHeaders, Retries: &r0}); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel transport error, got %v", err)
	}
	predReq := observed[len(observed)-1]
	if predReq.Header.Get("POLYMARKET_CLIENT") != expectedMeta {
		t.Fatalf("POLYMARKET_CLIENT = %q, want %q", predReq.Header.Get("POLYMARKET_CLIENT"), expectedMeta)
	}
	if predReq.Header.Get("x-environment") != "retained" || predReq.Header.Get("x-request") != "retained" {
		t.Fatalf("unexpected merged headers: %v", predReq.Header)
	}
	if predReq.URL.String() != "https://api-defi-staging.polymarket.dev/metadata" {
		t.Fatalf("URL = %q", predReq.URL.String())
	}

	// Non-predictions services must NOT send POLYMARKET_CLIENT.
	for _, svc := range []*ServiceClient{pub.Clob(), pub.Gamma(), pub.Data(), pub.Relayer(), pub.Perps()} {
		if _, err := svc.Get("/direct", &ServiceClientGetOptions{Retries: &r0}); !errors.Is(err, sentinel) {
			t.Fatalf("expected sentinel error, got %v", err)
		}
		if observed[len(observed)-1].Header.Get("POLYMARKET_CLIENT") != "" {
			t.Fatalf("unexpected POLYMARKET_CLIENT header on non-predictions service")
		}
	}
}

func TestSecureClientL2HeadersAuthenticateSeamAndLifecycle(t *testing.T) {
	// Source: packages/client/src/clients.ts:470-533, 822-894 & clients.test.ts:428-529, 599-656.
	signerAddr := types.EvmAddress("0x0000000000000000000000000000000000000001")
	creds := clob.ApiKeyCreds{
		Key:        bindings.ToApiKey("test-api-key"),
		Secret:     "dGVzdA==",
		Passphrase: "test-passphrase",
	}
	fixedClock := func() time.Time { return time.Unix(1700000000, 0).UTC() }

	t.Run("ValidateBeginAuthenticationRequest enforces mutual exclusivity", func(t *testing.T) {
		nonce := uint64(0)
		_, err := ValidateBeginAuthenticationRequest(BeginAuthenticationRequest{
			Wallet:      string(signerAddr),
			Credentials: &creds,
			Nonce:       &nonce,
		})
		var userErr *UserInputError
		if !errors.As(err, &userErr) {
			t.Fatalf("expected UserInputError when both credentials and nonce provided, got %v", err)
		}
		_, err = ValidateBeginAuthenticationRequest(BeginAuthenticationRequest{
			Wallet: "not-an-address",
		})
		if !errors.As(err, &userErr) {
			t.Fatalf("expected UserInputError for invalid wallet, got %v", err)
		}
	})

	t.Run("Authenticate reuses valid credentials via FetchApiKeys callback", func(t *testing.T) {
		pub := NewPublicClient(PublicClientOptions{Now: fixedClock})
		signer := &stubSigner{address: signerAddr}
		fetchCalled := false
		createCalled := false

		sc, err := pub.Authenticate(context.Background(), BeginAuthenticationRequest{
			Wallet:      string(signerAddr),
			Credentials: &creds,
		}, signer, 1700000000, AuthCallbacks{
			FetchApiKeys: func(_ context.Context, _ *SecureClient) ([]bindings.ApiKey, error) {
				fetchCalled = true
				return []bindings.ApiKey{creds.Key}, nil
			},
			CreateOrDeriveApiKey: func(context.Context, Client, ApiKeyAuthPayload) (clob.ApiKeyCreds, error) {
				createCalled = true
				return clob.ApiKeyCreds{}, nil
			},
		})
		if err != nil {
			t.Fatalf("Authenticate error: %v", err)
		}
		if !fetchCalled || createCalled || signer.typedCalls != 0 {
			t.Fatalf("unexpected calls: fetch=%v create=%v typed=%d", fetchCalled, createCalled, signer.typedCalls)
		}
		if !sc.IsSecureClient() || sc.IsPublicClient() || sc.Account().WalletType != gamma.WalletTypeEOA {
			t.Fatalf("unexpected secure client account: %+v", sc.Account())
		}
	})

	t.Run("Authenticate falls back to fresh L1 signing when FetchApiKeys returns 401", func(t *testing.T) {
		pub := NewPublicClient(PublicClientOptions{Now: fixedClock})
		signer := &stubSigner{
			address:      signerAddr,
			typedDataSig: testEvmSignature,
		}
		var capturedAuth ApiKeyAuthPayload
		freshCreds := clob.ApiKeyCreds{
			Key:        bindings.ToApiKey("fresh-key"),
			Secret:     "dGVzdA==",
			Passphrase: "fresh-pass",
		}

		safeWallet, err := DeriveSafeWalletAddress(signerAddr, pub.Environment().WalletDerivation)
		if err != nil {
			t.Fatalf("DeriveSafeWalletAddress: %v", err)
		}

		sc, err := pub.Authenticate(context.Background(), BeginAuthenticationRequest{
			Wallet:      string(safeWallet),
			Credentials: &creds,
		}, signer, 1739491200, AuthCallbacks{
			FetchApiKeys: func(context.Context, *SecureClient) ([]bindings.ApiKey, error) {
				return nil, NewRequestRejectedError("unauthorized", RequestRejectedErrorOptions{Status: 401})
			},
			CreateOrDeriveApiKey: func(_ context.Context, _ Client, payload ApiKeyAuthPayload) (clob.ApiKeyCreds, error) {
				capturedAuth = payload
				return freshCreds, nil
			},
		})
		if err != nil {
			t.Fatalf("Authenticate fallback error: %v", err)
		}
		if capturedAuth.Address != signerAddr || capturedAuth.Nonce != 0 ||
			capturedAuth.Timestamp != 1739491200 || capturedAuth.Signature != testEvmSignature {
			t.Fatalf("unexpected L1 payload: %+v", capturedAuth)
		}
		if sc.Credentials() != freshCreds || sc.Account().WalletType != gamma.WalletTypeGnosisSafe {
			t.Fatalf("unexpected secure client state: creds=%+v account=%+v", sc.Credentials(), sc.Account())
		}
	})

	t.Run("SecureClob signs L2 headers deterministically without query string and EndAuthentication invalidates client", func(t *testing.T) {
		// Independent expected signature for secret="dGVzdA==", ts=1700000000, GET, /orders (from hmac_test.go).
		const wantOrdersSig = "CQaNj_Z1ZUxmk8SY7soCOpExNXXiCH42RWHAyloTRIY="

		var observedReq *http.Request
		pub := NewPublicClient(PublicClientOptions{
			Now: fixedClock,
			Fetch: func(req *http.Request) (*http.Response, error) {
				observedReq = req
				return mockJSONResponse(req, http.StatusOK, nil, `{"ok":true}`), nil
			},
		})
		identity := ResolveAccountIdentity(pub.Environment(), signerAddr, signerAddr)
		sc := pub.NewSecureClient(creds, identity, &stubSigner{address: signerAddr})

		params := url.Values{"limit": {"5"}}
		if _, err := sc.SecureClob().Get("/orders", &ServiceClientGetOptions{Params: params}); err != nil {
			t.Fatalf("SecureClob.Get error: %v", err)
		}
		if observedReq.Header.Get("POLY_ADDRESS") != string(signerAddr) ||
			observedReq.Header.Get("POLY_API_KEY") != string(creds.Key) ||
			observedReq.Header.Get("POLY_PASSPHRASE") != creds.Passphrase ||
			observedReq.Header.Get("POLY_TIMESTAMP") != "1700000000" ||
			observedReq.Header.Get("POLY_SIGNATURE") != wantOrdersSig {
			t.Fatalf("unexpected L2 headers: %+v", observedReq.Header)
		}
		if observedReq.URL.RawQuery != "limit=5" {
			t.Fatalf("expected query param on URL, got %q", observedReq.URL.RawQuery)
		}

		// EndAuthentication calls revoke, marks SecureClient ended, and returns fresh PublicClient.
		revoked := false
		nextPub, err := sc.EndAuthentication(context.Background(), func(_ context.Context, _ *SecureClient) error {
			revoked = true
			return nil
		})
		if err != nil || !revoked || nextPub == nil || !nextPub.IsPublicClient() {
			t.Fatalf("EndAuthentication = (%v, %v, revoked=%v)", nextPub, err, revoked)
		}
		if !sc.IsEnded() {
			t.Fatalf("expected SecureClient.IsEnded() == true")
		}
		var invErr *types.InvariantError
		if err := sc.CheckActive(); !errors.As(err, &invErr) {
			t.Fatalf("expected InvariantError from CheckActive, got %v", err)
		}
		if _, err := sc.SecureClob().Get("/orders", nil); !errors.As(err, &invErr) {
			t.Fatalf("expected InvariantError from ended SecureClient request, got %v", err)
		}
	})

	t.Run("CreateL2Headers matches rs-clob-client-v2 auth.rs:337-390 hardcoded vectors", func(t *testing.T) {
		// Source: rs-clob-client-v2/src/auth.rs:337-373 (l2_headers_should_succeed).
		hardhatChecksum := types.EvmAddress("0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266")
		rustCreds := clob.ApiKeyCreds{
			Key:        bindings.ToApiKey("00000000-0000-0000-0000-000000000000"),
			Secret:     "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
			Passphrase: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		}
		h, err := CreateL2Headers(hardhatChecksum, rustCreds, 1, ServiceRequest{
			Method: ServiceRequestMethodGet,
			Path:   "/",
		})
		if err != nil {
			t.Fatalf("CreateL2Headers error: %v", err)
		}
		if h.Get("POLY_ADDRESS") != string(hardhatChecksum) ||
			h.Get("POLY_API_KEY") != "00000000-0000-0000-0000-000000000000" ||
			h.Get("POLY_PASSPHRASE") != rustCreds.Passphrase ||
			h.Get("POLY_TIMESTAMP") != "1" ||
			h.Get("POLY_SIGNATURE") != "eHaylCwqRSOa2LFD77Nt_SaTpbsxzN8eTEI3LryhEj4=" {
			t.Fatalf("CreateL2Headers mismatch against Rust auth.rs:357-370: %+v", h)
		}

		// Source: rs-clob-client-v2/src/auth.rs:376-390 (request_args_should_succeed): 1POST/path{"foo":"bar"}.
		postBody := `{"foo":"bar"}`
		hPost, err := CreateL2Headers(hardhatChecksum, rustCreds, 1, ServiceRequest{
			Method: ServiceRequestMethodPost,
			Path:   "/path",
			Body:   &postBody,
		})
		if err != nil {
			t.Fatalf("CreateL2Headers POST error: %v", err)
		}
		wantPostSig, err := BuildHmacSignature(rustCreds.Secret, 1, "POST", "/path", postBody)
		if err != nil || hPost.Get("POLY_SIGNATURE") != wantPostSig {
			t.Fatalf("CreateL2Headers POST sig = %q, want %q (err=%v)", hPost.Get("POLY_SIGNATURE"), wantPostSig, err)
		}
	})
}

func TestClientWebSocketsAssemblyAndTransportErrorWrapping(t *testing.T) {
	t.Parallel()

	badWS := "ws://127.0.0.1:1/unreachable"
	env := ForkEnvironmentConfig(EnvironmentConfigFork{
		Clob: &ClobEndpointsFork{
			Market: &WebSocketEndpointFork{WS: &badWS},
			User:   &WebSocketEndpointFork{WS: &badWS},
		},
	})

	pub := NewPublicClient(PublicClientOptions{Environment: &env})
	if pub.WebSockets().ClobMarket == nil {
		t.Fatal("expected PublicClient.WebSockets().ClobMarket initialized")
	}
	if _, err := pub.WebSockets().ClobMarket.Subscribe(context.Background(), websockets.MarketSubscription{
		Topic:    websockets.TopicMarket,
		AssetIds: []string{"1"},
	}); err == nil {
		t.Fatal("expected dial error on unreachable endpoint")
	} else {
		var transportErr *TransportError
		if !errors.As(err, &transportErr) {
			t.Fatalf("err = %T (%v), want *TransportError", err, err)
		}
	}
	if err := pub.CloseSubscriptions(); err != nil {
		t.Fatalf("PublicClient.CloseSubscriptions: %v", err)
	}

	sc, err := NewSecureClient(SecureClientConfig{
		PublicClientOptions: PublicClientOptions{Environment: &env},
		Account: AccountIdentity{
			Signer:     types.EvmAddress("0x0000000000000000000000000000000000000001"),
			SignerType: SignerTypeOwner,
			Wallet:     types.EvmAddress("0x0000000000000000000000000000000000000001"),
			WalletType: gamma.WalletTypeEOA,
		},
		Credentials: clob.ApiKeyCreds{
			Key:        bindings.ToApiKey("test-key"),
			Secret:     "test-secret",
			Passphrase: "test-passphrase",
		},
	})
	if err != nil {
		t.Fatalf("NewSecureClient: %v", err)
	}
	if sc.WebSockets().ClobMarket == nil || sc.WebSockets().ClobUser == nil {
		t.Fatal("expected SecureClient.WebSockets() to initialize both ClobMarket and ClobUser")
	}
	if _, err := sc.WebSockets().ClobUser.Subscribe(context.Background(), websockets.UserSubscription{
		Topic: websockets.TopicUser,
	}); err == nil {
		t.Fatal("expected dial error on unreachable user endpoint")
	} else {
		var transportErr *TransportError
		if !errors.As(err, &transportErr) {
			t.Fatalf("user subscribe err = %T (%v), want *TransportError", err, err)
		}
	}
	if err := sc.CloseSubscriptions(); err != nil {
		t.Fatalf("SecureClient.CloseSubscriptions: %v", err)
	}
}
