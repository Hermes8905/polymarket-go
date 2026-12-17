package data

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/bindings"
)

func baseActivityMap(overrides map[string]any) map[string]any {
	m := map[string]any{
		"proxy_wallet":            "0x" + strings.Repeat("1", 40),
		"timestamp":               1700000000,
		"condition_id":            "",
		"size":                    0,
		"usdc_size":               0,
		"transaction_hash":        "0x" + strings.Repeat("b", 64),
		"price":                   0,
		"token_id":                "",
		"side":                    "",
		"outcome_index":           999,
		"title":                   "",
		"slug":                    "",
		"icon":                    "",
		"event_slug":              "",
		"outcome":                 "",
		"name":                    "",
		"pseudonym":               "",
		"bio":                     "",
		"profile_image":           "",
		"profile_image_optimized": "",
	}
	maps.Copy(m, overrides)
	return m
}

func marshalAct(t *testing.T, overrides map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(baseActivityMap(overrides))
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return b
}

func TestParseActivityClobTrade(t *testing.T) {
	t.Parallel()

	cid := "0x" + strings.Repeat("a", 64)
	for _, evSlug := range []string{"normalization-event", ""} {
		act, err := ParseActivity(marshalAct(t, map[string]any{
			"type":          "TRADE",
			"side":          "BUY",
			"size":          10,
			"usdc_size":     5,
			"price":         0.5,
			"token_id":      "456",
			"condition_id":  cid,
			"outcome":       "Yes",
			"outcome_index": 0,
			"title":         "Will this normalize?",
			"slug":          "will-this-normalize",
			"event_slug":    evSlug,
			"name":          "ExampleTrader",
		}))
		if err != nil {
			t.Fatalf("ParseActivity(event_slug=%q) error: %v", evSlug, err)
		}
		if !act.IsKnownType() {
			t.Fatal("expected TRADE to be known type")
		}
		trade, ok := act.AsClobTrade()
		if !ok {
			t.Fatalf("expected AsClobTrade to succeed: %+v", act)
		}
		if trade.Side != bindings.OrderSideBuy ||
			string(trade.AssetId) != "456" ||
			trade.TokenId != trade.AssetId ||
			string(trade.ConditionId) != cid ||
			string(trade.Shares) != "10" ||
			string(trade.Amount) != "5" ||
			string(trade.Price) != "0.5" ||
			trade.Timestamp != 1700000000000 ||
			trade.OutcomeIndex == nil || *trade.OutcomeIndex != 0 ||
			trade.Name == nil || *trade.Name != "ExampleTrader" {
			t.Fatalf("unexpected ClobTradeActivity: %+v", trade)
		}
		if evSlug == "" && trade.EventSlug != nil {
			t.Fatalf("empty event_slug must normalize to nil, got %q", *trade.EventSlug)
		}
		if evSlug != "" && (trade.EventSlug == nil || *trade.EventSlug != evSlug) {
			t.Fatalf("EventSlug = %v, want %q", trade.EventSlug, evSlug)
		}
	}

	// Unknown outcome_index 999 normalizes to nil.
	act999, err := ParseActivity(marshalAct(t, map[string]any{
		"type":          "TRADE",
		"side":          "SELL",
		"size":          10,
		"usdc_size":     5,
		"price":         0.5,
		"token_id":      "456",
		"condition_id":  cid,
		"outcome":       "Yes",
		"outcome_index": 999,
		"title":         "T",
		"slug":          "s",
	}))
	if err != nil {
		t.Fatalf("ParseActivity(outcome_index=999) error: %v", err)
	}
	if act999.OutcomeIndex != nil {
		t.Fatalf("outcome_index 999 must normalize to nil, got %d", *act999.OutcomeIndex)
	}
}

func TestParseActivityUnknownTypeKeepsPageParseable(t *testing.T) {
	t.Parallel()

	pageBytes, err := json.Marshal(map[string]any{
		"data": []any{
			baseActivityMap(map[string]any{"type": "DEPOSIT", "usdc_size": 10}),
			baseActivityMap(map[string]any{
				"type":       "NEW_ACTIVITY_TYPE",
				"usdc_size":  25,
				"title":      "Bitcoin price on Friday",
				"slug":       "bitcoin-price-on-friday",
				"event_slug": "bitcoin-price-on-friday",
			}),
		},
		"pagination": map[string]any{
			"limit":       2,
			"offset":      0,
			"has_more":    false,
			"next_cursor": nil,
		},
	})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	page, err := ParseListActivityResponse(pageBytes)
	if err != nil {
		t.Fatalf("ParseListActivityResponse() error: %v", err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(page.Items))
	}

	unknown := page.Items[1]
	if unknown.IsKnownType() {
		t.Fatal("expected NEW_ACTIVITY_TYPE to be unlisted")
	}
	opaque, ok := unknown.AsOpaque()
	if !ok || opaque.Type.String() != "NEW_ACTIVITY_TYPE" {
		t.Fatalf("AsOpaque() = (%+v, %v)", opaque, ok)
	}
	// Only ActivityBase fields survive; variant-specific fields must remain unset.
	if unknown.Amount != nil || unknown.Title != nil || unknown.Slug != nil || unknown.EventSlug != nil || unknown.ConditionId != nil {
		t.Fatalf("unlisted activity type leaked variant fields: %+v", unknown)
	}
	if unknown.Timestamp != 1700000000000 {
		t.Fatalf("Timestamp = %d, want 1700000000000", unknown.Timestamp)
	}
}

