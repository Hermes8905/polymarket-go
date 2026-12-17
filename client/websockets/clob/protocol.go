// 翻译自 packages/client/src/websockets/clob/protocol.ts
package clob

import (
	"slices"
	"strings"

	bindingclob "github.com/Hermes8905/polymarket-go/bindings/clob"
	"github.com/Hermes8905/polymarket-go/bindings/subscriptions"
	"github.com/Hermes8905/polymarket-go/client/websockets"
)

// SendWebSocketMessage transmits a protocol JSON frame over the active WebSocket connection (protocol.ts:12).
type SendWebSocketMessage func(message any)

// MarketSubscriptionEntry is a registry entry for a CLOB market subscription (protocol.ts:14-17).
type MarketSubscriptionEntry = websockets.SubscriptionRegistryEntry[websockets.MarketSubscription, subscriptions.MarketEvent]

// MarketServerSubscription represents the derived server-side CLOB /ws/market subscription state (protocol.ts:19-22).
type MarketServerSubscription struct {
	AssetsIds            []string
	CustomFeatureEnabled bool
}

// UserSubscriptionEntry is a registry entry for a CLOB user subscription (protocol.ts:24-27).
type UserSubscriptionEntry = websockets.SubscriptionRegistryEntry[websockets.UserSubscription, subscriptions.UserEvent]

// UserServerSubscription represents the derived server-side CLOB /ws/user subscription state (protocol.ts:29-32).
type UserServerSubscription struct {
	IncludeAllMarkets bool
	Markets           []string
}

type marketSubscribeMessage struct {
	AssetsIds            []string `json:"assets_ids"`
	CustomFeatureEnabled bool     `json:"custom_feature_enabled"`
	Type                 string   `json:"type"`
}

type marketSubscribeUpdateMessage struct {
	AssetsIds            []string `json:"assets_ids"`
	CustomFeatureEnabled bool     `json:"custom_feature_enabled"`
	Operation            string   `json:"operation"`
}

type marketUnsubscribeUpdateMessage struct {
	AssetsIds []string `json:"assets_ids"`
	Operation string   `json:"operation"`
}

type userSubscribeAuth struct {
	ApiKey     string `json:"apiKey"`
	Passphrase string `json:"passphrase"`
	Secret     string `json:"secret"`
}

type userSubscribeMessage struct {
	Auth    userSubscribeAuth `json:"auth"`
	Markets []string          `json:"markets,omitempty"`
	Type    string            `json:"type"`
}

type userUpdateMessage struct {
	Markets   []string `json:"markets"`
	Operation string   `json:"operation"`
}

// SyncMarketSubscription emits incremental subscribe/unsubscribe frames for asset and custom-feature diffs (protocol.ts:34-63).
func SyncMarketSubscription(
	send SendWebSocketMessage,
	before MarketServerSubscription,
	after MarketServerSubscription,
) {
	addedAssets := difference(after.AssetsIds, before.AssetsIds)
	removedAssets := difference(before.AssetsIds, after.AssetsIds)

	if len(addedAssets) > 0 {
		send(buildMarketSubscribeUpdate(addedAssets, after.CustomFeatureEnabled))
	}
	if len(addedAssets) == 0 &&
		before.CustomFeatureEnabled != after.CustomFeatureEnabled &&
		len(after.AssetsIds) > 0 {
		// CLOB applies `custom_feature_enabled` before rejecting duplicate assets as
		// "NO NEW ASSETS", so this toggles connection-level custom events in place.
		send(buildMarketSubscribeUpdate([]string{after.AssetsIds[0]}, after.CustomFeatureEnabled))
	}
	if len(removedAssets) > 0 {
		send(buildMarketUnsubscribeUpdate(removedAssets))
	}
}

// SyncUserSubscription emits incremental subscribe/unsubscribe frames for user market filter diffs (protocol.ts:65-93).
func SyncUserSubscription(
	send SendWebSocketMessage,
	before UserServerSubscription,
	after UserServerSubscription,
) {
	if after.IncludeAllMarkets {
		if !before.IncludeAllMarkets && len(before.Markets) > 0 {
			send(buildUserUnsubscribeUpdate(before.Markets))
		}
		return
	}

	if before.IncludeAllMarkets {
		if len(after.Markets) > 0 {
			send(buildUserSubscribeUpdate(after.Markets))
		}
		return
	}

	addedMarkets := difference(after.Markets, before.Markets)
	removedMarkets := difference(before.Markets, after.Markets)

	if len(addedMarkets) > 0 {
		send(buildUserSubscribeUpdate(addedMarkets))
	}
	if len(removedMarkets) > 0 {
		send(buildUserUnsubscribeUpdate(removedMarkets))
	}
}

// DeriveMarketServerSubscription aggregates distinct asset IDs (preserving insertion order)
// and customFeatureEnabled across active market entries (protocol.ts:95-107).
func DeriveMarketServerSubscription(entries []*MarketSubscriptionEntry) MarketServerSubscription {
	seen := make(map[string]struct{})
	assets := make([]string, 0)
	customFeatureEnabled := false
	for _, entry := range entries {
		for _, assetID := range entry.Subscription.EffectiveAssetIDs() {
			if _, ok := seen[assetID]; !ok {
				seen[assetID] = struct{}{}
				assets = append(assets, assetID)
			}
		}
		if entry.Subscription.CustomFeatureEnabled {
			customFeatureEnabled = true
		}
	}
	return MarketServerSubscription{
		AssetsIds:            assets,
		CustomFeatureEnabled: customFeatureEnabled,
	}
}

