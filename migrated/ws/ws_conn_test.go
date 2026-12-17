package ws

import (
	"encoding/json"
	"testing"
	"time"
)

func TestNormalizeTokenIDAndBackoff(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"0x10", "16"},
		{"0x477ec8b4501ead6270bf0a6d05b6af8bf8d6763b88ad8d52b88dfac747ab53b9", "32338220190071351435772801779725302244575775216413325951443816017994629993401"},
		{" 42 ", "42"},
		{"non-numeric", "non-numeric"},
	}
	for _, tc := range cases {
		if got := NormalizeTokenID(tc.in); got != tc.want {
			t.Errorf("NormalizeTokenID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	if got := nextWSBackoff(0, 30*time.Second); got != defaultWSInitialBackoff {
		t.Errorf("nextWSBackoff(0) = %v, want %v", got, defaultWSInitialBackoff)
	}
	if got := nextWSBackoff(20*time.Second, 30*time.Second); got != 30*time.Second {
		t.Errorf("nextWSBackoff(20s, 30s) = %v, want 30s", got)
	}

	if _, err := decodeFlexibleJSONString(json.RawMessage(`true`)); err == nil {
		t.Fatal("expected error for boolean JSON value")
	}
}
