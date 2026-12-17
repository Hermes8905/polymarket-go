package client

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/protocol"
)

// Fixture from packages/client/src/protocol.test.ts:18-20.
const testComboConditionID = bindings.ComboConditionId("0x032def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000")

func makeV2Position(moduleID, marker, outcome byte) bindings.PositionId {
	var b [32]byte
	b[0] = moduleID
	b[30] = marker
	b[31] = outcome
	v := new(big.Int).SetBytes(b[:])
	return bindings.ToPositionId(v.String())
}

func makeLegPosition(marker, outcome byte) bindings.PositionId {
	return makeV2Position(1, marker, outcome)
}

func positionConditionIDHex(posID bindings.PositionId) string {
	v, ok := new(big.Int).SetString(string(posID), 10)
	if !ok {
		panic("invalid position id")
	}
	h := padUint256Hex(v)
	return "0x" + h[:len(h)-2]
}

func makeComboPosition(condID bindings.ComboConditionId, outcome byte) bindings.PositionId {
	v, err := parseJSBigInt(fmt.Sprintf("%s%02x", string(condID), outcome))
	if err != nil {
		panic(err)
	}
	return bindings.ToPositionId(v.String())
}

func TestV2ReservedBitsMaskAndIsV2PositionID(t *testing.T) {
	// Source: packages/client/src/protocol.ts:26,144-150 & protocol.test.ts:23-43.
	mask := V2ReservedBitsMask()
	wantMaskHex := "00000000000000000000000000000000000000ffffffffffffffff0000000000"
	if gotHex := padUint256Hex(mask); gotHex != wantMaskHex {
		t.Fatalf("V2ReservedBitsMask = %s, want %s", gotHex, wantMaskHex)
	}

	posID := makeV2Position(1, 7, 1)
	posInt, _ := new(big.Int).SetString(string(posID), 10)
	bit40 := new(big.Int).Lsh(big.NewInt(1), 40)
	bit103 := new(big.Int).Lsh(big.NewInt(1), 103)
	bit39 := new(big.Int).Lsh(big.NewInt(1), 39)
	bit104 := new(big.Int).Lsh(big.NewInt(1), 104)

	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{name: "v2 position ID", input: string(posID), want: true},
		{name: "v2 position ID hex form", input: "0x01a1b2c3d4e5f60718293a4b5c6d7e8f10000000000000000000000000000100", want: true},
		{name: "realistic 256-bit CTF token ID", input: "70699496133902294703493293706634699144393664149155371031977113684573861485244", want: false},
		{name: "bit 39 set (below reserved)", input: new(big.Int).Or(posInt, bit39).String(), want: true},
		{name: "bit 104 set (above reserved)", input: new(big.Int).Or(posInt, bit104).String(), want: true},
		{name: "bit 40 set (reserved low edge)", input: new(big.Int).Or(posInt, bit40).String(), want: false},
		{name: "bit 103 set (reserved high edge)", input: new(big.Int).Or(posInt, bit103).String(), want: false},
		{name: "empty string", input: "", want: false},
		{name: "whitespace only", input: "  ", want: false},
		{name: "negative", input: "-1", want: false},
		{name: "non-numeric", input: "invalid", want: false},
		{name: "overflow uint256", input: new(big.Int).Lsh(big.NewInt(1), 256).String(), want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsV2PositionID(bindings.ToTokenId(tc.input)); got != tc.want {
				t.Fatalf("IsV2PositionID(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestCanonicalizeComboLegs(t *testing.T) {
	// Source: packages/client/src/protocol.test.ts:45-63.
	t.Run("sorts unordered legs", func(t *testing.T) {
		legs, err := CanonicalizeComboLegs([]bindings.PositionId{
			makeLegPosition(2, 1),
			makeLegPosition(1, 0),
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(legs) != 2 ||
			legs[0].String() != string(makeLegPosition(1, 0)) ||
			legs[1].String() != string(makeLegPosition(2, 1)) {
			t.Fatalf("unexpected sorted legs: %v", legs)
		}
	})

	t.Run("rejects both outcomes for same condition", func(t *testing.T) {
		_, err := CanonicalizeComboLegs([]bindings.PositionId{
			makeLegPosition(1, 0),
			makeLegPosition(1, 1),
		})
		var userErr *UserInputError
		if !errors.As(err, &userErr) || !strings.Contains(err.Error(), "both outcomes") {
			t.Fatalf("expected UserInputError mentioning 'both outcomes', got %v", err)
		}
	})

	t.Run("rejects duplicate position IDs", func(t *testing.T) {
		_, err := CanonicalizeComboLegs([]bindings.PositionId{
			makeLegPosition(1, 0),
			makeLegPosition(1, 0),
		})
		var userErr *UserInputError
		if !errors.As(err, &userErr) || !strings.Contains(err.Error(), "duplicate") {
			t.Fatalf("expected UserInputError mentioning 'duplicate', got %v", err)
		}
	})

	t.Run("rejects empty legs", func(t *testing.T) {
		_, err := CanonicalizeComboLegs(nil)
		var userErr *UserInputError
		if !errors.As(err, &userErr) {
			t.Fatalf("expected UserInputError, got %v", err)
		}
	})

	t.Run("accepts neg-risk module 2 leg and rejects combo module 3 or >50 legs", func(t *testing.T) {
		negLeg := makeV2Position(2, 3, 1)
		legs, err := CanonicalizeComboLegs([]bindings.PositionId{negLeg, makeLegPosition(1, 0)})
		if err != nil || len(legs) != 2 {
			t.Fatalf("neg-risk leg rejected: legs=%v err=%v", legs, err)
		}

		// Combo leg (module 3) is invalid as a combo input leg.
		var userErr *UserInputError
		if _, err := CanonicalizeComboLegs([]bindings.PositionId{makeV2Position(3, 1, 0)}); !errors.As(err, &userErr) {
			t.Fatalf("expected UserInputError for module 3 leg, got %v", err)
		}

		// Exceeding maxComboLegs (50) is rejected.
		tooMany := make([]bindings.PositionId, 51)
		for i := range tooMany {
			tooMany[i] = makeLegPosition(byte(i+1), 0)
		}
		if _, err := CanonicalizeComboLegs(tooMany); !errors.As(err, &userErr) {
			t.Fatalf("expected UserInputError for 51 legs, got %v", err)
		}
	})
}

func TestDeriveComboPositionContext(t *testing.T) {
	// Source: packages/client/src/protocol.test.ts:65-86.
	leg1, _ := new(big.Int).SetString(string(makeLegPosition(1, 0)), 10)
	leg2, _ := new(big.Int).SetString(string(makeLegPosition(2, 1)), 10)

	ctx, err := DeriveComboPositionContext(CanonicalComboLegs{leg1, leg2})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ctx.ConditionID != testComboConditionID {
		t.Fatalf("ConditionID = %s, want %s", ctx.ConditionID, testComboConditionID)
	}
	wantYes := makeComboPosition(testComboConditionID, 0)
	wantNo := makeComboPosition(testComboConditionID, 1)
	if ctx.PositionIDs[0] != wantYes || ctx.PositionIDs[1] != wantNo {
		t.Fatalf("PositionIDs = %v, want [%s, %s]", ctx.PositionIDs, wantYes, wantNo)
	}

	// Source: packages/client/src/protocol.test.ts:81-85 (normalizes combo condition ID wire forms).
	for _, wireForm := range []string{
		string(testComboConditionID),
		string(testComboConditionID) + "00",
		string(testComboConditionID) + "01",
	} {
		got, err := bindings.ToComboConditionId(wireForm)
		if err != nil || got != testComboConditionID {
			t.Fatalf("ToComboConditionId(%q) = (%q, %v), want %q", wireForm, got, err, testComboConditionID)
		}
	}
}

func TestDecodeV2OutcomePositionID(t *testing.T) {
	// Source: packages/client/src/protocol.test.ts:88-120.
	for _, mod := range []byte{1, 2, 3} {
		posID := makeV2Position(mod, 7, 1)
		decoded, err := DecodeV2OutcomePositionID(posID)
		if err != nil {
			t.Fatalf("module %d unexpected error: %v", mod, err)
		}
		wantCond := bindings.ConditionId(positionConditionIDHex(posID))
		if decoded.ConditionID != wantCond || decoded.OutcomeIndex != 1 {
			t.Fatalf("module %d decoded = %+v, want (%s, 1)", mod, decoded, wantCond)
		}
	}

	t.Run("decodes combo position ID", func(t *testing.T) {
		posID := makeComboPosition(testComboConditionID, 1)
		decoded, err := DecodeV2OutcomePositionID(posID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if string(decoded.ConditionID) != string(testComboConditionID) || decoded.OutcomeIndex != 1 {
			t.Fatalf("decoded = %+v, want (%s, 1)", decoded, testComboConditionID)
		}
	})

	t.Run("rejects unsupported protocol module", func(t *testing.T) {
		_, err := DecodeV2OutcomePositionID(makeV2Position(5, 1, 0))
		var userErr *UserInputError
		if !errors.As(err, &userErr) || !strings.Contains(err.Error(), "supported protocol v2 module") {
			t.Fatalf("expected UserInputError for unsupported module, got %v", err)
		}
	})

	t.Run("rejects non-binary outcome", func(t *testing.T) {
		_, err := DecodeV2OutcomePositionID(makeComboPosition(testComboConditionID, 2))
		var userErr *UserInputError
		if !errors.As(err, &userErr) || !strings.Contains(err.Error(), "YES/NO") {
			t.Fatalf("expected UserInputError for non-binary outcome, got %v", err)
		}
	})
}

func TestDirectionalPositionHelpers(t *testing.T) {
	// Construct a valid directional event ID (module=4, bucketCount=5 at bits 104..119, reserved bits 40..103 zero).
	// Layout of 32-byte position ID: byte 0 = 0x04; bytes 1..16 = hash; bytes 17..18 = bucketCount (0x0005);
	// bytes 19..26 = 8 zero bytes (64 reserved bits 40..103); bytes 27..28 = 2 bytes event tail (0x0000);
	// bytes 29..30 = condition descriptor; byte 31 = outcome (0 or 1).
	var b [29]byte
	b[0] = 0x04
	b[1] = 0xaa
	b[17] = 0x00
	b[18] = 0x05 // 5 buckets
	eventID, err := protocol.ParseDirectionalEventId("0x" + hex.EncodeToString(b[:]))
	if err != nil {
		t.Fatalf("ParseDirectionalEventId error: %v", err)
	}

	// Bucket 2 YES
	bucketPos, err := DeriveBucketYesPositionID(eventID, 2)
	if err != nil {
		t.Fatalf("DeriveBucketYesPositionID error: %v", err)
	}
	if !IsDirectionalPositionID(string(bucketPos)) {
		t.Fatalf("expected bucketPos to be directional")
	}
	decodedBucket, err := DecodeDirectionalPositionID(bucketPos)
	if err != nil {
		t.Fatalf("DecodeDirectionalPositionID error: %v", err)
	}
	if decodedBucket.EventID != eventID || decodedBucket.Line != nil || decodedBucket.OutcomeIndex != 0 {
		t.Fatalf("unexpected decoded bucket: %+v", decodedBucket)
	}

	// Threshold line 3 (0x8003) BELOW (outcome 1)
	threshCond, err := bindings.ToConditionId(string(eventID) + "8003")
	if err != nil {
		t.Fatalf("ToConditionId: %v", err)
	}
	threshPos, err := DeriveOutcomePositionID(threshCond, 1)
	if err != nil {
		t.Fatalf("DeriveOutcomePositionID: %v", err)
	}
	decodedThresh, err := DecodeDirectionalPositionID(threshPos)
	if err != nil {
		t.Fatalf("DecodeDirectionalPositionID threshold error: %v", err)
	}
	if decodedThresh.Line == nil || *decodedThresh.Line != 3 || decodedThresh.OutcomeIndex != 1 {
		t.Fatalf("unexpected decoded threshold: %+v", decodedThresh)
	}
}
