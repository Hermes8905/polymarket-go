package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/types"
)

func TestJsonRpcClientEthCallAndEstimateGas(t *testing.T) {
	to := types.EvmAddress("0x0000000000000000000000000000000000000001")
	from := types.EvmAddress("0x0000000000000000000000000000000000000002")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req["method"] {
		case "eth_call":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"0xabcdef"}`))
		case "eth_estimateGas":
			params := req["params"].([]any)[0].(map[string]any)
			if params["from"] != string(from) || params["gasPrice"] != "0x3b9aca00" || params["value"] != "0x0" {
				t.Errorf("unexpected eth_estimateGas params: %#v", params)
			}
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"0x15650"}`))
		default:
			http.Error(w, "unexpected method", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	rpc := NewJsonRpcClient(JsonRpcClientConfig{URL: srv.URL})
	res, err := rpc.EthCall(context.Background(), EthCallRequest{To: to, Data: "0x12345678"})
	if err != nil || res != "0xabcdef" {
		t.Fatalf("EthCall = (%q, %v)", res, err)
	}

	data := types.HexString("0x12345678")
	gas, err := rpc.EthEstimateGas(context.Background(), EthEstimateGasRequest{
		To:       to,
		From:     &from,
		Data:     &data,
		GasPrice: big.NewInt(1_000_000_000),
		Value:    big.NewInt(0),
	})
	if err != nil || gas.Cmp(big.NewInt(87_632)) != 0 {
		t.Fatalf("EthEstimateGas = (%v, %v)", gas, err)
	}
}

func TestJsonRpcClientEthCallBatchAndSplitRecovery(t *testing.T) {
	to := types.EvmAddress("0x0000000000000000000000000000000000000001")

	t.Run("matches out-of-order responses by id", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"jsonrpc":"2.0","id":2,"result":"0xbbbb"},{"jsonrpc":"2.0","id":1,"result":"0xaaaa"}]`))
		}))
		defer srv.Close()

		rpc := NewJsonRpcClient(JsonRpcClientConfig{URL: srv.URL})
		got, err := rpc.EthCallBatch(context.Background(), []EthCallRequest{
			{To: to, Data: "0x11111111"},
			{To: to, Data: "0x22222222"},
		})
		if err != nil {
			t.Fatalf("EthCallBatch: %v", err)
		}
		if len(got) != 2 || got[0] != "0xaaaa" || got[1] != "0xbbbb" {
			t.Fatalf("unexpected batch order: %v", got)
		}
	})

	t.Run("splits 5xx batches recursively while preserving order", func(t *testing.T) {
		var count atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			count.Add(1)
			body, _ := io.ReadAll(r.Body)
			if len(body) > 0 && body[0] == '[' {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			var req struct {
				ID     int   `json:"id"`
				Params []any `json:"params"`
			}
			_ = json.Unmarshal(body, &req)
			callObj := req.Params[0].(map[string]any)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result":  callObj["data"],
			})
		}))
		defer srv.Close()

		rpc := NewJsonRpcClient(JsonRpcClientConfig{URL: srv.URL})
		got, err := rpc.EthCallBatch(context.Background(), []EthCallRequest{
			{To: to, Data: "0x11111111"},
			{To: to, Data: "0x22222222"},
			{To: to, Data: "0x33333333"},
			{To: to, Data: "0x44444444"},
		})
		if err != nil {
			t.Fatalf("EthCallBatch split failed: %v", err)
		}
		want := []types.HexString{"0x11111111", "0x22222222", "0x33333333", "0x44444444"}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("got[%d]=%q, want %q", i, got[i], want[i])
			}
		}
		// 4 -> [2, 2] -> [1, 1, 1, 1] = 1 + 2 + 4 = 7 requests.
		if count.Load() != 7 {
			t.Fatalf("request count = %d, want 7", count.Load())
		}
	})
}

func TestJsonRpcClientErrorsAndContractRevertMapping(t *testing.T) {
	to := types.EvmAddress("0x0000000000000000000000000000000000000001")

	t.Run("maps JSON-RPC revert errors and detects them via IsJsonRpcContractRevert", func(t *testing.T) {
		for _, tc := range []struct {
			code   int
			msg    string
			data   any
			revert bool
		}{
			{3, "execution reverted: insufficient allowance", nil, true},
			{-32000, "execution reverted", nil, true},
			{-32003, "transaction revert", nil, true},
			{-32015, "vm error", "invalid opcode", true},
			{-32603, "internal error", map[string]string{"detail": "Revert"}, true},
			{-32602, "execution reverted", nil, false}, // invalid params code not in revert set
			{-32000, "header not found", nil, false},
		} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      1,
					"error": map[string]any{
						"code":    tc.code,
						"message": tc.msg,
						"data":    tc.data,
					},
				})
			}))
			rpc := NewJsonRpcClient(JsonRpcClientConfig{URL: srv.URL})
			_, err := rpc.EthCall(context.Background(), EthCallRequest{To: to, Data: "0x12345678"})
			srv.Close()

			var rejected *RequestRejectedError
			if !errors.As(err, &rejected) || rejected.Status != http.StatusOK {
				t.Fatalf("code=%d: expected RequestRejectedError(200), got %v", tc.code, err)
			}
			if got := IsJsonRpcContractRevert(err); got != tc.revert {
				t.Fatalf("code=%d msg=%q: IsJsonRpcContractRevert=%v, want %v", tc.code, tc.msg, got, tc.revert)
			}
		}
	})

	t.Run("rejects malformed non-hex result and non-2xx HTTP status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"not-hex"}`))
		}))
		defer srv.Close()

		rpc := NewJsonRpcClient(JsonRpcClientConfig{URL: srv.URL})
		_, err := rpc.EthCall(context.Background(), EthCallRequest{To: to, Data: "0x12345678"})
		var unexpected *UnexpectedResponseError
		if !errors.As(err, &unexpected) {
			t.Fatalf("expected UnexpectedResponseError, got %v", err)
		}

		srv502 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		}))
		defer srv502.Close()

		rpc502 := NewJsonRpcClient(JsonRpcClientConfig{URL: srv502.URL})
		_, err = rpc502.EthCall(context.Background(), EthCallRequest{To: to, Data: "0x12345678"})
		var rejected *RequestRejectedError
		if !errors.As(err, &rejected) || rejected.Status != http.StatusBadGateway {
			t.Fatalf("expected RequestRejectedError(502), got %v", err)
		}
	})

	t.Run("maps context cancellation to RequestAbortedError and per-attempt timeout to TransportError", func(t *testing.T) {
		canceledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		rpc := NewJsonRpcClient(JsonRpcClientConfig{URL: "http://127.0.0.1:1"})
		_, err := rpc.EthCall(canceledCtx, EthCallRequest{To: to, Data: "0x1234"})
		var aborted *RequestAbortedError
		if !errors.As(err, &aborted) {
			t.Fatalf("expected RequestAbortedError, got %v", err)
		}

		slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}))
		defer slowSrv.Close()

		shortTimeout := 25 * time.Millisecond
		rpcSlow := NewJsonRpcClient(JsonRpcClientConfig{URL: slowSrv.URL})
		_, err = rpcSlow.EthCall(context.Background(), EthCallRequest{To: to, Data: "0x1234"}, RequestOptions{
			Timeout: &shortTimeout,
		})
		var transport *TransportError
		if !errors.As(err, &transport) {
			t.Fatalf("expected TransportError on per-attempt timeout, got %v", err)
		}
	})
}

