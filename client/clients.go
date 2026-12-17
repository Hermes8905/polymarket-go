// 翻译自 packages/client/src/clients.ts
//
// 裁剪说明（按计划裁剪点 ①、阶段 C2 恢复 WebSocket 装配与阶段 D1 恢复 RPC 装配）：
//   - 移除 ./decorators（PublicActions / SecureActions / allActions / extend）
//   - 移除 ./websockets 中的非 CLOB 管理器（Realtime / Sports / Perps / RfqQuoter），保留 ClobMarket 与 ClobUser 及 CloseSubscriptions
//   - 移除 ./actions/gasless 反向导入（isWalletDeployed / deployDepositWallet 由 client/actions/gasless.go 直接提供，避免 Go 包循环依赖）
//   - 已恢复 ./rpc（JsonRpcClient）与 Client.Rpc() 访问器
//
// 唯一环依赖解耦接缝（供下一层 client/actions/auth.go 使用）：
//
//	在官方 TS SDK 中，clients.ts:16 引用了 ./actions/auth（createOrDeriveApiKey / fetchApiKeys / deleteApiKey），
//	而 actions/*.ts 又普遍引用 ../clients。为满足 Go 零循环依赖红线，本文件不 import client/actions，
//	而是导出以下接缝：
//	  1. NewSecureClient(cfg SecureClientConfig) 与 (*PublicClient).NewSecureClient(creds, account, signer)：
//	     直接用已获得的 L2 ApiKeyCreds 构造 *SecureClient。
//	  2. AuthCallbacks{FetchApiKeys, CreateOrDeriveApiKey} 与 (*PublicClient).Authenticate(ctx, req, signer, timestamp, callbacks)：
//	     由 client/actions/auth.go 注入 FetchApiKeys 与 CreateOrDeriveApiKey 后驱动完整 L1 鉴权流程：
//	       func Authenticate(ctx context.Context, pub *client.PublicClient, req client.BeginAuthenticationRequest, signer client.Signer, timestamp int64) (*client.SecureClient, error) {
//	           return pub.Authenticate(ctx, req, signer, timestamp, client.AuthCallbacks{
//	               FetchApiKeys:         FetchApiKeys,
//	               CreateOrDeriveApiKey: CreateOrDeriveApiKey,
//	           })
//	       }
//	  3. RevokeApiKeyFunc 与 (*SecureClient).EndAuthentication(ctx, revoke)：
//	     由 client/actions/auth.go 传入 DeleteApiKey 完成服务端吊销并使当前 SecureClient 失效。
package client

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/clob"
	"github.com/Hermes8905/polymarket-go/client/websockets"
	clobws "github.com/Hermes8905/polymarket-go/client/websockets/clob"
	"github.com/Hermes8905/polymarket-go/types"
)

// Client is the common interface implemented by both *PublicClient and *SecureClient,
// matching TS BaseClient = BasePublicClient | BaseSecureClient.
type Client interface {
	Environment() EnvironmentConfig
	Predictions() *ServiceClient
	Clob() *ServiceClient
	Relayer() *ServiceClient
	Rpc() *JsonRpcClient
	Gamma() *ServiceClient
	Data() *ServiceClient
	Rfq() *ServiceClient
	Perps() *ServiceClient
	PublicWebSockets() websockets.PublicWebSocketManagers
	CloseSubscriptions() error
	SupportsGasless() bool
	HasBuilderApiKey() bool
	IsSecureClient() bool
	IsPublicClient() bool
}

// PublicClientOptions configures NewPublicClient.
type PublicClientOptions struct {
	Fetch             Fetch
	Environment       *EnvironmentConfig
	APIKey            ApiKeyAuthorization
	OnRateLimitUpdate RateLimitUpdateListener
	// Now overrides the clock used by ServiceClient and SecureClient L2 header signing (defaults to time.Now).
	Now func() time.Time
	// Sleep overrides retry backoff waiting for tests (defaults to types.Delay).
	Sleep func(ctx context.Context, d time.Duration) error
}