func TestParseActivityVariantsTipRangeComboAndErrors(t *testing.T) {
	t.Parallel()

	// TIP with direction and without direction.
	tipIn, err := ParseActivity(marshalAct(t, map[string]any{"type": "TIP", "usdc_size": 2.5, "side": "IN"}))
	if err != nil || tipIn.TipSide == nil || *tipIn.TipSide != TipSideIn || string(*tipIn.Amount) != "2.5" {
		t.Fatalf("tipIn = (%+v, %v)", tipIn, err)
	}
	tipEmpty, err := ParseActivity(marshalAct(t, map[string]any{"type": "TIP", "usdc_size": 1, "side": ""}))
	if err != nil || tipEmpty.TipSide != nil {
		t.Fatalf("tipEmpty = (%+v, %v)", tipEmpty, err)
	}

	// Range-event DIRECTIONAL_SPLIT keyed on 29-byte event ID in condition_id.
	eventID := "0x044f3ac2e5a585735d4292855e9eb6b238000600000000000000000000"
	dirSplit, err := ParseActivity(marshalAct(t, map[string]any{
		"type":         "DIRECTIONAL_SPLIT",
		"condition_id": eventID,
		"usdc_size":    25,
	}))
	if err != nil {
		t.Fatalf("DIRECTIONAL_SPLIT error: %v", err)
	}
	if dirSplit.ConditionId != nil || dirSplit.EventId == nil || string(*dirSplit.EventId) != eventID {
		t.Fatalf("expected eventId %q and nil conditionId, got %+v", eventID, dirSplit)
	}

	// THRESHOLD_COMPOSE requires condition_id and reports shares (not amount).
	cid := "0x" + strings.Repeat("d", 64)
	thresh, err := ParseActivity(marshalAct(t, map[string]any{
		"type":         "THRESHOLD_COMPOSE",
		"size":         100,
		"condition_id": cid,
	}))
	if err != nil || thresh.Amount != nil || thresh.Shares == nil || string(*thresh.Shares) != "100" {
		t.Fatalf("THRESHOLD_COMPOSE = (%+v, %v)", thresh, err)
	}
	if _, err := ParseActivity(marshalAct(t, map[string]any{"type": "THRESHOLD_COMPOSE"})); err == nil {
		t.Fatal("expected THRESHOLD_COMPOSE without condition_id to fail")
	}

	// Combo TRADE inside /v2/activity mixed page parses cleanly and narrows via AsComboTrade.
	comboCID := "0x03" + strings.Repeat("ab", 30)
	comboAct, err := ParseActivity(marshalAct(t, map[string]any{
		"type":          "TRADE",
		"is_combo":      true,
		"condition_id":  comboCID,
		"token_id":      "1373525411643998707269718504228978186297414887389368269897738957660941713408",
		"size":          17.105871,
		"usdc_size":     0.5,
		"price":         0.03,
		"side":          "BUY",
		"title":         "Georgia vs. Arkansas",
		"outcome":       "Yes",
		"outcome_index": 0,
	}))
	if err != nil {
		t.Fatalf("combo TRADE error: %v", err)
	}
	if _, isClob := comboAct.AsClobTrade(); isClob {
		t.Fatal("combo trade must not match AsClobTrade")
	}
	comboTrade, ok := comboAct.AsComboTrade()
	if !ok || string(comboTrade.ConditionId) != comboCID || !comboTrade.IsCombo {
		t.Fatalf("AsComboTrade = (%+v, %v)", comboTrade, ok)
	}

	// Malformed combo condition_id rejected before normalization.
	if _, err := ParseActivity(marshalAct(t, map[string]any{
		"type":         "REDEEM",
		"is_combo":     true,
		"condition_id": "0x01" + strings.Repeat("ab", 30),
	})); err == nil {
		t.Fatal("expected malformed combo condition_id to fail")
	}

	// Invalid address, tx hash, and decimal values rejected.
	for _, bad := range []map[string]any{
		{"type": "DEPOSIT", "proxy_wallet": "bad-wallet"},
		{"type": "DEPOSIT", "transaction_hash": "0xabc"},
		{"type": "DEPOSIT", "usdc_size": "not-a-number"},
		{"type": "TRADE", "side": "IN", "condition_id": cid, "token_id": "1", "outcome": "Yes", "title": "T", "slug": "s"},
	} {
		if _, err := ParseActivity(marshalAct(t, bad)); err == nil {
			t.Fatalf("expected error for invalid activity %v", bad)
		}
	}
}
