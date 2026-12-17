package data

import (
	"encoding/json"
	"testing"
)

type testEnvelopeItem struct {
	ID string `json:"id"`
}

func parseTestEnvelopeItem(raw []byte) (testEnvelopeItem, error) {
	var item testEnvelopeItem
	if err := json.Unmarshal(raw, &item); err != nil {
		return testEnvelopeItem{}, err
	}
	return item, nil
}

func TestParseDataPage(t *testing.T) {
	t.Parallel()

	t.Run("continuing_page_with_cursor", func(t *testing.T) {
		t.Parallel()
		page, err := ParseDataPage([]byte(`{
			"data": [{"id":"a"},{"id":"b"}],
			"pagination": {"limit": 2, "offset": 0, "has_more": true, "next_cursor": "eyJkYXRhIjp7"}
		}`), parseTestEnvelopeItem)
		if err != nil {
			t.Fatalf("ParseDataPage() unexpected error: %v", err)
		}
		if len(page.Items) != 2 || page.Items[0].ID != "a" || page.Items[1].ID != "b" {
			t.Fatalf("unexpected items: %+v", page.Items)
		}
		if !page.HasMore || page.NextCursor == nil || string(*page.NextCursor) != "eyJkYXRhIjp7" {
			t.Fatalf("unexpected pagination state: hasMore=%v nextCursor=%v", page.HasMore, page.NextCursor)
		}
	})

	t.Run("final_page_null_cursor", func(t *testing.T) {
		t.Parallel()
		page, err := ParseDataPage([]byte(`{
			"data": [],
			"pagination": {"limit": 2, "offset": 4, "has_more": false, "next_cursor": null}
		}`), parseTestEnvelopeItem)
		if err != nil {
			t.Fatalf("ParseDataPage() unexpected error: %v", err)
		}
		if len(page.Items) != 0 || page.HasMore || page.NextCursor != nil {
			t.Fatalf("unexpected final page: %+v", page)
		}
	})

	inconsistent := []struct {
		name string
		body string
	}{
		{
			name: "has_more_true_with_null_cursor",
			body: `{"data":[],"pagination":{"limit":2,"offset":0,"has_more":true,"next_cursor":null}}`,
		},
		{
			name: "has_more_false_with_cursor",
			body: `{"data":[],"pagination":{"limit":2,"offset":0,"has_more":false,"next_cursor":"cur-1"}}`,
		},
		{
			name: "has_more_true_with_empty_cursor",
			body: `{"data":[],"pagination":{"limit":2,"offset":0,"has_more":true,"next_cursor":""}}`,
		},
		{
			name: "null_data_rejected",
			body: `{"data":null,"pagination":{"limit":2,"offset":0,"has_more":false,"next_cursor":null}}`,
		},
		{
			name: "missing_limit",
			body: `{"data":[],"pagination":{"offset":0,"has_more":false,"next_cursor":null}}`,
		},
		{
			name: "float_offset",
			body: `{"data":[],"pagination":{"limit":2,"offset":1.5,"has_more":false,"next_cursor":null}}`,
		},
	}
	for _, tc := range inconsistent {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseDataPage([]byte(tc.body), parseTestEnvelopeItem); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestParseDataEnvelope(t *testing.T) {
	t.Parallel()

	item, err := ParseDataEnvelope([]byte(`{"data":{"id":"a"}}`), parseTestEnvelopeItem)
	if err != nil {
		t.Fatalf("ParseDataEnvelope() unexpected error: %v", err)
	}
	if item.ID != "a" {
		t.Fatalf("item.ID = %q, want a", item.ID)
	}

	nullable, err := ParseDataEnvelope([]byte(`{"data":null}`), func(raw []byte) (*testEnvelopeItem, error) {
		if string(raw) == "null" {
			return nil, nil
		}
		v, err := parseTestEnvelopeItem(raw)
		if err != nil {
			return nil, err
		}
		return &v, nil
	})
	if err != nil || nullable != nil {
		t.Fatalf("nullable envelope = (%v, %v), want (nil, nil)", nullable, err)
	}
}