// SecureClientConfig configures direct construction of a *SecureClient via NewSecureClient.
type SecureClientConfig struct {
	PublicClientOptions
	Account     AccountIdentity
	Credentials clob.ApiKeyCreds
	Signer      Signer
}

// BeginAuthenticationRequest defines parameters for authenticating a signer & wallet.
type BeginAuthenticationRequest struct {
	Wallet      string
	Nonce       *uint64
	Credentials *clob.ApiKeyCreds
}

// ApiKeyAuthPayload carries the L1-signed payload forwarded to actions/auth.CreateOrDeriveApiKey.
type ApiKeyAuthPayload struct {
	Address   types.EvmAddress
	Nonce     uint64
	Signature types.EvmSignature
	Timestamp int64
}

// AuthCallbacks is the dependency-injection seam implemented by client/actions/auth.go
// to supply API key lookup and derivation without creating a Go package cycle.
type AuthCallbacks struct {
	// FetchApiKeys verifies whether existing credentials remain valid (optional).
	FetchApiKeys func(ctx context.Context, client *SecureClient) ([]bindings.ApiKey, error)
	// CreateOrDeriveApiKey creates or derives L2 credentials using an L1 signature.
	CreateOrDeriveApiKey func(ctx context.Context, client Client, req ApiKeyAuthPayload) (clob.ApiKeyCreds, error)
}

// RevokeApiKeyFunc revokes the active L2 API key during SecureClient.EndAuthentication.
type RevokeApiKeyFunc func(ctx context.Context, client *SecureClient) error

// CreateSecureClientErrorGuard matches errors returned during secure client creation.
var CreateSecureClientErrorGuard = MakeErrorGuard(
	IsErrorType[*CancelledSigningError](),
	IsErrorType[*RateLimitError](),
	IsErrorType[*RequestRejectedError](),
	IsErrorType[*SigningError](),
	IsErrorType[*TimeoutError](),
	IsErrorType[*TransactionFailedError](),
	IsErrorType[*TransportError](),
	IsErrorType[*UnexpectedResponseError](),
	IsErrorType[*UserInputError](),
)

// ValidateBeginAuthenticationRequest validates wallet address and mutual exclusivity of credentials and nonce.
func ValidateBeginAuthenticationRequest(req BeginAuthenticationRequest) (BeginAuthenticationRequest, error) {
	var issues []ValidationIssue

	if _, err := bindings.ParseEvmAddress(req.Wallet); err != nil {
		issues = append(issues, ValidationIssue{
			Code:    "custom",
			Message: "Expected an EVM address",
			Path:    []any{"wallet"},
		})
	}
	if req.Credentials != nil && req.Nonce != nil {
		issues = append(issues, ValidationIssue{
			Code:    "custom",
			Message: "`credentials` and `nonce` are mutually exclusive.",
			Path:    []any{"nonce"},
		})
	}
	if req.Credentials != nil && req.Credentials.Key == "" {
		issues = append(issues, ValidationIssue{
			Code:    "too_small",
			Message: "Expected a non-empty API key",
			Path:    []any{"credentials", "key"},
		})
	}
	if len(issues) > 0 {
		return BeginAuthenticationRequest{}, NewUserInputErrorFromValidation(&ValidationError{Issues: issues})
	}

	out := BeginAuthenticationRequest{
		Wallet: req.Wallet,
	}
	if req.Credentials != nil {
		creds := *req.Credentials
		out.Credentials = &creds
	} else if req.Nonce != nil {
		n := *req.Nonce
		out.Nonce = &n
	}
	return out, nil
}

