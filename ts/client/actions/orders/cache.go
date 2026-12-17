// 翻译自 packages/client/src/actions/orders/cache.ts
package orders

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/client/actions"
)

// MetadataTTL is the 10-minute cache TTL for /clob-markets and builder taker fee rates (cache.ts:16).
const MetadataTTL = 10 * time.Minute

// OrderMarketMetadata holds the cached market attributes needed to prepare orders.
type OrderMarketMetadata struct {
	FeeInfo  clob.MarketFeeInfo
	NegRisk  bool
	TickSize bindings.TickSizeValue
}

// OrderMetadataCacheDeps injects upstream fetchers and an optional clock for OrderMetadataCache.
type OrderMetadataCacheDeps struct {
	FetchBuilderTakerFeeRate func(ctx context.Context, builderCode bindings.BuilderCode) (float64, error)
	FetchMarket              func(ctx context.Context, conditionID bindings.ConditionId) (clob.MarketInfo, error)
	ResolveCondition         func(ctx context.Context, assetID bindings.ClobAssetId) (bindings.ConditionId, error)
	// Now optionally overrides time.Now for deterministic TTL tests.
	Now func() time.Time
}

type marketRecord struct {
	OrderMarketMetadata
	assetIDs map[bindings.ClobAssetId]struct{}
}

type cacheEntry[T any] struct {
	done      chan struct{}
	val       T
	err       error
	hasExpiry bool
	expiresAt time.Time
}

// OrderMetadataCache caches:
//   - /markets-by-token asset -> condition mappings permanently (immutable TTL)
//   - /clob-markets condition -> market metadata for MetadataTTL (10 minutes)
//   - /fees/builder-fees taker fee rates for MetadataTTL (10 minutes)
//
// Concurrent cold reads for the same key coalesce onto a single in-flight fetch (singleflight).
type OrderMetadataCache struct {
	deps OrderMetadataCacheDeps
	now  func() time.Time

	mu                   sync.Mutex
	builderTakerFeeRates map[bindings.BuilderCode]*cacheEntry[float64]
	conditions           map[bindings.ClobAssetId]*cacheEntry[bindings.ConditionId]
	markets              map[bindings.ConditionId]*cacheEntry[marketRecord]
}

// NewOrderMetadataCache constructs a new OrderMetadataCache with deps.
func NewOrderMetadataCache(deps OrderMetadataCacheDeps) *OrderMetadataCache {
	nowFn := deps.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &OrderMetadataCache{
		deps:                 deps,
		now:                  nowFn,
		builderTakerFeeRates: make(map[bindings.BuilderCode]*cacheEntry[float64]),
		conditions:           make(map[bindings.ClobAssetId]*cacheEntry[bindings.ConditionId]),
		markets:              make(map[bindings.ConditionId]*cacheEntry[marketRecord]),
	}
}

// ResolveMarket resolves market metadata for assetID using the permanent condition cache and
// 10-minute market metadata cache (cache.ts:53-61).
func (c *OrderMetadataCache) ResolveMarket(ctx context.Context, assetID bindings.ClobAssetId) (OrderMarketMetadata, error) {
	record, err := c.resolveMarketRecord(ctx, assetID)
	if err != nil {
		return OrderMarketMetadata{}, err
	}
	return record.OrderMarketMetadata, nil
}

// ResolveBuilderTakerFeeRate returns 0 when builderCode is nil/empty, otherwise reads through
// the 10-minute builder fee cache (cache.ts:63-76).
func (c *OrderMetadataCache) ResolveBuilderTakerFeeRate(
	ctx context.Context,
	builderCode *bindings.BuilderCode,
) (float64, error) {
	if builderCode == nil || *builderCode == "" {
		return 0, nil
	}
	code := *builderCode
	return readThrough(
		&c.mu,
		c.builderTakerFeeRates,
		code,
		MetadataTTL,
		false,
		c.now,
		func() (float64, error) {
			return c.deps.FetchBuilderTakerFeeRate(ctx, code)
		},
	)
}

// FetchCurrentMarket bypasses the cached market entry, fetches fresh /clob-markets metadata,
// validates asset membership, and refreshes the cache entry with MetadataTTL (cache.ts:78-95).
func (c *OrderMetadataCache) FetchCurrentMarket(
	ctx context.Context,
	assetID bindings.ClobAssetId,
) (OrderMarketMetadata, error) {
	conditionID, err := readThrough(
		&c.mu,
		c.conditions,
		assetID,
		0,
		true,
		c.now,
		func() (bindings.ConditionId, error) {
			return c.deps.ResolveCondition(ctx, assetID)
		},
	)
	if err != nil {
		return OrderMarketMetadata{}, err
	}

	market, err := c.fetchMarket(ctx, conditionID)
	if err != nil {
		return OrderMarketMetadata{}, err
	}
	if err := c.assertMarketContainsAsset(assetID, conditionID, market); err != nil {
		return OrderMarketMetadata{}, err
	}

	c.mu.Lock()
	c.markets[conditionID] = resolvedEntry(market, MetadataTTL, false, c.now)
	c.mu.Unlock()

	return market.OrderMarketMetadata, nil
}

func (c *OrderMetadataCache) resolveMarketRecord(
	ctx context.Context,
	assetID bindings.ClobAssetId,
) (marketRecord, error) {
	conditionID, err := readThrough(
		&c.mu,
		c.conditions,
		assetID,
		0,
		true,
		c.now,
		func() (bindings.ConditionId, error) {
			return c.deps.ResolveCondition(ctx, assetID)
		},
	)
	if err != nil {
		return marketRecord{}, err
	}

	market, err := readThrough(
		&c.mu,
		c.markets,
		conditionID,
		MetadataTTL,
		false,
		c.now,
		func() (marketRecord, error) {
			return c.fetchMarket(ctx, conditionID)
		},
	)
	if err != nil {
		return marketRecord{}, err
	}

	if err := c.assertMarketContainsAsset(assetID, conditionID, market); err != nil {
		return marketRecord{}, err
	}
	return market, nil
}

