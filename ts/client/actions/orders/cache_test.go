package orders

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

func TestOrderMetadataCache(t *testing.T) {
	// Source: packages/client/src/actions/orders/cache.test.ts:11-152.
	const (
		tokenYes   = bindings.ClobAssetId("111")
		tokenNo    = bindings.ClobAssetId("222")
		strayToken = bindings.ClobAssetId("999")
	)
	condID := bindings.ConditionId("0x" + strings.Repeat("ab", 32))
	builderCode := bindings.BuilderCode("0x" + strings.Repeat("cd", 32))

	baseMarket := clob.MarketInfo{
		FeeInfo:  clob.MarketFeeInfo{Exponent: 1, Rate: 0.02},
		NegRisk:  false,
		TickSize: bindings.TickSize0_01,
		Tokens: []clob.MarketToken{
			{AssetId: tokenYes, TokenId: tokenYes, Outcome: "Yes"},
			{AssetId: tokenNo, TokenId: tokenNo, Outcome: "No"},
		},
	}

	t.Run("caches market metadata and warms sibling token mappings", func(t *testing.T) {
		var resolveCount, fetchCount atomic.Int32
		cache := NewOrderMetadataCache(OrderMetadataCacheDeps{
			ResolveCondition: func(context.Context, bindings.ClobAssetId) (bindings.ConditionId, error) {
				resolveCount.Add(1)
				return condID, nil
			},
			FetchMarket: func(context.Context, bindings.ConditionId) (clob.MarketInfo, error) {
				fetchCount.Add(1)
				return baseMarket, nil
			},
			FetchBuilderTakerFeeRate: func(context.Context, bindings.BuilderCode) (float64, error) {
				return 0.01, nil
			},
		})

		got, err := cache.ResolveMarket(context.Background(), tokenYes)
		if err != nil || got.TickSize != bindings.TickSize0_01 || got.NegRisk || got.FeeInfo != baseMarket.FeeInfo {
			t.Fatalf("ResolveMarket(YES) = (%+v, %v)", got, err)
		}
		if _, err := cache.ResolveMarket(context.Background(), tokenYes); err != nil {
			t.Fatalf("second YES failed: %v", err)
		}
		if _, err := cache.ResolveMarket(context.Background(), tokenNo); err != nil {
			t.Fatalf("sibling NO failed: %v", err)
		}
		if resolveCount.Load() != 1 || fetchCount.Load() != 1 {
			t.Fatalf("resolveCount=%d fetchCount=%d, want 1 and 1", resolveCount.Load(), fetchCount.Load())
		}
	})

	t.Run("coalesces concurrent cold reads", func(t *testing.T) {
		var resolveCount, fetchCount atomic.Int32
		gate := make(chan struct{})
		cache := NewOrderMetadataCache(OrderMetadataCacheDeps{
			ResolveCondition: func(context.Context, bindings.ClobAssetId) (bindings.ConditionId, error) {
				resolveCount.Add(1)
				<-gate
				return condID, nil
			},
			FetchMarket: func(context.Context, bindings.ConditionId) (clob.MarketInfo, error) {
				fetchCount.Add(1)
				return baseMarket, nil
			},
		})

		var wg sync.WaitGroup
		errs := make([]error, 4)
		for i := range errs {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				_, errs[idx] = cache.ResolveMarket(context.Background(), tokenYes)
			}(i)
		}
		time.Sleep(10 * time.Millisecond)
		close(gate)
		wg.Wait()

		for i, err := range errs {
			if err != nil {
				t.Fatalf("goroutine %d err: %v", i, err)
			}
		}
		if resolveCount.Load() != 1 || fetchCount.Load() != 1 {
			t.Fatalf("resolveCount=%d fetchCount=%d, want 1 and 1", resolveCount.Load(), fetchCount.Load())
		}
	})

	t.Run("evicts rejected reads so next call retries", func(t *testing.T) {
		var resolveCount, fetchCount atomic.Int32
		cache := NewOrderMetadataCache(OrderMetadataCacheDeps{
			ResolveCondition: func(context.Context, bindings.ClobAssetId) (bindings.ConditionId, error) {
				resolveCount.Add(1)
				return condID, nil
			},
			FetchMarket: func(context.Context, bindings.ConditionId) (clob.MarketInfo, error) {
				if fetchCount.Add(1) == 1 {
					return clob.MarketInfo{}, errors.New("boom")
				}
				return baseMarket, nil
			},
		})

		if _, err := cache.ResolveMarket(context.Background(), tokenYes); err == nil || !strings.Contains(err.Error(), "boom") {
			t.Fatalf("expected boom error, got %v", err)
		}
		got, err := cache.ResolveMarket(context.Background(), tokenYes)
		if err != nil || got.TickSize != bindings.TickSize0_01 {
			t.Fatalf("retry ResolveMarket = (%+v, %v)", got, err)
		}
		if resolveCount.Load() != 1 || fetchCount.Load() != 2 {
			t.Fatalf("resolveCount=%d fetchCount=%d, want 1 and 2", resolveCount.Load(), fetchCount.Load())
		}
	})

	t.Run("refreshes expired market metadata without re-resolving condition", func(t *testing.T) {
		now := time.Unix(1700000000, 0)
		var resolveCount, fetchCount atomic.Int32
		cache := NewOrderMetadataCache(OrderMetadataCacheDeps{
			Now: func() time.Time { return now },
			ResolveCondition: func(context.Context, bindings.ClobAssetId) (bindings.ConditionId, error) {
				resolveCount.Add(1)
				return condID, nil
			},
			FetchMarket: func(context.Context, bindings.ConditionId) (clob.MarketInfo, error) {
				if fetchCount.Add(1) == 1 {
					return baseMarket, nil
				}
				m := baseMarket
				m.TickSize = bindings.TickSize0_001
				return m, nil
			},
		})

		if _, err := cache.ResolveMarket(context.Background(), tokenYes); err != nil {
			t.Fatalf("initial ResolveMarket: %v", err)
		}
		now = now.Add(MetadataTTL + time.Millisecond)
		got, err := cache.ResolveMarket(context.Background(), tokenYes)
		if err != nil || got.TickSize != bindings.TickSize0_001 {
			t.Fatalf("expired refresh = (%+v, %v), want tickSize 0.001", got, err)
		}
		if resolveCount.Load() != 1 || fetchCount.Load() != 2 {
			t.Fatalf("resolveCount=%d fetchCount=%d, want 1 and 2", resolveCount.Load(), fetchCount.Load())
		}
	})

	t.Run("rejects inconsistent token-to-market responses without caching token mapping", func(t *testing.T) {
		var resolveCount, fetchCount atomic.Int32
		cache := NewOrderMetadataCache(OrderMetadataCacheDeps{
			ResolveCondition: func(context.Context, bindings.ClobAssetId) (bindings.ConditionId, error) {
				resolveCount.Add(1)
				return condID, nil
			},
			FetchMarket: func(context.Context, bindings.ConditionId) (clob.MarketInfo, error) {
				fetchCount.Add(1)
				return baseMarket, nil
			},
		})

		var unexpected *client.UnexpectedResponseError
		if _, err := cache.ResolveMarket(context.Background(), strayToken); !errors.As(err, &unexpected) {
			t.Fatalf("first stray call expected UnexpectedResponseError, got %v", err)
		}
		if _, err := cache.ResolveMarket(context.Background(), strayToken); !errors.As(err, &unexpected) {
			t.Fatalf("second stray call expected UnexpectedResponseError, got %v", err)
		}
		if resolveCount.Load() != 2 || fetchCount.Load() != 2 {
			t.Fatalf("resolveCount=%d fetchCount=%d, want 2 and 2", resolveCount.Load(), fetchCount.Load())
		}
	})

	t.Run("FetchCurrentMarket fetches fresh metadata sequentially and updates cache", func(t *testing.T) {
		var resolveCount, fetchCount atomic.Int32
		cache := NewOrderMetadataCache(OrderMetadataCacheDeps{
			ResolveCondition: func(context.Context, bindings.ClobAssetId) (bindings.ConditionId, error) {
				resolveCount.Add(1)
				return condID, nil
			},
			FetchMarket: func(context.Context, bindings.ConditionId) (clob.MarketInfo, error) {
				n := fetchCount.Add(1)
				m := baseMarket
				if n == 2 {
					m.TickSize = bindings.TickSize0_001
				}
				return m, nil
			},
		})

		if _, err := cache.ResolveMarket(context.Background(), tokenYes); err != nil {
			t.Fatalf("initial ResolveMarket: %v", err)
		}
		got2, err := cache.FetchCurrentMarket(context.Background(), tokenYes)
		if err != nil || got2.TickSize != bindings.TickSize0_001 {
			t.Fatalf("FetchCurrentMarket #1 = (%+v, %v), want 0.001", got2, err)
		}
		if _, err := cache.FetchCurrentMarket(context.Background(), tokenYes); err != nil {
			t.Fatalf("FetchCurrentMarket #2: %v", err)
		}
		gotCached, err := cache.ResolveMarket(context.Background(), tokenYes)
		if err != nil || gotCached.TickSize != bindings.TickSize0_01 {
			t.Fatalf("cached ResolveMarket = (%+v, %v), want 0.01", gotCached, err)
		}
		if resolveCount.Load() != 1 || fetchCount.Load() != 3 {
			t.Fatalf("resolveCount=%d fetchCount=%d, want 1 and 3", resolveCount.Load(), fetchCount.Load())
		}
	})

	t.Run("caches builder taker fees until MetadataTTL expires", func(t *testing.T) {
		now := time.Unix(1700000000, 0)
		var feeCalls atomic.Int32
		cache := NewOrderMetadataCache(OrderMetadataCacheDeps{
			Now: func() time.Time { return now },
			FetchBuilderTakerFeeRate: func(context.Context, bindings.BuilderCode) (float64, error) {
				if feeCalls.Add(1) == 1 {
					return 0.01, nil
				}
				return 0.02, nil
			},
		})

		rate, err := cache.ResolveBuilderTakerFeeRate(context.Background(), nil)
		if err != nil || rate != 0 {
			t.Fatalf("nil builderCode = (%v, %v), want 0", rate, err)
		}
		rate, err = cache.ResolveBuilderTakerFeeRate(context.Background(), &builderCode)
		if err != nil || rate != 0.01 {
			t.Fatalf("first builder fee = (%v, %v), want 0.01", rate, err)
		}
		rate, err = cache.ResolveBuilderTakerFeeRate(context.Background(), &builderCode)
		if err != nil || rate != 0.01 || feeCalls.Load() != 1 {
			t.Fatalf("cached builder fee = (%v, %v, calls=%d)", rate, err, feeCalls.Load())
		}

		now = now.Add(MetadataTTL + time.Millisecond)
		rate, err = cache.ResolveBuilderTakerFeeRate(context.Background(), &builderCode)
		if err != nil || rate != 0.02 || feeCalls.Load() != 2 {
			t.Fatalf("refreshed builder fee = (%v, %v, calls=%d)", rate, err, feeCalls.Load())
		}
	})
}