// CreateL2Headers deterministically builds the 5 POLY_* L2 authentication headers for request
// using an explicit unix timestamp in seconds (no time.Now()).
func CreateL2Headers(
	signer types.EvmAddress,
	creds clob.ApiKeyCreds,
	timestamp int64,
	request ServiceRequest,
) (http.Header, error) {
	body := ""
	if request.Body != nil {
		body = *request.Body
	}
	sig, err := BuildHmacSignature(
		creds.Secret,
		timestamp,
		string(request.Method),
		request.Path,
		body,
	)
	if err != nil {
		return nil, SigningErrorFromError(err, "Could not sign the L2-authenticated request")
	}

	h := make(http.Header, 5)
	h.Set("POLY_ADDRESS", string(signer))
	h.Set("POLY_API_KEY", string(creds.Key))
	h.Set("POLY_PASSPHRASE", creds.Passphrase)
	h.Set("POLY_SIGNATURE", sig)
	h.Set("POLY_TIMESTAMP", strconv.FormatInt(timestamp, 10))
	return h, nil
}

type publicContext struct {
	fetch             Fetch
	apiKey            ApiKeyAuthorization
	environment       EnvironmentConfig
	onRateLimitUpdate RateLimitUpdateListener
	now               func() time.Time
	sleep             func(ctx context.Context, d time.Duration) error
	predictions       *ServiceClient
	clob              *ServiceClient
	relayer           *ServiceClient
	rpc               *JsonRpcClient
	gamma             *ServiceClient
	data              *ServiceClient
	rfq               *ServiceClient
	perps             *ServiceClient
	webSockets        websockets.PublicWebSocketManagers
}

func resolveEnv(opt *EnvironmentConfig) EnvironmentConfig {
	if opt == nil {
		return Production()
	}
	return cloneEnvironmentConfig(*opt)
}

func createPredictionsService(
	env EnvironmentConfig,
	fetch Fetch,
	now func() time.Time,
	sleep func(ctx context.Context, d time.Duration) error,
	guard func() error,
) *ServiceClient {
	metadata := CreateClientMetadata()
	retryMutations := false
	return NewServiceClient(ServiceClientConfig{
		Fetch:          fetch,
		RetryMutations: &retryMutations,
		Headers:        headersFromMap(env.Predictions.Headers),
		Root:           env.Predictions.Rest,
		Now:            now,
		Sleep:          sleep,
		ResolveHeaders: func(_ context.Context, _ ServiceRequest) (http.Header, error) {
			if guard != nil {
				if err := guard(); err != nil {
					return nil, err
				}
			}
			h := make(http.Header, 1)
			h.Set("POLYMARKET_CLIENT", metadata)
			return h, nil
		},
	})
}

