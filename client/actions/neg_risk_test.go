package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Hermes8905/polymarket-go/bindings/relayer"
	"github.com/Hermes8905/polymarket-go/client"
)

func TestNegRiskConvertHorizontalSplitAndMerge(t *testing.T) {
	signer := newHardhatTestSigner(t)
	safeAddr, _ := client.DeriveSafeWalletAddress(signer.addr, client.Production().WalletDerivation)

	// Valid protocol V2 neg-risk condition ID: module 0x02, arity 0x0003 (3 real conditions), index 0x0002.
	condID := "0x02111111111111111111111111111111110003000000000000000000000002"
	amount := big.NewInt(2_500_000)

	var submitted []relayer.RelayerLegacyExecuteRequest
	relayerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/account/transactions/params":
			_, _ = w.Write([]byte(`{"address":"0x3333333333333333333333333333333333333333","nonce":"1"}`))
		case "/submit":
			var req relayer.RelayerLegacyExecuteRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			submitted = append(submitted, req)
			_, _ = fmt.Fprintf(w, `{"state":"STATE_NEW","transactionHash":null,"transactionID":"nr-%d"}`, len(submitted))
		}
	}))
	defer relayerSrv.Close()

	auth := client.RelayerApiKey(client.RelayerApiKeyConfig{Key: "k", Address: string(signer.addr)})
	safeClient := newTestSecureClientForWallet(t, relayerSrv.URL, "", "", "", signer, safeAddr, auth)
	eoaClient := newTestSecureClientForWallet(t, relayerSrv.URL, "", "", "", signer, signer.addr, nil)

	if _, err := Convert(context.Background(), safeClient, PrepareConvertRequest{ConditionID: condID, Amount: amount}); err != nil {
		t.Fatalf("Convert(Safe): %v", err)
	}
	if _, err := HorizontalSplit(context.Background(), safeClient, PrepareHorizontalSplitRequest{ConditionID: condID, Amount: amount}); err != nil {
		t.Fatalf("HorizontalSplit(Safe): %v", err)
	}
	if _, err := HorizontalMerge(context.Background(), eoaClient, PrepareHorizontalMergeRequest{ConditionID: condID, Amount: amount}); err != nil {
		t.Fatalf("HorizontalMerge(EOA): %v", err)
	}

	if len(submitted) != 2 {
		t.Fatalf("expected 2 Safe relayer submissions, got %d", len(submitted))
	}
	if len(signer.SentTransactions()) != 1 {
		t.Fatalf("expected 1 EOA direct transaction, got %d", len(signer.SentTransactions()))
	}

	// Out-of-bounds condition index (0x0004 > arity 0x0003) must fail with UserInputError.
	badCondID := "0x02111111111111111111111111111111110003000000000000000000000004"
	_, err := Convert(context.Background(), safeClient, PrepareConvertRequest{ConditionID: badCondID, Amount: amount})
	var uie *client.UserInputError
	if !errors.As(err, &uie) {
		t.Fatalf("expected *client.UserInputError, got %v", err)
	}
}
