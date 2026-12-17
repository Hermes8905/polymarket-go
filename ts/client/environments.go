// 翻译自 packages/client/src/environments.ts
package client

import (
	"maps"

	"github.com/Hermes8905/polymarket-go/ts/types"
	"github.com/ethereum/go-ethereum/common"
)

// Polygon 137 production contract addresses, wallet derivation addresses, and REST/WS URL constants.
const (
	ProductionChainID int64 = 137

	ProductionRPCURL = "https://polygon.drpc.org"

	// Wallet derivation contracts on Polygon 137 (environments.ts:133-152).
	ProductionDepositWalletFactory        types.EvmAddress = "0x00000000000Fb5C9ADea0298D729A0CB3823Cc07"
	ProductionDepositWalletBeacon         types.EvmAddress = "0x7A18EDfe055488A3128f01F563e5B479D92ffc3a"
	ProductionDepositWalletImplementation types.EvmAddress = "0x58CA52ebe0DadfdF531Cde7062e76746de4Db1eB"
	ProductionProxyFactory                types.EvmAddress = "0xaB45c5A4B0c941a2F231C04C3f49182e1A254052"
	ProductionProxyImplementation         types.EvmAddress = "0x44e999d5c2F66Ef0861317f9A4805AC2e90aEB4f"
	ProductionSafeFactory                 types.EvmAddress = "0xaacFeEa03eb1561C4e67d661e40682Bd20E3541b"
	ProductionSafeInitCodeHash            types.HexString  = "0x2bce2127ff07fb632d16c8347c4ebf501f4841168bed00d9e6ef715ddb6fcecf"

	// Core Polymarket protocol contracts on Polygon 137 (environments.ts:153-204).
	ProductionCollateralToken          types.EvmAddress = "0xC011a7E12a19f7B1f670d46F03B03f3342E82DFB"
	ProductionConditionalTokens        types.EvmAddress = "0x4D97DCd97eC945f40cF65F87097ACe5EA0476045"
	ProductionNegRiskAdapter           types.EvmAddress = "0xd91E80cF2E7be2e162c6513ceD06f1dD0dA35296"
	ProductionCollateralAdapter        types.EvmAddress = "0xAdA100Db00Ca00073811820692005400218FcE1f"
	ProductionNegRiskCollateralAdapter types.EvmAddress = "0xadA2005600Dec949baf300f4C6120000bDB6eAab"
	ProductionStandardExchange         types.EvmAddress = "0xE111180000d2663C0091e4f400237545B87B996B"
	ProductionNegRiskExchange          types.EvmAddress = "0xe2222d279d744050d28e00520010520000310F59"
	ProductionExchangeV3               types.EvmAddress = "0xe3333700cA9d93003F00f0F71f8515005F6c00Aa"
	ProductionProtocolV2Router         types.EvmAddress = "0x12121212006e4CD160D18e3f00711DA5c3372600"
	ProductionBinaryModule             types.EvmAddress = "0x1000008dD9001B968442c1000017eaE6E0dA00Ba"
	ProductionNegRiskModule            types.EvmAddress = "0x200000900045e3B6259600682756002200028933"
	ProductionCombinatorialModule      types.EvmAddress = "0x30000034706c7d8e12009dab006be20000c031a8"
	ProductionPositionManager          types.EvmAddress = "0x006F54F7f9A22e0000CC2AB60031000000ae9fEF"
	ProductionAutoRedeemOperator       types.EvmAddress = "0xa1200000d0002264C9a1698e001292D00E1b00af"
	ProductionSafeMultisend            types.EvmAddress = "0xA238CBeb142c10Ef7Ad8442C6D1f9E89e07e7761"
	ProductionSafeMultisendCallOnly    types.EvmAddress = "0x40A2aCCbd92BCA938b02010E17A5b8929b49130D"
	ProductionRelayHub                 types.EvmAddress = "0xD216153c06E857cD7f72665E0aF1d7D82172F494"
	ProductionPerpsDepositContract     types.EvmAddress = "0xDCa4af75705dbB50f62437045afF9921947917d2"

	// Production REST & WebSocket endpoint URLs (environments.ts:205-231).
	ProductionPredictionsRestURL            = "https://api.defi.polymarket.com"
	ProductionClobRestURL                   = "https://clob.polymarket.com"
	ProductionClobMarketWSURL               = "wss://ws-subscriptions-clob.polymarket.com/ws/market"
	ProductionClobUserWSURL                 = "wss://ws-subscriptions-clob.polymarket.com/ws/user"
	ProductionRelayerRestURL                = "https://relayer-v2.polymarket.com"
	ProductionGammaRestURL                  = "https://gamma-api.polymarket.com"
	ProductionDataRestURL                   = "https://data-api.polymarket.com"
	ProductionCombosRestURL                 = "https://combos-rfq-api.polymarket.com"
	ProductionCombosWSURL                   = "wss://combos-rfq-gateway-quoter.polymarket.com/ws/rfq"
	ProductionCombosBuilderGatewayRestURL   = "https://combos-rfq-gateway-builder.polymarket.com"
	ProductionCombosCollateralReturnRestURL = "https://combos-rfq-collateral-return.polymarket.com"
	ProductionPerpsRestURL                  = "https://api.perpetuals.polymarket.com"
	ProductionPerpsWSURL                    = "wss://ws.perpetuals.polymarket.com/v1/ws"
	ProductionRealtimeWSURL                 = "wss://ws-live-v2.polymarket.com/ws"
	ProductionSportsWSURL                   = "wss://sports-api.polymarket.com/ws"
	ProductionRelayerMaxPolls               = 100
	ProductionRelayerPollFrequencyMs        = 2000

	// Preproduction REST endpoint overrides (environments.ts:322-329).
	PreproductionPredictionsRestURL = "https://api-defi-staging.polymarket.dev"
	PreproductionClobRestURL        = "https://clob-preprod-int-v2.polymarket.com"
	PreproductionDataRestURL        = "https://data-api-preprod-int.polymarket.com"
	PreproductionGammaRestURL       = "https://gamma-api-preprod-int.polymarket.com"
	PreproductionRelayerRestURL     = "https://relayer-v2-preprod-int.polymarket.com"
)

