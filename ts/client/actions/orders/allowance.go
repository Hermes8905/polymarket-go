// 翻译自 packages/client/src/actions/orders/allowance.ts
package orders

import (
	"context"
	"math/big"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/client/actions"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

// ResolveBalanceAllowanceAssetType chooses the CLOB AssetType for balance/allowance queries and updates:
//   - BUY  -> COLLATERAL
//   - SELL -> CONDITIONAL-V2 if assetID is a Protocol V2 position ID, otherwise CONDITIONAL
//
// (allowance.ts:9-20).
func ResolveBalanceAllowanceAssetType(side bindings.OrderSide, assetID bindings.ClobAssetId) clob.AssetType {
	if side == bindings.OrderSideBuy {
		return clob.AssetTypeCollateral
	}
	if client.IsV2PositionID(assetID) {
		return clob.AssetTypeConditionalV2
	}
	return clob.AssetTypeConditional
}

// ResolveCurrentAllowanceParams identifies the asset, side, and spender contract for allowance lookup.
type ResolveCurrentAllowanceParams struct {
	AssetId        bindings.ClobAssetId
	SpenderAddress types.EvmAddress
	Side           bindings.OrderSide
}

// ResolveCurrentAllowance fetches the current allowance granted to SpenderAddress for an order's asset
// (allowance.ts:29-50).
func ResolveCurrentAllowance(
	ctx context.Context,
	c *client.SecureClient,
	params ResolveCurrentAllowanceParams,
) (*big.Int, error) {
	assetType := ResolveBalanceAllowanceAssetType(params.Side, params.AssetId)
	req := actions.FetchBalanceAllowanceRequest{
		AssetType: assetType,
	}
	if params.Side != bindings.OrderSideBuy {
		req.AssetId = string(params.AssetId)
	}
	resp, err := actions.FetchBalanceAllowance(ctx, c, req)
	if err != nil {
		return nil, err
	}
	return resolveAllowanceAmount(resp.Allowances, params.SpenderAddress), nil
}

func resolveAllowanceAmount(allowances map[bindings.EvmAddress]*big.Int, spender types.EvmAddress) *big.Int {
	for addr, amount := range allowances {
		if types.IsSameEvmAddress(addr, spender) {
			if amount == nil {
				return big.NewInt(0)
			}
			return new(big.Int).Set(amount)
		}
	}
	return big.NewInt(0)
}
