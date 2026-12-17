package orders

import (
	"errors"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/client"
)

func TestResolveOrderAsset(t *testing.T) {
	// Source: packages/client/src/actions/orders/asset.ts (:1-14) & bindings/src/shared.ts (:562-564):
	// ClobAssetIdSchema accepts any string; AssetIdOrderAssetSchema / TokenIdOrderAssetSchema enforce mutual exclusivity.
	id, err := ResolveOrderAsset("12345", "")
	if err != nil || string(id) != "12345" {
		t.Fatalf("ResolveOrderAsset(assetId) = (%q, %v)", id, err)
	}
	id, err = ResolveOrderAsset("", "67890")
	if err != nil || string(id) != "67890" {
		t.Fatalf("ResolveOrderAsset(tokenId) = (%q, %v)", id, err)
	}
	for _, tc := range [][2]string{{"", ""}, {"12345", "67890"}} {
		_, err := ResolveOrderAsset(tc[0], tc[1])
		var userErr *client.UserInputError
		if !errors.As(err, &userErr) {
			t.Fatalf("ResolveOrderAsset(%q, %q) expected UserInputError, got %v", tc[0], tc[1], err)
		}
	}
}
