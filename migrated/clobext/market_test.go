package clobext

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMarketSnapshotDecodesV2AndV1RESTResponses(t *testing.T) {
	t.Parallel()

	const (
		cidV2 = "0x02aae516179133fb83c6cc60512c7c3e0c000700000000000000000000000100"
		cidV1 = "0x8473649eee1da24c9f13e479cce8c69a36b2d96b0833016579f7bab963cd7445"
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/markets/" + cidV2:
			_, _ = w.Write([]byte(`{
				"active": true,
				"closed": true,
				"accepting_orders": false,
				"version": "v2",
				"tokens": [
					{"token_id": "1001", "outcome": "Yes", "price": 1, "winner": true},
					{"token_id": "1002", "outcome": "No", "price": 0, "winner": false}
				]
			}`))
		case "/markets/" + cidV1:
			_, _ = w.Write([]byte(`{
				"active": true,
				"closed": false,
				"accepting_orders": true,
				"version": "v1",
				"tokens": [
					{"token_id": "2001", "outcome": "Yes", "price": "0.945", "winner": false},
					{"token_id": "2002", "outcome": "No", "price": 0.055, "winner": false}
				]
			}`))
		case "/markets/bad-json":
			_, _ = w.Write([]byte(`{not-json`))
		default:
			http.Error(w, `{"error":"market not found"}`, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClientWithConfig(Config{Host: srv.URL, HTTPClient: srv.Client()})

	rawV2, err := c.Market(cidV2)
	if err != nil {
		t.Fatalf("Market(v2): %v", err)
	}
	if !json.Valid(rawV2) {
		t.Fatalf("Market(v2) returned invalid JSON: %s", rawV2)
	}

	snapV2, err := c.MarketSnapshot(cidV2)
	if err != nil {
		t.Fatalf("MarketSnapshot(v2): %v", err)
	}
	if snapV2.Version != "v2" || !snapV2.Active || !snapV2.Closed || snapV2.AcceptingOrders {
		t.Fatalf("unexpected v2 snapshot: %+v", snapV2)
	}
	if len(snapV2.Tokens) != 2 || snapV2.Tokens[0].Price != "1" || !snapV2.Tokens[0].Winner || snapV2.Tokens[1].Price != "0" {
		t.Fatalf("unexpected v2 tokens: %+v", snapV2.Tokens)
	}

	snapV1, err := c.MarketSnapshot(cidV1)
	if err != nil {
		t.Fatalf("MarketSnapshot(v1): %v", err)
	}
	if snapV1.Version != "v1" || !snapV1.AcceptingOrders {
		t.Fatalf("unexpected v1 snapshot: %+v", snapV1)
	}
	if len(snapV1.Tokens) != 2 || snapV1.Tokens[0].Price != "0.945" || snapV1.Tokens[1].Price != "0.055" {
		t.Fatalf("unexpected v1 tokens: %+v", snapV1.Tokens)
	}

	var nilClient *Client
	if _, err := nilClient.Market(cidV2); err == nil {
		t.Fatal("expected error for nil client")
	}
	if _, err := c.MarketSnapshot("   "); err == nil {
		t.Fatal("expected error for blank condition_id")
	}
	if _, err := c.MarketSnapshot("0xdeadbeef"); err == nil {
		t.Fatal("expected error for HTTP 404")
	}
	if _, err := c.MarketSnapshot("bad-json"); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestWireMarketSnapshotDecodeEdgeCases(t *testing.T) {
	t.Parallel()

	var okWire wireMarketSnapshot
	rawOK := []byte(`{"active":true,"version":"v2","tokens":[{"token_id":"1","outcome":"Yes","price":null},{"token_id":"2","outcome":"No"}]}`)
	if err := json.Unmarshal(rawOK, &okWire); err != nil {
		t.Fatalf("unmarshal valid wire snapshot: %v", err)
	}
	snap, err := okWire.toMarketSnapshot()
	if err != nil {
		t.Fatalf("toMarketSnapshot: %v", err)
	}
	if snap.Version != "v2" || len(snap.Tokens) != 2 || snap.Tokens[0].Price != "" || snap.Tokens[1].Price != "" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	var badWire wireMarketSnapshot
	rawBad := []byte(`{"version":"v2","tokens":[{"token_id":"1","outcome":"Yes","price":true}]}`)
	if err := json.Unmarshal(rawBad, &badWire); err != nil {
		t.Fatalf("unmarshal wire snapshot with boolean price: %v", err)
	}
	if _, err := badWire.toMarketSnapshot(); err == nil {
		t.Fatal("expected error for boolean token price")
	}
}
