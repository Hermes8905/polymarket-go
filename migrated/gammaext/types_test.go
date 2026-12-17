package gammaext

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/shopspring/decimal"
)

func TestDecodeStringList(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     json.RawMessage
		want    []string
		wantErr bool
	}{
		{
			name: "string_encoded_strings",
			raw:  json.RawMessage(`"[\"Yes\",\"No\"]"`),
			want: []string{"Yes", "No"},
		},
		{
			name: "string_encoded_numbers",
			raw:  json.RawMessage(`"[0.0035, 0.9965]"`),
			want: []string{"0.0035", "0.9965"},
		},
		{
			name: "native_array_strings",
			raw:  json.RawMessage(`["Yes","No"]`),
			want: []string{"Yes", "No"},
		},
		{
			name: "native_array_numbers",
			raw:  json.RawMessage(`[0.0035, 0.9965]`),
			want: []string{"0.0035", "0.9965"},
		},
		{
			name: "empty_array",
			raw:  json.RawMessage(`[]`),
			want: []string{},
		},
		{
			name: "string_encoded_empty_array",
			raw:  json.RawMessage(`"[]"`),
			want: []string{},
		},
		{
			name: "absent",
			raw:  nil,
			want: nil,
		},
		{
			name: "null",
			raw:  json.RawMessage(`null`),
			want: nil,
		},
		{
			name: "string_encoded_null",
			raw:  json.RawMessage(`"null"`),
			want: nil,
		},
		{
			name: "empty_string",
			raw:  json.RawMessage(`""`),
			want: nil,
		},
		{
			name:    "plain_non_array_string_rejected",
			raw:     json.RawMessage(`"Yes"`),
			wantErr: true,
		},
		{
			name:    "object_rejected",
			raw:     json.RawMessage(`{"a":1}`),
			wantErr: true,
		},
		{
			name:    "bool_element_rejected",
			raw:     json.RawMessage(`[true]`),
			wantErr: true,
		},
		{
			name:    "null_element_rejected",
			raw:     json.RawMessage(`[null]`),
			wantErr: true,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := decodeStringList(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("decodeStringList(%s) = %#v, want error", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("decodeStringList(%s) unexpected error: %v", tc.raw, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("decodeStringList(%s) = %#v, want %#v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestMarketsRequest_ClosedJSON(t *testing.T) {
	t.Parallel()

	boolPtr := func(v bool) *bool { return &v }
	tests := []struct {
		name string
		req  MarketsRequest
		want string
	}{
		{
			name: "omitted_when_nil",
			req:  MarketsRequest{ID: []string{"1"}},
			want: `{"id":["1"]}`,
		},
		{
			name: "closed_true",
			req:  MarketsRequest{ID: []string{"1"}, Closed: boolPtr(true)},
			want: `{"closed":true,"id":["1"]}`,
		},
		{
			name: "closed_false",
			req:  MarketsRequest{ID: []string{"1"}, Closed: boolPtr(false)},
			want: `{"closed":false,"id":["1"]}`,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := json.Marshal(tc.req)
			if err != nil {
				t.Fatalf("json.Marshal: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("json = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestDecodeOptionalDecimal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     json.RawMessage
		want    string
		wantErr bool
	}{
		{"absent", nil, "0", false},
		{"null", json.RawMessage(`null`), "0", false},
		{"empty_string", json.RawMessage(`""`), "0", false},
		{"quoted_decimal", json.RawMessage(`"32789.81800000001"`), "32789.81800000001", false},
		{"bare_number", json.RawMessage(`679120.478939`), "679120.478939", false},
		{"invalid", json.RawMessage(`"abc"`), "", true},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := decodeOptionalDecimal(tc.raw)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && !got.Equal(decimal.RequireFromString(tc.want)) {
				t.Fatalf("got = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestDecodeOptionalString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     json.RawMessage
		want    string
		wantErr bool
	}{
		{"absent", nil, "", false},
		{"null", json.RawMessage(`null`), "", false},
		{"quoted_string", json.RawMessage(`"123.45"`), "123.45", false},
		{"bare_number", json.RawMessage(`98765.4321`), "98765.4321", false},
		{"bool_rejected", json.RawMessage(`true`), "", true},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := decodeOptionalString(tc.raw)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && got != tc.want {
				t.Fatalf("got = %q, want %q", got, tc.want)
			}
		})
	}
}
