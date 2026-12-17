// 翻译自 packages/bindings/src/errors.ts
package bindings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// GatewayKnownErrorCode enumerates known server rejection codes; unknown future codes remain valid.
type GatewayKnownErrorCode string

// GatewayErrorCode is a known rejection code or an unrecognized code returned by the server.
type GatewayErrorCode = GatewayKnownErrorCode

const (
	GatewayErrorInvalidCursor                 GatewayKnownErrorCode = "invalid_cursor"
	GatewayErrorInvalidQueryParam             GatewayKnownErrorCode = "invalid_query_param"
	GatewayErrorInvalidPathParam              GatewayKnownErrorCode = "invalid_path_param"
	GatewayErrorInvalidRequestBody            GatewayKnownErrorCode = "invalid_request_body"
	GatewayErrorInsufficientLiquidity         GatewayKnownErrorCode = "insufficient_liquidity"
	GatewayErrorInvalidApiKey                 GatewayKnownErrorCode = "invalid_api_key"
	GatewayErrorInvalidCredentials            GatewayKnownErrorCode = "invalid_credentials"
	GatewayErrorLoginRejected                 GatewayKnownErrorCode = "login_rejected"
	GatewayErrorInvalidOrderTokenId           GatewayKnownErrorCode = "invalid_order_token_id"
	GatewayErrorInvalidOrderPrice             GatewayKnownErrorCode = "invalid_order_price"
	GatewayErrorInvalidBuilderCode            GatewayKnownErrorCode = "invalid_builder_code"
	GatewayErrorInvalidOrderExpiration        GatewayKnownErrorCode = "invalid_order_expiration"
	GatewayErrorInvalidOrderAmount            GatewayKnownErrorCode = "invalid_order_amount"
	GatewayErrorInvalidOrderIdentity          GatewayKnownErrorCode = "invalid_order_identity"
	GatewayErrorOrderTooSmall                 GatewayKnownErrorCode = "order_too_small"
	GatewayErrorInvalidClobCredentials        GatewayKnownErrorCode = "invalid_clob_credentials"
	GatewayErrorPayloadTooLarge               GatewayKnownErrorCode = "payload_too_large"
	GatewayErrorInvalidBuilderCredentials     GatewayKnownErrorCode = "invalid_builder_credentials"
	GatewayErrorUpstreamUnavailable           GatewayKnownErrorCode = "upstream_unavailable"
	GatewayErrorRateLimited                   GatewayKnownErrorCode = "rate_limited"
	GatewayErrorSubmissionOutcomeUnknown      GatewayKnownErrorCode = "submission_outcome_unknown"
	GatewayErrorCancelOutcomeUnknown          GatewayKnownErrorCode = "cancel_outcome_unknown"
	GatewayErrorRfqOutcomeUnknown             GatewayKnownErrorCode = "rfq_outcome_unknown"
	GatewayErrorBuilderAttributionUnsupported GatewayKnownErrorCode = "builder_attribution_unsupported"
	GatewayErrorRestrictedRegionCloseOnly     GatewayKnownErrorCode = "restricted_region_close_only"
	GatewayErrorNotFound                      GatewayKnownErrorCode = "not_found"
	GatewayErrorEventArchived                 GatewayKnownErrorCode = "event_archived"
	GatewayErrorMarketNotFound                GatewayKnownErrorCode = "market_not_found"
	GatewayErrorDepositWalletNotFound         GatewayKnownErrorCode = "deposit_wallet_not_found"
	GatewayErrorInvalidTransaction            GatewayKnownErrorCode = "invalid_transaction"
	GatewayErrorTransactionNotAllowed         GatewayKnownErrorCode = "transaction_not_allowed"
	GatewayErrorDuplicateInFlightNonce        GatewayKnownErrorCode = "duplicate_in_flight_nonce"
	GatewayErrorInternalError                 GatewayKnownErrorCode = "internal_error"
	GatewayErrorInvalidAccessToken            GatewayKnownErrorCode = "invalid_access_token"
	GatewayErrorExpiredAccessToken            GatewayKnownErrorCode = "expired_access_token"
	GatewayErrorApiKeyMismatch                GatewayKnownErrorCode = "api_key_mismatch"
	GatewayErrorIdentityProviderUnavailable   GatewayKnownErrorCode = "identity_provider_unavailable"
	GatewayErrorIdentityProviderProtocolError GatewayKnownErrorCode = "identity_provider_protocol_error"
	GatewayErrorInvalidSigner                 GatewayKnownErrorCode = "invalid_signer"
	GatewayErrorInvalidSignature              GatewayKnownErrorCode = "invalid_signature"
	GatewayErrorMalformedRefreshToken         GatewayKnownErrorCode = "malformed_refresh_token"
	GatewayErrorChallengeNotFound             GatewayKnownErrorCode = "challenge_not_found"
	GatewayErrorChallengeExpired              GatewayKnownErrorCode = "challenge_expired"
	GatewayErrorInvalidAttestation            GatewayKnownErrorCode = "invalid_attestation"
	GatewayErrorInvalidRefreshToken           GatewayKnownErrorCode = "invalid_refresh_token"
	GatewayErrorChallengeConsumed             GatewayKnownErrorCode = "challenge_consumed"
	GatewayErrorInvalidWallet                 GatewayKnownErrorCode = "invalid_wallet"
	GatewayErrorWalletNotAuthorized           GatewayKnownErrorCode = "wallet_not_authorized"
)

