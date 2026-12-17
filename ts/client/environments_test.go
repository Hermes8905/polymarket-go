package client

import (
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/types"
	"github.com/ethereum/go-ethereum/common"
)

func TestProductionEnvironmentConstants(t *testing.T) {
	// Source: packages/client/src/environments.ts:129-232 (character-by-character verification).
	env := Production()

	if env.Name != "production" {
		t.Fatalf("Name = %q, want production", env.Name)
	}
	if env.ChainID != 137 {
		t.Fatalf("ChainID = %d, want 137", env.ChainID)
	}
	if env.RPC != "https://polygon.drpc.org" {
		t.Fatalf("RPC = %q, want https://polygon.drpc.org", env.RPC)
	}

	addressChecks := []struct {
		name string
		got  types.EvmAddress
		want string
	}{
		{"depositWalletFactory", env.WalletDerivation.DepositWalletFactory, "0x00000000000Fb5C9ADea0298D729A0CB3823Cc07"},
		{"depositWalletBeacon", env.WalletDerivation.DepositWalletBeacon, "0x7A18EDfe055488A3128f01F563e5B479D92ffc3a"},
		{"depositWalletImplementation", env.WalletDerivation.DepositWalletImplementation, "0x58CA52ebe0DadfdF531Cde7062e76746de4Db1eB"},
		{"proxyFactory", env.WalletDerivation.ProxyFactory, "0xaB45c5A4B0c941a2F231C04C3f49182e1A254052"},
		{"proxyImplementation", env.WalletDerivation.ProxyImplementation, "0x44e999d5c2F66Ef0861317f9A4805AC2e90aEB4f"},
		{"safeFactory", env.WalletDerivation.SafeFactory, "0xaacFeEa03eb1561C4e67d661e40682Bd20E3541b"},
		{"collateralToken", env.Contracts.CollateralToken, "0xC011a7E12a19f7B1f670d46F03B03f3342E82DFB"},
		{"conditionalTokens", env.Contracts.ConditionalTokens, "0x4D97DCd97eC945f40cF65F87097ACe5EA0476045"},
		{"negRiskAdapter", env.Contracts.NegRiskAdapter, "0xd91E80cF2E7be2e162c6513ceD06f1dD0dA35296"},
		{"collateralAdapter", env.Contracts.CollateralAdapter, "0xAdA100Db00Ca00073811820692005400218FcE1f"},
		{"negRiskCollateralAdapter", env.Contracts.NegRiskCollateralAdapter, "0xadA2005600Dec949baf300f4C6120000bDB6eAab"},
		{"standardExchange", env.Contracts.StandardExchange, "0xE111180000d2663C0091e4f400237545B87B996B"},
		{"negRiskExchange", env.Contracts.NegRiskExchange, "0xe2222d279d744050d28e00520010520000310F59"},
		{"exchangeV3", env.Contracts.ExchangeV3, "0xe3333700cA9d93003F00f0F71f8515005F6c00Aa"},
		{"protocolV2Router", env.Contracts.ProtocolV2Router, "0x12121212006e4CD160D18e3f00711DA5c3372600"},
		{"binaryModule", env.Contracts.BinaryModule, "0x1000008dD9001B968442c1000017eaE6E0dA00Ba"},
		{"negRiskModule", env.Contracts.NegRiskModule, "0x200000900045e3B6259600682756002200028933"},
		{"combinatorialModule", env.Contracts.CombinatorialModule, "0x30000034706c7d8e12009dab006be20000c031a8"},
		{"positionManager", env.Contracts.PositionManager, "0x006F54F7f9A22e0000CC2AB60031000000ae9fEF"},
		{"autoRedeemOperator", env.Contracts.AutoRedeemOperator, "0xa1200000d0002264C9a1698e001292D00E1b00af"},
		{"safeMultisend", env.Contracts.SafeMultisend, "0xA238CBeb142c10Ef7Ad8442C6D1f9E89e07e7761"},
		{"relayHub", env.Contracts.RelayHub, "0xD216153c06E857cD7f72665E0aF1d7D82172F494"},
		{"perpsDepositContract", env.Contracts.PerpsDepositContract, "0xDCa4af75705dbB50f62437045afF9921947917d2"},
	}
	for _, tc := range addressChecks {
		if string(tc.got) != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
		if !common.IsHexAddress(string(tc.got)) {
			t.Errorf("%s = %q is not a valid EVM hex address", tc.name, tc.got)
		}
	}
	if env.Contracts.SafeMultisendCallOnly == nil || string(*env.Contracts.SafeMultisendCallOnly) != "0x40A2aCCbd92BCA938b02010E17A5b8929b49130D" {
		t.Errorf("safeMultisendCallOnly = %v, want 0x40A2aCCbd92BCA938b02010E17A5b8929b49130D", env.Contracts.SafeMultisendCallOnly)
	}
	if string(env.WalletDerivation.SafeInitCodeHash) != "0x2bce2127ff07fb632d16c8347c4ebf501f4841168bed00d9e6ef715ddb6fcecf" {
		t.Errorf("safeInitCodeHash = %q", env.WalletDerivation.SafeInitCodeHash)
	}

	urlChecks := []struct {
		name string
		got  string
		want string
	}{
		{"predictions.rest", env.Predictions.Rest, "https://api.defi.polymarket.com"},
		{"clob.rest", env.Clob.Rest, "https://clob.polymarket.com"},
		{"clob.market.ws", env.Clob.Market.WS, "wss://ws-subscriptions-clob.polymarket.com/ws/market"},
		{"clob.user.ws", env.Clob.User.WS, "wss://ws-subscriptions-clob.polymarket.com/ws/user"},
		{"relayer.rest", env.Relayer.Rest, "https://relayer-v2.polymarket.com"},
		{"gamma.rest", env.Gamma.Rest, "https://gamma-api.polymarket.com"},
		{"data.rest", env.Data.Rest, "https://data-api.polymarket.com"},
		{"combos.rest", env.Combos.Rest, "https://combos-rfq-api.polymarket.com"},
		{"combos.ws", env.Combos.WS, "wss://combos-rfq-gateway-quoter.polymarket.com/ws/rfq"},
		{"combos.builderGateway.rest", env.Combos.BuilderGateway.Rest, "https://combos-rfq-gateway-builder.polymarket.com"},
		{"combos.collateralReturn.rest", env.Combos.CollateralReturn.Rest, "https://combos-rfq-collateral-return.polymarket.com"},
		{"perps.rest", env.Perps.Rest, "https://api.perpetuals.polymarket.com"},
		{"perps.ws", env.Perps.WS, "wss://ws.perpetuals.polymarket.com/v1/ws"},
		{"realtime.ws", env.Realtime.WS, "wss://ws-live-v2.polymarket.com/ws"},
		{"sports.ws", env.Sports.WS, "wss://sports-api.polymarket.com/ws"},
	}
	for _, tc := range urlChecks {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
	if env.RelayerMaxPolls != 100 || env.RelayerPollFrequencyMs != 2000 {
		t.Errorf("relayer polling = (%d, %d), want (100, 2000)", env.RelayerMaxPolls, env.RelayerPollFrequencyMs)
	}
}

func TestPreproductionAndForkEnvironmentConfig(t *testing.T) {
	// Source: environments.ts:240-329 & clients.test.ts:234-265.
	preprod := Preproduction()
	if preprod.Name != "preproduction" ||
		preprod.Predictions.Rest != "https://api-defi-staging.polymarket.dev" ||
		preprod.Clob.Rest != "https://clob-preprod-int-v2.polymarket.com" ||
		preprod.Data.Rest != "https://data-api-preprod-int.polymarket.com" ||
		preprod.Gamma.Rest != "https://gamma-api-preprod-int.polymarket.com" ||
		preprod.Relayer.Rest != "https://relayer-v2-preprod-int.polymarket.com" ||
		preprod.ChainID != 137 {
		t.Fatalf("unexpected preproduction config: %+v", preprod)
	}

	base := ForkEnvironmentConfig(EnvironmentConfigFork{
		Name: "gateway-base",
		Predictions: &RestEndpointFork{
			Headers: map[string]string{"x-base": "base", "x-override": "base"},
		},
	})
	stagingURL := "https://api-defi-staging.polymarket.dev"
	fork := ForkEnvironmentConfig(EnvironmentConfigFork{
		Name: "gateway-fork",
		Predictions: &RestEndpointFork{
			Rest:    &stagingURL,
			Headers: map[string]string{"x-override": "fork"},
		},
	}, base)

	if fork.Predictions.Rest != stagingURL {
		t.Fatalf("fork predictions.rest = %q, want %q", fork.Predictions.Rest, stagingURL)
	}
	if fork.Predictions.Headers["x-base"] != "base" || fork.Predictions.Headers["x-override"] != "fork" {
		t.Fatalf("unexpected merged headers: %v", fork.Predictions.Headers)
	}
	// Base and Production must remain unmutated.
	if base.Predictions.Headers["x-override"] != "base" {
		t.Fatalf("base headers mutated: %v", base.Predictions.Headers)
	}
	if Production().Predictions.Rest != "https://api.defi.polymarket.com" {
		t.Fatalf("production predictions.rest mutated")
	}
}
