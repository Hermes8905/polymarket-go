package actions

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/relayer"
	"github.com/Hermes8905/polymarket-go/client"
	"github.com/Hermes8905/polymarket-go/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
)

func encodeUint256WordHex(v *big.Int) string {
	var word [32]byte
	v.FillBytes(word[:])
	return "0x" + hex.EncodeToString(word[:])
}

func encodeBoolWordHex(b bool) string {
	var word [32]byte
	if b {
		word[31] = 1
	}
	return "0x" + hex.EncodeToString(word[:])
}

func encodeUint256SliceHex(vals ...*big.Int) string {
	uint256Slice, _ := abi.NewType("uint256[]", "", nil)
	encoded, _ := (abi.Arguments{{Type: uint256Slice}}).Pack(vals)
	return "0x" + hex.EncodeToString(encoded)
}

func TestEndToEndApprovalMergeAndRedeemFlows(t *testing.T) {
	signer := newHardhatTestSigner(t)
	safeAddr, err := client.DeriveSafeWalletAddress(signer.addr, client.Production().WalletDerivation)
	if err != nil {
		t.Fatalf("DeriveSafeWalletAddress: %v", err)
	}

	ctfCondID := "0x1111111111111111111111111111111111111111111111111111111111111111"
	negRiskCondID := "0x2222222222222222222222222222222222222222222222222222222222222222"
	v2CondID := "0x012def24bfb0c5c57fb236fac08b94236a0000000000000000000000000000"
	v2YesPos, _ := client.DeriveOutcomePositionID(bindings.ConditionId(v2CondID), 0)
	v2NoPos, _ := client.DeriveOutcomePositionID(bindings.ConditionId(v2CondID), 1)

	// Fake Gamma server serving CTF standard, CTF neg-risk, and Protocol V2 markets.
	gammaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		cid := r.URL.Query().Get("condition_ids")
		var marketJSON string
		switch cid {
		case ctfCondID:
			marketJSON = fmt.Sprintf(`{
				"id":"101","version":"v1","conditionId":%q,"negRisk":false,
				"outcomes":["Yes","No"],"clobTokenIds":["1001","1002"]
			}`, ctfCondID)
		case negRiskCondID:
			marketJSON = fmt.Sprintf(`{
				"id":"102","version":"v1","conditionId":%q,"negRisk":true,
				"outcomes":["Yes","No"],"clobTokenIds":["2001","2002"]
			}`, negRiskCondID)
		case v2CondID:
			marketJSON = fmt.Sprintf(`{
				"id":"103","version":"v2","conditionId":%q,"negRisk":false,
				"outcomes":["Yes","No"],"positionIds":[%q,%q]
			}`, v2CondID, v2YesPos, v2NoPos)
		default:
			_, _ = w.Write([]byte(`{"markets":[]}`))
			return
		}
		_, _ = fmt.Fprintf(w, `{"markets":[%s]}`, marketJSON)
	}))
	defer gammaSrv.Close()

	// Fake JSON-RPC server tracking approval checks and ERC-1155 balanceOfBatch / balanceOf reads.
	var rpcMu sync.Mutex
	var approvalMissing bool = true
	var seenRpcTargets []string

	rpcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")

		// Handle batch eth_call (used by SetupTradingApprovals -> 7 ERC20 + 10 ERC1155 = 17 calls).
		if len(body) > 0 && body[0] == '[' {
			var reqs []struct {
				ID     int   `json:"id"`
				Params []any `json:"params"`
			}
			_ = json.Unmarshal(body, &reqs)
			resps := make([]map[string]any, len(reqs))
			rpcMu.Lock()
			missing := approvalMissing
			rpcMu.Unlock()
			for i, req := range reqs {
				callObj := req.Params[0].(map[string]any)
				dataStr := callObj["data"].(string)
				var resHex string
				switch {
				case strings.HasPrefix(dataStr, "0xdd62ed3e"): // ERC20 allowance(owner, spender)
					if missing && i == 0 {
						resHex = encodeUint256WordHex(big.NewInt(0))
					} else {
						resHex = encodeUint256WordHex(client.MaxUint256())
					}
				case strings.HasPrefix(dataStr, "0xe985e9c5"): // ERC1155 isApprovedForAll(owner, op)
					if missing && i == len(reqs)-1 {
						resHex = encodeBoolWordHex(false)
					} else {
						resHex = encodeBoolWordHex(true)
					}
				default:
					resHex = encodeUint256WordHex(big.NewInt(0))
				}
				resps[i] = map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": resHex}
			}
			_ = json.NewEncoder(w).Encode(resps)
			return
		}

		// Handle single eth_call (balanceOfBatch or balanceOf).
		var req struct {
			ID     int   `json:"id"`
			Params []any `json:"params"`
		}
		_ = json.Unmarshal(body, &req)
		callObj := req.Params[0].(map[string]any)
		target := callObj["to"].(string)
		dataStr := callObj["data"].(string)
		rpcMu.Lock()
		seenRpcTargets = append(seenRpcTargets, target)
		rpcMu.Unlock()

		var resHex string
		switch {
		case strings.HasPrefix(dataStr, "0x4e1273f4"): // balanceOfBatch
			// YES = 5_000_000, NO = 3_000_000 -> merge 'max' = 3_000_000; V2 redeem emits 2 calls.
			resHex = encodeUint256SliceHex(big.NewInt(5_000_000), big.NewInt(3_000_000))
		case strings.HasPrefix(dataStr, "0x00fdd58e"): // ERC1155 balanceOf
			resHex = encodeUint256WordHex(big.NewInt(4_200_000))
		default:
			resHex = encodeUint256WordHex(big.NewInt(0))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": resHex})
	}))
	defer rpcSrv.Close()

	// Fake Relayer server capturing every submission and confirming immediately on GET.
	var relayerMu sync.Mutex
	var submitted []relayer.RelayerLegacyExecuteRequest
	nonce := 1

	relayerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/account/transactions/params":
			relayerMu.Lock()
			n := nonce
			relayerMu.Unlock()
			_, _ = fmt.Fprintf(w, `{"address":"0x3333333333333333333333333333333333333333","nonce":"%d"}`, n)
		case r.Method == http.MethodPost && r.URL.Path == "/submit":
			body, _ := io.ReadAll(r.Body)
			parsed, err := relayer.ParseRelayerLegacyExecuteRequest(body)
			if err != nil {
				t.Errorf("parse submit: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			relayerMu.Lock()
			submitted = append(submitted, parsed)
			id := fmt.Sprintf("tx-%d", len(submitted))
			nonce++
			relayerMu.Unlock()
			_, _ = fmt.Fprintf(w, `{"state":"STATE_NEW","transactionHash":null,"transactionID":%q}`, id)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/account/transactions/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/account/transactions/")
			hash := fmt.Sprintf("0x%064x", len(submitted))
			_, _ = fmt.Fprintf(w, `{"error_msg":null,"state":"STATE_CONFIRMED","transaction_hash":%q,"transaction_id":%q}`, hash, id)
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer relayerSrv.Close()

	auth := client.RelayerApiKey(client.RelayerApiKeyConfig{Key: "k", Address: string(signer.addr)})
	sc := newTestSecureClientForWallet(t, relayerSrv.URL, rpcSrv.URL, gammaSrv.URL, "", signer, safeAddr, auth)

	// Step A: Read on-chain approvals -> submit 2 missing approvals (1 ERC20 + 1 ERC1155) as Safe multisend (op 1) -> wait confirmed.
	if err := SetupTradingApprovals(context.Background(), sc); err != nil {
		t.Fatalf("SetupTradingApprovals: %v", err)
	}
	if len(submitted) != 1 {
		t.Fatalf("expected 1 batched approval submission, got %d", len(submitted))
	}
	if submitted[0].To != client.ProductionSafeMultisend || *submitted[0].SignatureParams.Operation != "1" {
		t.Fatalf("expected Safe multisend operation 1 for 2 missing approvals, got to=%s op=%v", submitted[0].To, submitted[0].SignatureParams.Operation)
	}

	// Mark all approvals satisfied -> second SetupTradingApprovals is a no-op.
	rpcMu.Lock()
	approvalMissing = false
	rpcMu.Unlock()
	if err := SetupTradingApprovals(context.Background(), sc); err != nil {
		t.Fatalf("SetupTradingApprovals(no-op): %v", err)
	}
	if len(submitted) != 1 {
		t.Fatalf("expected no submission when already approved, got %d", len(submitted))
	}

	// Step B: Merge CTF standard market with MaxAmount -> min(5e6, 3e6) = 3e6 -> CollateralAdapter.
	mergeHandle, err := MergeMarketPosition(context.Background(), sc, PrepareMergeMarketPositionRequest{
		ConditionID: ctfCondID,
		MaxAmount:   true,
	})
	if err != nil {
		t.Fatalf("MergeMarketPosition(CTF): %v", err)
	}
	mergeOut, err := mergeHandle.Wait(context.Background())
	if err != nil || mergeOut.TransactionHash == "" {
		t.Fatalf("mergeHandle.Wait: (%+v, %v)", mergeOut, err)
	}
	wantCTFMerge, _ := client.CtfMergePositionsCall(
		client.ProductionCollateralAdapter,
		client.ProductionCollateralToken,
		bindings.ConditionId(ctfCondID),
		big.NewInt(3_000_000),
	)
	if submitted[1].To != wantCTFMerge.To || submitted[1].Data != string(wantCTFMerge.Data) || *submitted[1].SignatureParams.Operation != "0" {
		t.Fatalf("CTF merge mismatch:\ngot:  to=%s data=%s\nwant: to=%s data=%s", submitted[1].To, submitted[1].Data, wantCTFMerge.To, wantCTFMerge.Data)
	}

	// Step C: Redeem CTF NegRisk market -> MUST target NegRiskCollateralAdapter (0xadA2...eAab), NOT deprecated NegRiskAdapter.
	redeemNRHandle, err := RedeemPositions(context.Background(), sc, PrepareRedeemPositionsRequest{
		ConditionID: negRiskCondID,
	})
	if err != nil {
		t.Fatalf("RedeemPositions(CTF NegRisk): %v", err)
	}
	if _, err := redeemNRHandle.Wait(context.Background()); err != nil {
		t.Fatalf("redeemNRHandle.Wait: %v", err)
	}
	wantNRRedeem, _ := client.CtfRedeemPositionsCall(
		client.ProductionNegRiskCollateralAdapter,
		client.ProductionCollateralToken,
		bindings.ConditionId(negRiskCondID),
	)
	if submitted[2].To != client.ProductionNegRiskCollateralAdapter || submitted[2].Data != string(wantNRRedeem.Data) {
		t.Fatalf("NegRisk redeem must target NegRiskCollateralAdapter:\ngot:  to=%s data=%s\nwant: to=%s data=%s", submitted[2].To, submitted[2].Data, wantNRRedeem.To, wantNRRedeem.Data)
	}

	// Step D: Redeem Protocol V2 market (both YES=5e6 and NO=3e6 held -> 2 Router.redeem calls batched via Safe multisend op 1).
	redeemV2Handle, err := RedeemPositions(context.Background(), sc, PrepareRedeemPositionsRequest{
		ConditionID: v2CondID,
	})
	if err != nil {
		t.Fatalf("RedeemPositions(V2): %v", err)
	}
	if _, err := redeemV2Handle.Wait(context.Background()); err != nil {
		t.Fatalf("redeemV2Handle.Wait: %v", err)
	}
	if submitted[3].To != client.ProductionSafeMultisend || *submitted[3].SignatureParams.Operation != "1" {
		t.Fatalf("expected V2 dual-outcome redeem to use Safe multisend op 1, got to=%s op=%v", submitted[3].To, submitted[3].SignatureParams.Operation)
	}

	// Step E: Redeem single V2 positionId (reads PositionManager.balanceOf = 4_200_000 -> Router.redeem).
	redeemPosHandle, err := RedeemPositions(context.Background(), sc, PrepareRedeemPositionsRequest{
		PositionID: string(v2YesPos),
	})
	if err != nil {
		t.Fatalf("RedeemPositions(V2 positionId): %v", err)
	}
	if _, err := redeemPosHandle.Wait(context.Background()); err != nil {
		t.Fatalf("redeemPosHandle.Wait: %v", err)
	}
	wantPosRedeem, _ := client.RouterRedeemCall(client.ProductionProtocolV2Router, v2CondID, 0, big.NewInt(4_200_000))
	if submitted[4].To != client.ProductionProtocolV2Router || submitted[4].Data != string(wantPosRedeem.Data) {
		t.Fatalf("V2 single position redeem mismatch")
	}

	// Step F: EOA account routes merge & redeem directly through Signer.SendTransaction without hitting relayer.
	eoaClient := newTestSecureClientForWallet(t, relayerSrv.URL, rpcSrv.URL, gammaSrv.URL, "", signer, signer.addr, nil)
	eoaHandle, err := MergeMarketPosition(context.Background(), eoaClient, PrepareMergeMarketPositionRequest{
		ConditionID: v2CondID,
		Amount:      big.NewInt(1_500_000),
	})
	if err != nil {
		t.Fatalf("MergeMarketPosition(EOA V2): %v", err)
	}
	if _, err := eoaHandle.Wait(context.Background()); err != nil {
		t.Fatalf("eoaHandle.Wait: %v", err)
	}
	sentEOA := signer.SentTransactions()
	if len(sentEOA) != 1 || sentEOA[0].To != client.ProductionProtocolV2Router || sentEOA[0].ChainID != 137 {
		t.Fatalf("unexpected EOA direct tx: %+v", sentEOA)
	}
	if len(submitted) != 5 {
		t.Fatalf("EOA merge must not submit to relayer; submitted=%d", len(submitted))
	}

	// Verify merge exceeding balance fails with UserInputError.
	_, err = MergeMarketPosition(context.Background(), sc, PrepareMergeMarketPositionRequest{
		ConditionID: ctfCondID,
		Amount:      big.NewInt(4_000_000), // exceeds min(5e6, 3e6)
	})
	var userErr *client.UserInputError
	if !errors.As(err, &userErr) {
		t.Fatalf("expected UserInputError when merge exceeds balance, got %v", err)
	}

	// Step G: Direct approval actions (EOA & Safe) + EOA SetupTradingApprovals + SplitMarketPosition + MergeComboPosition.
	if _, err := ApproveErc20(context.Background(), eoaClient, PrepareErc20ApprovalRequest{
		MaxAmount:      true,
		SpenderAddress: string(client.ProductionProtocolV2Router),
		TokenAddress:   string(client.ProductionCollateralToken),
	}); err != nil {
		t.Fatalf("ApproveErc20(EOA): %v", err)
	}
	approvedTrue := true
	if _, err := ApproveErc1155ForAll(context.Background(), sc, PrepareErc1155ApprovalForAllRequest{
		Approved:        &approvedTrue,
		OperatorAddress: string(client.ProductionCollateralAdapter),
		TokenAddress:    string(client.ProductionConditionalTokens),
	}); err != nil {
		t.Fatalf("ApproveErc1155ForAll(Safe): %v", err)
	}

	rpcMu.Lock()
	approvalMissing = true
	rpcMu.Unlock()
	prevEOACount := len(signer.SentTransactions())
	if err := SetupTradingApprovals(context.Background(), eoaClient); err != nil {
		t.Fatalf("SetupTradingApprovals(EOA): %v", err)
	}
	if len(signer.SentTransactions()) != prevEOACount+2 {
		t.Fatalf("expected 2 direct EOA approval txs, got %d", len(signer.SentTransactions())-prevEOACount)
	}

	if _, err := SplitMarketPosition(context.Background(), sc, PrepareSplitMarketPositionRequest{
		ConditionID: ctfCondID,
		Amount:      big.NewInt(1_000_000),
	}); err != nil {
		t.Fatalf("SplitMarketPosition(CTF): %v", err)
	}

	leg1, _ := client.DeriveOutcomePositionID(bindings.ConditionId("0x01111111111111111111111111111111110000000000000000000000000001"), 0)
	leg2, _ := client.DeriveOutcomePositionID(bindings.ConditionId("0x01222222222222222222222222222222220000000000000000000000000002"), 1)
	if _, err := MergeComboPosition(context.Background(), sc, PrepareMergeComboPositionRequest{
		Legs:      []bindings.PositionId{leg1, leg2},
		MaxAmount: true,
	}); err != nil {
		t.Fatalf("MergeComboPosition(Safe): %v", err)
	}
	lastSubmitted := submitted[len(submitted)-1]
	if lastSubmitted.To != client.ProductionSafeMultisend || *lastSubmitted.SignatureParams.Operation != "1" {
		t.Fatalf("expected combo merge (prepareCondition + router.merge) to batch via SafeMultisend op=1")
	}
}

func TestFetchTradingApprovalsStateAndIndexedResolution(t *testing.T) {
	signer := newHardhatTestSigner(t)
	contracts := client.Production().Contracts
	erc20Spenders := []types.EvmAddress{
		contracts.StandardExchange,
		contracts.NegRiskExchange,
		contracts.CollateralAdapter,
		contracts.NegRiskCollateralAdapter,
		contracts.ProtocolV2Router,
		contracts.ExchangeV3,
		contracts.PerpsDepositContract,
	}
	erc1155Pairs := [][2]types.EvmAddress{
		{contracts.ConditionalTokens, contracts.StandardExchange},
		{contracts.ConditionalTokens, contracts.NegRiskExchange},
		{contracts.ConditionalTokens, contracts.CollateralAdapter},
		{contracts.ConditionalTokens, contracts.NegRiskCollateralAdapter},
		{contracts.ConditionalTokens, contracts.AutoRedeemOperator},
		{contracts.ConditionalTokens, contracts.BinaryModule},
		{contracts.ConditionalTokens, contracts.NegRiskModule},
		{contracts.PositionManager, contracts.ProtocolV2Router},
		{contracts.PositionManager, contracts.ExchangeV3},
		{contracts.PositionManager, contracts.AutoRedeemOperator},
	}

	var rows []map[string]any
	for i, sp := range erc20Spenders {
		approved := i != 2 // make CollateralAdapter unapproved
		rows = append(rows, map[string]any{
			"token":    contracts.CollateralToken,
			"spender":  sp,
			"standard": "ERC20",
			"amount":   "max",
			"approved": approved,
		})
	}
	for i, pair := range erc1155Pairs {
		approved := i != 0 // make StandardExchange ERC1155 unapproved
		rows = append(rows, map[string]any{
			"token":    pair[0],
			"spender":  pair[1],
			"standard": "ERC1155",
			"approved": approved,
		})
	}
	// Add an unknown ERC721 row to ensure forward-compatible catalog rows are ignored.
	rows = append(rows, map[string]any{
		"token":    "0x9999999999999999999999999999999999999999",
		"spender":  "0x8888888888888888888888888888888888888888",
		"standard": "ERC721",
		"approved": "yes",
	})

	dataSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/approvals" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"address":   signer.addr,
				"chain_id":  137,
				"contracts": rows,
			},
		})
	}))
	defer dataSrv.Close()

	env := client.ForkEnvironmentConfig(client.EnvironmentConfigFork{
		Data: &client.RestEndpointFork{Rest: &dataSrv.URL},
	})
	pub := client.NewPublicClient(client.PublicClientOptions{Environment: &env})

	state, err := FetchTradingApprovalsState(context.Background(), pub, FetchTradingApprovalsStateRequest{
		User: string(signer.addr),
	})
	if err != nil {
		t.Fatalf("FetchTradingApprovalsState: %v", err)
	}
	if state.IsFullyApproved {
		t.Fatal("expected IsFullyApproved == false")
	}
	if len(state.Missing.Erc20) != 1 || state.Missing.Erc20[0].SpenderAddress != contracts.CollateralAdapter {
		t.Fatalf("unexpected missing ERC20: %+v", state.Missing.Erc20)
	}
	if len(state.Missing.Erc1155) != 1 || state.Missing.Erc1155[0].OperatorAddress != contracts.StandardExchange {
		t.Fatalf("unexpected missing ERC1155: %+v", state.Missing.Erc1155)
	}
}
