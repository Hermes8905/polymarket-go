package gamma

import (
	"encoding/json"
	"strings"
	"testing"
)

func baseBinaryMarketMap() map[string]any {
	return map[string]any{
		"id":            "1",
		"outcomes":      `["Yes", "No"]`,
		"outcomePrices": `["0.4", "0.6"]`,
	}
}

func rawMultiOutcomeMarketMap() map[string]any {
	return map[string]any{
		"id":       "2",
		"outcomes": `["Jeff Bezos", "Elon Musk", "Other"]`,
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	return b
}

func TestMarketSchema(t *testing.T) {
	t.Run("preserves_takerDelayMs_across_values", func(t *testing.T) {
		cases := []struct {
			name string
			set  bool
			val  any
			want *int64
		}{
			{name: "zero", set: true, val: 0, want: ptrInt64(0)},
			{name: "500", set: true, val: 500, want: ptrInt64(500)},
			{name: "2000", set: true, val: 2000, want: ptrInt64(2000)},
			{name: "null", set: true, val: nil, want: nil},
			{name: "absent", set: false, want: nil},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				m := baseBinaryMarketMap()
				m["secondsDelay"] = 2
				if tc.set {
					m["takerDelayMs"] = tc.val
				}
				market, err := ParseMarket(mustMarshal(t, m))
				if err != nil {
					t.Fatalf("ParseMarket error: %v", err)
				}
				if market.Trading.SecondsDelay == nil || *market.Trading.SecondsDelay != 2 {
					t.Fatalf("SecondsDelay = %v, want 2", market.Trading.SecondsDelay)
				}
				if tc.want == nil {
					if market.Trading.TakerDelayMs != nil {
						t.Fatalf("TakerDelayMs = %v, want nil", *market.Trading.TakerDelayMs)
					}
				} else if market.Trading.TakerDelayMs == nil || *market.Trading.TakerDelayMs != *tc.want {
					t.Fatalf("TakerDelayMs = %v, want %d", market.Trading.TakerDelayMs, *tc.want)
				}
			})
		}
	})

	t.Run("preserves_v2_oracle_resolution_metadata", func(t *testing.T) {
		onchainEventID := "0x" + strings.Repeat("ab", 29) + "000000"
		requestID := "0x" + strings.Repeat("cd", 31) + "00"
		m := baseBinaryMarketMap()
		m["version"] = "v2"
		m["onchainEventId"] = onchainEventID
		m["requestId"] = requestID
		m["resolutionStatus"] = "active"

		market, err := ParseMarket(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseMarket error: %v", err)
		}
		if market.Resolution.OnchainEventId == nil || *market.Resolution.OnchainEventId != onchainEventID {
			t.Fatalf("OnchainEventId = %v", market.Resolution.OnchainEventId)
		}
		if market.Resolution.RequestId == nil || string(*market.Resolution.RequestId) != requestID {
			t.Fatalf("RequestId = %v", market.Resolution.RequestId)
		}
		if market.Resolution.ResolutionStatus == nil || *market.Resolution.ResolutionStatus != MarketResolutionActive {
			t.Fatalf("ResolutionStatus = %v", market.Resolution.ResolutionStatus)
		}
		if market.Resolution.UmaResolutionStatus != nil {
			t.Fatalf("UmaResolutionStatus = %v, want nil", *market.Resolution.UmaResolutionStatus)
		}
	})

	t.Run("accepts_absent_empty_and_null_v2_resolution_metadata", func(t *testing.T) {
		variants := []map[string]any{
			{},
			{"onchainEventId": nil, "requestId": nil, "resolutionStatus": nil},
			{"onchainEventId": "", "requestId": "", "resolutionStatus": ""},
		}
		for _, extra := range variants {
			m := baseBinaryMarketMap()
			for k, v := range extra {
				m[k] = v
			}
			market, err := ParseMarket(mustMarshal(t, m))
			if err != nil {
				t.Fatalf("ParseMarket(%v) error: %v", extra, err)
			}
			if market.Resolution.OnchainEventId != nil || market.Resolution.RequestId != nil || market.Resolution.ResolutionStatus != nil {
				t.Fatalf("expected nil v2 resolution fields, got %+v", market.Resolution)
			}
		}
	})

	t.Run("rejects_malformed_v2_metadata", func(t *testing.T) {
		badVariants := []map[string]any{
			{"onchainEventId": "0x" + strings.Repeat("ab", 29) + "000001"},
			{"onchainEventId": "not-hex"},
			{"requestId": "0x" + strings.Repeat("ab", 32)},
			{"requestId": "0x1234"},
			{"requestId": "0x" + strings.Repeat("ab", 31) + "00\n"},
			{"resolutionStatus": "pending"},
		}
		for _, extra := range badVariants {
			m := baseBinaryMarketMap()
			for k, v := range extra {
				m[k] = v
			}
			if _, err := ParseMarket(mustMarshal(t, m)); err == nil {
				t.Fatalf("expected error for malformed v2 metadata %v", extra)
			}
		}
	})

	t.Run("exposes_instrument_only_when_both_kind_and_index_present", func(t *testing.T) {
		m := baseBinaryMarketMap()
		m["instrumentKind"] = "bucket"
		m["instrumentIndex"] = 2
		market, err := ParseMarket(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseMarket error: %v", err)
		}
		if market.Instrument == nil || market.Instrument.Kind != MarketInstrumentBucket || market.Instrument.Index != 2 {
			t.Fatalf("Instrument = %+v", market.Instrument)
		}

		m2 := baseBinaryMarketMap()
		m2["instrumentKind"] = "void"
		market2, err := ParseMarket(mustMarshal(t, m2))
		if err != nil {
			t.Fatalf("ParseMarket error: %v", err)
		}
		if market2.Instrument != nil {
			t.Fatalf("Instrument = %+v, want nil when index absent", market2.Instrument)
		}
	})

	t.Run("normalizes_binary_outcomes_and_combo_status", func(t *testing.T) {
		m := baseBinaryMarketMap()
		m["comboStatus"] = "enabled"
		market, err := ParseMarket(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseMarket error: %v", err)
		}
		if market.State.ComboStatus == nil || *market.State.ComboStatus != ComboStatusEnabled {
			t.Fatalf("ComboStatus = %v", market.State.ComboStatus)
		}
		if market.Outcomes.Yes.Label != "Yes" || *market.Outcomes.Yes.Price != "0.4" || market.Outcomes.Yes.TokenId != nil || market.Outcomes.Yes.PositionId != nil {
			t.Fatalf("Yes outcome mismatch: %+v", market.Outcomes.Yes)
		}
		if market.Outcomes.No.Label != "No" || *market.Outcomes.No.Price != "0.6" || market.Outcomes.No.TokenId != nil || market.Outcomes.No.PositionId != nil {
			t.Fatalf("No outcome mismatch: %+v", market.Outcomes.No)
		}

		// Unknown combo status flows through as string
		m2 := baseBinaryMarketMap()
		m2["comboStatus"] = "not-a-status-yet"
		market2, err := ParseMarket(mustMarshal(t, m2))
		if err != nil {
			t.Fatalf("ParseMarket unknown comboStatus error: %v", err)
		}
		if market2.State.ComboStatus == nil || string(*market2.State.ComboStatus) != "not-a-status-yet" {
			t.Fatalf("ComboStatus = %v", market2.State.ComboStatus)
		}
	})

	t.Run("normalizes_outcome_identifiers_for_CTF_PolyV2_and_Combos", func(t *testing.T) {
		cases := []struct {
			name     string
			extra    map[string]any
			wantYesT string
			wantYesP string
			wantNoT  string
			wantNoP  string
			wantPosN int
			wantVer  ProtocolVersion
		}{
			{
				name:     "CTF market",
				extra:    map[string]any{"clobTokenIds": `["11", "12"]`, "version": "v1"},
				wantYesT: "11", wantNoT: "12", wantPosN: 0, wantVer: ProtocolVersionV1,
			},
			{
				name:     "PolyV2 market",
				extra:    map[string]any{"positionIds": `["21", "22"]`, "version": "v2"},
				wantYesP: "21", wantNoP: "22", wantPosN: 2, wantVer: ProtocolVersionV2,
			},
			{
				name:     "CTF market with Combos",
				extra:    map[string]any{"clobTokenIds": `["11", "12"]`, "positionIds": `["21", "22"]`, "version": "v1"},
				wantYesT: "11", wantYesP: "21", wantNoT: "12", wantNoP: "22", wantPosN: 2, wantVer: ProtocolVersionV1,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				m := baseBinaryMarketMap()
				for k, v := range tc.extra {
					m[k] = v
				}
				market, err := ParseMarket(mustMarshal(t, m))
				if err != nil {
					t.Fatalf("ParseMarket error: %v", err)
				}
				if market.Version == nil || *market.Version != tc.wantVer {
					t.Fatalf("Version = %v, want %q", market.Version, tc.wantVer)
				}
				if len(market.PositionIds) != tc.wantPosN {
					t.Fatalf("len(PositionIds) = %d, want %d", len(market.PositionIds), tc.wantPosN)
				}
				if (tc.wantYesT == "") != (market.Outcomes.Yes.TokenId == nil) || (tc.wantYesT != "" && string(*market.Outcomes.Yes.TokenId) != tc.wantYesT) {
					t.Fatalf("Yes.TokenId mismatch: %v", market.Outcomes.Yes.TokenId)
				}
				if (tc.wantYesP == "") != (market.Outcomes.Yes.PositionId == nil) || (tc.wantYesP != "" && string(*market.Outcomes.Yes.PositionId) != tc.wantYesP) {
					t.Fatalf("Yes.PositionId mismatch: %v", market.Outcomes.Yes.PositionId)
				}
				if (tc.wantNoT == "") != (market.Outcomes.No.TokenId == nil) || (tc.wantNoT != "" && string(*market.Outcomes.No.TokenId) != tc.wantNoT) {
					t.Fatalf("No.TokenId mismatch: %v", market.Outcomes.No.TokenId)
				}
				if (tc.wantNoP == "") != (market.Outcomes.No.PositionId == nil) || (tc.wantNoP != "" && string(*market.Outcomes.No.PositionId) != tc.wantNoP) {
					t.Fatalf("No.PositionId mismatch: %v", market.Outcomes.No.PositionId)
				}
			})
		}
	})

	t.Run("protocol_version_and_polymorphic_condition_ids", func(t *testing.T) {
		mBad := baseBinaryMarketMap()
		mBad["version"] = "v3"
		if _, err := ParseMarket(mustMarshal(t, mBad)); err == nil {
			t.Fatal("expected version v3 to fail")
		}

		mNull := baseBinaryMarketMap()
		mNull["version"] = nil
		marketNull, err := ParseMarket(mustMarshal(t, mNull))
		if err != nil || marketNull.Version != nil {
			t.Fatalf("null version = (%v, %v)", marketNull.Version, err)
		}

		polyV2 := "0x012def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000"
		for _, cid := range []string{
			"0x" + strings.Repeat("ab", 32),
			polyV2,
			polyV2 + "00",
			"0x042def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000",
		} {
			m := baseBinaryMarketMap()
			m["conditionId"] = cid
			market, err := ParseMarket(mustMarshal(t, m))
			if err != nil || market.ConditionId == nil || string(*market.ConditionId) != cid {
				t.Fatalf("conditionId %s failed: (%v, %v)", cid, market.ConditionId, err)
			}
		}

		mBadCID := baseBinaryMarketMap()
		mBadCID["conditionId"] = "not-hex"
		if _, err := ParseMarket(mustMarshal(t, mBadCID)); err == nil {
			t.Fatal("expected non-hex conditionId to fail")
		}
	})

	t.Run("preserves_volume24hrClob_and_feeSchedule_and_ignores_legacy_AMM_fields", func(t *testing.T) {
		m := baseBinaryMarketMap()
		m["volume24hrClob"] = 12345.67
		m["feeSchedule"] = map[string]any{
			"exponent":   2,
			"rate":       0.25,
			"takerOnly":  true,
			"rebateRate": "0.1",
		}
		// Legacy removed AMM fields must be ignored cleanly
		m["marketMakerAddress"] = "0x0000000000000000000000000000000000000000"
		m["ammType"] = "fpmm"
		m["fpmmLive"] = true
		m["volumeAmm"] = "123.45"
		m["volume24hrAmm"] = "1.5"
		m["liquidityAmm"] = "67.89"
		m["pagerDutyNotificationEnabled"] = true
		m["requiresTranslation"] = true

		market, err := ParseMarket(mustMarshal(t, m))
		if err != nil {
			t.Fatalf("ParseMarket error: %v", err)
		}
		if market.Metrics.Volume24hrClob == nil || *market.Metrics.Volume24hrClob != "12345.67" {
			t.Fatalf("Metrics.Volume24hrClob = %v, want 12345.67", market.Metrics.Volume24hrClob)
		}
		if market.Raw == nil || market.Raw.Volume24hrClob == nil || *market.Raw.Volume24hrClob != "12345.67" {
			t.Fatalf("Raw.Volume24hrClob missing")
		}
		if market.Trading.FeeSchedule == nil ||
			market.Trading.FeeSchedule.Exponent != 2 ||
			market.Trading.FeeSchedule.Rate != "0.25" ||
			!market.Trading.FeeSchedule.TakerOnly ||
			market.Trading.FeeSchedule.RebateRate != "0.1" {
			t.Fatalf("FeeSchedule = %+v", market.Trading.FeeSchedule)
		}
	})

	t.Run("multi_outcome_fails_single_parse_but_skipped_in_list_and_keyset", func(t *testing.T) {
		if _, err := ParseMarket(mustMarshal(t, rawMultiOutcomeMarketMap())); err == nil {
			t.Fatal("expected single ParseMarket to fail on multi-outcome market")
		}

		list, err := ParseListMarketsResponse(mustMarshal(t, []any{
			rawMultiOutcomeMarketMap(),
			baseBinaryMarketMap(),
		}))
		if err != nil {
			t.Fatalf("ParseListMarketsResponse error: %v", err)
		}
		if len(list) != 1 || list[0].Id != "1" {
			t.Fatalf("list = %+v, want only id=1", list)
		}

		keyset, err := ParseListMarketsKeysetResponse(mustMarshal(t, map[string]any{
			"markets":     []any{baseBinaryMarketMap(), rawMultiOutcomeMarketMap()},
			"next_cursor": "cursor-1",
		}))
		if err != nil {
			t.Fatalf("ParseListMarketsKeysetResponse error: %v", err)
		}
		if len(keyset.Items) != 1 || keyset.Items[0].Id != "1" {
			t.Fatalf("keyset.Items = %+v, want only id=1", keyset.Items)
		}
		if keyset.NextCursor == nil || *keyset.NextCursor != "cursor-1" {
			t.Fatalf("keyset.NextCursor = %v, want cursor-1", keyset.NextCursor)
		}
	})
}

func ptrInt64(v int64) *int64 { return &v }
