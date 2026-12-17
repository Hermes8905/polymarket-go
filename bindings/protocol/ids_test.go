package protocol

import (
	"fmt"
	"math/big"
	"testing"
)

// buildDirectional32 constructs a 32-byte directional position-ID hex value for testing:
// top byte (248..255): moduleID
// bits 104..119: bucketCount
// bits 40..103: reserved
// bits 8..23: conditionIndex
// bits 0..7: outcomeByte
func buildDirectional32(moduleID uint8, bucketCount uint16, reserved uint64, conditionIndex uint16, outcomeByte uint8) string {
	v := new(big.Int)
	v.Or(v, new(big.Int).Lsh(big.NewInt(int64(moduleID)), 248))
	v.Or(v, new(big.Int).Lsh(big.NewInt(int64(bucketCount)), 104))
	v.Or(v, new(big.Int).Lsh(new(big.Int).SetUint64(reserved), 40))
	v.Or(v, new(big.Int).Lsh(big.NewInt(int64(conditionIndex)), 8))
	v.Or(v, big.NewInt(int64(outcomeByte)))
	return fmt.Sprintf("0x%064x", v)
}

func TestParseDirectionalEventId(t *testing.T) {
	padded := buildDirectional32(4, 5, 0, 0, 0)
	canonical := padded[:60]

	tests := []struct {
		name    string
		input   string
		want    DirectionalEventId
		wantErr bool
	}{
		{name: "canonical bytes29", input: canonical, want: DirectionalEventId(canonical)},
		{name: "zero-padded bytes32", input: padded, want: DirectionalEventId(canonical)},
		{name: "non-zero trailing bytes", input: buildDirectional32(4, 5, 0, 1, 0), wantErr: true},
		{name: "wrong module id", input: buildDirectional32(2, 5, 0, 0, 0), wantErr: true},
		{name: "non-zero reserved bits", input: buildDirectional32(4, 5, 1, 0, 0), wantErr: true},
		{name: "bucket count too small", input: buildDirectional32(4, 1, 0, 0, 0), wantErr: true},
		{name: "bucket count too large", input: buildDirectional32(4, 0x8000, 0, 0, 0), wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseDirectionalEventId(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %s, got %s", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestParseDirectionalConditionId(t *testing.T) {
	validBucket := buildDirectional32(4, 5, 0, 5, 0)
	validVoid := buildDirectional32(4, 5, 0, 0, 0)
	validThreshold := buildDirectional32(4, 5, 0, 0x8000|4, 0)

	tests := []struct {
		name    string
		input   string
		wantOK  bool
		wantLen int
	}{
		{name: "bucket bytes31", input: validBucket[:64], wantOK: true, wantLen: 64},
		{name: "bucket padded bytes32", input: validBucket, wantOK: true, wantLen: 64},
		{name: "void condition", input: validVoid[:64], wantOK: true, wantLen: 64},
		{name: "threshold line 4 of 5", input: validThreshold[:64], wantOK: true, wantLen: 64},
		{name: "non-zero outcome byte rejected", input: buildDirectional32(4, 5, 0, 1, 1), wantOK: false},
		{name: "bucket index exceeds count", input: buildDirectional32(4, 5, 0, 6, 0)[:64], wantOK: false},
		{name: "threshold line 0 rejected", input: buildDirectional32(4, 5, 0, 0x8000, 0)[:64], wantOK: false},
		{name: "threshold line equals bucketCount rejected", input: buildDirectional32(4, 5, 0, 0x8000|5, 0)[:64], wantOK: false},
		{name: "non-directional module", input: buildDirectional32(2, 5, 0, 1, 0)[:64], wantOK: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseDirectionalConditionId(tc.input)
			if IsDirectionalConditionId(tc.input) != tc.wantOK {
				t.Fatalf("IsDirectionalConditionId(%s) = %v, want %v", tc.input, !tc.wantOK, tc.wantOK)
			}
			if !tc.wantOK {
				if err == nil {
					t.Fatalf("expected error for %s, got %s", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != tc.wantLen {
				t.Fatalf("len(got) = %d, want %d", len(got), tc.wantLen)
			}
		})
	}
}
