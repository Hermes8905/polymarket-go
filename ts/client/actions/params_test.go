package actions

import (
	"errors"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

func TestParamsSnakeCaseAndSearchParams(t *testing.T) {
	// Expected values derived manually from packages/client/src/actions/params.ts:23-63,130-205.
	if got := ToSnakeCase("makerAddress"); got != "maker_address" {
		t.Fatalf("ToSnakeCase(makerAddress) = %q, want maker_address", got)
	}
	if got := ToSnakeCase("minVolume24hr"); got != "min_volume24hr" {
		t.Fatalf("ToSnakeCase(minVolume24hr) = %q, want min_volume24hr", got)
	}

	explicit := ToSearchParams(
		map[string]any{
			"pageSize": 10,
			"version":  []string{"v1", "v2"},
			"omitted":  (*string)(nil),
		},
		SearchParamMappings{
			"pageSize": "limit",
			"version":  "version",
			"omitted":  "omitted",
		},
	)
	if explicit.Get("limit") != "10" {
		t.Fatalf("limit = %q, want 10", explicit.Get("limit"))
	}
	versions := explicit["version"]
	if len(versions) != 2 || versions[0] != "v1" || versions[1] != "v2" {
		t.Fatalf("version = %v, want [v1 v2]", versions)
	}
	if explicit.Has("omitted") {
		t.Fatalf("expected omitted nil pointer to be skipped")
	}

	snake := ToSnakeCaseSearchParams(
		map[string]any{
			"assetId":   "123",
			"pageSize":  50,
			"tagIds":    []int{1, 2},
			"ascending": true,
		},
		SnakeCase(map[string]string{
			"pageSize": "limit",
			"tagIds":   "tag_id",
		}),
	)
	if snake.Get("asset_id") != "123" || snake.Get("limit") != "50" || snake.Get("ascending") != "true" {
		t.Fatalf("unexpected snake params: %v", snake)
	}
	if got := snake["tag_id"]; len(got) != 2 || got[0] != "1" || got[1] != "2" {
		t.Fatalf("tag_id = %v, want [1 2]", got)
	}

	// Data endpoints use comma-separated arrays (params.ts:130-154).
	dataParams := ToDataSearchParams(map[string]any{
		"eventId":   []string{"10", "20"},
		"minValue":  1.5,
		"isCurrent": false,
	})
	if dataParams.Get("event_id") != "10,20" || dataParams.Get("min_value") != "1.5" || dataParams.Get("is_current") != "false" {
		t.Fatalf("unexpected data params: %v", dataParams)
	}
}

func TestParamsTimeWindowEventIdAndDistinctIdList(t *testing.T) {
	// Expected values derived from packages/client/src/actions/params.ts:69-125.
	full, err := NormalizeTimeWindow(TimeWindow{Full: true})
	if err != nil || full.Start == nil || *full.Start != 1 || full.End != nil {
		t.Fatalf("NormalizeTimeWindow(full) = (%+v, %v), want start=1", full, err)
	}

	start, end := int64(200), int64(100)
	if _, err := NormalizeTimeWindow(TimeWindow{Start: &start, End: &end}); err == nil {
		t.Fatalf("expected error when end < start")
	}

	// End == 0 means unbounded on wire (params.ts:91-95).
	zero := int64(0)
	unbounded, err := NormalizeTimeWindow(TimeWindow{Start: &start, End: &zero})
	if err != nil || unbounded.End == nil || *unbounded.End != 0 {
		t.Fatalf("NormalizeTimeWindow(end=0) = (%+v, %v), want end=0 allowed", unbounded, err)
	}

	sec, err := EpochSecondsFromTime(time.UnixMilli(1700000000999))
	if err != nil || sec != 1700000000 {
		t.Fatalf("EpochSecondsFromTime = (%d, %v), want 1700000000", sec, err)
	}

	if id, err := ParsePositiveInt32EventId("2147483647"); err != nil || id != "2147483647" {
		t.Fatalf("ParsePositiveInt32EventId(max int32) = (%q, %v)", id, err)
	}
	for _, bad := range []string{"0", "-1", "01", "2147483648", "abc"} {
		if _, err := ParsePositiveInt32EventId(bad); err == nil {
			t.Fatalf("expected error for invalid int32 event ID %q", bad)
		}
	}

	// Case-insensitive deduplication keeping first-seen casing, capping distinct count at max.
	deduped, err := DistinctIdList(
		[]string{"0xAbCd", "0xabcd", "0xABCD", "0x1234"},
		func(s string) (bindings.EventId, error) { return bindings.ToEventId(s), nil },
		2,
	)
	if err != nil {
		t.Fatalf("DistinctIdList unexpected error: %v", err)
	}
	if len(deduped) != 2 || deduped[0] != "0xAbCd" || deduped[1] != "0x1234" {
		t.Fatalf("DistinctIdList = %v, want [0xAbCd 0x1234]", deduped)
	}
	var userErr *client.UserInputError
	if _, err := DistinctIdList(
		[]string{"a", "b", "c"},
		func(s string) (bindings.EventId, error) { return bindings.ToEventId(s), nil },
		2,
	); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError when exceeding max distinct ids, got %v", err)
	}
}
