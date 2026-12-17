package actions

import (
	"errors"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/client"
)

func TestExchangeAssetMutualExclusivity(t *testing.T) {
	// Source: packages/client/src/actions/exchange-asset.ts:8-40.
	if id, err := ResolveRequiredExchangeAsset("111", ""); err != nil || id != "111" {
		t.Fatalf("ResolveRequiredExchangeAsset(assetId) = (%q, %v)", id, err)
	}
	if id, err := ResolveRequiredExchangeAsset("", "222"); err != nil || id != "222" {
		t.Fatalf("ResolveRequiredExchangeAsset(tokenId) = (%q, %v)", id, err)
	}

	var userErr *client.UserInputError
	if _, err := ResolveRequiredExchangeAsset("", ""); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError when neither provided, got %v", err)
	}
	if _, err := ResolveRequiredExchangeAsset("111", "222"); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError when both provided, got %v", err)
	}

	if id, err := ResolveOptionalExchangeAsset("", ""); err != nil || id != nil {
		t.Fatalf("ResolveOptionalExchangeAsset(empty) = (%v, %v), want (nil, nil)", id, err)
	}
	if id, err := ResolveOptionalExchangeAsset("111", ""); err != nil || id == nil || *id != "111" {
		t.Fatalf("ResolveOptionalExchangeAsset(assetId) = (%v, %v)", id, err)
	}
	if id, err := ResolveOptionalExchangeAsset("", "222"); err != nil || id == nil || *id != "222" {
		t.Fatalf("ResolveOptionalExchangeAsset(tokenId) = (%v, %v)", id, err)
	}
	if _, err := ResolveOptionalExchangeAsset("111", "222"); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError for optional both provided, got %v", err)
	}
}
