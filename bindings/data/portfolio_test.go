package data

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/bindings/gamma"
)

func basePositionMap() map[string]any {
	return map[string]any{
		"proxy_wallet":         "0x" + strings.Repeat("1", 40),
		"token_id":             "123",
		"condition_id":         "0x" + strings.Repeat("2", 64),
		"current_size":         10,
		"avg_price":            0.4,
		"entry_cost_usdc":      4,
		"entry_fees_usdc":      0,
		"total_cost_usdc":      4,
		"current_price":        0.5,
		"current_value":        5,
		"total_size":           10,
		"realized_pnl":         0,
		"unrealized_pnl":       1,
		"total_pnl":            1,
		"percent_pnl":          25,
		"percent_realized_pnl": 0,
		"status":               "OPEN",
		"redeemable":           false,
		"mergeable":            false,
		"negative_risk":        false,
		"archived":             false,
		"verified":             false,
		"last_event_at":        1700000000,
	}
}

func marshalPos(t *testing.T, overrides map[string]any) []byte {
	t.Helper()
	m := basePositionMap()
	maps.Copy(m, overrides)
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return b
}

func TestParsePositionFullMappingAndNormalization(t *testing.T) {
	t.Parallel()

	raw := []byte(`{
		"proxy_wallet": "0xabcdef0123456789abcdef0123456789abcdef01",
		"token_id": "609787495421744004022769909749023025876284945735121575694184863414286811137",
		"condition_id": "0x015920a3494b5b64dc00288ffc598a7fa8000000000000000000000000000000",
		"current_size": 12345678901234567890.123456,
		"avg_price": 0.57,
		"entry_cost_usdc": 18384.9852,
		"entry_fees_usdc": 0.0,
		"total_cost_usdc": 18384.9852,
		"current_price": 0.595,
		"current_value": 19191.3442,
		"total_size": 32254.36,
		"realized_pnl": 0.0,
		"unrealized_pnl": 806.359,
		"total_pnl": 806.359,
		"percent_pnl": 4.3859,
		"percent_realized_pnl": 4.3859,
		"status": "OPEN",
		"redeemable": false,
		"mergeable": true,
		"negative_risk": true,
		"archived": false,
		"title": "Stoke City FC vs. West Bromwich Albion FC: O/U 2.5",
		"slug": "elc-sto-wba-2026-12-12-total-2pt5",
		"icon": "",
		"event_id": "12345",
		"event_slug": "stoke-vs-wba",
		"outcome": "Under",
		"outcome_index": 0,
		"opposite_outcome": "Over",
		"opposite_token_id": "999888777",
		"end_date": "2026-12-12",
		"last_event_at": 1700000000,
		"first_entry_at": 1690000000,
		"name": "",
		"profile_image": "",
		"verified": true
	}`)

	pos, err := ParsePosition(raw)
	if err != nil {
		t.Fatalf("ParsePosition() unexpected error: %v", err)
	}

	if string(pos.Wallet) != "0xabcdef0123456789abcdef0123456789abcdef01" {
		t.Fatalf("Wallet = %q", pos.Wallet)
	}
	if string(pos.AssetId) != "609787495421744004022769909749023025876284945735121575694184863414286811137" ||
		pos.TokenId != pos.AssetId {
		t.Fatalf("AssetId/TokenId mismatch: %q / %q", pos.AssetId, pos.TokenId)
	}
	if string(pos.CurrentSize) != "12345678901234567890.123456" {
		t.Fatalf("CurrentSize lost decimal precision: got %q", pos.CurrentSize)
	}
	if string(pos.EntryFeesUsdc) != "0" || string(pos.AvgPrice) != "0.57" || string(pos.UnrealizedPnl) != "806.359" {
		t.Fatalf("unexpected numeric fields: %+v", pos)
	}
	if pos.Status != PositionStatusOpen || pos.Redeemable || !pos.Mergeable || !pos.NegativeRisk || !pos.Verified {
		t.Fatalf("unexpected flags: %+v", pos)
	}
	if pos.Title == nil || *pos.Title != "Stoke City FC vs. West Bromwich Albion FC: O/U 2.5" {
		t.Fatalf("Title = %v", pos.Title)
	}
	if pos.Icon != nil || pos.Name != nil || pos.ProfileImage != nil {
		t.Fatalf("empty string optional text fields must normalize to nil")
	}
	if pos.OutcomeIndex == nil || *pos.OutcomeIndex != 0 {
		t.Fatalf("OutcomeIndex = %v, want *0", pos.OutcomeIndex)
	}
	if pos.OppositeAssetId == nil || string(*pos.OppositeAssetId) != "999888777" ||
		pos.OppositeTokenId == nil || *pos.OppositeTokenId != *pos.OppositeAssetId {
		t.Fatalf("OppositeAssetId/OppositeTokenId mismatch")
	}
	if pos.EndDate == nil || string(*pos.EndDate) != "2026-12-12" {
		t.Fatalf("EndDate = %v", pos.EndDate)
	}
	if pos.LastEventAt == nil || *pos.LastEventAt != 1700000000000 {
		t.Fatalf("LastEventAt = %v, want 1700000000000", pos.LastEventAt)
	}
	if pos.FirstEntryAt == nil || *pos.FirstEntryAt != 1690000000000 {
		t.Fatalf("FirstEntryAt = %v, want 1690000000000", pos.FirstEntryAt)
	}
}

