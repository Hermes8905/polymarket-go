package actions

import (
	"context"
	"crypto/ecdsa"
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
	"github.com/Hermes8905/polymarket-go/bindings/clob"
	"github.com/Hermes8905/polymarket-go/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/bindings/relayer"
	"github.com/Hermes8905/polymarket-go/client"
	"github.com/Hermes8905/polymarket-go/types"
	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// Public Hardhat test account #0 private key (offline testing only).
const hardhatTestPrivKeyHex = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"

type localOnchainTestSigner struct {
	mu      sync.Mutex
	key     *ecdsa.PrivateKey
	addr    types.EvmAddress
	sentTxs []client.SignerTransactionRequest
	txSeq   int
}

func newHardhatTestSigner(t *testing.T) *localOnchainTestSigner {
	t.Helper()
	key, err := crypto.HexToECDSA(hardhatTestPrivKeyHex)
	if err != nil {
		t.Fatalf("parse hardhat test key: %v", err)
	}
	addr := types.EvmAddressFromCommon(crypto.PubkeyToAddress(key.PublicKey))
	return &localOnchainTestSigner{key: key, addr: addr}
}

func (s *localOnchainTestSigner) GetAddress(context.Context) (types.EvmAddress, error) {
	return s.addr, nil
}

func (s *localOnchainTestSigner) SignMessage(_ context.Context, message types.HexString) (types.EvmSignature, error) {
	raw, err := decodeCallHexBytes(message)
	if err != nil {
		return "", err
	}
	hash := accounts.TextHash(raw)
	return client.SignDigest(common.BytesToHash(hash), s.key)
}

func (s *localOnchainTestSigner) SignTypedData(_ context.Context, payload client.TypedDataPayload) (types.EvmSignature, error) {
	digest, err := hashTestBatchTypedData(payload)
	if err != nil {
		return "", err
	}
	return client.SignDigest(digest, s.key)
}

func (s *localOnchainTestSigner) SendTransaction(_ context.Context, req client.SignerTransactionRequest) (client.TransactionHandle, error) {
	s.mu.Lock()
	s.sentTxs = append(s.sentTxs, req)
	s.txSeq++
	seq := s.txSeq
	s.mu.Unlock()

	h := types.TxHash(fmt.Sprintf("0x%064x", seq))
	return &staticTxHandle{hash: h}, nil
}

func (s *localOnchainTestSigner) SentTransactions() []client.SignerTransactionRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]client.SignerTransactionRequest, len(s.sentTxs))
	copy(out, s.sentTxs)
	return out
}

type staticTxHandle struct {
	hash types.TxHash
}

func (h *staticTxHandle) TransactionHash() *types.TxHash         { cp := h.hash; return &cp }
func (h *staticTxHandle) TransactionID() *bindings.TransactionId { return nil }
func (h *staticTxHandle) Wait(context.Context) (client.TransactionOutcome, error) {
	return client.TransactionOutcome{TransactionHash: h.hash}, nil
}