// WalletDerivationConfig holds factory/implementation addresses used for deterministic wallet derivation.
type WalletDerivationConfig struct {
	DepositWalletFactory        types.EvmAddress
	DepositWalletBeacon         types.EvmAddress
	DepositWalletImplementation types.EvmAddress
	ProxyFactory                types.EvmAddress
	ProxyImplementation         types.EvmAddress
	SafeFactory                 types.EvmAddress
	SafeInitCodeHash            types.HexString
}

// RestEndpoint configures an HTTP REST service root and optional static headers.
type RestEndpoint struct {
	Rest    string
	Headers map[string]string
}

// WebSocketEndpoint configures a WebSocket service URL and optional static headers.
type WebSocketEndpoint struct {
	WS      string
	Headers map[string]string
}

// ClobEndpoints configures the CLOB REST API and market/user WebSocket endpoints.
type ClobEndpoints struct {
	RestEndpoint
	Market WebSocketEndpoint
	User   WebSocketEndpoint
}

// CombosEndpoints configures the combos RFQ REST, WebSocket, builder gateway, and collateral return endpoints.
type CombosEndpoints struct {
	Rest             string
	WS               string
	Headers          map[string]string
	BuilderGateway   RestEndpoint
	CollateralReturn RestEndpoint
}

// PerpsEndpoints configures the perpetuals REST and WebSocket endpoints.
type PerpsEndpoints struct {
	Rest    string
	WS      string
	Headers map[string]string
}

// EnvironmentContracts holds all contract addresses for a Polymarket environment.
type EnvironmentContracts struct {
	CollateralToken          types.EvmAddress
	ConditionalTokens        types.EvmAddress
	NegRiskAdapter           types.EvmAddress
	CollateralAdapter        types.EvmAddress
	NegRiskCollateralAdapter types.EvmAddress
	StandardExchange         types.EvmAddress
	NegRiskExchange          types.EvmAddress
	ExchangeV3               types.EvmAddress
	ProtocolV2Router         types.EvmAddress
	BinaryModule             types.EvmAddress
	NegRiskModule            types.EvmAddress
	CombinatorialModule      types.EvmAddress
	PositionManager          types.EvmAddress
	AutoRedeemOperator       types.EvmAddress
	SafeMultisend            types.EvmAddress
	SafeMultisendCallOnly    *types.EvmAddress
	RelayHub                 types.EvmAddress
	PerpsDepositContract     types.EvmAddress
}

// CommonAddresses converts core exchange addresses into go-ethereum common.Address values.
func (c EnvironmentContracts) StandardExchangeCommon() common.Address {
	return c.StandardExchange.CommonAddress()
}

