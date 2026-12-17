// 翻译自 packages/client/src/actions/positions-market.ts
package actions

import (
	"fmt"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/client"
)

// PositionProtocol discriminates whether a market's positions settle on CTF v1 or Polymarket Protocol V2.
type PositionProtocol string

const (
	PositionProtocolCTF PositionProtocol = "ctf"
	PositionProtocolV2  PositionProtocol = "v2"
)

// NormalizedMarketPositionContext holds the protocol-specific market metadata extracted from a Gamma Market.
type NormalizedMarketPositionContext struct {
	MarketID      bindings.MarketId
	ConditionID   bindings.ConditionId
	Protocol      PositionProtocol
	NegRisk       bool
	CtfOutcomeIDs [2]bindings.TokenId
	V2OutcomeIDs  [2]bindings.PositionId
}

// NormalizeMarketPositionContext validates and extracts the protocol, condition ID, and YES/NO outcome IDs
// from a Gamma Market (matching normalizeMarketPositionContext in positions-market.ts:32-93).
func NormalizeMarketPositionContext(
	market gamma.Market,
	ctxLabel string,
) (NormalizedMarketPositionContext, error) {
	if market.ConditionId == nil {
		return NormalizedMarketPositionContext{}, client.NewUnexpectedResponseError(
			fmt.Sprintf("Missing condition ID for %s", ctxLabel),
		)
	}
	if market.Version == nil {
		return NormalizedMarketPositionContext{}, client.NewUnexpectedResponseError(
			fmt.Sprintf("Missing market version for %s", ctxLabel),
		)
	}

	yesTokenID := market.Outcomes.Yes.TokenId
	noTokenID := market.Outcomes.No.TokenId
	yesPosID := market.Outcomes.Yes.PositionId
	noPosID := market.Outcomes.No.PositionId

	if *market.Version == gamma.ProtocolVersionV2 {
		if (yesPosID != nil) != (noPosID != nil) {
			return NormalizedMarketPositionContext{}, client.NewUnexpectedResponseError(
				fmt.Sprintf("Incomplete market position IDs for %s", ctxLabel),
			)
		}
		if yesPosID == nil || noPosID == nil {
			return NormalizedMarketPositionContext{}, client.NewUnexpectedResponseError(
				fmt.Sprintf("Missing market position IDs for %s", ctxLabel),
			)
		}
		return NormalizedMarketPositionContext{
			MarketID:     market.Id,
			ConditionID:  *market.ConditionId,
			Protocol:     PositionProtocolV2,
			V2OutcomeIDs: [2]bindings.PositionId{*yesPosID, *noPosID},
		}, nil
	}

	if (yesTokenID != nil) != (noTokenID != nil) {
		return NormalizedMarketPositionContext{}, client.NewUnexpectedResponseError(
			fmt.Sprintf("Incomplete market token IDs for %s", ctxLabel),
		)
	}

	if yesTokenID != nil && noTokenID != nil {
		if market.State.NegRisk == nil {
			return NormalizedMarketPositionContext{}, client.NewUnexpectedResponseError(
				fmt.Sprintf("Missing negative-risk flag for %s", ctxLabel),
			)
		}
		return NormalizedMarketPositionContext{
			MarketID:      market.Id,
			ConditionID:   *market.ConditionId,
			Protocol:      PositionProtocolCTF,
			NegRisk:       *market.State.NegRisk,
			CtfOutcomeIDs: [2]bindings.TokenId{*yesTokenID, *noTokenID},
		}, nil
	}

	return NormalizedMarketPositionContext{}, client.NewUnexpectedResponseError(
		fmt.Sprintf("Missing market token IDs for %s", ctxLabel),
	)
}