// hashTestBatchTypedData computes EIP-712 digest for DepositWallet Batch typed data payloads.
func hashTestBatchTypedData(payload client.TypedDataPayload) (common.Hash, error) {
	if payload.PrimaryType != "Batch" {
		return common.Hash{}, fmt.Errorf("unsupported test typed data primaryType: %s", payload.PrimaryType)
	}
	bytes32Type, _ := abi.NewType("bytes32", "", nil)
	uint256Type, _ := abi.NewType("uint256", "", nil)
	addressType, _ := abi.NewType("address", "", nil)

	domainTypeHash := crypto.Keccak256Hash([]byte("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"))
	domainEncoded, err := (abi.Arguments{
		{Type: bytes32Type},
		{Type: bytes32Type},
		{Type: bytes32Type},
		{Type: uint256Type},
		{Type: addressType},
	}).Pack(
		domainTypeHash,
		crypto.Keccak256Hash([]byte(payload.Domain.Name)),
		crypto.Keccak256Hash([]byte(payload.Domain.Version)),
		big.NewInt(*payload.Domain.ChainID),
		payload.Domain.VerifyingContract.CommonAddress(),
	)
	if err != nil {
		return common.Hash{}, err
	}
	domainSep := crypto.Keccak256Hash(domainEncoded)

	callTypeHash := crypto.Keccak256Hash([]byte("Call(address target,uint256 value,bytes data)"))
	batchTypeHash := crypto.Keccak256Hash([]byte("Batch(address wallet,uint256 nonce,uint256 deadline,Call[] calls)Call(address target,uint256 value,bytes data)"))

	msgCalls := payload.Message["calls"].([]map[string]any)
	var callHashesConcat []byte
	for _, mc := range msgCalls {
		target := mc["target"].(types.EvmAddress)
		val := mc["value"].(*big.Int)
		dataHex := mc["data"].(types.HexString)
		dataBytes, err := decodeCallHexBytes(dataHex)
		if err != nil {
			return common.Hash{}, err
		}
		enc, err := (abi.Arguments{
			{Type: bytes32Type},
			{Type: addressType},
			{Type: uint256Type},
			{Type: bytes32Type},
		}).Pack(callTypeHash, target.CommonAddress(), val, crypto.Keccak256Hash(dataBytes))
		if err != nil {
			return common.Hash{}, err
		}
		h := crypto.Keccak256Hash(enc)
		callHashesConcat = append(callHashesConcat, h.Bytes()...)
	}
	callsArrayHash := crypto.Keccak256Hash(callHashesConcat)

	wallet := payload.Message["wallet"].(types.EvmAddress)
	nonce := payload.Message["nonce"].(*big.Int)
	deadline := payload.Message["deadline"].(*big.Int)

	structEnc, err := (abi.Arguments{
		{Type: bytes32Type},
		{Type: addressType},
		{Type: uint256Type},
		{Type: uint256Type},
		{Type: bytes32Type},
	}).Pack(batchTypeHash, wallet.CommonAddress(), nonce, deadline, callsArrayHash)
	if err != nil {
		return common.Hash{}, err
	}
	structHash := crypto.Keccak256Hash(structEnc)

	buf := make([]byte, 2+64)
	buf[0] = 0x19
	buf[1] = 0x01
	copy(buf[2:34], domainSep.Bytes())
	copy(buf[34:], structHash.Bytes())
	return crypto.Keccak256Hash(buf), nil
}

func recoverEthSignedMessageSigner(t *testing.T, digestHex types.HexString, sigHex string, safePacked bool) common.Address {
	t.Helper()
	rawDigest, err := decodeCallHexBytes(digestHex)
	if err != nil {
		t.Fatalf("decode digest: %v", err)
	}
	sigBytes, err := hex.DecodeString(strings.TrimPrefix(sigHex, "0x"))
	if err != nil || len(sigBytes) != 65 {
		t.Fatalf("invalid signature %q: err=%v len=%d", sigHex, err, len(sigBytes))
	}
	v := sigBytes[64]
	if safePacked {
		if v != 31 && v != 32 {
			t.Fatalf("expected packed Safe eth_sign v in {31,32}, got %d", v)
		}
		sigBytes[64] = v - 31 // crypto.SigToPub expects recovery id 0 or 1
	} else {
		if v >= 27 {
			sigBytes[64] = v - 27
		}
	}
	ethMsgHash := accounts.TextHash(rawDigest)
	pub, err := crypto.SigToPub(ethMsgHash, sigBytes)
	if err != nil {
		t.Fatalf("SigToPub: %v", err)
	}
	return crypto.PubkeyToAddress(*pub)
}

func newTestSecureClientForWallet(
	t *testing.T,
	relayerURL string,
	rpcURL string,
	gammaURL string,
	dataURL string,
	signer *localOnchainTestSigner,
	wallet types.EvmAddress,
	apiKey client.ApiKeyAuthorization,
) *client.SecureClient {
	t.Helper()
	pollMs := 1
	maxPolls := 5
	fork := client.EnvironmentConfigFork{
		Name:                   "test",
		RelayerPollFrequencyMs: &pollMs,
		RelayerMaxPolls:        &maxPolls,
	}
	if relayerURL != "" {
		fork.Relayer = &client.RestEndpointFork{Rest: &relayerURL}
	}
	if rpcURL != "" {
		fork.RPC = &rpcURL
	}
	if gammaURL != "" {
		fork.Gamma = &client.RestEndpointFork{Rest: &gammaURL}
	}
	if dataURL != "" {
		fork.Data = &client.RestEndpointFork{Rest: &dataURL}
	}
	env := client.ForkEnvironmentConfig(fork)
	identity := client.ResolveAccountIdentity(env, signer.addr, wallet)
	sc, err := client.NewSecureClient(client.SecureClientConfig{
		PublicClientOptions: client.PublicClientOptions{
			Environment: &env,
			APIKey:      apiKey,
		},
		Account: identity,
		Credentials: clob.ApiKeyCreds{
			Key:        bindings.ToApiKey("test-key"),
			Secret:     "dGVzdC1zZWNyZXQ=",
			Passphrase: "pass",
		},
		Signer: signer,
	})
	if err != nil {
		t.Fatalf("NewSecureClient: %v", err)
	}
	return sc
}