// NegRiskExchangeCommon returns NegRiskExchange as go-ethereum's common.Address.
func (c EnvironmentContracts) NegRiskExchangeCommon() common.Address {
	return c.NegRiskExchange.CommonAddress()
}

// ExchangeV3Common returns ExchangeV3 as go-ethereum's common.Address.
func (c EnvironmentContracts) ExchangeV3Common() common.Address {
	return c.ExchangeV3.CommonAddress()
}

// EnvironmentConfig defines chain, contract, wallet derivation, and service endpoint settings.
type EnvironmentConfig struct {
	Name                   string
	ChainID                int64
	RPC                    string
	WalletDerivation       WalletDerivationConfig
	Contracts              EnvironmentContracts
	Predictions            RestEndpoint
	Clob                   ClobEndpoints
	Relayer                RestEndpoint
	Gamma                  RestEndpoint
	Data                   RestEndpoint
	Combos                 CombosEndpoints
	Perps                  PerpsEndpoints
	Realtime               WebSocketEndpoint
	Sports                 WebSocketEndpoint
	RelayerMaxPolls        int
	RelayerPollFrequencyMs int
}

// WalletDerivationConfigFork defines optional overrides for WalletDerivationConfig.
type WalletDerivationConfigFork struct {
	DepositWalletFactory        *types.EvmAddress
	DepositWalletBeacon         *types.EvmAddress
	DepositWalletImplementation *types.EvmAddress
	ProxyFactory                *types.EvmAddress
	ProxyImplementation         *types.EvmAddress
	SafeFactory                 *types.EvmAddress
	SafeInitCodeHash            *types.HexString
}

// EnvironmentContractsFork defines optional overrides for EnvironmentContracts.
type EnvironmentContractsFork struct {
	CollateralToken          *types.EvmAddress
	ConditionalTokens        *types.EvmAddress
	NegRiskAdapter           *types.EvmAddress
	CollateralAdapter        *types.EvmAddress
	NegRiskCollateralAdapter *types.EvmAddress
	StandardExchange         *types.EvmAddress
	NegRiskExchange          *types.EvmAddress
	ExchangeV3               *types.EvmAddress
	ProtocolV2Router         *types.EvmAddress
	BinaryModule             *types.EvmAddress
	NegRiskModule            *types.EvmAddress
	CombinatorialModule      *types.EvmAddress
	PositionManager          *types.EvmAddress
	AutoRedeemOperator       *types.EvmAddress
	SafeMultisend            *types.EvmAddress
	SafeMultisendCallOnly    *types.EvmAddress
	RelayHub                 *types.EvmAddress
	PerpsDepositContract     *types.EvmAddress
}

// RestEndpointFork defines optional overrides for a RestEndpoint.
type RestEndpointFork struct {
	Rest    *string
	Headers map[string]string
}

// WebSocketEndpointFork defines optional overrides for a WebSocketEndpoint.
type WebSocketEndpointFork struct {
	WS      *string
	Headers map[string]string
}

// ClobEndpointsFork defines optional overrides for ClobEndpoints.
type ClobEndpointsFork struct {
	Rest    *string
	Headers map[string]string
	Market  *WebSocketEndpointFork
	User    *WebSocketEndpointFork
}

// CombosEndpointsFork defines optional overrides for CombosEndpoints.
type CombosEndpointsFork struct {
	Rest             *string
	WS               *string
	Headers          map[string]string
	BuilderGateway   *RestEndpointFork
	CollateralReturn *RestEndpointFork
}

// PerpsEndpointsFork defines optional overrides for PerpsEndpoints.
type PerpsEndpointsFork struct {
	Rest    *string
	WS      *string
	Headers map[string]string
}

// EnvironmentConfigFork defines partial overrides applied via ForkEnvironmentConfig.
type EnvironmentConfigFork struct {
	Name                   string
	ChainID                *int64
	RPC                    *string
	WalletDerivation       *WalletDerivationConfigFork
	Contracts              *EnvironmentContractsFork
	Predictions            *RestEndpointFork
	Clob                   *ClobEndpointsFork
	Relayer                *RestEndpointFork
	Gamma                  *RestEndpointFork
	Data                   *RestEndpointFork
	Combos                 *CombosEndpointsFork
	Perps                  *PerpsEndpointsFork
	Realtime               *WebSocketEndpointFork
	Sports                 *WebSocketEndpointFork
	RelayerMaxPolls        *int
	RelayerPollFrequencyMs *int
}

