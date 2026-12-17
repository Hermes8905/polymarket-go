// 翻译自 packages/bindings/src/clob/api-key.ts
package clob

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// ApiKeyCreds holds L2 API credentials normalized from the wire shape ({apiKey, secret, passphrase}).
type ApiKeyCreds struct {
	Key        bindings.ApiKey `json:"key"`
	Secret     string          `json:"secret"`
	Passphrase string          `json:"passphrase"`
}

// ParseApiKeyCreds decodes wire API key credentials ({apiKey, secret, passphrase}).
func ParseApiKeyCreds(data []byte) (ApiKeyCreds, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return ApiKeyCreds{}, fmt.Errorf("api key creds: %w", err)
	}
	if raw == nil {
		return ApiKeyCreds{}, errors.New("api key creds: expected JSON object")
	}

	apiKey, err := decodeRequiredString(raw, "apiKey")
	if err != nil {
		return ApiKeyCreds{}, fmt.Errorf("api key creds: %w", err)
	}
	secret, err := decodeRequiredString(raw, "secret")
	if err != nil {
		return ApiKeyCreds{}, fmt.Errorf("api key creds: %w", err)
	}
	passphrase, err := decodeRequiredString(raw, "passphrase")
	if err != nil {
		return ApiKeyCreds{}, fmt.Errorf("api key creds: %w", err)
	}

	return ApiKeyCreds{
		Key:        bindings.ToApiKey(apiKey),
		Secret:     secret,
		Passphrase: passphrase,
	}, nil
}

// UnmarshalJSON decodes wire JSON into ApiKeyCreds.
func (c *ApiKeyCreds) UnmarshalJSON(data []byte) error {
	parsed, err := ParseApiKeyCreds(data)
	if err != nil {
		return err
	}
	*c = parsed
	return nil
}

// ApiKeysResponse is the response listing API keys.
type ApiKeysResponse struct {
	ApiKeys []bindings.ApiKey `json:"apiKeys"`
}

// ParseApiKeysResponse decodes an ApiKeysResponse payload.
func ParseApiKeysResponse(data []byte) (ApiKeysResponse, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return ApiKeysResponse{}, fmt.Errorf("api keys response: %w", err)
	}
	if raw == nil {
		return ApiKeysResponse{}, errors.New("api keys response: expected JSON object")
	}
	keysRaw, ok := raw["apiKeys"]
	if !ok {
		return ApiKeysResponse{}, errors.New("api keys response: missing required field apiKeys")
	}
	var list []string
	if err := json.Unmarshal(keysRaw, &list); err != nil {
		return ApiKeysResponse{}, fmt.Errorf("api keys response: invalid apiKeys: %w", err)
	}
	keys := make([]bindings.ApiKey, len(list))
	for i, k := range list {
		keys[i] = bindings.ToApiKey(k)
	}
	return ApiKeysResponse{ApiKeys: keys}, nil
}

// UnmarshalJSON decodes wire JSON into ApiKeysResponse.
func (r *ApiKeysResponse) UnmarshalJSON(data []byte) error {
	parsed, err := ParseApiKeysResponse(data)
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}

// BuilderApiKeyCreds holds Builder L2 credentials ({key, secret, passphrase}).
type BuilderApiKeyCreds struct {
	Key        bindings.ApiKey `json:"key"`
	Secret     string          `json:"secret"`
	Passphrase string          `json:"passphrase"`
}

// ParseBuilderApiKeyCreds decodes wire BuilderApiKeyCreds.
func ParseBuilderApiKeyCreds(data []byte) (BuilderApiKeyCreds, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return BuilderApiKeyCreds{}, fmt.Errorf("builder api key creds: %w", err)
	}
	if raw == nil {
		return BuilderApiKeyCreds{}, errors.New("builder api key creds: expected JSON object")
	}
	key, err := decodeRequiredString(raw, "key")
	if err != nil {
		return BuilderApiKeyCreds{}, fmt.Errorf("builder api key creds: %w", err)
	}
	secret, err := decodeRequiredString(raw, "secret")
	if err != nil {
		return BuilderApiKeyCreds{}, fmt.Errorf("builder api key creds: %w", err)
	}
	passphrase, err := decodeRequiredString(raw, "passphrase")
	if err != nil {
		return BuilderApiKeyCreds{}, fmt.Errorf("builder api key creds: %w", err)
	}
	return BuilderApiKeyCreds{
		Key:        bindings.ToApiKey(key),
		Secret:     secret,
		Passphrase: passphrase,
	}, nil
}

