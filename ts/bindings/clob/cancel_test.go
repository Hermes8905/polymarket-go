package clob

import (
	"encoding/json"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

func TestCancelOrdersResponse(t *testing.T) {
	tests := []struct {
		name            string
		input           string
		wantErr         bool
		wantCanceled    int
		wantNotCanceled map[bindings.OrderId]string
	}{
		{
			name:         "full payload",
			input:        `{"canceled":["o1","o2"],"not_canceled":{"o3":"already matched"}}`,
			wantCanceled: 2,
			wantNotCanceled: map[bindings.OrderId]string{
				"o3": "already matched",
			},
		},
		{
			name:            "missing not_canceled tolerated",
			input:           `{"canceled":["o1"]}`,
			wantCanceled:    1,
			wantNotCanceled: map[bindings.OrderId]string{},
		},
		{
			name:            "missing canceled and null not_canceled tolerated",
			input:           `{"not_canceled":null}`,
			wantCanceled:    0,
			wantNotCanceled: map[bindings.OrderId]string{},
		},
		{
			name:            "empty object tolerated with non-nil slices and maps",
			input:           `{}`,
			wantCanceled:    0,
			wantNotCanceled: map[bindings.OrderId]string{},
		},
		{
			name:    "invalid canceled type rejected",
			input:   `{"canceled":"o1","not_canceled":{}}`,
			wantErr: true,
		},
		{
			name:    "invalid not_canceled type rejected",
			input:   `{"canceled":[],"not_canceled":["bad"]}`,
			wantErr: true,
		},
		{
			name:    "null root rejected",
			input:   `null`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var resp CancelOrdersResponse
			err := json.Unmarshal([]byte(tc.input), &resp)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %s, got %+v", tc.input, resp)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if resp.Canceled == nil || len(resp.Canceled) != tc.wantCanceled {
				t.Fatalf("Canceled = %#v, want len %d", resp.Canceled, tc.wantCanceled)
			}
			if resp.NotCanceled == nil || len(resp.NotCanceled) != len(tc.wantNotCanceled) {
				t.Fatalf("NotCanceled = %#v, want %#v", resp.NotCanceled, tc.wantNotCanceled)
			}
			for k, wantV := range tc.wantNotCanceled {
				if resp.NotCanceled[k] != wantV {
					t.Fatalf("NotCanceled[%q] = %q, want %q", k, resp.NotCanceled[k], wantV)
				}
			}
		})
	}
}