// ErrorResponse is the normalized error envelope decoded from either passthrough
// or native gateway error responses.
type ErrorResponse struct {
	Code       *GatewayErrorCode `json:"code,omitempty"`
	Message    string            `json:"message"`
	RetryAfter *float64          `json:"retryAfter,omitempty"`
}

// GatewayErrorResponse is the normalized native gateway error envelope.
type GatewayErrorResponse = ErrorResponse

// PassthroughErrorResponse is the normalized upstream passthrough error envelope.
type PassthroughErrorResponse = ErrorResponse

func parseOptionalRetryAfterSeconds(raw json.RawMessage) (*float64, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	var val float64
	if err := json.Unmarshal(trimmed, &val); err != nil {
		return nil, fmt.Errorf("retry_after_seconds: expected a number: %w", err)
	}
	if math.IsNaN(val) || math.IsInf(val, 0) || val < 0 {
		return nil, fmt.Errorf("retry_after_seconds: expected a finite non-negative number, got %v", val)
	}
	return &val, nil
}

// ParseGatewayErrorResponse decodes a native gateway error envelope.
func ParseGatewayErrorResponse(data []byte) (*GatewayErrorResponse, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("gateway error response: expected JSON object: %w", err)
	}
	if raw == nil {
		return nil, errors.New("gateway error response: expected JSON object, got null")
	}

	codeRaw, ok := raw["code"]
	if !ok {
		return nil, errors.New("gateway error response: missing required field code")
	}
	var codeStr string
	if err := json.Unmarshal(codeRaw, &codeStr); err != nil || len(codeStr) < 1 {
		return nil, errors.New("gateway error response: code must be a non-empty string")
	}

	msgRaw, ok := raw["message"]
	if !ok {
		return nil, errors.New("gateway error response: missing required field message")
	}
	var msgStr string
	if err := json.Unmarshal(msgRaw, &msgStr); err != nil || len(msgStr) < 1 {
		return nil, errors.New("gateway error response: message must be a non-empty string")
	}

	retryAfter, err := parseOptionalRetryAfterSeconds(raw["retry_after_seconds"])
	if err != nil {
		return nil, err
	}

	code := GatewayErrorCode(codeStr)
	return &GatewayErrorResponse{
		Code:       &code,
		Message:    msgStr,
		RetryAfter: retryAfter,
	}, nil
}

// ParsePassthroughErrorResponse decodes an upstream passthrough error envelope.
func ParsePassthroughErrorResponse(data []byte) (*PassthroughErrorResponse, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("passthrough error response: expected JSON object: %w", err)
	}
	if raw == nil {
		return nil, errors.New("passthrough error response: expected JSON object, got null")
	}

	errRaw, ok := raw["error"]
	if !ok {
		return nil, errors.New("passthrough error response: missing required field error")
	}
	var errStr string
	if err := json.Unmarshal(errRaw, &errStr); err != nil || len(errStr) < 1 {
		return nil, errors.New("passthrough error response: error must be a non-empty string")
	}

	var codePtr *GatewayErrorCode
	if codeRaw, hasCode := raw["code"]; hasCode {
		trimmed := bytes.TrimSpace(codeRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			var codeStr string
			if err := json.Unmarshal(trimmed, &codeStr); err != nil {
				return nil, fmt.Errorf("passthrough error response: code must be a string or null: %w", err)
			}
			if codeStr != "" {
				c := GatewayErrorCode(codeStr)
				codePtr = &c
			}
		}
	}

	retryAfter, err := parseOptionalRetryAfterSeconds(raw["retry_after_seconds"])
	if err != nil {
		return nil, err
	}

	return &PassthroughErrorResponse{
		Code:       codePtr,
		Message:    errStr,
		RetryAfter: retryAfter,
	}, nil
}

// ParseErrorResponse decodes either a passthrough or native gateway error envelope,
// preserving upstream passthrough precedence when a payload contains both shapes.
func ParseErrorResponse(data []byte) (*ErrorResponse, error) {
	if resp, err := ParsePassthroughErrorResponse(data); err == nil {
		return resp, nil
	}
	if resp, err := ParseGatewayErrorResponse(data); err == nil {
		return resp, nil
	}
	return nil, errors.New("invalid error response envelope: matches neither passthrough nor gateway error shape")
}

// UnmarshalJSON decodes ErrorResponse using ParseErrorResponse.
func (e *ErrorResponse) UnmarshalJSON(data []byte) error {
	parsed, err := ParseErrorResponse(data)
	if err != nil {
		return err
	}
	*e = *parsed
	return nil
}