func buildPublicContext(opts PublicClientOptions, guard func() error) publicContext {
	env := resolveEnv(opts.Environment)
	ctx := publicContext{
		fetch:             opts.Fetch,
		apiKey:            opts.APIKey,
		environment:       env,
		onRateLimitUpdate: opts.OnRateLimitUpdate,
		now:               opts.Now,
		sleep:             opts.Sleep,
	}

	wrapGuard := func(resolver RequestHeadersResolver) RequestHeadersResolver {
		if guard == nil {
			return resolver
		}
		return func(reqCtx context.Context, req ServiceRequest) (http.Header, error) {
			if err := guard(); err != nil {
				return nil, err
			}
			if resolver == nil {
				return nil, nil
			}
			return resolver(reqCtx, req)
		}
	}

	resolveClob := func(reqCtx context.Context, req ServiceRequest) (http.Header, error) {
		if ctx.apiKey != nil && ctx.apiKey.IsBuilderKey() {
			return ctx.apiKey.Authorize(
				ApiKeyAuthorizationRequest{
					Method: req.Method,
					Path:   req.Path,
					Body:   req.Body,
				},
				&ApiKeyAuthorizationOptions{
					Context: reqCtx,
					Fetch:   ctx.fetch,
				},
			)
		}
		return nil, nil
	}

	resolveRelayer := func(reqCtx context.Context, req ServiceRequest) (http.Header, error) {
		if ctx.apiKey != nil && ctx.apiKey.SupportGasless() {
			return ctx.apiKey.Authorize(
				ApiKeyAuthorizationRequest{
					Method: req.Method,
					Path:   req.Path,
					Body:   req.Body,
				},
				&ApiKeyAuthorizationOptions{
					Context: reqCtx,
					Fetch:   ctx.fetch,
				},
			)
		}
		return nil, nil
	}

	ctx.predictions = createPredictionsService(env, opts.Fetch, opts.Now, opts.Sleep, guard)
	ctx.data = NewServiceClient(ServiceClientConfig{
		Fetch:          opts.Fetch,
		Headers:        headersFromMap(env.Data.Headers),
		Root:           env.Data.Rest,
		Now:            opts.Now,
		Sleep:          opts.Sleep,
		ResolveHeaders: wrapGuard(nil),
	})
	ctx.gamma = NewServiceClient(ServiceClientConfig{
		Fetch:          opts.Fetch,
		Headers:        headersFromMap(env.Gamma.Headers),
		Root:           env.Gamma.Rest,
		Now:            opts.Now,
		Sleep:          opts.Sleep,
		ResolveHeaders: wrapGuard(nil),
	})
	ctx.clob = NewServiceClient(ServiceClientConfig{
		Fetch:             opts.Fetch,
		Headers:           headersFromMap(env.Clob.Headers),
		OnRateLimitUpdate: opts.OnRateLimitUpdate,
		Root:              env.Clob.Rest,
		Now:               opts.Now,
		Sleep:             opts.Sleep,
		ResolveHeaders:    wrapGuard(resolveClob),
	})
	ctx.relayer = NewServiceClient(ServiceClientConfig{
		Fetch:          opts.Fetch,
		Headers:        headersFromMap(env.Relayer.Headers),
		Root:           env.Relayer.Rest,
		Now:            opts.Now,
		Sleep:          opts.Sleep,
		ResolveHeaders: wrapGuard(resolveRelayer),
	})
	ctx.rfq = NewServiceClient(ServiceClientConfig{
		Fetch:          opts.Fetch,
		Headers:        headersFromMap(env.Combos.Headers),
		Root:           env.Combos.Rest,
		Now:            opts.Now,
		Sleep:          opts.Sleep,
		ResolveHeaders: wrapGuard(nil),
	})
	ctx.perps = NewServiceClient(ServiceClientConfig{
		Fetch:          opts.Fetch,
		Headers:        headersFromMap(env.Perps.Headers),
		Root:           env.Perps.Rest,
		Now:            opts.Now,
		Sleep:          opts.Sleep,
		ResolveHeaders: wrapGuard(nil),
	})
	ctx.rpc = NewJsonRpcClient(JsonRpcClientConfig{
		URL:   env.RPC,
		Fetch: opts.Fetch,
	})
	ctx.webSockets = websockets.PublicWebSocketManagers{
		ClobMarket: clobws.NewClobMarketWebSocketManager(clobws.ClobMarketWebSocketManagerOptions{
			Headers:            env.Clob.Market.Headers,
			URL:                env.Clob.Market.WS,
			Now:                opts.Now,
			WrapTransportError: wrapTransportError,
		}),
	}

	return ctx
}

func wrapTransportError(message string, cause error) error {
	return NewTransportError(message, cause)
}

// PublicClient provides unauthenticated access to Polymarket REST services.
type PublicClient struct {
	ctx publicContext
}

// NewPublicClient creates a new PublicClient (defaults to Production environment).
func NewPublicClient(options ...PublicClientOptions) *PublicClient {
	var opts PublicClientOptions
	if len(options) > 0 {
		opts = options[0]
	}
	return &PublicClient{
		ctx: buildPublicContext(opts, nil),
	}
}

func (c *PublicClient) Environment() EnvironmentConfig {
	return cloneEnvironmentConfig(c.ctx.environment)
}
func (c *PublicClient) Predictions() *ServiceClient { return c.ctx.predictions }
func (c *PublicClient) Clob() *ServiceClient        { return c.ctx.clob }
func (c *PublicClient) Relayer() *ServiceClient     { return c.ctx.relayer }
func (c *PublicClient) Rpc() *JsonRpcClient         { return c.ctx.rpc }
func (c *PublicClient) Gamma() *ServiceClient       { return c.ctx.gamma }
func (c *PublicClient) Data() *ServiceClient        { return c.ctx.data }
func (c *PublicClient) Rfq() *ServiceClient         { return c.ctx.rfq }
func (c *PublicClient) Perps() *ServiceClient       { return c.ctx.perps }

