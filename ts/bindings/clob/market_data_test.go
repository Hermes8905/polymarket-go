package clob

import (
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

const testTokenID = "8501497159083948713316135768103773293754490207922884688769443031624417212426"

func TestMidpointsSpreadsPrices(t *testing.T) {
	tokenID := bindings.ClobAssetId(testTokenID)

	midpoints, err := ParseMidpoints(mustMarshal(t, map[string]string{testTokenID: "0.53"}))
	if err != nil || midpoints[tokenID] != "0.53" {
		t.Fatalf("ParseMidpoints = (%v, %v)", midpoints, err)
	}

	prices, err := ParsePrices(mustMarshal(t, map[string]any{
		testTokenID: map[string]string{"BUY": "0.52"},
	}))
	if err != nil {
		t.Fatalf("ParsePrices error: %v", err)
	}
	if prices[tokenID][bindings.OrderSideBuy] != "0.52" {
		t.Fatalf("BUY price = %q, want 0.52", prices[tokenID][bindings.OrderSideBuy])
	}
	if _, hasSell := prices[tokenID][bindings.OrderSideSell]; hasSell {
		t.Fatal("expected SELL price to be absent")
	}

	if _, err := ParsePrices(mustMarshal(t, map[string]any{
		testTokenID: map[string]string{"HOLD": "0.52"},
	})); err == nil {
		t.Fatal("expected unknown side key HOLD to fail")
	}

	spreads, err := ParseSpreads(mustMarshal(t, map[string]string{testTokenID: "0.02"}))
	if err != nil || spreads[tokenID] != "0.02" {
		t.Fatalf("ParseSpreads = (%v, %v)", spreads, err)
	}
}

func TestLastTradePrice(t *testing.T) {
	got, err := ParseLastTradePrice([]byte(`{"price":"0.5","side":""}`))
	if err != nil || got != nil {
		t.Fatalf("ParseLastTradePrice empty side = (%v, %v), want (nil, nil)", got, err)
	}

	if _, err := ParseLastTradePrice([]byte(`{"price":"0.53","side":"HOLD"}`)); err == nil {
		t.Fatal("expected unknown side HOLD to fail")
	}

	got, err = ParseLastTradePrice([]byte(`{"price":"0.53","side":"SELL"}`))
	if err != nil || got == nil || got.Price != "0.53" || got.Side != bindings.OrderSideSell {
		t.Fatalf("ParseLastTradePrice valid = (%+v, %v)", got, err)
	}
}

func TestMarketInfoShortKeys(t *testing.T) {
	info, err := ParseMarketInfo([]byte(`{
		"fd": {"r": 0.02, "e": 1},
		"mts": 0.01,
		"t": [{"t": "` + testTokenID + `", "o": "Yes"}]
	}`))
	if err != nil {
		t.Fatalf("ParseMarketInfo error: %v", err)
	}
	if info.FeeInfo.Rate != 0.02 || info.FeeInfo.Exponent != 1 {
		t.Fatalf("FeeInfo = %+v", info.FeeInfo)
	}
	if info.NegRisk != false {
		t.Fatalf("NegRisk = %v, want false", info.NegRisk)
	}
	if info.TickSize != bindings.TickSize0_01 {
		t.Fatalf("TickSize = %v, want 0.01", info.TickSize)
	}
	if len(info.Tokens) != 1 || string(info.Tokens[0].AssetId) != testTokenID || info.Tokens[0].TokenId != info.Tokens[0].AssetId || info.Tokens[0].Outcome != "Yes" {
		t.Fatalf("Tokens = %+v", info.Tokens)
	}

	// Null fd defaults to {rate: 0, exponent: 0}
	infoNoFee, err := ParseMarketInfo([]byte(`{"fd":null,"mts":0.001,"nr":true,"t":[]}`))
	if err != nil {
		t.Fatalf("ParseMarketInfo null fd error: %v", err)
	}
	if infoNoFee.FeeInfo != (MarketFeeInfo{Rate: 0, Exponent: 0}) || !infoNoFee.NegRisk {
		t.Fatalf("infoNoFee = %+v", infoNoFee)
	}

	// Rejects missing and unsupported tick sizes
	if _, err := ParseMarketInfo([]byte(`{"t":[{"t":"` + testTokenID + `","o":"Yes"}]}`)); err == nil {
		t.Fatal("expected missing mts to fail")
	}
	if _, err := ParseMarketInfo([]byte(`{"mts":0.02,"t":[{"t":"` + testTokenID + `","o":"Yes"}]}`)); err == nil {
		t.Fatal("expected unsupported mts 0.02 to fail")
	}
}