// UnmarshalJSON decodes wire JSON into BuilderApiKeyCreds.
func (c *BuilderApiKeyCreds) UnmarshalJSON(data []byte) error {
	parsed, err := ParseBuilderApiKeyCreds(data)
	if err != nil {
		return err
	}
	*c = parsed
	return nil
}

// BuilderApiKey describes a builder API key entry.
type BuilderApiKey struct {
	Key       bindings.ApiKey             `json:"key"`
	CreatedAt *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	RevokedAt *bindings.IsoDateTimeString `json:"revokedAt,omitempty"`
}

// ParseBuilderApiKey decodes either a BuilderApiKey object or a bare ApiKey string.
func ParseBuilderApiKey(data []byte) (BuilderApiKey, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var keyStr string
		if err := json.Unmarshal(trimmed, &keyStr); err != nil {
			return BuilderApiKey{}, err
		}
		return BuilderApiKey{Key: bindings.ToApiKey(keyStr)}, nil
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return BuilderApiKey{}, fmt.Errorf("builder api key: %w", err)
	}
	if raw == nil {
		return BuilderApiKey{}, errors.New("builder api key: expected JSON object or string")
	}

	key, err := decodeRequiredString(raw, "key")
	if err != nil {
		return BuilderApiKey{}, fmt.Errorf("builder api key: %w", err)
	}

	out := BuilderApiKey{Key: bindings.ToApiKey(key)}

	if createdRaw, ok := raw["createdAt"]; ok {
		ts, err := bindings.ParseDateLikeToIsoDateTimeStringJSON(createdRaw)
		if err != nil {
			return BuilderApiKey{}, fmt.Errorf("builder api key: createdAt: %w", err)
		}
		out.CreatedAt = &ts
	}

	if revokedRaw, ok := raw["revokedAt"]; ok {
		t := bytes.TrimSpace(revokedRaw)
		if len(t) > 0 && !bytes.Equal(t, []byte("null")) {
			ts, err := bindings.ParseDateLikeToIsoDateTimeStringJSON(t)
			if err != nil {
				return BuilderApiKey{}, fmt.Errorf("builder api key: revokedAt: %w", err)
			}
			out.RevokedAt = &ts
		}
	}

	return out, nil
}

// UnmarshalJSON decodes wire JSON into BuilderApiKey.
func (k *BuilderApiKey) UnmarshalJSON(data []byte) error {
	parsed, err := ParseBuilderApiKey(data)
	if err != nil {
		return err
	}
	*k = parsed
	return nil
}

// BuilderApiKeysResponse is a list of builder API keys.
type BuilderApiKeysResponse []BuilderApiKey

// ParseBuilderApiKeysResponse decodes an array of string keys or BuilderApiKey objects.
func ParseBuilderApiKeysResponse(data []byte) (BuilderApiKeysResponse, error) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil {
		return nil, fmt.Errorf("builder api keys response: %w", err)
	}
	if rawItems == nil {
		return nil, errors.New("builder api keys response: expected JSON array")
	}
	res := make(BuilderApiKeysResponse, len(rawItems))
	for i, item := range rawItems {
		parsed, err := ParseBuilderApiKey(item)
		if err != nil {
			return nil, fmt.Errorf("builder api keys response[%d]: %w", i, err)
		}
		res[i] = parsed
	}
	return res, nil
}

func decodeRequiredString(raw map[string]json.RawMessage, field string) (string, error) {
	valRaw, ok := raw[field]
	if !ok {
		return "", fmt.Errorf("missing required field %s", field)
	}
	var s string
	if err := json.Unmarshal(valRaw, &s); err != nil {
		return "", fmt.Errorf("field %s must be string: %w", field, err)
	}
	return s, nil
}
