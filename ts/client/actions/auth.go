// 翻译自 packages/client/src/actions/auth.ts
//
// 唯一环依赖解耦接入点：
// 本文件使用 ts/client/clients.go 导出的接缝（AuthCallbacks / (*PublicClient).Authenticate /
// RevokeApiKeyFunc / (*SecureClient).EndAuthentication），在不产生任何反向 import 的前提下
// 驱动完整的 L1 鉴权与吊销流程。
package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

// ApiKeyAuthRequest carries the L1-signed authentication payload for API key creation/derivation.
// Aliased to client.ApiKeyAuthPayload so CreateOrDeriveApiKey plugs directly into client.AuthCallbacks.
type ApiKeyAuthRequest = client.ApiKeyAuthPayload

// Error guards matching packages/client/src/actions/auth.ts.
var (
	CreateApiKeyErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
	)

	DeriveApiKeyErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
	)

	CreateOrDeriveApiKeyErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
	)

	FetchApiKeysErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	DeleteApiKeyErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
	)

	CreateBuilderApiKeyErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
	)

	FetchBuilderApiKeysErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RequestAbortedError](),
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	RevokeBuilderApiKeyErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
	)
)

// CreateApiKey creates a new L2 API key from a signed L1 auth payload (POST /auth/api-key).
func CreateApiKey(
	ctx context.Context,
	c client.Client,
	request ApiKeyAuthRequest,
) (clob.ApiKeyCreds, error) {
	if c == nil {
		return clob.ApiKeyCreds{}, client.NewUserInputError("client is required")
	}
	return client.PostJSON(
		c.Clob(),
		"/auth/api-key",
		&client.ServiceClientPostOptions{
			Context: ctx,
			Headers: toL1Headers(request),
		},
		clob.ParseApiKeyCreds,
	)
}

// DeriveApiKey derives an existing L2 API key from a signed L1 auth payload (GET /auth/derive-api-key).
func DeriveApiKey(
	ctx context.Context,
	c client.Client,
	request ApiKeyAuthRequest,
) (clob.ApiKeyCreds, error) {
	if c == nil {
		return clob.ApiKeyCreds{}, client.NewUserInputError("client is required")
	}
	return client.GetWorkflowJSON(
		c.Clob(),
		"/auth/derive-api-key",
		&client.ServiceClientWorkflowGetOptions{
			Context: ctx,
			Headers: toL1Headers(request),
		},
		clob.ParseApiKeyCreds,
	)
}

// CreateOrDeriveApiKey creates an API key via POST /auth/api-key and falls back to
// GET /auth/derive-api-key when the server rejects creation with HTTP 400 (auth.ts:131-144).
func CreateOrDeriveApiKey(
	ctx context.Context,
	c client.Client,
	request ApiKeyAuthRequest,
) (clob.ApiKeyCreds, error) {
	creds, err := CreateApiKey(ctx, c, request)
	if err == nil {
		return creds, nil
	}
	var rejected *client.RequestRejectedError
	if !errors.As(err, &rejected) || rejected.Status != http.StatusBadRequest {
		return clob.ApiKeyCreds{}, err
	}
	return DeriveApiKey(ctx, c, request)
}

// FetchApiKeys fetches all API keys associated with the authenticated client (GET /auth/api-keys).
func FetchApiKeys(
	ctx context.Context,
	c *client.SecureClient,
	options ...client.RequestOptions,
) ([]bindings.ApiKey, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return nil, err
	}
	resp, err := client.GetJSON(
		c.SecureClob(),
		"/auth/api-keys",
		toServiceRequestOptions(ctx, reqOpts, nil),
		clob.ParseApiKeysResponse,
	)
	if err != nil {
		return nil, err
	}
	return resp.ApiKeys, nil
}