func TestWalletDepositFactoryProbeAndClientRpcAccessor(t *testing.T) {
	signer := types.EvmAddress("0xf39fd6e51aad88f6f4ce6ab8827279cfffb92266")
	cfg := Production().WalletDerivation

	// Beacon factory returning non-zero beacon address.
	beaconSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"0x0000000000000000000000007a18edfe055488a3128f01f563e5b479d92ffc3a"}`))
	}))
	defer beaconSrv.Close()

	env := ForkEnvironmentConfig(EnvironmentConfigFork{RPC: &beaconSrv.URL})
	pub := NewPublicClient(PublicClientOptions{Environment: &env})
	if pub.Rpc() == nil || pub.Rpc().URL() != beaconSrv.URL {
		t.Fatalf("expected PublicClient.Rpc() wired to %s", beaconSrv.URL)
	}

	derivedBeacon, err := DeriveCurrentDepositWalletAddress(context.Background(), pub.Rpc(), signer, cfg)
	if err != nil {
		t.Fatalf("DeriveCurrentDepositWalletAddress(beacon): %v", err)
	}
	wantBeacon, _ := DeriveBeaconDepositWalletAddress(signer, cfg)
	if !types.IsSameEvmAddress(derivedBeacon, wantBeacon) {
		t.Fatalf("got %s, want beacon %s", derivedBeacon, wantBeacon)
	}

	// Legacy UUPS factory reverting on beacon() selector.
	uupsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":3,"message":"execution reverted"}}`))
	}))
	defer uupsSrv.Close()

	derivedUups, err := DeriveCurrentDepositWalletAddress(context.Background(), NewJsonRpcClient(JsonRpcClientConfig{URL: uupsSrv.URL}), signer, cfg)
	if err != nil {
		t.Fatalf("DeriveCurrentDepositWalletAddress(uups): %v", err)
	}
	wantUups, _ := DeriveUupsDepositWalletAddress(signer, cfg)
	if !types.IsSameEvmAddress(derivedUups, wantUups) {
		t.Fatalf("got %s, want uups %s", derivedUups, wantUups)
	}
}
