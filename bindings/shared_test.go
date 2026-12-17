package bindings

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

const canonicalComboConditionID = "0x032def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000"

var comboConditionIDPattern = regexp.MustCompile(`^0x03[0-9a-f]{60}$`)

func TestConditionIDParsers(t *testing.T) {
	binaryConditionID := "0x012def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000"
	paddedBinaryConditionID := binaryConditionID + "00"
	negativeRiskConditionID := "0x022def24bfb0c5c57fb236fac08b94236a0004000000000000000000000003"
	ctfConditionID := "0x" + strings.Repeat("ab", 32)

	for _, id := range []string{
		binaryConditionID,
		paddedBinaryConditionID,
		negativeRiskConditionID,
		ctfConditionID,
	} {
		got, err := ParseConditionId(id)
		if err != nil {
			t.Fatalf("ParseConditionId(%q) unexpected error: %v", id, err)
		}
		if string(got) != id {
			t.Fatalf("ParseConditionId(%q) = %q", id, got)
		}
	}

	if _, err := ParseConditionId("0x1"); err == nil {
		t.Fatal("expected ParseConditionId(0x1) to fail")
	}

	// Verify CtfConditionId is an exact type alias of ConditionId.
	var c ConditionId = ConditionId(ctfConditionID)
	var ctf CtfConditionId = c
	if ctf != c {
		t.Fatal("CtfConditionId alias mismatch")
	}
}

func TestToComboConditionIdAndParse(t *testing.T) {
	for _, value := range []string{
		canonicalComboConditionID,
		canonicalComboConditionID + "00",
		canonicalComboConditionID + "01",
		strings.ToUpper(canonicalComboConditionID[:2]) + strings.ToUpper(canonicalComboConditionID[2:]),
	} {
		// Fix 0x prefix lowercase for uppercase hex test.
		v := "0x" + value[2:]
		got, err := ToComboConditionId(v)
		if err != nil {
			t.Fatalf("ToComboConditionId(%q) unexpected error: %v", v, err)
		}
		if string(got) != canonicalComboConditionID || len(got) != 64 || !comboConditionIDPattern.MatchString(string(got)) {
			t.Fatalf("ToComboConditionId(%q) = %q, want %q", v, got, canonicalComboConditionID)
		}

		parsed, err := ParseComboConditionId(v)
		if err != nil || parsed != got {
			t.Fatalf("ParseComboConditionId(%q) = (%q, %v), want %q", v, parsed, err, got)
		}
	}

	for _, bad := range []string{
		"0x022def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000",
		canonicalComboConditionID + "02",
	} {
		if _, err := ToComboConditionId(bad); err == nil || !strings.Contains(err.Error(), "combo condition ID") {
			t.Fatalf("ToComboConditionId(%q) err = %v, want combo condition ID error", bad, err)
		}
		if _, err := ParseComboConditionId(bad); err == nil {
			t.Fatalf("ParseComboConditionId(%q) expected error", bad)
		}
	}
}

func TestBrandedHexValidators(t *testing.T) {
	if _, err := ParseEvmAddress("0x1"); err == nil {
		t.Fatal("expected ParseEvmAddress(0x1) to fail")
	}
	if _, err := ParseQuestionId("0x1"); err == nil {
		t.Fatal("expected ParseQuestionId(0x1) to fail")
	}
	if _, err := ParseTxHash("0x1"); err == nil {
		t.Fatal("expected ParseTxHash(0x1) to fail")
	}
	if _, err := ToBuilderCode("0x1"); err == nil {
		t.Fatal("expected ToBuilderCode(0x1) to fail")
	}
	if _, err := ToBuilderCode("0x" + strings.Repeat("aa", 32)); err != nil {
		t.Fatalf("valid ToBuilderCode failed: %v", err)
	}
}