func TestParsePositionSentinelsAndMetadata(t *testing.T) {
	t.Parallel()

	// Sentinel 999 -> OutcomeIndex nil; first_entry_at 0 -> nil; "" -> nil.
	pos, err := ParsePosition(marshalPos(t, map[string]any{
		"outcome_index":     999,
		"first_entry_at":    0,
		"last_event_at":     0,
		"end_date":          "",
		"opposite_token_id": "",
	}))
	if err != nil {
		t.Fatalf("ParsePosition() error: %v", err)
	}
	if pos.OutcomeIndex != nil {
		t.Fatalf("outcome_index 999 must normalize to nil, got %d", *pos.OutcomeIndex)
	}
	if pos.FirstEntryAt != nil || pos.LastEventAt != nil || pos.EndDate != nil || pos.OppositeAssetId != nil {
		t.Fatalf("sentinels must normalize to nil: %+v", pos)
	}

	// Directional metadata with instrument kinds.
	for _, kind := range []gamma.MarketInstrumentKind{
		gamma.MarketInstrumentBucket,
		gamma.MarketInstrumentVoid,
		gamma.MarketInstrumentThreshold,
	} {
		p, err := ParsePosition(marshalPos(t, map[string]any{
			"metadata": map[string]any{
				"module":    "directional",
				"module_id": 4,
				"instrument": map[string]any{
					"kind":         string(kind),
					"index":        2,
					"bucket_count": 5,
				},
			},
		}))
		if err != nil {
			t.Fatalf("directional %s metadata error: %v", kind, err)
		}
		if p.Metadata == nil || p.Metadata.Module != TokenModuleDirectional || p.Metadata.ModuleId != 4 ||
			p.Metadata.Instrument == nil || p.Metadata.Instrument.Kind != kind ||
			p.Metadata.Instrument.Index != 2 || p.Metadata.Instrument.BucketCount != 5 {
			t.Fatalf("unexpected directional metadata: %+v", p.Metadata)
		}
	}

	// Valid metadata without instrument.
	for _, meta := range []map[string]any{
		{"module": "v1_ctf", "module_id": 0},
		{"module": "directional", "module_id": 4},
	} {
		p, err := ParsePosition(marshalPos(t, map[string]any{"metadata": meta}))
		if err != nil {
			t.Fatalf("metadata %v error: %v", meta, err)
		}
		if p.Metadata == nil || string(p.Metadata.Module) != meta["module"] {
			t.Fatalf("unexpected metadata: %+v", p.Metadata)
		}
	}

	// Reject mismatched module_id and instrument on non-directional modules.
	for _, badMeta := range []map[string]any{
		{"module": "directional", "module_id": 0},
		{
			"module":    "binary",
			"module_id": 1,
			"instrument": map[string]any{
				"kind":         "bucket",
				"index":        2,
				"bucket_count": 5,
			},
		},
	} {
		if _, err := ParsePosition(marshalPos(t, map[string]any{"metadata": badMeta})); err == nil {
			t.Fatalf("expected error for invalid metadata %v", badMeta)
		}
	}
}

func TestParsePositionRejectsInvalidAddressAndValues(t *testing.T) {
	t.Parallel()

	badCases := []struct {
		name      string
		overrides map[string]any
	}{
		{name: "invalid_wallet", overrides: map[string]any{"proxy_wallet": "not-an-address"}},
		{name: "invalid_condition_id", overrides: map[string]any{"condition_id": "0x1234"}},
		{name: "invalid_decimal_string", overrides: map[string]any{"current_size": "abc"}},
		{name: "null_decimal", overrides: map[string]any{"avg_price": nil}},
		{name: "invalid_status_filter_only", overrides: map[string]any{"status": "REDEEMABLE_LOST"}},
		{name: "null_title", overrides: map[string]any{"title": nil}},
		{name: "float_outcome_index", overrides: map[string]any{"outcome_index": 1.5}},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParsePosition(marshalPos(t, tc.overrides)); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