// DeleteApiKey deletes the authenticated client's API key (DELETE /auth/api-key).
func DeleteApiKey(ctx context.Context, c *client.SecureClient) error {
	if c == nil {
		return client.NewUserInputError("client is required")
	}
	_, err := client.DelJSON(
		c.SecureClob(),
		"/auth/api-key",
		&client.ServiceClientDeleteOptions{Context: ctx},
		parseLiteralOK,
	)
	return err
}

// CreateBuilderApiKey creates a new builder API key for the authenticated client (POST /auth/builder-api-key).
func CreateBuilderApiKey(ctx context.Context, c *client.SecureClient) (clob.BuilderApiKeyCreds, error) {
	if c == nil {
		return clob.BuilderApiKeyCreds{}, client.NewUserInputError("client is required")
	}
	return client.PostJSON(
		c.SecureClob(),
		"/auth/builder-api-key",
		&client.ServiceClientPostOptions{Context: ctx},
		clob.ParseBuilderApiKeyCreds,
	)
}

// FetchBuilderApiKeys fetches builder API keys associated with the authenticated client (GET /auth/builder-api-key).
func FetchBuilderApiKeys(
	ctx context.Context,
	c *client.SecureClient,
	options ...client.RequestOptions,
) ([]clob.BuilderApiKey, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(ctx, options)
	if err != nil {
		return nil, err
	}
	resp, err := client.GetJSON(
		c.SecureClob(),
		"/auth/builder-api-key",
		toServiceRequestOptions(ctx, reqOpts, nil),
		clob.ParseBuilderApiKeysResponse,
	)
	if err != nil {
		return nil, err
	}
	return []clob.BuilderApiKey(resp), nil
}

// RevokeBuilderApiKey revokes a builder API key (DELETE /auth/builder-api-key).
func RevokeBuilderApiKey(ctx context.Context, c client.Client) error {
	if c == nil {
		return client.NewUserInputError("client is required")
	}
	_, err := client.DelJSON(
		c.Clob(),
		"/auth/builder-api-key",
		&client.ServiceClientDeleteOptions{Context: ctx},
		parseLiteralOK,
	)
	return err
}

// Authenticate drives the complete L1/L2 authentication workflow on pub using the AuthCallbacks
// seam exported by ts/client/clients.go (breaking the clients <-> actions/auth cycle).
// The caller supplies timestamp (Unix seconds) explicitly for deterministic signing.
func Authenticate(
	ctx context.Context,
	pub *client.PublicClient,
	request client.BeginAuthenticationRequest,
	signer client.Signer,
	timestamp int64,
) (*client.SecureClient, error) {
	if pub == nil {
		return nil, client.NewUserInputError("public client is required")
	}
	return pub.Authenticate(ctx, request, signer, timestamp, client.AuthCallbacks{
		FetchApiKeys: func(stepCtx context.Context, sc *client.SecureClient) ([]bindings.ApiKey, error) {
			return FetchApiKeys(stepCtx, sc)
		},
		CreateOrDeriveApiKey: CreateOrDeriveApiKey,
	})
}

// EndAuthentication revokes the active L2 API key via DeleteApiKey, invalidates sc,
// and returns a fresh *client.PublicClient using the RevokeApiKeyFunc seam on SecureClient.
func EndAuthentication(ctx context.Context, sc *client.SecureClient) (*client.PublicClient, error) {
	if sc == nil {
		return nil, client.NewUserInputError("secure client is required")
	}
	return sc.EndAuthentication(ctx, DeleteApiKey)
}

func toL1Headers(auth ApiKeyAuthRequest) http.Header {
	h := make(http.Header, 4)
	h.Set("POLY_ADDRESS", string(auth.Address))
	h.Set("POLY_NONCE", strconv.FormatUint(auth.Nonce, 10))
	h.Set("POLY_SIGNATURE", string(auth.Signature))
	h.Set("POLY_TIMESTAMP", strconv.FormatInt(auth.Timestamp, 10))
	return h
}

func parseLiteralOK(raw []byte) (string, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", err
	}
	if s != "OK" {
		return "", fmt.Errorf("expected literal \"OK\", got %q", s)
	}
	return s, nil
}