// WebSockets returns the shared public WebSocket subscription managers (clients.ts:196-198).
func (c *PublicClient) WebSockets() websockets.PublicWebSocketManagers { return c.ctx.webSockets }

// PublicWebSockets implements Client for uniform public WebSocket manager access.
func (c *PublicClient) PublicWebSockets() websockets.PublicWebSocketManagers {
	return c.ctx.webSockets
}

// CloseSubscriptions closes all active realtime subscriptions owned by this client (clients.ts:436-442).
func (c *PublicClient) CloseSubscriptions() error {
	if c.ctx.webSockets.ClobMarket != nil {
		return c.ctx.webSockets.ClobMarket.Close()
	}
	return nil
}

func (c *PublicClient) SupportsGasless() bool {
	return c.ctx.apiKey != nil && c.ctx.apiKey.SupportGasless()
}

func (c *PublicClient) HasBuilderApiKey() bool {
	return c.ctx.apiKey != nil && c.ctx.apiKey.IsBuilderKey()
}

func (c *PublicClient) IsSecureClient() bool { return false }
func (c *PublicClient) IsPublicClient() bool { return true }

// NewSecureClient constructs a *SecureClient inheriting this PublicClient's environment, transport,
// builder/relayer API key authorization, rate-limit listener, and clock configuration.
func (c *PublicClient) NewSecureClient(
	credentials clob.ApiKeyCreds,
	account AccountIdentity,
	signer Signer,
) *SecureClient {
	env := cloneEnvironmentConfig(c.ctx.environment)
	return newSecureClientUnchecked(SecureClientConfig{
		PublicClientOptions: PublicClientOptions{
			Fetch:             c.ctx.fetch,
			Environment:       &env,
			APIKey:            c.ctx.apiKey,
			OnRateLimitUpdate: c.ctx.onRateLimitUpdate,
			Now:               c.ctx.now,
			Sleep:             c.ctx.sleep,
		},
		Account:     account,
		Credentials: credentials,
		Signer:      signer,
	})
}

// Authenticate executes the L1/L2 authentication workflow using caller-supplied callbacks
// (intended to be wired by client/actions/auth.go to break the clients <-> actions/auth cycle).
// The caller supplies timestamp explicitly for determinism.
func (c *PublicClient) Authenticate(
	ctx context.Context,
	request BeginAuthenticationRequest,
	signer Signer,
	timestamp int64,
	callbacks AuthCallbacks,
) (*SecureClient, error) {
	params, err := ValidateBeginAuthenticationRequest(request)
	if err != nil {
		return nil, err
	}
	if signer == nil {
		return nil, NewUserInputError("signer is required")
	}

	return AuthenticateWith(ctx, signer, func(stepCtx context.Context, dispatch WorkflowDispatch) (*SecureClient, error) {
		addrRes, err := dispatch(stepCtx, RequestAddress())
		if err != nil {
			return nil, err
		}
		signerAddress, err := types.ExpectEvmAddress(string(addrRes.Address))
		if err != nil {
			return nil, err
		}
		wallet, err := types.ExpectEvmAddress(params.Wallet)
		if err != nil {
			return nil, err
		}
		identity := ResolveAccountIdentity(c.ctx.environment, signerAddress, wallet)

		if params.Credentials != nil {
			candidate := c.NewSecureClient(*params.Credentials, identity, signer)
			if callbacks.FetchApiKeys == nil {
				return candidate, nil
			}
			apiKeys, err := callbacks.FetchApiKeys(stepCtx, candidate)
			if err == nil {
				for _, k := range apiKeys {
					if k == params.Credentials.Key {
						return candidate, nil
					}
				}
			} else {
				var rejected *RequestRejectedError
				if !errors.As(err, &rejected) || rejected.Status != http.StatusUnauthorized {
					return nil, err
				}
			}
		}

		if callbacks.CreateOrDeriveApiKey == nil {
			return nil, types.NewInvariantError("AuthCallbacks.CreateOrDeriveApiKey is required for fresh authentication")
		}

		var nonce uint64
		if params.Nonce != nil {
			nonce = *params.Nonce
		}

		payload := CreateApiKeyAuthTypedDataPayload(CreateApiKeyAuthTypedDataPayloadRequest{
			Address:   signerAddress,
			ChainID:   c.ctx.environment.ChainID,
			Nonce:     &nonce,
			Timestamp: timestamp,
		})
		sigRes, err := dispatch(stepCtx, SignAuthMessage(payload))
		if err != nil {
			return nil, err
		}
		sig, err := types.ExpectEvmSignature(string(sigRes.Signature))
		if err != nil {
			return nil, err
		}

		creds, err := callbacks.CreateOrDeriveApiKey(stepCtx, c, ApiKeyAuthPayload{
			Address:   signerAddress,
			Nonce:     nonce,
			Signature: sig,
			Timestamp: timestamp,
		})
		if err != nil {
			return nil, err
		}

		return c.NewSecureClient(creds, identity, signer), nil
	})
}

