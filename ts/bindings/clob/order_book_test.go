package clob

import (
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

func baseOrderBookMap() map[string]any {
	return map[string]any{
		"market":         "0x" + strings.Repeat("ab", 32),
		"asset_id":       "111",
		"bids":           []any{},
		"asks":           []any{},
		"min_order_size": "5",
		"tick_size":      "0.01",
		"neg_risk":       false,
		"hash":           strings.Repeat("a", 40),
	}
}

func TestOrderBook(t *testing.T) {
	t.Run("normalizes_tick_size_and_keeps_valid_hash", func(t *testing.T) {
		book, err := ParseOrderBook(mustMarshal(t, baseOrderBookMap()))
		if err != nil {
			t.Fatalf("ParseOrderBook error: %v", err)
		}
		if book.AssetId != "111" || book.TokenId != book.AssetId {
			t.Fatalf("AssetId/TokenId mismatch: %q / %q", book.AssetId, book.TokenId)
		}
		if book.TickSize != bindings.TickSize0_01 {
			t.Fatalf("TickSize = %v, want 0.01", book.TickSize)
		}
		wantHash := strings.Repeat("a", 40)
		if book.Hash == nil || string(*book.Hash) != wantHash {
			t.Fatalf("Hash = %v, want %q", book.Hash, wantHash)
		}
	})

	hashCases := []struct {
		name string
		set  bool
		val  any
	}{
		{name: "omitted", set: false},
		{name: "empty", set: true, val: ""},
		{name: "null", set: true, val: nil},
		{name: "unrecognized", set: true, val: "hash-1"},
		{name: "uppercase_rejected_tolerantly", set: true, val: strings.Repeat("A", 40)},
	}
	for _, tc := range hashCases {
		t.Run("hash_"+tc.name, func(t *testing.T) {
			m := baseOrderBookMap()
			if !tc.set {
				delete(m, "hash")
			} else {
				m["hash"] = tc.val
			}
			book, err := ParseOrderBook(mustMarshal(t, m))
			if err != nil {
				t.Fatalf("ParseOrderBook(%s) unexpected error: %v", tc.name, err)
			}
			if book.Hash != nil {
				t.Fatalf("Hash = %v, want nil", *book.Hash)
			}
		})
	}

	t.Run("rejects_unsupported_tick_size", func(t *testing.T) {
		m := baseOrderBookMap()
		m["tick_size"] = "0.02"
		if _, err := ParseOrderBook(mustMarshal(t, m)); err == nil {
			t.Fatal("expected unsupported tick_size 0.02 to fail")
		}
	})
}
