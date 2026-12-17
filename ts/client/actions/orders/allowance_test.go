package orders

import (
	"context"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

func TestResolveBalanceAllowanceAssetType(t *testing.T) {
	// Source: packages/client/src/actions/orders/orders.test.ts:25-43.
	ctfTokenID := bindings.ClobAssetId(new(big.Int).Lsh(big.NewInt(1), 40).String())
	v2PosID := bindings.ClobAssetId(new(big.Int).Lsh(big.NewInt(1), 248).String())

	if clob.AssetTypeConditionalV2 != "CONDITIONAL-V2" {
		t.Fatalf("AssetTypeConditionalV2 = %q, want CONDITIONAL-V2", clob.AssetTypeConditionalV2)
	}

	cases := []struct {
		side    bindings.OrderSide
		assetID bindings.ClobAssetId
		want    clob.AssetType
	}{
		{bindings.OrderSideBuy, ctfTokenID, clob.AssetTypeCollateral},
		{bindings.OrderSideBuy, v2PosID, clob.AssetTypeCollateral},
		{bindings.OrderSideSell, ctfTokenID, clob.AssetTypeConditional},
		{bindings.OrderSideSell, v2PosID, clob.AssetTypeConditionalV2},
	}
	for _, tc := range cases {
		got := ResolveBalanceAllowanceAssetType(tc.side, tc.assetID)
		if got != tc.want {
			t.Fatalf("ResolveBalanceAllowanceAssetType(%s, %s) = %q, want %q", tc.side, tc.assetID, got, tc.want)
		}
		if err := got.Validate(); err != nil {
			t.Fatalf("invalid AssetType %q: %v", got, err)
		}
	}
}

func TestResolveCurrentAllowance(t *testing.T) {
	// Source: packages/client/src/actions/orders/allowance.ts:29-61.
	const spenderMixed = types.EvmAddress("0xE111180000d2663C0091e4f400237545B87B996B")
	const spenderLower = "0xe111180000d2663c0091e4f400237545b87b996b"
	v2PosID := bindings.ClobAssetId(new(big.Int).Lsh(big.NewInt(1), 248).String())

	var lastQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"balance":"100","allowances":{"` + spenderLower + `":"42000000"}}`))
	}))
	defer srv.Close()

	clobURL := srv.URL
	env := client.ForkEnvironmentConfig(client.EnvironmentConfigFork{
		Name: "test",
		Clob: &client.ClobEndpointsFork{Rest: &clobURL},
	})
	pub := client.NewPublicClient(client.PublicClientOptions{
		Environment: &env,
		Now:         func() time.Time { return time.Unix(1700000000, 0) },
	})
	signerAddr := types.EvmAddress("0x0000000000000000000000000000000000000001")
	sc := pub.NewSecureClient(
		clob.ApiKeyCreds{Key: "k", Secret: "dGVzdA==", Passphrase: "p"},
		client.ResolveAccountIdentity(pub.Environment(), signerAddr, signerAddr),
		nil,
	)

	// SELL V2 sends CONDITIONAL-V2 + token_id and matches spender case-insensitively.
	got, err := ResolveCurrentAllowance(context.Background(), sc, ResolveCurrentAllowanceParams{
		AssetId:        v2PosID,
		SpenderAddress: spenderMixed,
		Side:           bindings.OrderSideSell,
	})
	if err != nil || got.Cmp(big.NewInt(42_000_000)) != 0 {
		t.Fatalf("ResolveCurrentAllowance(SELL V2) = (%v, %v), want 42000000", got, err)
	}
	wantQuery := "asset_type=CONDITIONAL-V2&signature_type=0&token_id=" + string(v2PosID)
	if lastQuery != wantQuery {
		t.Fatalf("SELL V2 query = %q, want %q", lastQuery, wantQuery)
	}

	// BUY omits token_id and queries COLLATERAL.
	got, err = ResolveCurrentAllowance(context.Background(), sc, ResolveCurrentAllowanceParams{
		AssetId:        v2PosID,
		SpenderAddress: types.EvmAddress("0x0000000000000000000000000000000000000099"),
		Side:           bindings.OrderSideBuy,
	})
	if err != nil || got.Sign() != 0 {
		t.Fatalf("ResolveCurrentAllowance(BUY missing spender) = (%v, %v), want 0", got, err)
	}
	if lastQuery != "asset_type=COLLATERAL&signature_type=0" {
		t.Fatalf("BUY query = %q", lastQuery)
	}
}
