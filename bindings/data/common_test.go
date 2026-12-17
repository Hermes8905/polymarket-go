package data

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseCanonicalMarketConditionId(t *testing.T) {
	t.Parallel()

	bytes32 := "0x" + strings.Repeat("AB", 32)
	got32, err := ParseCanonicalMarketConditionId(bytes32)
	if err != nil || string(got32) != strings.ToLower(bytes32) {
		t.Fatalf("32-byte conditionId = (%q, %v)", got32, err)
	}

	binary31 := "0x01" + strings.Repeat("CD", 30)
	gotBin, err := ParseCanonicalMarketConditionId(binary31)
	if err != nil || string(gotBin) != strings.ToLower(binary31)+"00" {
		t.Fatalf("31-byte binary conditionId = (%q, %v)", gotBin, err)
	}

	negRisk31 := "0x02" + strings.Repeat("EF", 30)
	gotNR, err := ParseCanonicalMarketConditionId(negRisk31)
	if err != nil || string(gotNR) != strings.ToLower(negRisk31)+"00" {
		t.Fatalf("31-byte negRisk conditionId = (%q, %v)", gotNR, err)
	}

	// Combo 31-byte condition ID must be rejected as a market condition ID.
	combo31 := "0x03" + strings.Repeat("ab", 30)
	if _, err := ParseCanonicalMarketConditionId(combo31); err == nil {
		t.Fatal("expected 31-byte combo condition ID to be rejected")
	}

	// Invalid hex / wrong length must be rejected.
	for _, bad := range []string{"", "0x1234", strings.Repeat("ab", 32)} {
		if _, err := ParseCanonicalMarketConditionId(bad); err == nil {
			t.Fatalf("expected %q to fail", bad)
		}
	}
}

func TestEnumsJSONRoundTrip(t *testing.T) {
	t.Parallel()

	var mod TokenModule
	if err := json.Unmarshal([]byte(`"directional"`), &mod); err != nil || mod != TokenModuleDirectional {
		t.Fatalf("TokenModule unmarshal = (%q, %v)", mod, err)
	}
	if err := json.Unmarshal([]byte(`"unknown_mod"`), &mod); err == nil {
		t.Fatal("expected invalid TokenModule to fail")
	}

	var dir SortDirection
	if err := json.Unmarshal([]byte(`"DESC"`), &dir); err != nil || dir != SortDirectionDesc {
		t.Fatalf("SortDirection unmarshal = (%q, %v)", dir, err)
	}
	if err := json.Unmarshal([]byte(`"SIDEWAYS"`), &dir); err == nil {
		t.Fatal("expected invalid SortDirection to fail")
	}

	var ts TipSide
	if err := json.Unmarshal([]byte(`"IN"`), &ts); err != nil || ts != TipSideIn {
		t.Fatalf("TipSide unmarshal = (%q, %v)", ts, err)
	}
	if err := json.Unmarshal([]byte(`"BUY"`), &ts); err == nil {
		t.Fatal("expected invalid TipSide to fail")
	}
}
