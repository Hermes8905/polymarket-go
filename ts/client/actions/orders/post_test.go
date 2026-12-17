package orders

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

func newOrderTestSecureClient(t *testing.T, clobURL string, signer client.Signer) *client.SecureClient {
	t.Helper()
	env := client.ForkEnvironmentConfig(client.EnvironmentConfigFork{
		Name: "test",
		Clob: &client.ClobEndpointsFork{Rest: &clobURL},
	})
	pub := client.NewPublicClient(client.PublicClientOptions{
		Environment: &env,
		Now:         func() time.Time { return time.Unix(1700000000, 0) },
		Sleep:       func(context.Context, time.Duration) error { return nil },
	})
	signerAddr := types.EvmAddress("0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266")
	return pub.NewSecureClient(
		clob.ApiKeyCreds{
			Key:        bindings.ToApiKey("owner-api-key"),
			Secret:     "dGVzdA==",
			Passphrase: "test-pass",
		},
		client.ResolveAccountIdentity(pub.Environment(), signerAddr, signerAddr),
		signer,
	)
}

func sampleSignedOrder(salt string, orderType bindings.OrderType, postOnly *bool) SignedOrder {
	return SignedOrder{
		Builder:       client.Bytes32Zero,
		Expiration:    0,
		Maker:         "0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266",
		MakerAmount:   "500000",
		Metadata:      client.Bytes32Zero,
		OrderType:     orderType,
		Salt:          salt,
		Side:          bindings.OrderSideBuy,
		SignatureType: clob.SignatureTypeEOA,
		Signer:        "0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266",
		TakerAmount:   "1000000",
		Timestamp:     "1700000000000",
		TokenId:       "12345",
		Signature:     "0x111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111b",
		PostOnly:      postOnly,
	}
}

func TestIsClobSafeSaltAndCreateSendOrderPayloadWireFormat(t *testing.T) {
	// Source: packages/client/src/actions/orders/post.ts:24-31,146-185.
	if !IsClobSafeSalt("0") || !IsClobSafeSalt("9007199254740991") {
		t.Fatalf("expected 0 and 2^53-1 to be safe salts")
	}
	for _, bad := range []string{"", "-1", "9007199254740992", "abc", "12.5"} {
		if IsClobSafeSalt(bad) {
			t.Fatalf("expected %q to be rejected as unsafe salt", bad)
		}
	}

	sc := newOrderTestSecureClient(t, "http://127.0.0.1:1", nil)
	trueVal := true

	// Verify exact JSON wire format: salt is a JSON NUMBER (unquoted), side is string, expiration is string.
	payload, err := CreateSendOrderPayload(sc, sampleSignedOrder("9007199254740991", bindings.OrderTypeGTC, &trueVal))
	if err != nil {
		t.Fatalf("CreateSendOrderPayload error: %v", err)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	jsonStr := string(raw)
	if !strings.Contains(jsonStr, `"salt":9007199254740991,`) {
		t.Fatalf("salt must serialize as JSON number, got: %s", jsonStr)
	}
	if !strings.Contains(jsonStr, `"side":"BUY"`) ||
		!strings.Contains(jsonStr, `"expiration":"0"`) ||
		!strings.Contains(jsonStr, `"owner":"owner-api-key"`) ||
		!strings.Contains(jsonStr, `"deferExec":false`) ||
		!strings.Contains(jsonStr, `"postOnly":true`) {
		t.Fatalf("unexpected wire JSON: %s", jsonStr)
	}

	// postOnly=false or nil must omit postOnly key from JSON.
	payloadNoPostOnly, err := CreateSendOrderPayload(sc, sampleSignedOrder("1", bindings.OrderTypeGTC, nil))
	if err != nil {
		t.Fatalf("CreateSendOrderPayload(no postOnly): %v", err)
	}
	rawNoPostOnly, _ := json.Marshal(payloadNoPostOnly)
	if strings.Contains(string(rawNoPostOnly), `"postOnly"`) {
		t.Fatalf("expected postOnly omitted when nil/false, got: %s", string(rawNoPostOnly))
	}

	// postOnly=true is rejected on FAK and FOK with InvariantError (post.ts:147-152).
	var invErr *types.InvariantError
	for _, ot := range []bindings.OrderType{bindings.OrderTypeFAK, bindings.OrderTypeFOK} {
		if _, err := CreateSendOrderPayload(sc, sampleSignedOrder("1", ot, &trueVal)); !errors.As(err, &invErr) {
			t.Fatalf("expected InvariantError for postOnly on %s, got %v", ot, err)
		}
	}
}

func TestPostOrderAndPostOrdersViaHTTPTest(t *testing.T) {
	// Source: packages/client/src/actions/orders/post.ts:87-144.
	var capturedBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		capturedBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/order":
			if r.Header.Get("POLY_SIGNATURE") == "" {
				t.Errorf("missing L2 POLY_SIGNATURE header")
			}
			_, _ = w.Write([]byte(`{"success":true,"orderID":"ord-99","status":"live","makingAmount":"0.5","takingAmount":"1"}`))
		case "/orders":
			_, _ = w.Write([]byte(`[{"success":true,"orderID":"ord-1","status":"live"},{"success":true,"orderID":"ord-2","status":"matched"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sc := newOrderTestSecureClient(t, srv.URL, nil)

	// Unsafe salt rejected before HTTP.
	var userErr *client.UserInputError
	if _, err := PostOrder(context.Background(), sc, sampleSignedOrder("9007199254740992", bindings.OrderTypeGTC, nil)); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError for 2^53 salt, got %v", err)
	}

	resp, err := PostOrder(context.Background(), sc, sampleSignedOrder("123456", bindings.OrderTypeGTC, nil))
	if err != nil || !resp.Ok || resp.OrderId != "ord-99" || resp.Status != clob.OrderPostStatusLive {
		t.Fatalf("PostOrder = (%+v, %v)", resp, err)
	}
	if !strings.Contains(capturedBody, `"salt":123456`) {
		t.Fatalf("wire body did not encode salt as JSON number: %s", capturedBody)
	}

	batch, err := PostOrders(context.Background(), sc, []SignedOrder{
		sampleSignedOrder("1", bindings.OrderTypeGTC, nil),
		sampleSignedOrder("2", bindings.OrderTypeGTC, nil),
	})
	if err != nil || len(batch) != 2 || batch[1].OrderId != "ord-2" {
		t.Fatalf("PostOrders = (%+v, %v)", batch, err)
	}

	// Empty or >15 batch rejected before HTTP (post.ts:32).
	if _, err := PostOrders(context.Background(), sc, nil); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError for empty batch, got %v", err)
	}
	tooMany := make([]SignedOrder, 16)
	for i := range tooMany {
		tooMany[i] = sampleSignedOrder("1", bindings.OrderTypeGTC, nil)
	}
	if _, err := PostOrders(context.Background(), sc, tooMany); !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError for 16-order batch, got %v", err)
	}

	// HTTP 425 maps to TradingRestrictionRestarting (post.ts:100-102).
	srv425 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooEarly)
		_, _ = w.Write([]byte(`{"error":"restarting"}`))
	}))
	defer srv425.Close()
	sc425 := newOrderTestSecureClient(t, srv425.URL, nil)
	_, err = PostOrder(context.Background(), sc425, sampleSignedOrder("1", bindings.OrderTypeGTC, nil))
	var rej *client.RequestRejectedError
	if !errors.As(err, &rej) || rej.Restriction == nil || *rej.Restriction != client.TradingRestrictionRestarting {
		t.Fatalf("expected RESTARTING restriction on 425, got %v", err)
	}
}