func TestDateLikeToIsoDateTimeString(t *testing.T) {
	normalizeCases := []struct {
		input string
		want  IsoDateTimeString
	}{
		{"2026-10-17 23:30:00+00", "2026-10-17T23:30:00.000Z"},
		{"2026-10-17T23:30:00+00", "2026-10-17T23:30:00.000Z"},
		{"2026-10-17 23:30:00.123456-05", "2026-10-18T04:30:00.123Z"},
		{"2026-10-17 23:30:00+05:30", "2026-10-17T18:00:00.000Z"},
		{"2026-10-17", "2026-10-17T00:00:00.000Z"},
	}

	for _, tc := range normalizeCases {
		raw, _ := json.Marshal(tc.input)
		got, err := ParseDateLikeToIsoDateTimeStringJSON(raw)
		if err != nil {
			t.Fatalf("ParseDateLikeToIsoDateTimeStringJSON(%q) error: %v", tc.input, err)
		}
		if got != tc.want {
			t.Fatalf("input %q -> got %q, want %q", tc.input, got, tc.want)
		}
	}

	unchangedCases := []string{
		"2026-10-17T23:30:00Z",
		"2026-10-17T23:30:00+00:00",
		"2026-10-17T23:30:00.123-05:00",
	}
	for _, input := range unchangedCases {
		raw, _ := json.Marshal(input)
		got, err := ParseDateLikeToIsoDateTimeStringJSON(raw)
		if err != nil {
			t.Fatalf("unchanged input %q error: %v", input, err)
		}
		if string(got) != input {
			t.Fatalf("unchanged input %q -> got %q", input, got)
		}
	}

	impossibleCases := []string{
		"2026-13-17 23:30:00+00",
		"2026-10-17 25:30:00+00",
		"2026-02-30 23:30:00+00",
	}
	for _, input := range impossibleCases {
		raw, _ := json.Marshal(input)
		if _, err := ParseDateLikeToIsoDateTimeStringJSON(raw); err == nil {
			t.Fatalf("expected impossible datetime %q to fail", input)
		}
	}
}

func TestEnumsAndTickSize(t *testing.T) {
	// OrderSide
	for _, s := range []OrderSide{OrderSideBuy, OrderSideSell} {
		if err := s.Validate(); err != nil {
			t.Fatalf("valid side %q failed: %v", s, err)
		}
	}
	if _, err := ParseOrderSide("HOLD"); err == nil {
		t.Fatal("expected invalid OrderSide HOLD to fail")
	}

	// OrderType
	for _, ot := range []OrderType{OrderTypeGTC, OrderTypeFOK, OrderTypeGTD, OrderTypeFAK} {
		if err := ot.Validate(); err != nil {
			t.Fatalf("valid order type %q failed: %v", ot, err)
		}
	}
	if _, err := ParseOrderType("IOC"); err == nil {
		t.Fatal("expected invalid OrderType IOC to fail")
	}

	// TradeStatus normalization (both REST prefixed and WS plain)
	statusCases := []struct {
		input string
		want  TradeStatus
	}{
		{"TRADE_STATUS_CONFIRMED", TradeStatusConfirmed},
		{"CONFIRMED", TradeStatusConfirmed},
		{"MATCHED", TradeStatusMatched},
		{"MATCHED_NOT_BROADCASTED", TradeStatusMatchedNotBroadcasted},
		{"TRADE_STATUS_FAILED", TradeStatusFailed},
		{"FAILED", TradeStatusFailed},
		{"MINED", TradeStatusMined},
		{"RETRYING", TradeStatusRetrying},
	}
	for _, tc := range statusCases {
		got, err := ParseTradeStatus(tc.input)
		if err != nil || got != tc.want {
			t.Fatalf("ParseTradeStatus(%q) = (%q, %v), want %q", tc.input, got, err, tc.want)
		}
	}
	if _, err := ParseTradeStatus("UNKNOWN"); err == nil {
		t.Fatal("expected invalid TradeStatus to fail")
	}

	// 6 TickSizeValue levels
	validTicks := []TickSizeValue{
		TickSize0_1, TickSize0_01, TickSize0_005, TickSize0_0025, TickSize0_001, TickSize0_0001,
	}
	for _, ts := range validTicks {
		if !ts.IsValid() || ts.Validate() != nil {
			t.Fatalf("expected %v to be valid tick size", ts)
		}
		if _, err := ParseTickSizeValueFromString(ts.String()); err != nil {
			t.Fatalf("ParseTickSizeValueFromString(%q) failed: %v", ts.String(), err)
		}
	}
	if MinimumTickSizeValue != TickSize0_0001 {
		t.Fatalf("MinimumTickSizeValue = %v, want 0.0001", MinimumTickSizeValue)
	}
	if _, err := ParseTickSizeValue(0.02); err == nil {
		t.Fatal("expected unsupported tick size 0.02 to fail")
	}
}