// Production returns a fresh copy of the Polygon 137 production EnvironmentConfig.
func Production() EnvironmentConfig {
	safeMultisendCallOnly := ProductionSafeMultisendCallOnly
	return EnvironmentConfig{
		Name:    "production",
		ChainID: ProductionChainID,
		RPC:     ProductionRPCURL,
		WalletDerivation: WalletDerivationConfig{
			DepositWalletFactory:        ProductionDepositWalletFactory,
			DepositWalletBeacon:         ProductionDepositWalletBeacon,
			DepositWalletImplementation: ProductionDepositWalletImplementation,
			ProxyFactory:                ProductionProxyFactory,
			ProxyImplementation:         ProductionProxyImplementation,
			SafeFactory:                 ProductionSafeFactory,
			SafeInitCodeHash:            ProductionSafeInitCodeHash,
		},
		Contracts: EnvironmentContracts{
			CollateralToken:          ProductionCollateralToken,
			ConditionalTokens:        ProductionConditionalTokens,
			NegRiskAdapter:           ProductionNegRiskAdapter,
			CollateralAdapter:        ProductionCollateralAdapter,
			NegRiskCollateralAdapter: ProductionNegRiskCollateralAdapter,
			StandardExchange:         ProductionStandardExchange,
			NegRiskExchange:          ProductionNegRiskExchange,
			ExchangeV3:               ProductionExchangeV3,
			ProtocolV2Router:         ProductionProtocolV2Router,
			BinaryModule:             ProductionBinaryModule,
			NegRiskModule:            ProductionNegRiskModule,
			CombinatorialModule:      ProductionCombinatorialModule,
			PositionManager:          ProductionPositionManager,
			AutoRedeemOperator:       ProductionAutoRedeemOperator,
			SafeMultisend:            ProductionSafeMultisend,
			SafeMultisendCallOnly:    &safeMultisendCallOnly,
			RelayHub:                 ProductionRelayHub,
			PerpsDepositContract:     ProductionPerpsDepositContract,
		},
		Predictions: RestEndpoint{Rest: ProductionPredictionsRestURL},
		Clob: ClobEndpoints{
			RestEndpoint: RestEndpoint{Rest: ProductionClobRestURL},
			Market:       WebSocketEndpoint{WS: ProductionClobMarketWSURL},
			User:         WebSocketEndpoint{WS: ProductionClobUserWSURL},
		},
		Relayer: RestEndpoint{Rest: ProductionRelayerRestURL},
		Gamma:   RestEndpoint{Rest: ProductionGammaRestURL},
		Data:    RestEndpoint{Rest: ProductionDataRestURL},
		Combos: CombosEndpoints{
			Rest:             ProductionCombosRestURL,
			WS:               ProductionCombosWSURL,
			BuilderGateway:   RestEndpoint{Rest: ProductionCombosBuilderGatewayRestURL},
			CollateralReturn: RestEndpoint{Rest: ProductionCombosCollateralReturnRestURL},
		},
		Perps: PerpsEndpoints{
			Rest: ProductionPerpsRestURL,
			WS:   ProductionPerpsWSURL,
		},
		Realtime:               WebSocketEndpoint{WS: ProductionRealtimeWSURL},
		Sports:                 WebSocketEndpoint{WS: ProductionSportsWSURL},
		RelayerMaxPolls:        ProductionRelayerMaxPolls,
		RelayerPollFrequencyMs: ProductionRelayerPollFrequencyMs,
	}
}

// Preproduction returns a fresh copy of the preproduction EnvironmentConfig forked from Production.
func Preproduction() EnvironmentConfig {
	pred := PreproductionPredictionsRestURL
	clobURL := PreproductionClobRestURL
	dataURL := PreproductionDataRestURL
	gammaURL := PreproductionGammaRestURL
	relayerURL := PreproductionRelayerRestURL
	return ForkEnvironmentConfig(EnvironmentConfigFork{
		Name:        "preproduction",
		Predictions: &RestEndpointFork{Rest: &pred},
		Clob:        &ClobEndpointsFork{Rest: &clobURL},
		Data:        &RestEndpointFork{Rest: &dataURL},
		Gamma:       &RestEndpointFork{Rest: &gammaURL},
		Relayer:     &RestEndpointFork{Rest: &relayerURL},
	})
}

