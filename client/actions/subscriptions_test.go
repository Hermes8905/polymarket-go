package actions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/clob"
	"github.com/Hermes8905/polymarket-go/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/bindings/subscriptions"
	"github.com/Hermes8905/polymarket-go/client"
	"github.com/Hermes8905/polymarket-go/types"
	"github.com/gorilla/websocket"
)

func TestSubscribeErrorGuard(t *testing.T) {
	t.Parallel()

	if !SubscribeErrorGuard.IsError(client.NewUserInputError("invalid")) {
		t.Fatal("expected SubscribeErrorGuard to match UserInputError")
	}
	if !SubscribeErrorGuard.IsError(client.NewTransportError("dial failed")) {
		t.Fatal("expected SubscribeErrorGuard to match TransportError")
	}
	if !SubscribeErrorGuard.IsError(client.NewConnectionLostError("lost", client.ConnectionLostErrorOptions{
		Code: client.WebSocketCloseAbnormalClosure,
	})) {
		t.Fatal("expected SubscribeErrorGuard to match ConnectionLostError")
	}
	if SubscribeErrorGuard.IsError(errors.New("unrelated")) {
		t.Fatal("unexpected match for arbitrary error")
	}
}

func TestSubscribe_ValidatesBatchBeforeOpeningAnySubscriptions(t *testing.T) {
	t.Parallel()

	var dialed bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dialed = true
		http.Error(w, "should not be dialed", http.StatusInternalServerError)
	}))
	defer srv.Close()

	marketWS := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/market"
	env := client.ForkEnvironmentConfig(client.EnvironmentConfigFork{
		Clob: &client.ClobEndpointsFork{
			Market: &client.WebSocketEndpointFork{WS: &marketWS},
		},
	})
	pub := client.NewPublicClient(client.PublicClientOptions{Environment: &env})

	_, err := Subscribe(context.Background(), pub, []SubscriptionSpec{
		MarketSubscription{Topic: TopicMarket, AssetIds: []string{"123"}},
		MarketSubscription{Topic: TopicMarket, AssetIds: []string{"123"}, TokenIds: []string{"456"}},
	})
	var inputErr *client.UserInputError
	if !errors.As(err, &inputErr) {
		t.Fatalf("err = %v, want *client.UserInputError", err)
	}
	if !strings.Contains(inputErr.Error(), "mutually exclusive") {
		t.Fatalf("error message = %q, want 'mutually exclusive'", inputErr.Error())
	}
	if dialed {
		t.Fatal("expected batch validation failure before dialing any WebSocket")
	}
}

func TestSubscribe_PublicClientRejectsUserTopicAndRollsBack(t *testing.T) {
	t.Parallel()

	closedCh := make(chan struct{}, 1)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() {
			_ = conn.Close()
			select {
			case closedCh <- struct{}{}:
			default:
			}
		}()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	marketWS := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/market"
	env := client.ForkEnvironmentConfig(client.EnvironmentConfigFork{
		Clob: &client.ClobEndpointsFork{
			Market: &client.WebSocketEndpointFork{WS: &marketWS},
		},
	})
	pub := client.NewPublicClient(client.PublicClientOptions{Environment: &env})
	defer func() { _ = pub.CloseSubscriptions() }()

	_, err := Subscribe(context.Background(), pub, []SubscriptionSpec{
		MarketSubscription{Topic: TopicMarket, AssetIds: []string{"1"}},
		UserSubscription{Topic: TopicUser},
	})
	var invErr *types.InvariantError
	if !errors.As(err, &invErr) {
		t.Fatalf("err = %v, want *types.InvariantError", err)
	}

	// Verify the already-opened market handle was rolled back and closed!
	select {
	case <-closedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for rolled-back market socket to close")
	}
}