func TestDecimalStringAndE6(t *testing.T) {
	d, err := DecimalString("123.456").Decimal()
	if err != nil || d.String() != "123.456" {
		t.Fatalf("DecimalString.Decimal() = (%s, %v)", d, err)
	}

	e6Cases := []struct {
		input   string
		want    DecimalString
		wantErr bool
	}{
		{input: "0", want: "0"},
		{input: "1000000", want: "1"},
		{input: "1500000", want: "1.5"},
		{input: "1", want: "0.000001"},
		{input: "12345678901234567890123456", want: "12345678901234567890.123456"},
		{input: "-1", wantErr: true},
		{input: "1.5", wantErr: true},
	}
	for _, tc := range e6Cases {
		got, err := ParseE6BigIntStringToDecimalString(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("expected error for %q, got %q", tc.input, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("ParseE6(%q) = (%q, %v), want %q", tc.input, got, err, tc.want)
		}
	}

	// NegRiskEventId validation
	// 0x02 + 32 hex chars (16 bytes) + 4 hex chars (condCount=0002) + 16 zeros (reserved) + 4 hex chars = 60 chars
	validNegRisk := "0x02" + strings.Repeat("ab", 16) + "0002" + strings.Repeat("0", 16) + "1234"
	gotNR, err := ParseNegRiskEventId(strings.ToUpper(validNegRisk[:2])[:0] + "0x" + strings.ToUpper(validNegRisk[2:]) + "000000")
	if err != nil || string(gotNR) != validNegRisk {
		t.Fatalf("ParseNegRiskEventId valid padded = (%q, %v), want %q", gotNR, err, validNegRisk)
	}
	badReserved := "0x02" + strings.Repeat("ab", 16) + "0002" + "0000000000000001" + "1234"
	if _, err := ParseNegRiskEventId(badReserved); err == nil {
		t.Fatal("expected non-zero reserved bits to fail")
	}
	badCount := "0x02" + strings.Repeat("ab", 16) + "0001" + strings.Repeat("0", 16) + "1234"
	if _, err := ParseNegRiskEventId(badCount); err == nil {
		t.Fatal("expected condCount < 2 to fail")
	}
}

func TestParseDecimalishJSONPreservesExactDecimalPrecision(t *testing.T) {
	cases := []struct {
		raw     string
		want    DecimalString
		wantErr bool
	}{
		{raw: `0`, want: "0"},
		{raw: `0.0`, want: "0"},
		{raw: `12.3456`, want: "12.3456"},
		{raw: `-201868.9335`, want: "-201868.9335"},
		// 26 significant digits would round if passed through float64.
		{raw: `12345678901234567890.123456`, want: "12345678901234567890.123456"},
		{raw: `"12345678901234567890.123456"`, want: "12345678901234567890.123456"},
		{raw: `1e-5`, want: "0.00001"},
		{raw: `null`, wantErr: true},
		{raw: `true`, wantErr: true},
		{raw: `{}`, wantErr: true},
		{raw: `[]`, wantErr: true},
	}
	for _, tc := range cases {
		got, err := ParseDecimalishJSON([]byte(tc.raw))
		if tc.wantErr {
			if err == nil {
				t.Fatalf("ParseDecimalishJSON(%s) expected error, got %q", tc.raw, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("ParseDecimalishJSON(%s) = (%q, %v), want %q", tc.raw, got, err, tc.want)
		}
	}
}

func TestParseEpochSecondsToMillisecondsJSON(t *testing.T) {
	got, err := ParseEpochSecondsToMillisecondsJSON([]byte(`1700000000`))
	if err != nil || got != 1700000000000 {
		t.Fatalf("ParseEpochSecondsToMillisecondsJSON(1700000000) = (%d, %v), want 1700000000000", got, err)
	}
	for _, bad := range []string{`1.5`, `"1700000000"`, `null`, `true`, `9223372036854776`} {
		if _, err := ParseEpochSecondsToMillisecondsJSON([]byte(bad)); err == nil {
			t.Fatalf("ParseEpochSecondsToMillisecondsJSON(%s) expected error", bad)
		}
	}
}
