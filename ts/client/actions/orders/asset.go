// 翻译自 packages/client/src/actions/orders/asset.ts
package orders

import (
	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/client/actions"
)

// ResolveOrderAsset enforces mutual exclusivity between AssetId and deprecated TokenId
// and returns the normalized ClobAssetId.
func ResolveOrderAsset(assetID, tokenID string) (bindings.ClobAssetId, error) {
	return actions.ResolveRequiredExchangeAsset(assetID, tokenID)
}