func TestSafeGaslessSingleAndMulticallFlowAndSignatureVerification(t *testing.T) {
	signer := newHardhatTestSigner(t)
	safeAddr, err := client.DeriveSafeWalletAddress(signer.addr, client.Production().WalletDerivation)
	if err != nil {
		t.Fatalf("DeriveSafeWalletAddress: %v", err)
	}

	var mu sync.Mutex
	var submitted []relayer.RelayerLegacyExecuteRequest
	var seenHeaders []http.Header
	pollCalls := 0
	txHash := "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	relayerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenHeaders = append(seenHeaders, r.Header.Clone())
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/account/transactions/params":
			if r.URL.Query().Get("type") != "SAFE" {
				t.Errorf("expected type=SAFE, got %q", r.URL.Query().Get("type"))
			}
			_, _ = w.Write([]byte(`{"address":"0x3333333333333333333333333333333333333333","nonce":"9"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/submit":
			body, _ := io.ReadAll(r.Body)
			req, err := relayer.ParseRelayerLegacyExecuteRequest(body)
			if err != nil {
				t.Errorf("invalid submit body: %v (%s)", err, string(body))
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			mu.Lock()
			submitted = append(submitted, req)
			idx := len(submitted)
			mu.Unlock()
			_, _ = fmt.Fprintf(w, `{"state":"STATE_NEW","transactionHash":null,"transactionID":"safe-tx-%d"}`, idx)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/account/transactions/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/account/transactions/")
			mu.Lock()
			pollCalls++
			step := pollCalls
			mu.Unlock()
			if step == 1 {
				_, _ = fmt.Fprintf(w, `{"error_msg":null,"state":"STATE_EXECUTED","transaction_hash":"","transaction_id":%q}`, id)
			} else {
				_, _ = fmt.Fprintf(w, `{"error_msg":null,"state":"STATE_CONFIRMED","transaction_hash":%q,"transaction_id":%q}`, txHash, id)
			}
		default:
			http.Error(w, "unexpected route "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer relayerSrv.Close()

	auth := client.RelayerApiKey(client.RelayerApiKeyConfig{Key: "test-rk", Address: string(signer.addr)})
	sc := newTestSecureClientForWallet(t, relayerSrv.URL, "", "", "", signer, safeAddr, auth)

	call1 := client.TransactionCall{
		To:   client.ProductionProtocolV2Router,
		Data: "0xdeadbeef",
	}
	call2 := client.TransactionCall{
		To:   client.ProductionCollateralAdapter,
		Data: "0xcafebabe",
	}

	// 1. Single call -> operation "0", direct target, poll until STATE_CONFIRMED.
	wf1, err := PrepareGaslessTransaction(sc, PrepareGaslessTransactionRequest{
		Calls:    []client.TransactionCall{call1},
		Metadata: "single-safe-call",
	})
	if err != nil {
		t.Fatalf("PrepareGaslessTransaction(single): %v", err)
	}
	handle1, err := client.CompleteWith(context.Background(), sc.Signer(), wf1)
	if err != nil {
		t.Fatalf("CompleteWith(single): %v", err)
	}
	outcome1, err := handle1.Wait(context.Background())
	if err != nil {
		t.Fatalf("handle1.Wait: %v", err)
	}
	if string(outcome1.TransactionHash) != txHash || outcome1.TransactionID == nil || *outcome1.TransactionID != "safe-tx-1" {
		t.Fatalf("unexpected outcome1: %+v", outcome1)
	}

	// Verify single-call payload & cryptographically verify SafeTx signature.
	req1 := submitted[0]
	if req1.To != call1.To || req1.Data != string(call1.Data) || req1.SignatureParams.Operation == nil || *req1.SignatureParams.Operation != "0" {
		t.Fatalf("unexpected single Safe request: %+v", req1)
	}
	digest1, err := HashSafeTypedData(137, safeAddr, call1.To, big.NewInt(0), call1.Data, 0, "9")
	if err != nil {
		t.Fatalf("HashSafeTypedData(single): %v", err)
	}
	recovered1 := recoverEthSignedMessageSigner(t, digest1, req1.Signature, true)
	if recovered1 != signer.addr.CommonAddress() {
		t.Fatalf("single Safe signature recovered %s, want %s", recovered1.Hex(), signer.addr)
	}

	// 2. Multi-call -> operation "1", target = SafeMultisend, data = EncodeSafeMultisendCall([call1, call2]).
	wf2, err := PrepareGaslessTransaction(sc, PrepareGaslessTransactionRequest{
		Calls:    []client.TransactionCall{call1, call2},
		Metadata: "multi-safe-call",
	})
	if err != nil {
		t.Fatalf("PrepareGaslessTransaction(multi): %v", err)
	}
	if _, err := client.CompleteWith(context.Background(), sc.Signer(), wf2); err != nil {
		t.Fatalf("CompleteWith(multi): %v", err)
	}

	req2 := submitted[1]
	wantMultiData, err := client.EncodeSafeMultisendCall([]client.TransactionCall{call1, call2})
	if err != nil {
		t.Fatalf("EncodeSafeMultisendCall: %v", err)
	}
	if req2.To != client.ProductionSafeMultisend || req2.Data != string(wantMultiData) || req2.SignatureParams.Operation == nil || *req2.SignatureParams.Operation != "1" {
		t.Fatalf("unexpected multi Safe request: %+v", req2)
	}
	digest2, err := HashSafeTypedData(137, safeAddr, client.ProductionSafeMultisend, big.NewInt(0), wantMultiData, 1, "9")
	if err != nil {
		t.Fatalf("HashSafeTypedData(multi): %v", err)
	}
	recovered2 := recoverEthSignedMessageSigner(t, digest2, req2.Signature, true)
	if recovered2 != signer.addr.CommonAddress() {
		t.Fatalf("multi Safe signature recovered %s, want %s", recovered2.Hex(), signer.addr)
	}

	// Verify RelayerApiKey headers were attached.
	if seenHeaders[0].Get("RELAYER_API_KEY") != "test-rk" || seenHeaders[0].Get("RELAYER_API_KEY_ADDRESS") != string(signer.addr) {
		t.Fatalf("expected RELAYER_API_KEY headers, got %v", seenHeaders[0])
	}
}

func TestProxyAndDepositWalletGaslessAndNonceResign(t *testing.T) {
	signer := newHardhatTestSigner(t)
	cfg := client.Production().WalletDerivation
	proxyAddr, _ := client.DeriveProxyWalletAddress(signer.addr, cfg)
	depositAddr, _ := client.DeriveBeaconDepositWalletAddress(signer.addr, cfg)
	relayAddr := types.EvmAddress("0x3333333333333333333333333333333333333333")

	rpcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"0x30d40"}`)) // 200_000 gas
	}))
	defer rpcSrv.Close()

	t.Run("proxy wallet builds RelayHub rlx hash and verifies signature", func(t *testing.T) {
		var gotReq relayer.RelayerLegacyExecuteRequest
		relayerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/v1/account/transactions/params":
				_, _ = fmt.Fprintf(w, `{"address":%q,"nonce":"5"}`, relayAddr)
			case "/submit":
				body, _ := io.ReadAll(r.Body)
				parsed, err := relayer.ParseRelayerLegacyExecuteRequest(body)
				if err != nil {
					t.Errorf("parse proxy submit: %v", err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				gotReq = parsed
				_, _ = w.Write([]byte(`{"state":"STATE_NEW","transactionHash":null,"transactionID":"proxy-tx-1"}`))
			}
		}))
		defer relayerSrv.Close()

		auth := client.RelayerApiKey(client.RelayerApiKeyConfig{Key: "k", Address: string(signer.addr)})
		sc := newTestSecureClientForWallet(t, relayerSrv.URL, rpcSrv.URL, "", "", signer, proxyAddr, auth)

		call := client.TransactionCall{To: client.ProductionProtocolV2Router, Data: "0xdeadbeef"}
		wf, err := PrepareGaslessTransaction(sc, PrepareGaslessTransactionRequest{
			Calls:    []client.TransactionCall{call},
			Metadata: "proxy-test",
		})
		if err != nil {
			t.Fatalf("PrepareGaslessTransaction(proxy): %v", err)
		}
		if _, err := client.CompleteWith(context.Background(), sc.Signer(), wf); err != nil {
			t.Fatalf("CompleteWith(proxy): %v", err)
		}
		if gotReq.Type != relayer.RelayerTransactionTypeProxy || gotReq.To != cfg.ProxyFactory {
			t.Fatalf("unexpected proxy request: %+v", gotReq)
		}
		if gotReq.SignatureParams.GasLimit == nil || *gotReq.SignatureParams.GasLimit != "200000" {
			t.Fatalf("unexpected proxy gasLimit: %+v", gotReq.SignatureParams)
		}

		wantHash, err := buildProxyTransactionHash(
			signer.addr,
			cfg.ProxyFactory,
			types.HexString(gotReq.Data),
			"0",
			"0",
			"200000",
			"5",
			client.ProductionRelayHub,
			relayAddr,
		)
		if err != nil {
			t.Fatalf("buildProxyTransactionHash: %v", err)
		}
		recovered := recoverEthSignedMessageSigner(t, wantHash, gotReq.Signature, false)
		if recovered != signer.addr.CommonAddress() {
			t.Fatalf("proxy signature recovered %s, want %s", recovered.Hex(), signer.addr)
		}
	})

	t.Run("deposit wallet extracts on-chain nonce from 400 error, re-signs, and resubmits once", func(t *testing.T) {
		var submitted []relayer.RelayerDepositWalletExecuteRequest
		relayerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/v1/account/transactions/params":
				_, _ = fmt.Fprintf(w, `{"address":%q,"nonce":"3"}`, relayAddr)
			case "/submit":
				body, _ := io.ReadAll(r.Body)
				parsed, err := relayer.ParseRelayerDepositWalletExecuteRequest(body)
				if err != nil {
					t.Errorf("parse deposit wallet submit: %v", err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				submitted = append(submitted, parsed)
				if len(submitted) == 1 {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"error":"batch nonce 3 does not match on-chain nonce 7"}`))
					return
				}
				_, _ = w.Write([]byte(`{"state":"STATE_NEW","transactionHash":null,"transactionID":"dw-tx-1"}`))
			}
		}))
		defer relayerSrv.Close()

		auth := client.RelayerApiKey(client.RelayerApiKeyConfig{Key: "k", Address: string(signer.addr)})
		sc := newTestSecureClientForWallet(t, relayerSrv.URL, rpcSrv.URL, "", "", signer, depositAddr, auth)

		call := client.TransactionCall{To: client.ProductionProtocolV2Router, Data: "0xdeadbeef"}
		wf, err := PrepareGaslessTransaction(sc, PrepareGaslessTransactionRequest{
			Calls:    []client.TransactionCall{call},
			Metadata: "dw-test",
		})
		if err != nil {
			t.Fatalf("PrepareGaslessTransaction(dw): %v", err)
		}
		handle, err := client.CompleteWith(context.Background(), sc.Signer(), wf)
		if err != nil {
			t.Fatalf("CompleteWith(dw): %v", err)
		}
		if handle.TransactionID() == nil || *handle.TransactionID() != "dw-tx-1" {
			t.Fatalf("unexpected handle: %+v", handle)
		}
		if len(submitted) != 2 || submitted[0].Nonce != "3" || submitted[1].Nonce != "7" {
			t.Fatalf("expected 2 submissions with nonces 3 then 7, got %+v", submitted)
		}
		if submitted[0].DepositWalletParams.Deadline != submitted[1].DepositWalletParams.Deadline {
			t.Fatalf("expected resign to preserve deadline")
		}
		if submitted[0].Signature == submitted[1].Signature {
			t.Fatalf("expected resign to produce a distinct signature for nonce 7")
		}
	})
}

func TestGaslessAuxiliaryAndFailurePaths(t *testing.T) {
	signer := newHardhatTestSigner(t)
	safeAddr, _ := client.DeriveSafeWalletAddress(signer.addr, client.Production().WalletDerivation)

	// ExtractOnChainNonceFromSubmitError & IsRetryableGaslessSubmitError
	nonceErr := client.NewRequestRejectedError("batch nonce 3 does not match on-chain nonce 7", client.RequestRejectedErrorOptions{Status: 400})
	if n, ok := ExtractOnChainNonceFromSubmitError(nonceErr); !ok || n != "7" {
		t.Fatalf("ExtractOnChainNonceFromSubmitError = (%q, %v)", n, ok)
	}
	if !IsRetryableGaslessSubmitError(nonceErr) {
		t.Fatal("expected submitted < onChain nonce error to be retryable")
	}
	aheadErr := client.NewRequestRejectedError("batch nonce 9 does not match on-chain nonce 7", client.RequestRejectedErrorOptions{Status: 400})
	if IsRetryableGaslessSubmitError(aheadErr) {
		t.Fatal("expected submitted > onChain nonce error NOT to be retryable")
	}
	if !IsRetryableGaslessSubmitError(client.NewRateLimitError("slow down")) {
		t.Fatal("expected RateLimitError to be retryable")
	}
	busyErr := client.NewRequestRejectedError("Wallet busy with an active action", client.RequestRejectedErrorOptions{Status: 400})
	if !IsRetryableGaslessSubmitError(busyErr) {
		t.Fatal("expected wallet busy error to be retryable")
	}

	// Terminal STATE_FAILED & TimeoutError on Wait, plus IsWalletDeployed & DeployDepositWallet.
	var seenDeployedQuery string
	relayerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/deployed":
			seenDeployedQuery = r.URL.RawQuery
			_, _ = w.Write([]byte(`{"deployed":true}`))
		case r.URL.Path == "/submit":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["type"] != "WALLET-CREATE" {
				t.Errorf("expected WALLET-CREATE, got %v", body["type"])
			}
			_, _ = w.Write([]byte(`{"state":"STATE_NEW","transactionHash":null,"transactionID":"create-1"}`))
		case r.URL.Path == "/v1/account/transactions/tx-failed":
			_, _ = w.Write([]byte(`{"error_msg":"reverted on-chain","state":"STATE_FAILED","transaction_hash":"","transaction_id":"tx-failed"}`))
		case r.URL.Path == "/v1/account/transactions/tx-pending":
			_, _ = w.Write([]byte(`{"error_msg":null,"state":"STATE_NEW","transaction_hash":"","transaction_id":"tx-pending"}`))
		}
	}))
	defer relayerSrv.Close()

	auth := client.RelayerApiKey(client.RelayerApiKeyConfig{Key: "k", Address: string(signer.addr)})
	sc := newTestSecureClientForWallet(t, relayerSrv.URL, "", "", "", signer, safeAddr, auth)

	// EOA IsWalletDeployed short-circuits to false without network call.
	deployedEOA, err := IsWalletDeployed(context.Background(), sc, &IsWalletDeployedRequest{
		Wallet: string(signer.addr),
		Type:   gamma.WalletTypeEOA,
	})
	if err != nil || deployedEOA {
		t.Fatalf("IsWalletDeployed(EOA) = (%v, %v)", deployedEOA, err)
	}

	// Deposit wallet sends type=WALLET query param.
	deployedDW, err := IsWalletDeployed(context.Background(), sc, &IsWalletDeployedRequest{
		Wallet: string(safeAddr),
		Type:   gamma.WalletTypeDepositWallet,
	})
	if err != nil || !deployedDW || !strings.Contains(seenDeployedQuery, "type=WALLET") {
		t.Fatalf("IsWalletDeployed(DW) = (%v, %v), query=%q", deployedDW, err, seenDeployedQuery)
	}

	// DeployDepositWallet submits WALLET-CREATE.
	createHandle, err := DeployDepositWallet(context.Background(), sc)
	if err != nil || createHandle.TransactionID() == nil || *createHandle.TransactionID() != "create-1" {
		t.Fatalf("DeployDepositWallet = (%v, %v)", createHandle, err)
	}

	// Wait on STATE_FAILED returns TransactionFailedError.
	failedHandle := NewGaslessTransactionHandle(sc, relayer.RelayerExecuteResponse{
		State:         relayer.RelayerTransactionStateNew,
		TransactionID: "tx-failed",
	})
	_, err = failedHandle.Wait(context.Background())
	var txFailed *client.TransactionFailedError
	if !errors.As(err, &txFailed) || !strings.Contains(txFailed.Message, "reverted on-chain") {
		t.Fatalf("expected TransactionFailedError, got %v", err)
	}

	// Wait exceeding RelayerMaxPolls returns TimeoutError.
	timeoutHandle := NewGaslessTransactionHandle(sc, relayer.RelayerExecuteResponse{
		State:         relayer.RelayerTransactionStateNew,
		TransactionID: "tx-pending",
	})
	_, err = timeoutHandle.Wait(context.Background())
	var timeoutErr *client.TimeoutError
	if !errors.As(err, &timeoutErr) {
		t.Fatalf("expected TimeoutError, got %v", err)
	}
}

func TestFetchExecuteParamsWithoutApiKeyAndSessionKeySignatureWrapping(t *testing.T) {
	signer := newHardhatTestSigner(t)
	var sawKeyHeader, sawOwnerHeader string
	var submittedDW relayer.RelayerDepositWalletExecuteRequest

	relayerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/account/transactions/params":
			sawKeyHeader = r.Header.Get("RELAYER_API_KEY")
			sawOwnerHeader = r.Header.Get("RELAYER_API_KEY_ADDRESS")
			_, _ = w.Write([]byte(`{"address":"0x3333333333333333333333333333333333333333","nonce":"12"}`))
		case "/submit":
			body, _ := io.ReadAll(r.Body)
			parsed, err := relayer.ParseRelayerDepositWalletExecuteRequest(body)
			if err != nil {
				t.Errorf("parse dw submit: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			submittedDW = parsed
			_, _ = w.Write([]byte(`{"state":"STATE_NEW","transactionHash":null,"transactionID":"sk-tx-1"}`))
		}
	}))
	defer relayerSrv.Close()

	// Production default has NO RelayerApiKey header: FetchExecuteParams works cleanly without API key headers.
	env := client.ForkEnvironmentConfig(client.EnvironmentConfigFork{
		Relayer: &client.RestEndpointFork{Rest: &relayerSrv.URL},
	})
	pub := client.NewPublicClient(client.PublicClientOptions{Environment: &env})
	params, err := FetchExecuteParams(context.Background(), pub, FetchExecuteParamsRequest{
		Address: string(signer.addr),
		Type:    relayer.RelayerTransactionTypeSafe,
	})
	if err != nil || params.Nonce != "12" {
		t.Fatalf("FetchExecuteParams = (%+v, %v)", params, err)
	}
	if sawKeyHeader != "" || sawOwnerHeader != "" {
		t.Fatalf("expected no RELAYER_API_KEY headers on default public client, got key=%q owner=%q", sawKeyHeader, sawOwnerHeader)
	}

	// Deposit Wallet with an unrelated wallet address classifies as SignerTypeSessionKey
	// and wraps the Batch signature with the 6492 session-signer envelope.
	unrelatedWallet := types.EvmAddress("0x9999999999999999999999999999999999999999")
	auth := client.RelayerApiKey(client.RelayerApiKeyConfig{Key: "k", Address: string(signer.addr)})
	skClient := newTestSecureClientForWallet(t, relayerSrv.URL, "", "", "", signer, unrelatedWallet, auth)
	if skClient.Account().SignerType != client.SignerTypeSessionKey {
		t.Fatalf("expected SignerTypeSessionKey, got %v", skClient.Account().SignerType)
	}

	wf, err := PrepareGaslessTransaction(skClient, PrepareGaslessTransactionRequest{
		Calls:    []client.TransactionCall{{To: client.ProductionProtocolV2Router, Data: "0xdeadbeef"}},
		Metadata: "session-key-test",
	})
	if err != nil {
		t.Fatalf("PrepareGaslessTransaction(session key): %v", err)
	}
	if _, err := client.CompleteWith(context.Background(), skClient.Signer(), wf); err != nil {
		t.Fatalf("CompleteWith(session key): %v", err)
	}
	const magicSuffix = "6492649264926492649264926492649264926492649264926492649264926492"
	if !strings.HasSuffix(submittedDW.Signature, magicSuffix) {
		t.Fatalf("expected session-signer 6492 magic suffix on signature, got %q", submittedDW.Signature)
	}
}