// ForkEnvironmentConfig forks an environment config from Production (or optional base) without mutating base.
func ForkEnvironmentConfig(fork EnvironmentConfigFork, base ...EnvironmentConfig) EnvironmentConfig {
	cfg := Production()
	if len(base) > 0 {
		cfg = cloneEnvironmentConfig(base[0])
	}

	if fork.Name != "" {
		cfg.Name = fork.Name
	}
	if fork.ChainID != nil {
		cfg.ChainID = *fork.ChainID
	}
	if fork.RPC != nil {
		cfg.RPC = *fork.RPC
	}
	if fork.RelayerMaxPolls != nil {
		cfg.RelayerMaxPolls = *fork.RelayerMaxPolls
	}
	if fork.RelayerPollFrequencyMs != nil {
		cfg.RelayerPollFrequencyMs = *fork.RelayerPollFrequencyMs
	}

	if fork.WalletDerivation != nil {
		wd := fork.WalletDerivation
		if wd.DepositWalletFactory != nil {
			cfg.WalletDerivation.DepositWalletFactory = *wd.DepositWalletFactory
		}
		if wd.DepositWalletBeacon != nil {
			cfg.WalletDerivation.DepositWalletBeacon = *wd.DepositWalletBeacon
		}
		if wd.DepositWalletImplementation != nil {
			cfg.WalletDerivation.DepositWalletImplementation = *wd.DepositWalletImplementation
		}
		if wd.ProxyFactory != nil {
			cfg.WalletDerivation.ProxyFactory = *wd.ProxyFactory
		}
		if wd.ProxyImplementation != nil {
			cfg.WalletDerivation.ProxyImplementation = *wd.ProxyImplementation
		}
		if wd.SafeFactory != nil {
			cfg.WalletDerivation.SafeFactory = *wd.SafeFactory
		}
		if wd.SafeInitCodeHash != nil {
			cfg.WalletDerivation.SafeInitCodeHash = *wd.SafeInitCodeHash
		}
	}

	if fork.Contracts != nil {
		c := fork.Contracts
		if c.CollateralToken != nil {
			cfg.Contracts.CollateralToken = *c.CollateralToken
		}
		if c.ConditionalTokens != nil {
			cfg.Contracts.ConditionalTokens = *c.ConditionalTokens
		}
		if c.NegRiskAdapter != nil {
			cfg.Contracts.NegRiskAdapter = *c.NegRiskAdapter
		}
		if c.CollateralAdapter != nil {
			cfg.Contracts.CollateralAdapter = *c.CollateralAdapter
		}
		if c.NegRiskCollateralAdapter != nil {
			cfg.Contracts.NegRiskCollateralAdapter = *c.NegRiskCollateralAdapter
		}
		if c.StandardExchange != nil {
			cfg.Contracts.StandardExchange = *c.StandardExchange
		}
		if c.NegRiskExchange != nil {
			cfg.Contracts.NegRiskExchange = *c.NegRiskExchange
		}
		if c.ExchangeV3 != nil {
			cfg.Contracts.ExchangeV3 = *c.ExchangeV3
		}
		if c.ProtocolV2Router != nil {
			cfg.Contracts.ProtocolV2Router = *c.ProtocolV2Router
		}
		if c.BinaryModule != nil {
			cfg.Contracts.BinaryModule = *c.BinaryModule
		}
		if c.NegRiskModule != nil {
			cfg.Contracts.NegRiskModule = *c.NegRiskModule
		}
		if c.CombinatorialModule != nil {
			cfg.Contracts.CombinatorialModule = *c.CombinatorialModule
		}
		if c.PositionManager != nil {
			cfg.Contracts.PositionManager = *c.PositionManager
		}
		if c.AutoRedeemOperator != nil {
			cfg.Contracts.AutoRedeemOperator = *c.AutoRedeemOperator
		}
		if c.SafeMultisend != nil {
			cfg.Contracts.SafeMultisend = *c.SafeMultisend
		}
		if c.SafeMultisendCallOnly != nil {
			v := *c.SafeMultisendCallOnly
			cfg.Contracts.SafeMultisendCallOnly = &v
		}
		if c.RelayHub != nil {
			cfg.Contracts.RelayHub = *c.RelayHub
		}
		if c.PerpsDepositContract != nil {
			cfg.Contracts.PerpsDepositContract = *c.PerpsDepositContract
		}
	}

	cfg.Predictions = forkRestEndpoint(cfg.Predictions, fork.Predictions)
	if fork.Clob != nil {
		cfg.Clob.RestEndpoint = forkRestEndpoint(cfg.Clob.RestEndpoint, &RestEndpointFork{
			Rest:    fork.Clob.Rest,
			Headers: fork.Clob.Headers,
		})
		cfg.Clob.Market = forkWebSocketEndpoint(cfg.Clob.Market, fork.Clob.Market)
		cfg.Clob.User = forkWebSocketEndpoint(cfg.Clob.User, fork.Clob.User)
	}
	cfg.Relayer = forkRestEndpoint(cfg.Relayer, fork.Relayer)
	cfg.Gamma = forkRestEndpoint(cfg.Gamma, fork.Gamma)
	cfg.Data = forkRestEndpoint(cfg.Data, fork.Data)
	if fork.Combos != nil {
		if fork.Combos.Rest != nil {
			cfg.Combos.Rest = *fork.Combos.Rest
		}
		if fork.Combos.WS != nil {
			cfg.Combos.WS = *fork.Combos.WS
		}
		cfg.Combos.Headers = forkHeaders(cfg.Combos.Headers, fork.Combos.Headers)
		cfg.Combos.BuilderGateway = forkRestEndpoint(cfg.Combos.BuilderGateway, fork.Combos.BuilderGateway)
		cfg.Combos.CollateralReturn = forkRestEndpoint(cfg.Combos.CollateralReturn, fork.Combos.CollateralReturn)
	}
	if fork.Perps != nil {
		if fork.Perps.Rest != nil {
			cfg.Perps.Rest = *fork.Perps.Rest
		}
		if fork.Perps.WS != nil {
			cfg.Perps.WS = *fork.Perps.WS
		}
		cfg.Perps.Headers = forkHeaders(cfg.Perps.Headers, fork.Perps.Headers)
	}
	cfg.Realtime = forkWebSocketEndpoint(cfg.Realtime, fork.Realtime)
	cfg.Sports = forkWebSocketEndpoint(cfg.Sports, fork.Sports)

	return cfg
}

