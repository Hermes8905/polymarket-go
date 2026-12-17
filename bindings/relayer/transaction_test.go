package relayer

import (
	"encoding/json"
	"testing"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/types"
)

const (
	testAddr1 = "0x1111111111111111111111111111111111111111"
	testAddr2 = "0x2222222222222222222222222222222222222222"
	testAddr3 = "0x3333333333333333333333333333333333333333"
	testHash  = "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

func TestRelayerTransactionTypeAndState(t *testing.T) {
	for _, tc := range []RelayerTransactionType{
		RelayerTransactionTypeSafe,
		RelayerTransactionTypeProxy,
		RelayerTransactionTypeSafeCreate,
		RelayerTransactionTypeWallet,
		RelayerTransactionTypeWalletCreate,
	} {
		parsed, err := ParseRelayerTransactionType(string(tc))
		if err != nil || parsed != tc {
			t.Fatalf("ParseRelayerTransactionType(%q) = (%q, %v)", tc, parsed, err)
		}
	}
	if _, err := ParseRelayerTransactionType("UNKNOWN"); err == nil {
		t.Fatal("expected error for unknown transaction type")
	}

	for _, st := range []RelayerTransactionState{
		RelayerTransactionStateNew,
		RelayerTransactionStateExecuted,
		RelayerTransactionStateMined,
		RelayerTransactionStateConfirmed,
		RelayerTransactionStateInvalid,
		RelayerTransactionStateFailed,
	} {
		parsed, err := ParseRelayerTransactionState(string(st))
		if err != nil || parsed != st {
			t.Fatalf("ParseRelayerTransactionState(%q) = (%q, %v)", st, parsed, err)
		}
	}
	if _, err := ParseRelayerTransactionState("BOGUS"); err == nil {
		t.Fatal("expected error for unknown transaction state")
	}
}

func TestParseRelayerExecuteParams(t *testing.T) {
	p, err := ParseRelayerExecuteParams([]byte(`{"address":"` + testAddr1 + `","nonce":"42"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.Address != types.EvmAddress(testAddr1) || p.Nonce != "42" {
		t.Fatalf("unexpected params: %+v", p)
	}

	for _, bad := range []string{
		`{"address":"not-an-addr","nonce":"1"}`,
		`{"address":"` + testAddr1 + `","nonce":""}`,
		`{"address":"` + testAddr1 + `"}`,
		`[]`,
	} {
		if _, err := ParseRelayerExecuteParams([]byte(bad)); err == nil {
			t.Fatalf("expected error for %s", bad)
		}
	}
}

func TestParseRelayerExecuteRequestUnion(t *testing.T) {
	safeJSON := `{
		"data":"0xdeadbeef",
		"from":"` + testAddr1 + `",
		"proxyWallet":"` + testAddr2 + `",
		"nonce":"7",
		"signature":"0x1234",
		"signatureParams":{"operation":"0","gasPrice":"0","gasToken":"0x0000000000000000000000000000000000000000"},
		"to":"` + testAddr3 + `",
		"type":"SAFE"
	}`
	req, err := ParseRelayerExecuteRequest([]byte(safeJSON))
	if err != nil {
		t.Fatalf("ParseRelayerExecuteRequest(SAFE): %v", err)
	}
	legacy, ok := req.(RelayerLegacyExecuteRequest)
	if !ok || legacy.Type != RelayerTransactionTypeSafe || legacy.Nonce == nil || *legacy.Nonce != "7" {
		t.Fatalf("unexpected SAFE request: %#v", req)
	}

	dwJSON := `{
		"depositWalletParams":{
			"calls":[{"data":"0xabcd","target":"` + testAddr3 + `","value":"0"}],
			"deadline":"1800000000",
			"depositWallet":"` + testAddr2 + `"
		},
		"from":"` + testAddr1 + `",
		"nonce":"3",
		"signature":"0x5678",
		"to":"` + testAddr3 + `",
		"type":"WALLET"
	}`
	req, err = ParseRelayerExecuteRequest([]byte(dwJSON))
	if err != nil {
		t.Fatalf("ParseRelayerExecuteRequest(WALLET): %v", err)
	}
	dw, ok := req.(RelayerDepositWalletExecuteRequest)
	if !ok || dw.Type != RelayerTransactionTypeWallet || len(dw.DepositWalletParams.Calls) != 1 {
		t.Fatalf("unexpected WALLET request: %#v", req)
	}

	createJSON := `{"from":"` + testAddr1 + `","to":"` + testAddr3 + `","type":"WALLET-CREATE"}`
	req, err = ParseRelayerExecuteRequest([]byte(createJSON))
	if err != nil {
		t.Fatalf("ParseRelayerExecuteRequest(WALLET-CREATE): %v", err)
	}
	if _, ok := req.(RelayerDepositWalletCreateRequest); !ok {
		t.Fatalf("unexpected WALLET-CREATE request: %#v", req)
	}

	// Empty calls array must be rejected.
	badDW := `{
		"depositWalletParams":{"calls":[],"deadline":"1","depositWallet":"` + testAddr2 + `"},
		"from":"` + testAddr1 + `","nonce":"1","signature":"0x12","to":"` + testAddr3 + `","type":"WALLET"
	}`
	if _, err := ParseRelayerExecuteRequest([]byte(badDW)); err == nil {
		t.Fatal("expected error for empty depositWalletParams.calls")
	}
}

func TestParseRelayerExecuteResponse(t *testing.T) {
	resp, err := ParseRelayerExecuteResponse([]byte(`{"state":"STATE_NEW","transactionHash":null,"transactionID":"tx-123"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.State != RelayerTransactionStateNew || resp.TransactionHash != nil || resp.TransactionID != bindings.ToTransactionId("tx-123") {
		t.Fatalf("unexpected response: %+v", resp)
	}

	var viaUnmarshal RelayerExecuteResponse
	if err := json.Unmarshal([]byte(`{"state":"STATE_MINED","transactionHash":"`+testHash+`","transactionID":"tx-456"}`), &viaUnmarshal); err != nil {
		t.Fatalf("UnmarshalJSON failed: %v", err)
	}
	if viaUnmarshal.TransactionHash == nil || *viaUnmarshal.TransactionHash != types.TxHash(testHash) {
		t.Fatalf("unexpected transactionHash: %+v", viaUnmarshal.TransactionHash)
	}

	if _, err := ParseRelayerExecuteResponse([]byte(`{"state":"STATE_NEW","transactionID":""}`)); err == nil {
		t.Fatal("expected error for empty transactionID")
	}
}

func TestParseRelayerDeployedResponse(t *testing.T) {
	resp, err := ParseRelayerDeployedResponse([]byte(`{"deployed":true}`))
	if err != nil || !resp.Deployed {
		t.Fatalf("unexpected deployed response: %+v, err=%v", resp, err)
	}
	if _, err := ParseRelayerDeployedResponse([]byte(`{"deployed":"true"}`)); err == nil {
		t.Fatal("expected error for non-boolean deployed")
	}
}

func TestParseGaslessTransaction(t *testing.T) {
	tx, err := ParseGaslessTransaction([]byte(`{
		"error_msg": null,
		"state": "STATE_NEW",
		"transaction_hash": "",
		"transaction_id": "tx-1"
	}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tx.ErrorMsg != nil || tx.TransactionHash != nil || tx.State != RelayerTransactionStateNew || tx.TransactionID != "tx-1" {
		t.Fatalf("unexpected gasless tx: %+v", tx)
	}

	tx2, err := ParseGaslessTransaction([]byte(`{
		"error_msg": "execution reverted",
		"state": "STATE_FAILED",
		"transaction_hash": "` + testHash + `",
		"transaction_id": "tx-2"
	}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tx2.ErrorMsg == nil || *tx2.ErrorMsg != "execution reverted" || tx2.TransactionHash == nil || *tx2.TransactionHash != types.TxHash(testHash) {
		t.Fatalf("unexpected gasless tx2: %+v", tx2)
	}

	// Null transaction_hash must fail (TS schema only allows "" or valid TxHash).
	if _, err := ParseGaslessTransaction([]byte(`{"state":"STATE_NEW","transaction_hash":null,"transaction_id":"tx-3"}`)); err == nil {
		t.Fatal("expected error for null transaction_hash")
	}
}