func (c *OrderMetadataCache) assertMarketContainsAsset(
	assetID bindings.ClobAssetId,
	conditionID bindings.ConditionId,
	market marketRecord,
) error {
	if _, ok := market.assetIDs[assetID]; ok {
		return nil
	}
	c.mu.Lock()
	delete(c.conditions, assetID)
	delete(c.markets, conditionID)
	c.mu.Unlock()
	return client.NewUnexpectedResponseError(
		fmt.Sprintf("Market %s does not include asset %s.", conditionID, assetID),
	)
}

func (c *OrderMetadataCache) fetchMarket(
	ctx context.Context,
	conditionID bindings.ConditionId,
) (marketRecord, error) {
	info, err := c.deps.FetchMarket(ctx, conditionID)
	if err != nil {
		return marketRecord{}, err
	}

	assetIDs := make(map[bindings.ClobAssetId]struct{}, len(info.Tokens))
	for _, tok := range info.Tokens {
		assetIDs[tok.AssetId] = struct{}{}
	}

	c.mu.Lock()
	for id := range assetIDs {
		c.conditions[id] = resolvedEntry(conditionID, 0, true, c.now)
	}
	c.mu.Unlock()

	return marketRecord{
		OrderMarketMetadata: OrderMarketMetadata{
			FeeInfo:  info.FeeInfo,
			NegRisk:  info.NegRisk,
			TickSize: info.TickSize,
		},
		assetIDs: assetIDs,
	}, nil
}

func readThrough[K comparable, V any](
	mu *sync.Mutex,
	entries map[K]*cacheEntry[V],
	key K,
	ttl time.Duration,
	immutable bool,
	now func() time.Time,
	load func() (V, error),
) (V, error) {
	mu.Lock()
	if cached, ok := entries[key]; ok {
		if !cached.hasExpiry || cached.expiresAt.After(now()) {
			mu.Unlock()
			<-cached.done
			return cached.val, cached.err
		}
	}

	entry := &cacheEntry[V]{done: make(chan struct{})}
	entries[key] = entry
	mu.Unlock()

	val, err := load()

	mu.Lock()
	entry.val = val
	entry.err = err
	if err != nil {
		if entries[key] == entry {
			delete(entries, key)
		}
	} else if !immutable {
		entry.hasExpiry = true
		entry.expiresAt = now().Add(ttl)
	}
	close(entry.done)
	mu.Unlock()

	return val, err
}

func resolvedEntry[V any](value V, ttl time.Duration, immutable bool, now func() time.Time) *cacheEntry[V] {
	done := make(chan struct{})
	close(done)
	entry := &cacheEntry[V]{
		done: done,
		val:  value,
	}
	if !immutable {
		entry.hasExpiry = true
		entry.expiresAt = now().Add(ttl)
	}
	return entry
}

var (
	clientCachesMu sync.RWMutex
	clientCaches   = make(map[client.Client]*OrderMetadataCache)
)

// ResolveOrderMarketMetadata resolves cached order market metadata for assetID on c (cache.ts:193-198).
func ResolveOrderMarketMetadata(
	ctx context.Context,
	c client.Client,
	assetID bindings.ClobAssetId,
) (OrderMarketMetadata, error) {
	return resolveCache(c).ResolveMarket(ctx, assetID)
}

// FetchCurrentOrderMarketMetadata fetches fresh order market metadata for assetID on c (cache.ts:201-206).
func FetchCurrentOrderMarketMetadata(
	ctx context.Context,
	c client.Client,
	assetID bindings.ClobAssetId,
) (OrderMarketMetadata, error) {
	return resolveCache(c).FetchCurrentMarket(ctx, assetID)
}

// ResolveBuilderTakerFeeRate resolves cached builder taker fee rate on c (cache.ts:209-214).
func ResolveBuilderTakerFeeRate(
	ctx context.Context,
	c client.Client,
	builderCode *bindings.BuilderCode,
) (float64, error) {
	return resolveCache(c).ResolveBuilderTakerFeeRate(ctx, builderCode)
}

func resolveCache(c client.Client) *OrderMetadataCache {
	clientCachesMu.RLock()
	existing, ok := clientCaches[c]
	clientCachesMu.RUnlock()
	if ok {
		return existing
	}

	clientCachesMu.Lock()
	defer clientCachesMu.Unlock()
	if existing, ok := clientCaches[c]; ok {
		return existing
	}

	created := NewOrderMetadataCache(OrderMetadataCacheDeps{
		FetchBuilderTakerFeeRate: func(ctx context.Context, builderCode bindings.BuilderCode) (float64, error) {
			rates, err := actions.FetchBuilderFeeRates(ctx, c, actions.FetchBuilderFeeRatesRequest{
				BuilderCode: builderCode,
			})
			if err != nil {
				return 0, err
			}
			return rates.Taker, nil
		},
		FetchMarket: func(ctx context.Context, conditionID bindings.ConditionId) (clob.MarketInfo, error) {
			return actions.FetchMarketInfo(ctx, c, actions.FetchMarketInfoRequest{
				ConditionId: conditionID,
			})
		},
		ResolveCondition: func(ctx context.Context, assetID bindings.ClobAssetId) (bindings.ConditionId, error) {
			return actions.ResolveConditionByToken(ctx, c, actions.ResolveConditionByTokenRequest{
				AssetId: string(assetID),
			})
		},
	})
	clientCaches[c] = created
	return created
}
