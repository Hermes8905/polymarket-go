package orders

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// Hardhat #0 well-known test private key (matches ts/client/exchange_test.go; never real funds).
const testOrderHardhat0PrivKeyHex = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"

type localOrderSigner struct {
	key  *ecdsa.PrivateKey
	addr types.EvmAddress
}

func newLocalOrderSigner(t *testing.T) *localOrderSigner {
	t.Helper()
	key, err := crypto.HexToECDSA(testOrderHardhat0PrivKeyHex)
	if err != nil {
		t.Fatalf("HexToECDSA: %v", err)
	}
	addr, err := types.ExpectEvmAddress(crypto.PubkeyToAddress(key.PublicKey).Hex())
	if err != nil {
		t.Fatalf("ExpectEvmAddress: %v", err)
	}
	return &localOrderSigner{key: key, addr: addr}
}

func (s *localOrderSigner) GetAddress(context.Context) (types.EvmAddress, error) {
	return s.addr, nil
}

func (s *localOrderSigner) SignTypedData(_ context.Context, payload client.TypedDataPayload) (types.EvmSignature, error) {
	chainID := int64(137)
	if payload.Domain.ChainID != nil {
		chainID = *payload.Domain.ChainID
	}
	var exchange types.EvmAddress
	if payload.Domain.VerifyingContract != nil {
		exchange = *payload.Domain.VerifyingContract
	}
	sideNum, _ := payload.Message["side"].(uint8)
	side := bindings.OrderSideBuy
	if sideNum == 1 {
		side = bindings.OrderSideSell
	}
	sigTypeNum, _ := payload.Message["signatureType"].(uint8)
	builder, _ := payload.Message["builder"].(types.HexString)
	metadata, _ := payload.Message["metadata"].(types.HexString)

	orderInput := client.ExchangeOrderInput{
		Builder:       &builder,
		Maker:         payload.Message["maker"].(types.EvmAddress),
		MakerAmount:   payload.Message["makerAmount"].(*big.Int).String(),
		Metadata:      &metadata,
		Salt:          payload.Message["salt"].(*big.Int).String(),
		Side:          side,
		SignatureType: clob.SignatureType(sigTypeNum),
		Signer:        payload.Message["signer"].(types.EvmAddress),
		TakerAmount:   payload.Message["takerAmount"].(*big.Int).String(),
		Timestamp:     payload.Message["timestamp"].(*big.Int).String(),
		TokenID:       bindings.ClobAssetId(payload.Message["tokenId"].(*big.Int).String()),
	}
	digest, err := client.HashExchangeOrderTypedData(client.CreateExchangeOrderTypedDataPayloadParams{
		Domain: client.ExchangeOrderDomain{
			ChainID:         chainID,
			Exchange:        exchange,
			ProtocolVersion: client.ExchangeOrderProtocolVersion(payload.Domain.Version),
		},
		Order: orderInput,
	})
	if err != nil {
		return "", err
	}
	return client.SignDigest(digest, s.key)
}

func (s *localOrderSigner) SignMessage(context.Context, types.HexString) (types.EvmSignature, error) {
	return "", errors.New("unexpected SignMessage")
}

func (s *localOrderSigner) SendTransaction(context.Context, client.SignerTransactionRequest) (client.TransactionHandle, error) {
	return nil, errors.New("unexpected SendTransaction")
}

func TestPrepareOrderAndPostingWorkflows(t *testing.T) {
	// Source: packages/client/src/actions/orders/prepare.ts (:71-94, :132-157, :181-189, :214-219).
	const condID = "0xbd31dc8a20211944f6b70f31557f1001557b59905b7738480ca09bd4532f84af"
	ctfAssetID := new(big.Int).Lsh(big.NewInt(1), 40).String()
	signer := newLocalOrderSigner(t)

	var lastOrderBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/markets-by-token/"+ctfAssetID:
			_, _ = w.Write([]byte(`{"condition_id":"` + condID + `"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/clob-markets/"+condID:
			_, _ = w.Write([]byte(`{"mts":0.01,"nr":false,"fd":{"r":0,"e":0},"t":[{"t":"` + ctfAssetID + `","o":"Yes"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/order":
			b, _ := io.ReadAll(r.Body)
			lastOrderBody = string(b)
			_, _ = w.Write([]byte(`{"success":true,"orderID":"prep-ord-1","status":"live","makingAmount":"5.2","takingAmount":"10"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sc := newOrderTestSecureClient(t, srv.URL, signer)

	limitReq := PrepareLimitOrderRequest{
		AssetId:   ctfAssetID,
		Price:     0.52,
		Size:      10,
		Side:      bindings.OrderSideBuy,
		PostOnly:  true,
		Salt:      "112233",
		Timestamp: "1700000000123",
	}
	wf, err := PrepareLimitOrder(sc, limitReq)
	if err != nil {
		t.Fatalf("PrepareLimitOrder: %v", err)
	}
	signed, err := client.CompleteWith(context.Background(), signer, wf)
	if err != nil {
		t.Fatalf("CompleteWith(PrepareLimitOrder): %v", err)
	}
	if signed.MakerAmount != "5200000" || signed.TakerAmount != "10000000" || signed.Salt != "112233" || signed.PostOnly == nil || !*signed.PostOnly {
		t.Fatalf("unexpected prepared limit order: %+v", signed)
	}

	postWF, err := PrepareLimitOrderPosting(sc, limitReq)
	if err != nil {
		t.Fatalf("PrepareLimitOrderPosting: %v", err)
	}
	resp, err := client.CompleteWith(context.Background(), signer, postWF)
	if err != nil || !resp.Ok || resp.OrderId != "prep-ord-1" {
		t.Fatalf("CompleteWith(PrepareLimitOrderPosting) = (%+v, %v)", resp, err)
	}
	if !strings.Contains(lastOrderBody, `"salt":112233,`) || !strings.Contains(lastOrderBody, `"postOnly":true`) {
		t.Fatalf("unexpected POST /order body from PrepareLimitOrderPosting: %s", lastOrderBody)
	}

	maxPrice := 0.55
	mktPostWF, err := PrepareMarketOrderPosting(sc, PrepareMarketOrderRequest{
		AssetId:   ctfAssetID,
		Side:      bindings.OrderSideBuy,
		Amount:    10,
		MaxPrice:  &maxPrice,
		Salt:      "445566",
		Timestamp: "1700000000456",
	})
	if err != nil {
		t.Fatalf("PrepareMarketOrderPosting: %v", err)
	}
	mktResp, err := client.CompleteWith(context.Background(), signer, mktPostWF)
	if err != nil || !mktResp.Ok {
		t.Fatalf("CompleteWith(PrepareMarketOrderPosting) = (%+v, %v)", mktResp, err)
	}
	if !strings.Contains(lastOrderBody, `"salt":445566,`) || !strings.Contains(lastOrderBody, `"orderType":"FAK"`) {
		t.Fatalf("unexpected POST /order body from PrepareMarketOrderPosting: %s", lastOrderBody)
	}
}