// SecureClient provides authenticated access to Polymarket REST services, including L2 HMAC signing.
type SecureClient struct {
	mu                     sync.RWMutex
	hasEndedAuthentication bool

	ctx            publicContext
	account        AccountIdentity
	credentials    clob.ApiKeyCreds
	signer         Signer
	secureClob     *ServiceClient
	combos         *ServiceClient
	builderGateway *ServiceClient
	webSockets     websockets.SecureWebSocketManagers
}

// NewSecureClient constructs a *SecureClient directly from credentials, account identity, and signer.
// This is the primary seam invoked by client/actions/auth.go after obtaining ApiKeyCreds.
func NewSecureClient(config SecureClientConfig) (*SecureClient, error) {
	if _, err := types.ExpectEvmAddress(string(config.Account.Signer)); err != nil {
		return nil, NewUserInputError("Invalid account signer address", err)
	}
	if _, err := types.ExpectEvmAddress(string(config.Account.Wallet)); err != nil {
		return nil, NewUserInputError("Invalid account wallet address", err)
	}
	if config.Credentials.Key == "" {
		return nil, NewUserInputError("API key credentials must include a non-empty key")
	}
	return newSecureClientUnchecked(config), nil
}

func newSecureClientUnchecked(config SecureClientConfig) *SecureClient {
	sc := &SecureClient{
		account:     config.Account,
		credentials: config.Credentials,
		signer:      config.Signer,
	}

	guard := func() error {
		return sc.CheckActive()
	}

	sc.ctx = buildPublicContext(config.PublicClientOptions, guard)
	env := sc.ctx.environment

	nowFn := sc.ctx.now
	if nowFn == nil {
		nowFn = time.Now
	}

	createL2 := func(req ServiceRequest) (http.Header, error) {
		if err := sc.CheckActive(); err != nil {
			return nil, err
		}
		return CreateL2Headers(sc.account.Signer, sc.credentials, nowFn().Unix(), req)
	}

	resolveClob := func(reqCtx context.Context, req ServiceRequest) (http.Header, error) {
		if sc.ctx.apiKey != nil && sc.ctx.apiKey.IsBuilderKey() {
			return sc.ctx.apiKey.Authorize(
				ApiKeyAuthorizationRequest{
					Method: req.Method,
					Path:   req.Path,
					Body:   req.Body,
				},
				&ApiKeyAuthorizationOptions{
					Context: reqCtx,
					Fetch:   sc.ctx.fetch,
				},
			)
		}
		return nil, nil
	}

	resolveRelayer := func(reqCtx context.Context, req ServiceRequest) (http.Header, error) {
		if err := sc.CheckActive(); err != nil {
			return nil, err
		}
		if sc.ctx.apiKey != nil && sc.ctx.apiKey.SupportGasless() {
			return sc.ctx.apiKey.Authorize(
				ApiKeyAuthorizationRequest{
					Method: req.Method,
					Path:   req.Path,
					Body:   req.Body,
				},
				&ApiKeyAuthorizationOptions{
					Context: reqCtx,
					Fetch:   sc.ctx.fetch,
				},
			)
		}
		return nil, nil
	}

	resolveBuilderGateway := func(reqCtx context.Context, req ServiceRequest) (http.Header, error) {
		if req.Method != ServiceRequestMethodGet && sc.ctx.apiKey != nil && sc.ctx.apiKey.IsBuilderKey() {
			return sc.ctx.apiKey.Authorize(
				ApiKeyAuthorizationRequest{
					Method: req.Method,
					Path:   req.Path,
					Body:   req.Body,
				},
				&ApiKeyAuthorizationOptions{
					Context: reqCtx,
					Fetch:   sc.ctx.fetch,
				},
			)
		}
		return nil, nil
	}

	sc.secureClob = NewServiceClient(ServiceClientConfig{
		Fetch:             config.Fetch,
		Headers:           headersFromMap(env.Clob.Headers),
		OnRateLimitUpdate: config.OnRateLimitUpdate,
		Root:              env.Clob.Rest,
		Now:               config.Now,
		Sleep:             config.Sleep,
		ResolveHeaders: func(reqCtx context.Context, req ServiceRequest) (http.Header, error) {
			if err := sc.CheckActive(); err != nil {
				return nil, err
			}
			clobHeaders, err := resolveClob(reqCtx, req)
			if err != nil {
				return nil, err
			}
			l2Headers, err := createL2(req)
			if err != nil {
				return nil, err
			}
			return mergeHeaders(clobHeaders, l2Headers), nil
		},
	})

	sc.combos = NewServiceClient(ServiceClientConfig{
		Fetch:          config.Fetch,
		Headers:        headersFromMap(env.Combos.CollateralReturn.Headers),
		Root:           env.Combos.CollateralReturn.Rest,
		Now:            config.Now,
		Sleep:          config.Sleep,
		ResolveHeaders: resolveRelayer,
	})

	sc.builderGateway = NewServiceClient(ServiceClientConfig{
		Fetch:   config.Fetch,
		Headers: headersFromMap(env.Combos.BuilderGateway.Headers),
		Root:    env.Combos.BuilderGateway.Rest,
		Now:     config.Now,
		Sleep:   config.Sleep,
		ResolveHeaders: func(reqCtx context.Context, req ServiceRequest) (http.Header, error) {
			if err := sc.CheckActive(); err != nil {
				return nil, err
			}
			bgHeaders, err := resolveBuilderGateway(reqCtx, req)
			if err != nil {
				return nil, err
			}
			l2Headers, err := createL2(req)
			if err != nil {
				return nil, err
			}
			return mergeHeaders(bgHeaders, l2Headers), nil
		},
	})

	sc.webSockets = websockets.SecureWebSocketManagers{
		PublicWebSocketManagers: sc.ctx.webSockets,
		ClobUser: clobws.NewClobUserWebSocketManager(clobws.ClobUserWebSocketManagerOptions{
			Credentials:        config.Credentials,
			Headers:            env.Clob.User.Headers,
			URL:                env.Clob.User.WS,
			Now:                config.Now,
			WrapTransportError: wrapTransportError,
		}),
	}

	return sc
}

