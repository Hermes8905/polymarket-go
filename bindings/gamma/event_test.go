package gamma

import (
	"testing"
)

func TestEventSchema(t *testing.T) {
	t.Run("exposes_protocol_version_shared_by_markets", func(t *testing.T) {
		ev, err := ParseEvent([]byte(`{"id":"570555","version":"v2"}`))
		if err != nil {
			t.Fatalf("ParseEvent error: %v", err)
		}
		if ev.Version == nil || *ev.Version != ProtocolVersionV2 {
			t.Fatalf("Version = %v, want v2", ev.Version)
		}
	})

	t.Run("identifies_directional_event_and_market_instruments", func(t *testing.T) {
		ev, err := ParseEvent([]byte(`{
			"id": "570555",
			"moduleType": "directional",
			"markets": [
				{
					"id": "1",
					"outcomes": "[\"Yes\",\"No\"]",
					"instrumentKind": "threshold",
					"instrumentIndex": 1
				},
				{
					"id": "2",
					"outcomes": "[\"Yes\",\"No\"]"
				}
			]
		}`))
		if err != nil {
			t.Fatalf("ParseEvent error: %v", err)
		}
		if ev.ModuleType == nil || *ev.ModuleType != "directional" {
			t.Fatalf("ModuleType = %v, want directional", ev.ModuleType)
		}
		if len(ev.Markets) != 2 {
			t.Fatalf("len(Markets) = %d, want 2", len(ev.Markets))
		}
		if ev.Markets[0].Instrument == nil ||
			ev.Markets[0].Instrument.Kind != MarketInstrumentThreshold ||
			ev.Markets[0].Instrument.Index != 1 {
			t.Fatalf("Markets[0].Instrument = %+v", ev.Markets[0].Instrument)
		}
		if ev.Markets[1].Instrument != nil {
			t.Fatalf("Markets[1].Instrument = %+v, want nil", ev.Markets[1].Instrument)
		}
	})

	t.Run("exposes_numeric_parentEventId_as_string", func(t *testing.T) {
		ev, err := ParseEvent([]byte(`{"id":"570555","parentEventId":570146}`))
		if err != nil {
			t.Fatalf("ParseEvent error: %v", err)
		}
		if ev.ParentEventId == nil || *ev.ParentEventId != "570146" {
			t.Fatalf("ParentEventId = %v, want 570146", ev.ParentEventId)
		}
	})

	t.Run("keeps_parentEventId_nil_when_absent_or_null", func(t *testing.T) {
		for _, raw := range []string{`{"id":"570146"}`, `{"id":"570146","parentEventId":null}`} {
			ev, err := ParseEvent([]byte(raw))
			if err != nil {
				t.Fatalf("ParseEvent(%s) error: %v", raw, err)
			}
			if ev.ParentEventId != nil {
				t.Fatalf("ParentEventId = %v, want nil", *ev.ParentEventId)
			}
		}
	})

	t.Run("preserves_typed_team_ordering", func(t *testing.T) {
		ev, err := ParseEvent([]byte(`{
			"id": "570146",
			"teams": [
				{"id": 114315, "ordering": "home"},
				{"id": 114317, "ordering": "away"}
			]
		}`))
		if err != nil {
			t.Fatalf("ParseEvent error: %v", err)
		}
		if len(ev.Sports.Teams) != 2 {
			t.Fatalf("len(Teams) = %d, want 2", len(ev.Sports.Teams))
		}
		if *ev.Sports.Teams[0].Ordering != TeamOrderingHome || *ev.Sports.Teams[1].Ordering != TeamOrderingAway {
			t.Fatalf("team orderings mismatch: %v / %v", ev.Sports.Teams[0].Ordering, ev.Sports.Teams[1].Ordering)
		}
	})

	t.Run("keyset_response_decodes_items_and_cursor", func(t *testing.T) {
		resp, err := ParseListEventsKeysetResponse([]byte(`{
			"events": [{"id": "100", "version": "v1"}],
			"next_cursor": "next-abc"
		}`))
		if err != nil {
			t.Fatalf("ParseListEventsKeysetResponse error: %v", err)
		}
		if len(resp.Items) != 1 || resp.Items[0].Id != "100" {
			t.Fatalf("Items = %+v", resp.Items)
		}
		if resp.NextCursor == nil || *resp.NextCursor != "next-abc" {
			t.Fatalf("NextCursor = %v", resp.NextCursor)
		}
	})
}