func TestSubscribe_SecureClientMergesMarketAndUserStreamsAndClosesOnEndAuth(t *testing.T) {
	t.Parallel()

	condID := "0x" + strings.Repeat("aa", 32)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		switch r.URL.Path {
		case "/ws/market":
			var sub map[string]any
			if err := json.Unmarshal(raw, &sub); err == nil && sub["type"] == "market" {
				_ = conn.WriteMessage(websocket.TextMessage, []byte(`{
					"event_type":"best_bid_ask",
					"market":"`+condID+`",
					"asset_id":"tok-1",
					"best_bid":"0.45",
					"best_ask":"0.48"
				}`))
			}
		case "/ws/user":
			var sub map[string]any
			if err := json.Unmarshal(raw, &sub); err == nil && sub["type"] == "user" {
				_ = conn.WriteMessage(websocket.TextMessage, []byte(`{
					"event_type":"order",
					"type":"UPDATE",
					"id":"ord-1",
					"owner":"owner-1",
					"market":"`+condID+`",
					"asset_id":"tok-1",
					"side":"BUY",
					"original_size":"20",
					"size_matched":"20",
					"price":"0.46",
					"status":"MATCHED",
					"timestamp":"1710000000000"
				}`))
			}
		}
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	marketWS := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/market"
	userWS := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/user"
	env := client.ForkEnvironmentConfig(client.EnvironmentConfigFork{
		Clob: &client.ClobEndpointsFork{
			Market: &client.WebSocketEndpointFork{WS: &marketWS},
			User:   &client.WebSocketEndpointFork{WS: &userWS},
		},
	})
	sc, err := client.NewSecureClient(client.SecureClientConfig{
		PublicClientOptions: client.PublicClientOptions{Environment: &env},
		Account: client.AccountIdentity{
			Signer:     types.EvmAddress("0x0000000000000000000000000000000000000001"),
			SignerType: client.SignerTypeOwner,
			Wallet:     types.EvmAddress("0x0000000000000000000000000000000000000001"),
			WalletType: gamma.WalletTypeEOA,
		},
		Credentials: clob.ApiKeyCreds{
			Key:        bindings.ToApiKey("test-key"),
			Secret:     "test-secret",
			Passphrase: "test-passphrase",
		},
	})
	if err != nil {
		t.Fatalf("NewSecureClient: %v", err)
	}

	handle, err := Subscribe(context.Background(), sc, []SubscriptionSpec{
		MarketSubscription{Topic: TopicMarket, AssetIds: []string{"tok-1"}, CustomFeatureEnabled: true},
		UserSubscription{Topic: TopicUser, Markets: []string{condID}},
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	var gotMarket, gotUser bool
	deadline := time.After(3 * time.Second)
	for !gotMarket || !gotUser {
		select {
		case ev, ok := <-handle.Events():
			if !ok {
				t.Fatal("merged Events channel closed before receiving both events")
			}
			switch e := ev.(type) {
			case subscriptions.MarketBestBidAskEvent:
				if e.Payload.AssetId == "tok-1" {
					gotMarket = true
				}
			case subscriptions.UserOrderEvent:
				if e.Payload.Id == "ord-1" {
					gotUser = true
				}
			}
		case <-deadline:
			t.Fatalf("timed out waiting for merged events: gotMarket=%v gotUser=%v", gotMarket, gotUser)
		}
	}

	// EndAuthentication must close active subscriptions and invalidate the SecureClient.
	nextPub, err := sc.EndAuthentication(context.Background(), nil)
	if err != nil || nextPub == nil {
		t.Fatalf("EndAuthentication: nextPub=%v err=%v", nextPub, err)
	}
	select {
	case _, ok := <-handle.Events():
		if ok {
			t.Fatal("expected merged handle closed after EndAuthentication")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for merged handle close on EndAuthentication")
	}

	// Further Subscribe on ended SecureClient must return *types.InvariantError.
	_, err = Subscribe(context.Background(), sc, []SubscriptionSpec{
		UserSubscription{Topic: TopicUser},
	})
	var invErr *types.InvariantError
	if !errors.As(err, &invErr) {
		t.Fatalf("Subscribe after EndAuthentication err = %v, want *types.InvariantError", err)
	}
}
