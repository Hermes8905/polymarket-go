// 翻译自 packages/client/src/authorization.ts
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// RelayerApiKeyConfig configures static Relayer API key header authorization.
type RelayerApiKeyConfig struct {
	Key     string
	Address string
}

// RemoteBuilderSigningConfig configures remote builder-key signing over HTTP POST.
type RemoteBuilderSigningConfig struct {
	// URL for the application's remote builder-signing endpoint.
	URL string
	// Headers supplies additional static headers to send to the remote signer.
	Headers http.Header
	// ResolveHeaders optionally computes additional per-request headers (takes precedence over Headers if non-nil).
	ResolveHeaders func(ctx context.Context) (http.Header, error)
}

type remoteBuilderSigningResponse struct {
	PolyBuilderAPIKey     string `json:"POLY_BUILDER_API_KEY"`
	PolyBuilderTimestamp  string `json:"POLY_BUILDER_TIMESTAMP"`
	PolyBuilderPassphrase string `json:"POLY_BUILDER_PASSPHRASE"`
	PolyBuilderSignature  string `json:"POLY_BUILDER_SIGNATURE"`
}

// RemoteBuilderSigning constructs an ApiKeyAuthorization backed by a remote builder signing endpoint.
func RemoteBuilderSigning(config RemoteBuilderSigningConfig) ApiKeyAuthorization {
	return &remoteBuilderAuthorization{config: config}
}

// RelayerApiKey constructs an ApiKeyAuthorization that attaches static RELAYER_API_KEY headers.
func RelayerApiKey(config RelayerApiKeyConfig) ApiKeyAuthorization {
	return &relayerApiKeyAuthorization{config: config}
}

type remoteBuilderAuthorization struct {
	config RemoteBuilderSigningConfig
}

func (a *remoteBuilderAuthorization) IsBuilderKey() bool   { return true }
func (a *remoteBuilderAuthorization) SupportGasless() bool { return true }

func (a *remoteBuilderAuthorization) Authorize(
	request ApiKeyAuthorizationRequest,
	options *ApiKeyAuthorizationOptions,
) (http.Header, error) {
	var ctx context.Context
	var fetchFn Fetch
	if options != nil {
		ctx = options.Context
		fetchFn = options.Fetch
	}
	if ctx == nil {
		ctx = context.Background()
	}

	headers, err := a.fetchBuilderKeyHeaders(ctx, fetchFn, request)
	if err != nil {
		var aborted *RequestAbortedError
		if errors.As(err, &aborted) {
			return nil, aborted
		}
		return nil, SigningErrorFromError(err, "Could not authorize the builder-authenticated request")
	}
	return headers, nil
}

func (a *remoteBuilderAuthorization) resolveHeaders(ctx context.Context) (http.Header, error) {
	out := make(http.Header)
	if a.config.ResolveHeaders != nil {
		resolved, err := WithAbort(ctx, func() (http.Header, error) {
			return a.config.ResolveHeaders(ctx)
		})
		if err != nil {
			return nil, err
		}
		for k, vals := range resolved {
			cp := make([]string, len(vals))
			copy(cp, vals)
			out[k] = cp
		}
	} else if a.config.Headers != nil {
		for k, vals := range a.config.Headers {
			cp := make([]string, len(vals))
			copy(cp, vals)
			out[k] = cp
		}
	}
	out.Set("Content-Type", "application/json")
	return out, nil
}

func (a *remoteBuilderAuthorization) fetchBuilderKeyHeaders(
	ctx context.Context,
	fetchFn Fetch,
	request ApiKeyAuthorizationRequest,
) (http.Header, error) {
	if err := AssertNotAborted(ctx); err != nil {
		return nil, err
	}
	headers, err := a.resolveHeaders(ctx)
	if err != nil {
		return nil, err
	}
	if err := AssertNotAborted(ctx); err != nil {
		return nil, err
	}

	payload := struct {
		Body   *string              `json:"body,omitempty"`
		Method ServiceRequestMethod `json:"method"`
		Path   string               `json:"path"`
	}{
		Body:   request.Body,
		Method: request.Method,
		Path:   request.Path,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.config.URL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header = headers

	if fetchFn == nil {
		httpClient := &http.Client{}
		fetchFn = httpClient.Do
	}

	resp, err := WithAbort(ctx, func() (*http.Response, error) {
		return fetchFn(httpReq)
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Remote signer rejected request with status %d", resp.StatusCode)
	}

	rawBody, err := WithAbort(ctx, func() ([]byte, error) {
		return io.ReadAll(resp.Body)
	})
	if err != nil {
		return nil, err
	}

	var parsed remoteBuilderSigningResponse
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return nil, err
	}
	if parsed.PolyBuilderAPIKey == "" ||
		parsed.PolyBuilderTimestamp == "" ||
		parsed.PolyBuilderPassphrase == "" ||
		parsed.PolyBuilderSignature == "" {
		return nil, errors.New("remote builder signing response missing required non-empty POLY_BUILDER_* headers")
	}

	out := make(http.Header, 4)
	out.Set("POLY_BUILDER_API_KEY", parsed.PolyBuilderAPIKey)
	out.Set("POLY_BUILDER_TIMESTAMP", parsed.PolyBuilderTimestamp)
	out.Set("POLY_BUILDER_PASSPHRASE", parsed.PolyBuilderPassphrase)
	out.Set("POLY_BUILDER_SIGNATURE", parsed.PolyBuilderSignature)
	return out, nil
}

type relayerApiKeyAuthorization struct {
	config RelayerApiKeyConfig
}

func (a *relayerApiKeyAuthorization) IsBuilderKey() bool   { return false }
func (a *relayerApiKeyAuthorization) SupportGasless() bool { return true }

func (a *relayerApiKeyAuthorization) Authorize(
	_ ApiKeyAuthorizationRequest,
	_ *ApiKeyAuthorizationOptions,
) (http.Header, error) {
	out := make(http.Header, 2)
	out.Set("RELAYER_API_KEY", a.config.Key)
	out.Set("RELAYER_API_KEY_ADDRESS", a.config.Address)
	return out, nil
}
