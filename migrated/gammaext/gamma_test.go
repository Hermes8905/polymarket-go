package gammaext

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func loadFixtureData(t *testing.T, name string) json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var env struct {
		OK   bool            `json:"ok"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("parse fixture envelope %s: %v", name, err)
	}
	if !env.OK {
		t.Fatalf("fixture %s has ok=false", name)
	}
	return env.Data
}

func TestDirectUnmarshalLiveMarketFailsOnStringEncodedArrays(t *testing.T) {
	t.Parallel()

	data := loadFixtureData(t, "markets_live_ffi.json")

	// Pin the original wire-shape bug: decoding the captured payload directly
	// into []Market (where Outcomes is []string) must fail because Gamma emits
	// outcomes/outcomePrices/clobTokenIds as JSON-encoded strings.
	var direct []Market
	if err := json.Unmarshal(data, &direct); err == nil {
		t.Fatal("expected direct json.Unmarshal into []Market to fail on string-encoded array fields")
	}

	var rawMarkets []map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawMarkets); err != nil {
		t.Fatalf("unmarshal raw market maps: %v", err)
	}
	var outcomes []string
	err := json.Unmarshal(rawMarkets[0]["outcomes"], &outcomes)
	if err == nil {
		t.Fatalf("expected direct json.Unmarshal of captured outcomes (%s) into []string to fail", rawMarkets[0]["outcomes"])
	}
	if !strings.Contains(err.Error(), "cannot unmarshal string") {
		t.Fatalf("unexpected direct unmarshal error: %v", err)
	}

	markets, err := decodeMarkets(data)
	if err != nil {
		t.Fatalf("decodeMarkets failed on captured live fixture: %v", err)
	}
	if len(markets) != 2 {
		t.Fatalf("len(markets) = %d, want 2", len(markets))
	}

	m0 := markets[0]
	if m0.ID != "559651" {
		t.Errorf("markets[0].ID = %q, want %q", m0.ID, "559651")
	}
	if m0.ConditionID != "0xa467b14d51f01b957109d9cbb1d6c124fab2a089d52ed8f471d23c2812e743b7" {
		t.Errorf("markets[0].ConditionID = %q", m0.ConditionID)
	}
	if m0.Question != "Xi Jinping out before 2027?" {
		t.Errorf("markets[0].Question = %q", m0.Question)
	}
	if want := []string{"Yes", "No"}; !reflect.DeepEqual(m0.Outcomes, want) {
		t.Errorf("markets[0].Outcomes = %#v, want %#v", m0.Outcomes, want)
	}
	if want := []string{"0.0035", "0.9965"}; !reflect.DeepEqual(m0.OutcomePrices, want) {
		t.Errorf("markets[0].OutcomePrices = %#v, want %#v", m0.OutcomePrices, want)
	}
	wantTokens := []string{
		"0x477ec8b4501ead6270bf0a6d05b6af8bf8d6763b88ad8d52b88dfac747ab53b9",
		"0x38baa7b9c7e668c00ae65e165613f74fa87c4ba6663eb953dd7bba951db8c75a",
	}
	if !reflect.DeepEqual(m0.ClobTokenIDs, wantTokens) {
		t.Errorf("markets[0].ClobTokenIDs = %#v, want %#v", m0.ClobTokenIDs, wantTokens)
	}
	if !m0.Volume24hrClob.Equal(decimal.RequireFromString("32789.81800000001")) {
		t.Errorf("markets[0].Volume24hrClob = %s, want 32789.81800000001", m0.Volume24hrClob)
	}
	if !m0.LiquidityClob.Equal(decimal.RequireFromString("549939.53846")) {
		t.Errorf("markets[0].LiquidityClob = %s, want 549939.53846", m0.LiquidityClob)
	}
	if !markets[1].LiquidityClob.Equal(decimal.RequireFromString("414084.69501")) {
		t.Errorf("markets[1].LiquidityClob = %s, want 414084.69501", markets[1].LiquidityClob)
	}
}

func TestDecodeEventsLiveFixture(t *testing.T) {
	t.Parallel()

	data := loadFixtureData(t, "events_live_ffi.json")

	// Direct unmarshal of captured events must also fail because Event.Markets
	// contains markets with string-encoded array fields.
	var direct []Event
	if err := json.Unmarshal(data, &direct); err == nil {
		t.Fatal("expected direct json.Unmarshal into []Event to fail on nested string-encoded market arrays")
	}

	events, err := decodeEvents(data)
	if err != nil {
		t.Fatalf("decodeEvents failed on captured live fixture: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("len(events) = %d, want 1", len(events))
	}

	ev := events[0]
	if ev.ID != "16183" || ev.Title != "Kraken IPO by ___ ?" {
		t.Errorf("unexpected event header: id=%q title=%q", ev.ID, ev.Title)
	}
	if ev.Volume != "1651463.3344579998" {
		t.Errorf("ev.Volume = %q, want 1651463.3344579998", ev.Volume)
	}
	if len(ev.Markets) != 7 {
		t.Fatalf("len(ev.Markets) = %d, want 7", len(ev.Markets))
	}

	// First nested market has all three fields as string-encoded arrays.
	first := ev.Markets[0]
	if first.ID != "516950" {
		t.Errorf("ev.Markets[0].ID = %q, want %q", first.ID, "516950")
	}
	if want := []string{"Yes", "No"}; !reflect.DeepEqual(first.Outcomes, want) {
		t.Errorf("ev.Markets[0].Outcomes = %#v, want %#v", first.Outcomes, want)
	}
	if want := []string{"0", "1"}; !reflect.DeepEqual(first.OutcomePrices, want) {
		t.Errorf("ev.Markets[0].OutcomePrices = %#v, want %#v", first.OutcomePrices, want)
	}
	if len(first.ClobTokenIDs) != 2 {
		t.Errorf("len(ev.Markets[0].ClobTokenIDs) = %d, want 2", len(first.ClobTokenIDs))
	}

	// Last nested market (live capture) has null outcomePrices and clobTokenIds.
	last := ev.Markets[6]
	if last.ID != "1642124" {
		t.Errorf("ev.Markets[6].ID = %q, want %q", last.ID, "1642124")
	}
	if want := []string{"Yes", "No"}; !reflect.DeepEqual(last.Outcomes, want) {
		t.Errorf("ev.Markets[6].Outcomes = %#v, want %#v", last.Outcomes, want)
	}
	if last.OutcomePrices != nil {
		t.Errorf("ev.Markets[6].OutcomePrices = %#v, want nil", last.OutcomePrices)
	}
	if last.ClobTokenIDs != nil {
		t.Errorf("ev.Markets[6].ClobTokenIDs = %#v, want nil", last.ClobTokenIDs)
	}
}

func TestDecodeMarketsNativeArraysFixture(t *testing.T) {
	t.Parallel()

	data := loadFixtureData(t, "market_native_arrays.json")
	markets, err := decodeMarkets(data)
	if err != nil {
		t.Fatalf("decodeMarkets failed on native-array fixture: %v", err)
	}
	if len(markets) != 2 {
		t.Fatalf("len(markets) = %d, want 2", len(markets))
	}

	if want := []string{"Yes", "No"}; !reflect.DeepEqual(markets[0].Outcomes, want) {
		t.Errorf("markets[0].Outcomes = %#v, want %#v", markets[0].Outcomes, want)
	}
	if want := []string{"0.0035", "0.9965"}; !reflect.DeepEqual(markets[0].OutcomePrices, want) {
		t.Errorf("markets[0].OutcomePrices = %#v, want %#v", markets[0].OutcomePrices, want)
	}
	if len(markets[0].ClobTokenIDs) != 2 {
		t.Errorf("len(markets[0].ClobTokenIDs) = %d, want 2", len(markets[0].ClobTokenIDs))
	}

	// Numeric-literal tolerance in outcomePrices.
	if want := []string{"0.0035", "0.9965"}; !reflect.DeepEqual(markets[1].OutcomePrices, want) {
		t.Errorf("markets[1].OutcomePrices = %#v, want %#v", markets[1].OutcomePrices, want)
	}
}

func TestDecodeMarketsAbsentAndNullFixture(t *testing.T) {
	t.Parallel()

	data := loadFixtureData(t, "market_absent_and_null.json")
	markets, err := decodeMarkets(data)
	if err != nil {
		t.Fatalf("decodeMarkets failed on absent/null fixture: %v", err)
	}
	if len(markets) != 2 {
		t.Fatalf("len(markets) = %d, want 2", len(markets))
	}

	for i, m := range markets {
		if m.Outcomes != nil {
			t.Errorf("markets[%d].Outcomes = %#v, want nil", i, m.Outcomes)
		}
		if m.OutcomePrices != nil {
			t.Errorf("markets[%d].OutcomePrices = %#v, want nil", i, m.OutcomePrices)
		}
		if m.ClobTokenIDs != nil {
			t.Errorf("markets[%d].ClobTokenIDs = %#v, want nil", i, m.ClobTokenIDs)
		}
		if !m.LiquidityClob.IsZero() {
			t.Errorf("markets[%d].LiquidityClob = %s, want 0", i, m.LiquidityClob)
		}
	}
}

func TestEventsHTTPQueryAndNumericVolumeDecoding(t *testing.T) {
	t.Parallel()

	var gotPath string
	var gotQuery map[string][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(`[
			{
				"id": "ev-1",
				"title": "Event One",
				"slug": "event-one",
				"endDate": "2026-12-31T00:00:00Z",
				"resolutionSource": "official",
				"description": "desc",
				"active": true,
				"closed": false,
				"volume": 98765.4321,
				"tags": [{"slug": "crypto"}],
				"markets": [{
					"id": "m-1",
					"conditionId": "0xaaa",
					"question": "Q1?",
					"active": true,
					"closed": false,
					"outcomes": "[\"Yes\",\"No\"]",
					"outcomePrices": "[\"0.6\",\"0.4\"]",
					"clobTokenIds": "[\"1\",\"2\"]",
					"volume24hrClob": 456.78,
					"liquidityClob": 1200.5,
					"feeSchedule": {"rate": 0.02, "exponent": 1}
				}]
			},
			{
				"id": "ev-2",
				"title": "Event Two",
				"volume": null
			}
		]`))
	}))
	defer srv.Close()

	client := NewClientWithConfig(Config{Host: srv.URL, HTTPClient: srv.Client()})
	events, err := client.Events(&EventsRequest{
		Limit:        ptrOf(int32(50)),
		Offset:       ptrOf(int32(100)),
		Active:       ptrOf(true),
		Archived:     ptrOf(false),
		Featured:     ptrOf(true),
		Closed:       ptrOf(false),
		TagID:        ptrOf("21"),
		TagSlug:      ptrOf("crypto"),
		Order:        ptrOf("volume"),
		Ascending:    ptrOf(false),
		EndDateMin:   ptrOf("2026-12-01T00:00:00Z"),
		EndDateMax:   ptrOf("2027-01-01T00:00:00Z"),
		StartDateMin: ptrOf("   "), // blank string must be omitted
		StartDateMax: ptrOf("2026-12-15T00:00:00Z"),
		ID:           []string{"ev-1", "ev-2"},
		Slug:         []string{"event-one"},
	})
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	if gotPath != "/events" {
		t.Fatalf("path = %q, want /events", gotPath)
	}
	if _, hasBlank := gotQuery["start_date_min"]; hasBlank {
		t.Errorf("blank start_date_min should be omitted, got %v", gotQuery["start_date_min"])
	}
	wantSingle := map[string]string{
		"limit":          "50",
		"offset":         "100",
		"active":         "true",
		"archived":       "false",
		"featured":       "true",
		"closed":         "false",
		"tag_id":         "21",
		"tag_slug":       "crypto",
		"order":          "volume",
		"ascending":      "false",
		"end_date_min":   "2026-12-01T00:00:00Z",
		"end_date_max":   "2027-01-01T00:00:00Z",
		"start_date_max": "2026-12-15T00:00:00Z",
	}
	for k, want := range wantSingle {
		if got := gotQuery[k]; len(got) != 1 || got[0] != want {
			t.Errorf("query[%q] = %v, want [%q]", k, got, want)
		}
	}
	if !reflect.DeepEqual(gotQuery["id"], []string{"ev-1", "ev-2"}) {
		t.Errorf("query[id] = %v, want [ev-1 ev-2]", gotQuery["id"])
	}
	if !reflect.DeepEqual(gotQuery["slug"], []string{"event-one"}) {
		t.Errorf("query[slug] = %v, want [event-one]", gotQuery["slug"])
	}

	if len(events) != 2 {
		t.Fatalf("len(events) = %d, want 2", len(events))
	}
	if events[0].Volume != "98765.4321" || len(events[0].Markets) != 1 {
		t.Fatalf("events[0] = %+v", events[0])
	}
	m := events[0].Markets[0]
	if !m.Volume24hrClob.Equal(decimal.RequireFromString("456.78")) ||
		m.FeeSchedule == nil || !m.FeeSchedule.Rate.Equal(decimal.RequireFromString("0.02")) {
		t.Errorf("nested market mismatch: %+v", m)
	}
	if events[1].Volume != "" {
		t.Errorf("events[1].Volume = %q, want empty", events[1].Volume)
	}
}

func TestMarketsHTTPQueryAndFeeScheduleDecoding(t *testing.T) {
	t.Parallel()

	var gotPath string
	var gotSlugs, gotIDs []string
	var gotLimit, gotClosed string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		q := r.URL.Query()
		gotSlugs = q["slug"]
		gotIDs = q["id"]
		gotLimit = q.Get("limit")
		gotClosed = q.Get("closed")
		_, _ = w.Write([]byte(`[
			{
				"id": "101",
				"conditionId": "0xaaa",
				"question": "High fee market?",
				"active": true,
				"closed": false,
				"outcomes": "[\"Yes\",\"No\"]",
				"outcomePrices": "[\"0.5\",\"0.5\"]",
				"clobTokenIds": "[\"1\",\"2\"]",
				"volume24hrClob": 1234.5,
				"liquidityClob": 5000.25,
				"feeSchedule": {"rate": 0.05, "exponent": 1, "takerOnly": true, "rebateRate": 0.2}
			},
			{
				"id": "102",
				"conditionId": "0xbbb",
				"question": "Zero fee market?",
				"active": true,
				"closed": false,
				"feeSchedule": {"rate": 0, "exponent": 1}
			},
			{
				"id": "103",
				"conditionId": "0xccc",
				"question": "Null fee schedule?",
				"active": true,
				"closed": false,
				"feeSchedule": null
			},
			{
				"id": "104",
				"conditionId": "0xddd",
				"question": "Missing fee schedule?",
				"active": true,
				"closed": false
			}
		]`))
	}))
	defer srv.Close()

	client := &Client{host: srv.URL, http: srv.Client()}
	markets, err := client.Markets(&MarketsRequest{
		Limit:  ptrOf(int32(4)),
		Closed: ptrOf(false),
		ID:     []string{"101", "102"},
		Slug:   []string{"slug-a", "slug-b"},
	})
	if err != nil {
		t.Fatalf("Markets: %v", err)
	}
	if gotPath != "/markets" || gotLimit != "4" || gotClosed != "false" {
		t.Fatalf("unexpected request: path=%q limit=%q closed=%q", gotPath, gotLimit, gotClosed)
	}
	if !reflect.DeepEqual(gotSlugs, []string{"slug-a", "slug-b"}) {
		t.Errorf("slugs = %#v, want [slug-a slug-b]", gotSlugs)
	}
	if !reflect.DeepEqual(gotIDs, []string{"101", "102"}) {
		t.Errorf("ids = %#v, want [101 102]", gotIDs)
	}
	if len(markets) != 4 {
		t.Fatalf("len(markets) = %d, want 4", len(markets))
	}
	if markets[0].FeeSchedule == nil || !markets[0].FeeSchedule.Rate.Equal(decimal.RequireFromString("0.05")) || markets[0].FeeSchedule.Exponent != 1 {
		t.Errorf("markets[0].FeeSchedule = %+v, want rate=0.05 exp=1", markets[0].FeeSchedule)
	}
	if !markets[0].Volume24hrClob.Equal(decimal.RequireFromString("1234.5")) || !markets[0].LiquidityClob.Equal(decimal.RequireFromString("5000.25")) {
		t.Errorf("markets[0] vol/liq = (%s, %s), want (1234.5, 5000.25)", markets[0].Volume24hrClob, markets[0].LiquidityClob)
	}
	if markets[1].FeeSchedule == nil || !markets[1].FeeSchedule.Rate.IsZero() {
		t.Errorf("markets[1].FeeSchedule = %+v, want rate=0", markets[1].FeeSchedule)
	}
	if markets[2].FeeSchedule != nil {
		t.Errorf("markets[2].FeeSchedule = %+v, want nil", markets[2].FeeSchedule)
	}
	if markets[3].FeeSchedule != nil {
		t.Errorf("markets[3].FeeSchedule = %+v, want nil", markets[3].FeeSchedule)
	}
}

func TestMarketsAndEventsHTTPErrorAndLifecycle(t *testing.T) {
	t.Parallel()

	c, err := NewClient()
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	c.Close()
	(*Client)(nil).Close()

	var nilClient *Client
	if _, err := nilClient.Events(nil); err == nil {
		t.Fatal("expected error for nil client Events")
	}
	if _, err := nilClient.Markets(nil); err == nil {
		t.Fatal("expected error for nil client Markets")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "upstream failure", http.StatusBadGateway)
	}))
	defer srv.Close()

	client := NewClientWithConfig(Config{Host: srv.URL, HTTPClient: srv.Client()})
	if _, err := client.Markets(&MarketsRequest{Slug: []string{"s1"}}); err == nil {
		t.Fatal("expected HTTP 502 error from Markets")
	}
	if _, err := client.Events(&EventsRequest{Slug: []string{"e1"}}); err == nil {
		t.Fatal("expected HTTP 502 error from Events")
	}
}
