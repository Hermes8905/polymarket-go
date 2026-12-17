// 翻译自 packages/client/src/actions/orders/context.ts
package orders

import (
	"fmt"
	"math/big"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
	"github.com/ethereum/go-ethereum/common"
)

// RoundingConfig holds the decimal precision for amount (USDC / taker shares) and size (order size)
// at a given market tick size.
type RoundingConfig struct {
	Amount int
	Size   int
}

// ResolveRoundingConfig returns the 6-tier Polymarket tick-size rounding table (context.ts:14-31).
func ResolveRoundingConfig(tickSize bindings.TickSizeValue) (RoundingConfig, error) {
	switch tickSize {
	case bindings.TickSize0_1:
		return RoundingConfig{Amount: 3, Size: 2}, nil
	case bindings.TickSize0_01:
		return RoundingConfig{Amount: 4, Size: 2}, nil
	case bindings.TickSize0_005:
		return RoundingConfig{Amount: 5, Size: 2}, nil
	case bindings.TickSize0_0025:
		return RoundingConfig{Amount: 6, Size: 2}, nil
	case bindings.TickSize0_001:
		return RoundingConfig{Amount: 5, Size: 2}, nil
	case bindings.TickSize0_0001:
		return RoundingConfig{Amount: 6, Size: 2}, nil
	default:
		return RoundingConfig{}, types.NewInvariantError(fmt.Sprintf("Unsupported tick size: %v", tickSize))
	}
}

// ValidatePriceOnTickGrid normalizes price to 6-decimal fixed point and verifies that it lies on
// tickSize's integer grid within [tickSize, 1 - tickSize] (context.ts:45-65).
func ValidatePriceOnTickGrid(price float64, tickSize bindings.TickSizeValue) (ScaledPrice, error) {
	if _, err := ResolveRoundingConfig(tickSize); err != nil {
		return nil, err
	}
	scaledPrice, err := ToScaledPrice(price)
	if err != nil {
		return nil, err
	}
	scaledTick, err := ToScaledPrice(float64(tickSize))
	if err != nil {
		return nil, err
	}

	maxScaledPrice := new(big.Int).Sub(FixedScaleBig(), scaledTick)
	if scaledPrice.Cmp(scaledTick) < 0 || scaledPrice.Cmp(maxScaledPrice) > 0 {
		return nil, client.NewUserInputError(
			fmt.Sprintf("must be between %s and %g for tick size %s.", tickSize.String(), 1-float64(tickSize), tickSize.String()),
		)
	}

	if new(big.Int).Rem(scaledPrice, scaledTick).Sign() != 0 {
		return nil, client.NewUserInputError(
			fmt.Sprintf("%g must be a multiple of tick size %s.", price, tickSize.String()),
		)
	}

	return scaledPrice, nil
}

// ResolveExchangeAddress selects the V2 CTF standard or neg-risk exchange contract address (context.ts:67-74).
func ResolveExchangeAddress(c *client.SecureClient, negRisk bool) types.EvmAddress {
	contracts := c.Environment().Contracts
	if negRisk {
		return contracts.NegRiskExchange
	}
	return contracts.StandardExchange
}

// ResolveOrderExchangeAddress routes Protocol V2 position IDs to ExchangeV3 and CTF tokens to
// StandardExchange / NegRiskExchange (context.ts:77-85).
func ResolveOrderExchangeAddress(c *client.SecureClient, assetID bindings.ClobAssetId, negRisk bool) types.EvmAddress {
	if client.IsV2PositionID(assetID) {
		return c.Environment().Contracts.ExchangeV3
	}
	return ResolveExchangeAddress(c, negRisk)
}

// ResolveOrderExchangeCommonAddress is a go-ethereum common.Address convenience wrapper over ResolveOrderExchangeAddress.
func ResolveOrderExchangeCommonAddress(c *client.SecureClient, assetID bindings.ClobAssetId, negRisk bool) common.Address {
	return ResolveOrderExchangeAddress(c, assetID, negRisk).CommonAddress()
}