// CheckActive returns *types.InvariantError if EndAuthentication has already been called.
func (c *SecureClient) CheckActive() error {
	c.mu.RLock()
	ended := c.hasEndedAuthentication
	c.mu.RUnlock()
	return types.Invariant(!ended, "This client has ended authentication and can no longer be used.")
}

// IsEnded reports whether authentication has been ended for this client.
func (c *SecureClient) IsEnded() bool {
	c.mu.RLock()
	ended := c.hasEndedAuthentication
	c.mu.RUnlock()
	return ended
}

func (c *SecureClient) Environment() EnvironmentConfig {
	return cloneEnvironmentConfig(c.ctx.environment)
}
func (c *SecureClient) Predictions() *ServiceClient    { return c.ctx.predictions }
func (c *SecureClient) Clob() *ServiceClient           { return c.ctx.clob }
func (c *SecureClient) Relayer() *ServiceClient        { return c.ctx.relayer }
func (c *SecureClient) Rpc() *JsonRpcClient            { return c.ctx.rpc }
func (c *SecureClient) Gamma() *ServiceClient          { return c.ctx.gamma }
func (c *SecureClient) Data() *ServiceClient           { return c.ctx.data }
func (c *SecureClient) Rfq() *ServiceClient            { return c.ctx.rfq }
func (c *SecureClient) Perps() *ServiceClient          { return c.ctx.perps }
func (c *SecureClient) SecureClob() *ServiceClient     { return c.secureClob }
func (c *SecureClient) Combos() *ServiceClient         { return c.combos }
func (c *SecureClient) BuilderGateway() *ServiceClient { return c.builderGateway }
func (c *SecureClient) Credentials() clob.ApiKeyCreds  { return c.credentials }
func (c *SecureClient) Account() AccountIdentity       { return c.account }
func (c *SecureClient) Signer() Signer                 { return c.signer }

