package clob

import (
	"encoding/json"
	"testing"
)

func TestSignatureTypeAndPagination(t *testing.T) {
	if EndCursor != "LTE=" {
		t.Fatalf("EndCursor = %q, want LTE=", EndCursor)
	}

	valid := []struct {
		raw  string
		want SignatureType
	}{
		{"0", SignatureTypeEOA},
		{"1", SignatureTypePolyProxy},
		{"2", SignatureTypePolyGnosisSafe},
		{"3", SignatureTypePoly1271},
	}
	for _, tc := range valid {
		var st SignatureType
		if err := json.Unmarshal([]byte(tc.raw), &st); err != nil {
			t.Fatalf("Unmarshal(%s) failed: %v", tc.raw, err)
		}
		if st != tc.want || !st.IsValid() {
			t.Fatalf("got %d, want %d", st, tc.want)
		}
	}

	for _, bad := range []string{"-1", "4", "1.5", `"0"`, `null`} {
		var st SignatureType
		if err := json.Unmarshal([]byte(bad), &st); err == nil {
			t.Fatalf("expected invalid SignatureType %s to fail", bad)
		}
	}
}