// DeriveUserServerSubscription aggregates user market subscriptions, entering broad all-markets
// mode whenever any active entry omits or passes empty Markets (protocol.ts:109-125).
func DeriveUserServerSubscription(entries []*UserSubscriptionEntry) UserServerSubscription {
	includeAllMarkets := false
	seen := make(map[string]struct{})
	markets := make([]string, 0)
	for _, entry := range entries {
		if isAllMarketsUserSubscription(entry.Subscription) {
			includeAllMarkets = true
			continue
		}
		for _, market := range entry.Subscription.Markets {
			if _, ok := seen[market]; !ok {
				seen[market] = struct{}{}
				markets = append(markets, market)
			}
		}
	}
	if includeAllMarkets {
		markets = []string{}
	}
	return UserServerSubscription{
		IncludeAllMarkets: includeAllMarkets,
		Markets:           markets,
	}
}

// BuildMarketSubscribeMessage builds the initial CLOB /ws/market subscribe frame (protocol.ts:127-135).
func BuildMarketSubscribeMessage(subscription MarketServerSubscription) any {
	assets := subscription.AssetsIds
	if assets == nil {
		assets = []string{}
	}
	return marketSubscribeMessage{
		AssetsIds:            assets,
		CustomFeatureEnabled: subscription.CustomFeatureEnabled,
		Type:                 "market",
	}
}

func buildMarketSubscribeUpdate(assetsIDs []string, customFeatureEnabled bool) any {
	return marketSubscribeUpdateMessage{
		AssetsIds:            assetsIDs,
		CustomFeatureEnabled: customFeatureEnabled,
		Operation:            "subscribe",
	}
}

func buildMarketUnsubscribeUpdate(assetsIDs []string) any {
	return marketUnsubscribeUpdateMessage{
		AssetsIds: assetsIDs,
		Operation: "unsubscribe",
	}
}

// BuildUserSubscribeMessage builds the initial CLOB /ws/user subscribe frame (protocol.ts:155-175).
// Credentials are passed by value; Markets is omitted when IncludeAllMarkets is true.
func BuildUserSubscribeMessage(
	subscription UserServerSubscription,
	credentials bindingclob.ApiKeyCreds,
) any {
	msg := userSubscribeMessage{
		Auth: userSubscribeAuth{
			ApiKey:     string(credentials.Key),
			Passphrase: credentials.Passphrase,
			Secret:     credentials.Secret,
		},
		Type: "user",
	}
	if !subscription.IncludeAllMarkets {
		markets := subscription.Markets
		if markets == nil {
			markets = []string{}
		}
		msg.Markets = markets
	}
	return msg
}

func buildUserSubscribeUpdate(markets []string) any {
	return userUpdateMessage{
		Markets:   markets,
		Operation: "subscribe",
	}
}

func buildUserUnsubscribeUpdate(markets []string) any {
	return userUpdateMessage{
		Markets:   markets,
		Operation: "unsubscribe",
	}
}

// MarketMatcherFor constructs an event filter predicate for subscription (protocol.ts:191-219).
func MarketMatcherFor(subscription websockets.MarketSubscription) func(subscriptions.MarketEvent) bool {
	assetIDs := append([]string(nil), subscription.EffectiveAssetIDs()...)
	customEnabled := subscription.CustomFeatureEnabled

	return func(event subscriptions.MarketEvent) bool {
		switch ev := event.(type) {
		case subscriptions.MarketPriceChangeEvent:
			for _, change := range ev.Payload.PriceChanges {
				if slices.Contains(assetIDs, string(change.AssetId)) {
					return true
				}
			}
			return false
		case subscriptions.NewMarketEvent:
			return customEnabled
		case subscriptions.MarketResolvedEvent:
			if !customEnabled {
				return false
			}
			for _, id := range ev.Payload.AssetIds {
				if slices.Contains(assetIDs, string(id)) {
					return true
				}
			}
			return false
		case subscriptions.MarketBestBidAskEvent:
			return customEnabled && slices.Contains(assetIDs, string(ev.Payload.AssetId))
		case subscriptions.MarketBookEvent:
			return slices.Contains(assetIDs, string(ev.Payload.AssetId))
		case subscriptions.MarketLastTradePriceEvent:
			return slices.Contains(assetIDs, string(ev.Payload.AssetId))
		case subscriptions.MarketTickSizeChangeEvent:
			return slices.Contains(assetIDs, string(ev.Payload.AssetId))
		default:
			return false
		}
	}
}

// UserMatcherFor constructs a case-insensitive market filter predicate for subscription (protocol.ts:221-232).
func UserMatcherFor(subscription websockets.UserSubscription) func(subscriptions.UserEvent) bool {
	if isAllMarketsUserSubscription(subscription) {
		return func(subscriptions.UserEvent) bool { return true }
	}
	markets := make(map[string]struct{}, len(subscription.Markets))
	for _, m := range subscription.Markets {
		markets[strings.ToLower(m)] = struct{}{}
	}
	return func(event subscriptions.UserEvent) bool {
		_, ok := markets[strings.ToLower(string(event.MarketConditionId()))]
		return ok
	}
}

func isAllMarketsUserSubscription(subscription websockets.UserSubscription) bool {
	return len(subscription.Markets) == 0
}

func difference(left, right []string) []string {
	rightSet := make(map[string]struct{}, len(right))
	for _, v := range right {
		rightSet[v] = struct{}{}
	}
	out := make([]string, 0)
	for _, v := range left {
		if _, ok := rightSet[v]; !ok {
			out = append(out, v)
		}
	}
	return out
}