// WebSockets returns the shared public and authenticated WebSocket managers (clients.ts:737-739).
func (c *SecureClient) WebSockets() websockets.SecureWebSocketManagers { return c.webSockets }

// PublicWebSockets implements Client for uniform public WebSocket manager access.
func (c *SecureClient) PublicWebSockets() websockets.PublicWebSocketManagers {
	return c.webSockets.PublicWebSocketManagers
}

// CloseSubscriptions closes all active public and authenticated realtime subscriptions (clients.ts:754-762).
func (c *SecureClient) CloseSubscriptions() error {
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error
	recordErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
	}
	if c.webSockets.ClobMarket != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recordErr(c.webSockets.ClobMarket.Close())
		}()
	}
	if c.webSockets.ClobUser != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recordErr(c.webSockets.ClobUser.Close())
		}()
	}
	wg.Wait()
	return firstErr
}

func (c *SecureClient) SupportsGasless() bool {
	return c.ctx.apiKey != nil && c.ctx.apiKey.SupportGasless()
}

func (c *SecureClient) HasBuilderApiKey() bool {
	return c.ctx.apiKey != nil && c.ctx.apiKey.IsBuilderKey()
}

func (c *SecureClient) IsSecureClient() bool { return true }
func (c *SecureClient) IsPublicClient() bool { return false }

// EndAuthentication revokes the current API key via revoke (when non-nil, e.g. actions.DeleteApiKey),
// invalidates this SecureClient instance, and returns a fresh *PublicClient.
func (c *SecureClient) EndAuthentication(ctx context.Context, revoke RevokeApiKeyFunc) (*PublicClient, error) {
	if err := c.CheckActive(); err != nil {
		return nil, err
	}

	env := cloneEnvironmentConfig(c.ctx.environment)
	opts := PublicClientOptions{
		Fetch:             c.ctx.fetch,
		Environment:       &env,
		APIKey:            c.ctx.apiKey,
		OnRateLimitUpdate: c.ctx.onRateLimitUpdate,
		Now:               c.ctx.now,
		Sleep:             c.ctx.sleep,
	}

	// Server-side revocation must not depend on local WebSocket cleanup (clients.ts:825-840).
	closeSubDone := make(chan struct{})
	go func() {
		defer close(closeSubDone)
		_ = c.CloseSubscriptions()
	}()

	var revokeErr error
	func() {
		defer func() {
			c.mu.Lock()
			c.hasEndedAuthentication = true
			c.mu.Unlock()
			<-closeSubDone
		}()
		if revoke != nil {
			revokeErr = revoke(ctx, c)
		}
	}()

	if revokeErr != nil {
		return nil, revokeErr
	}
	return NewPublicClient(opts), nil
}
