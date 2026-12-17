// 翻译自 packages/client/src/actions/exchange-asset.ts
package actions

import (
	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

// ExchangeAssetSelector represents the mutually exclusive `assetId` / deprecated `tokenId` input fields.
type ExchangeAssetSelector struct {
	// AssetId identifies a CTF token or Polymarket V2 position.
	AssetId string
	// TokenId is a deprecated alias of AssetId; mutually exclusive with AssetId.
	TokenId string
}

// ResolveRequiredExchangeAsset validates that exactly one of assetID or tokenID is non-empty
// and returns it normalized as a ClobAssetId.
func ResolveRequiredExchangeAsset(assetID, tokenID string) (bindings.ClobAssetId, error) {
	if assetID != "" && tokenID != "" {
		return "", client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "assetId and tokenId are mutually exclusive",
				Path:    []any{"tokenId"},
			}},
		})
	}
	if assetID == "" && tokenID == "" {
		return "", client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "invalid_type",
				Message: "assetId or tokenId is required",
				Path:    []any{"assetId"},
			}},
		})
	}
	if assetID != "" {
		return bindings.ClobAssetId(assetID), nil
	}
	return bindings.ClobAssetId(tokenID), nil
}

// ResolveOptionalExchangeAsset validates that assetID and tokenID are not both supplied
// and returns the resolved ClobAssetId pointer (nil when both are empty).
func ResolveOptionalExchangeAsset(assetID, tokenID string) (*bindings.ClobAssetId, error) {
	if assetID != "" && tokenID != "" {
		return nil, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "assetId and tokenId are mutually exclusive",
				Path:    []any{"tokenId"},
			}},
		})
	}
	if assetID != "" {
		id := bindings.ClobAssetId(assetID)
		return &id, nil
	}
	if tokenID != "" {
		id := bindings.ClobAssetId(tokenID)
		return &id, nil
	}
	return nil, nil
}