func cloneEnvironmentConfig(base EnvironmentConfig) EnvironmentConfig {
	cloned := base
	if base.Contracts.SafeMultisendCallOnly != nil {
		v := *base.Contracts.SafeMultisendCallOnly
		cloned.Contracts.SafeMultisendCallOnly = &v
	}
	cloned.Predictions.Headers = forkHeaders(base.Predictions.Headers, nil)
	cloned.Clob.Headers = forkHeaders(base.Clob.Headers, nil)
	cloned.Clob.Market.Headers = forkHeaders(base.Clob.Market.Headers, nil)
	cloned.Clob.User.Headers = forkHeaders(base.Clob.User.Headers, nil)
	cloned.Relayer.Headers = forkHeaders(base.Relayer.Headers, nil)
	cloned.Gamma.Headers = forkHeaders(base.Gamma.Headers, nil)
	cloned.Data.Headers = forkHeaders(base.Data.Headers, nil)
	cloned.Combos.Headers = forkHeaders(base.Combos.Headers, nil)
	cloned.Combos.BuilderGateway.Headers = forkHeaders(base.Combos.BuilderGateway.Headers, nil)
	cloned.Combos.CollateralReturn.Headers = forkHeaders(base.Combos.CollateralReturn.Headers, nil)
	cloned.Perps.Headers = forkHeaders(base.Perps.Headers, nil)
	cloned.Realtime.Headers = forkHeaders(base.Realtime.Headers, nil)
	cloned.Sports.Headers = forkHeaders(base.Sports.Headers, nil)
	return cloned
}

func forkRestEndpoint(base RestEndpoint, fork *RestEndpointFork) RestEndpoint {
	out := RestEndpoint{
		Rest:    base.Rest,
		Headers: forkHeaders(base.Headers, nil),
	}
	if fork == nil {
		return out
	}
	if fork.Rest != nil {
		out.Rest = *fork.Rest
	}
	out.Headers = forkHeaders(base.Headers, fork.Headers)
	return out
}

func forkWebSocketEndpoint(base WebSocketEndpoint, fork *WebSocketEndpointFork) WebSocketEndpoint {
	out := WebSocketEndpoint{
		WS:      base.WS,
		Headers: forkHeaders(base.Headers, nil),
	}
	if fork == nil {
		return out
	}
	if fork.WS != nil {
		out.WS = *fork.WS
	}
	out.Headers = forkHeaders(base.Headers, fork.Headers)
	return out
}

func forkHeaders(base, fork map[string]string) map[string]string {
	if base == nil && fork == nil {
		return nil
	}
	out := make(map[string]string, len(base)+len(fork))
	maps.Copy(out, base)
	maps.Copy(out, fork)
	return out
}
