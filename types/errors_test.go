package types

import (
	"errors"
	"fmt"
	"testing"
)

func TestPolymarketErrorAndInvariantError(t *testing.T) {
	inv := NewInvariantError("impossible state")
	if inv.PolymarketErrorName() != "InvariantError" {
		t.Fatalf("unexpected name: %q", inv.PolymarketErrorName())
	}
	if inv.Error() != "InvariantError: impossible state" {
		t.Fatalf("unexpected error string: %q", inv.Error())
	}
	if !IsPolymarketError(inv) {
		t.Fatal("expected IsPolymarketError(inv) to be true")
	}

	wrapped := fmt.Errorf("outer: %w", inv)
	if !IsPolymarketError(wrapped) {
		t.Fatal("expected IsPolymarketError(wrapped) to be true")
	}
	if IsPolymarketError(errors.New("plain error")) {
		t.Fatal("expected IsPolymarketError(plain) to be false")
	}
}
