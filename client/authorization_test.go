package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRelayerApiKeyAuthorization(t *testing.T) {
	auth := RelayerApiKey(RelayerApiKeyConfig{
		Key:     "relayer-test-key",
		Address: "0x1111111111111111111111111111111111111111",
	})
	if auth.IsBuilderKey() {
		t.Fatal("expected IsBuilderKey() == false")
	}
	if !auth.SupportGasless() {
		t.Fatal("expected SupportGasless() == true")
	}
	headers, err := auth.Authorize(ApiKeyAuthorizationRequest{Method: ServiceRequestMethodPost, Path: "/submit"}, nil)
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if headers.Get("RELAYER_API_KEY") != "relayer-test-key" ||
		headers.Get("RELAYER_API_KEY_ADDRESS") != "0x1111111111111111111111111111111111111111" {
		t.Fatalf("unexpected headers: %v", headers)
	}
}

func TestRemoteBuilderSigningAuthorization(t *testing.T) {
	var seenAuthHeader string
	var seenBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuthHeader = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&seenBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"POLY_BUILDER_API_KEY": "bk",
			"POLY_BUILDER_TIMESTAMP": "1700000000",
			"POLY_BUILDER_PASSPHRASE": "bp",
			"POLY_BUILDER_SIGNATURE": "bsig"
		}`))
	}))
	defer srv.Close()

	auth := RemoteBuilderSigning(RemoteBuilderSigningConfig{
		URL: srv.URL,
		ResolveHeaders: func(context.Context) (http.Header, error) {
			h := make(http.Header)
			h.Set("Authorization", "Bearer test-token")
			return h, nil
		},
	})
	if !auth.IsBuilderKey() || !auth.SupportGasless() {
		t.Fatal("expected builder and gasless support")
	}

	body := `{"hello":"world"}`
	headers, err := auth.Authorize(ApiKeyAuthorizationRequest{
		Method: ServiceRequestMethodPost,
		Path:   "/submit",
		Body:   &body,
	}, &ApiKeyAuthorizationOptions{Context: context.Background()})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if seenAuthHeader != "Bearer test-token" {
		t.Fatalf("unexpected forwarded auth header: %q", seenAuthHeader)
	}
	if seenBody["method"] != "POST" || seenBody["path"] != "/submit" || seenBody["body"] != body {
		t.Fatalf("unexpected remote signing body: %#v", seenBody)
	}
	if headers.Get("POLY_BUILDER_API_KEY") != "bk" || headers.Get("POLY_BUILDER_SIGNATURE") != "bsig" {
		t.Fatalf("unexpected builder headers: %v", headers)
	}

	// Non-2xx wraps into SigningError.
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer errSrv.Close()

	_, err = RemoteBuilderSigning(RemoteBuilderSigningConfig{URL: errSrv.URL}).Authorize(
		ApiKeyAuthorizationRequest{Method: ServiceRequestMethodPost, Path: "/submit"},
		&ApiKeyAuthorizationOptions{Context: context.Background()},
	)
	var signErr *SigningError
	if !errors.As(err, &signErr) {
		t.Fatalf("expected *SigningError, got %v", err)
	}

	// Canceled context propagates RequestAbortedError.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = auth.Authorize(
		ApiKeyAuthorizationRequest{Method: ServiceRequestMethodPost, Path: "/submit"},
		&ApiKeyAuthorizationOptions{Context: ctx},
	)
	var aborted *RequestAbortedError
	if !errors.As(err, &aborted) {
		t.Fatalf("expected *RequestAbortedError, got %v", err)
	}
}
