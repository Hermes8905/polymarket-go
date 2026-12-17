package orders

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

type parityFixture struct {
	Description           string             `json:"description"`
	TestPrivateKeyHex     string             `json:"testPrivateKeyHex"`
	ExpectedSignerAddress string             `json:"expectedSignerAddress"`
	SafeFunderAddress     string             `json:"safeFunderAddress"`
	ChainID               int64              `json:"chainId"`
	Credentials           parityCreds        `json:"credentials"`
	L1Auth                parityL1Vector     `json:"l1Auth"`
	OrderVectors          []parityOrderEntry `json:"orderVectors"`
}

type parityCreds struct {
	APIKey     string `json:"apiKey"`
	Secret     string `json:"secret"`
	Passphrase string `json:"passphrase"`
}

type parityL1Vector struct {
	Timestamp         int64  `json:"timestamp"`
	Nonce             uint64 `json:"nonce"`
	ExpectedSignature string `json:"expectedSignature"`
}

type parityOrderEntry struct {
	ID                      string `json:"id"`
	SignerMode              string `json:"signerMode"`
	Funder                  string `json:"funder"`
	AssetKind               string `json:"assetKind"`
	TokenID                 string `json:"tokenId"`
	NegRisk                 bool   `json:"negRisk"`
	OrderKind               string `json:"orderKind"`
	Side                    string `json:"side"`
	OrderType               string `json:"orderType"`
	Price                   string `json:"price"`
	Size                    string `json:"size"`
	Amount                  string `json:"amount"`
	PostOnly                bool   `json:"postOnly"`
	Salt                    string `json:"salt"`
	Timestamp               string `json:"timestamp"`
	L2Timestamp             int64  `json:"l2Timestamp"`
	ExpectedExchange        string `json:"expectedExchange"`
	ExpectedProtocolVersion string `json:"expectedProtocolVersion"`
	ExpectedDigest          string `json:"expectedDigest"`
	ExpectedSignature       string `json:"expectedSignature"`
	ExpectedL2Hmac          string `json:"expectedL2Hmac"`
	ExpectedCanonicalBody   string `json:"expectedCanonicalBody"`
}

type parityLocalSigner struct {
	priv    *ecdsa.PrivateKey
	address types.EvmAddress
}

func (s *parityLocalSigner) GetAddress(context.Context) (types.EvmAddress, error) {
	return s.address, nil
}

func (s *parityLocalSigner) SignMessage(context.Context, types.HexString) (types.EvmSignature, error) {
	return "", fmt.Errorf("SignMessage not supported in parity test")
}

func (s *parityLocalSigner) SignTypedData(_ context.Context, payload client.TypedDataPayload) (types.EvmSignature, error) {
	if payload.PrimaryType != "Order" {
		return "", fmt.Errorf("unexpected primaryType %q", payload.PrimaryType)
	}
	domain := client.ExchangeOrderDomain{
		ChainID:         *payload.Domain.ChainID,
		Exchange:        *payload.Domain.VerifyingContract,
		ProtocolVersion: client.ExchangeOrderProtocolVersion(payload.Domain.Version),
	}
	side := bindings.OrderSideBuy
	if payload.Message["side"].(uint8) == 1 {
		side = bindings.OrderSideSell
	}
	meta := payload.Message["metadata"].(types.HexString)
	bldr := payload.Message["builder"].(types.HexString)
	sigHex, err := client.SignExchangeOrder(client.CreateExchangeOrderTypedDataPayloadParams{
		Domain: domain,
		Order: client.ExchangeOrderInput{
			Builder:       &bldr,
			Maker:         payload.Message["maker"].(types.EvmAddress),
			MakerAmount:   payload.Message["makerAmount"].(*big.Int).String(),
			Metadata:      &meta,
			Salt:          payload.Message["salt"].(*big.Int).String(),
			Side:          side,
			SignatureType: clob.SignatureType(payload.Message["signatureType"].(uint8)),
			Signer:        payload.Message["signer"].(types.EvmAddress),
			TakerAmount:   payload.Message["takerAmount"].(*big.Int).String(),
			Timestamp:     payload.Message["timestamp"].(*big.Int).String(),
			TokenID:       bindings.ClobAssetId(payload.Message["tokenId"].(*big.Int).String()),
		},
	}, s.priv)
	if err != nil {
		return "", err
	}
	return types.ExpectEvmSignature(string(sigHex))
}

func (s *parityLocalSigner) SendTransaction(context.Context, client.SignerTransactionRequest) (client.TransactionHandle, error) {
	return nil, fmt.Errorf("SendTransaction not supported in parity test")
}

func recoverParitySigner(t *testing.T, digest common.Hash, sigHex string) common.Address {
	t.Helper()
	if !strings.HasPrefix(sigHex, "0x") {
		t.Fatalf("signature missing 0x prefix: %q", sigHex)
	}
	sigBytes, err := hex.DecodeString(sigHex[2:])
	if err != nil {
		t.Fatalf("decode signature %q: %v", sigHex, err)
	}
	if len(sigBytes) != 65 {
		t.Fatalf("signature length = %d, want 65", len(sigBytes))
	}
	rec := make([]byte, 65)
	copy(rec, sigBytes)
	if rec[64] >= 27 {
		rec[64] -= 27
	}
	pub, err := crypto.SigToPub(digest.Bytes(), rec)
	if err != nil {
		t.Fatalf("SigToPub: %v", err)
	}
	return crypto.PubkeyToAddress(*pub)
}

func assertNoJSONNulls(t *testing.T, v any, path string) {
	t.Helper()
	switch x := v.(type) {
	case nil:
		t.Fatalf("unexpected null JSON field at %s", path)
	case map[string]any:
		for k, val := range x {
			next := k
			if path != "" {
				next = path + "." + k
			}
			assertNoJSONNulls(t, val, next)
		}
	case []any:
		for i, val := range x {
			assertNoJSONNulls(t, val, fmt.Sprintf("%s[%d]", path, i))
		}
	}
}

func TestPhase0ParityRegressionVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "parity_vectors.json"))
	if err != nil {
		t.Fatalf("read parity_vectors.json: %v", err)
	}
	var fixture parityFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("unmarshal parity_vectors.json: %v", err)
	}
	if len(fixture.OrderVectors) < 12 {
		t.Fatalf("expected at least 12 order vectors, got %d", len(fixture.OrderVectors))
	}

	privKey, err := crypto.HexToECDSA(fixture.TestPrivateKeyHex)
	if err != nil {
		t.Fatalf("HexToECDSA: %v", err)
	}
	expectedSigner := crypto.PubkeyToAddress(privKey.PublicKey)
	signerAddr := types.EvmAddress(fixture.ExpectedSignerAddress)
	if signerAddr.CommonAddress() != expectedSigner {
		t.Fatalf("fixture signer %s != derived %s", signerAddr, expectedSigner.Hex())
	}

	// Verify L1 authentication vector (Polygon 137).
	t.Run("L1_Auth_Polygon_137", func(t *testing.T) {
		nonce := fixture.L1Auth.Nonce
		req := client.CreateApiKeyAuthTypedDataPayloadRequest{
			Address:   signerAddr,
			ChainID:   fixture.ChainID,
			Nonce:     &nonce,
			Timestamp: fixture.L1Auth.Timestamp,
		}
		digest, err := client.HashApiKeyAuthTypedData(req)
		if err != nil {
			t.Fatalf("HashApiKeyAuthTypedData: %v", err)
		}
		gotSig, err := client.SignApiKeyAuthTypedData(req, privKey)
		if err != nil {
			t.Fatalf("SignApiKeyAuthTypedData: %v", err)
		}
		if string(gotSig) != fixture.L1Auth.ExpectedSignature {
			t.Fatalf("L1 signature = %s, want %s", gotSig, fixture.L1Auth.ExpectedSignature)
		}
		if rec := recoverParitySigner(t, digest, string(gotSig)); rec != expectedSigner {
			t.Fatalf("L1 ecrecover = %s, want %s", rec.Hex(), expectedSigner.Hex())
		}
	})

	// Build condition lookup tables for local httptest CLOB mock.
	condByAssetKind := map[string]string{
		"CTF_STANDARD": "0x1111111111111111111111111111111111111111111111111111111111111111",
		"CTF_NEGRISK":  "0x2222222222222222222222222222222222222222222222222222222222222222",
		"PROTOCOL_V2":  "0x3333333333333333333333333333333333333333333333333333333333333333",
	}
	condByToken := make(map[string]string)
	negRiskByCond := make(map[string]bool)
	tokenByCond := make(map[string]string)
	for _, v := range fixture.OrderVectors {
		cid := condByAssetKind[v.AssetKind]
		condByToken[v.TokenID] = cid
		negRiskByCond[cid] = v.NegRisk
		tokenByCond[cid] = v.TokenID
	}

	var (
		mu           sync.Mutex
		capturedBody string
		capturedHdrs http.Header
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/markets-by-token/"):
			tid := strings.TrimPrefix(r.URL.Path, "/markets-by-token/")
			_ = json.NewEncoder(w).Encode(map[string]string{"condition_id": condByToken[tid]})
		case strings.HasPrefix(r.URL.Path, "/clob-markets/"):
			cid := strings.TrimPrefix(r.URL.Path, "/clob-markets/")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"mts": 0.01,
				"nr":  negRiskByCond[cid],
				"fd":  map[string]any{"r": 0, "e": 0},
				"t":   []map[string]string{{"t": tokenByCond[cid], "o": "Yes"}},
			})
		case r.URL.Path == "/book":
			tid := r.URL.Query().Get("token_id")
			cid := condByToken[tid]
			_ = json.NewEncoder(w).Encode(map[string]any{
				"market":         cid,
				"asset_id":       tid,
				"timestamp":      "1700000000000",
				"bids":           []map[string]string{{"price": "0.45", "size": "100"}, {"price": "0.49", "size": "100"}},
				"asks":           []map[string]string{{"price": "0.55", "size": "100"}, {"price": "0.50", "size": "100"}},
				"min_order_size": "5",
				"tick_size":      "0.01",
				"neg_risk":       negRiskByCond[cid],
				"hash":           "0x0",
			})
		case r.Method == http.MethodPost && r.URL.Path == "/order":
			mu.Lock()
			capturedBody = string(bodyBytes)
			capturedHdrs = r.Header.Clone()
			mu.Unlock()
			_, _ = w.Write([]byte(`{"success":true,"orderID":"ord-mock-1","status":"live","makingAmount":"0","takingAmount":"0"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	clobURL := srv.URL
	env := client.ForkEnvironmentConfig(client.EnvironmentConfigFork{
		Name: "parity-regression",
		Clob: &client.ClobEndpointsFork{Rest: &clobURL},
	})
	signerObj := &parityLocalSigner{priv: privKey, address: signerAddr}
	creds := clob.ApiKeyCreds{
		Key:        bindings.ToApiKey(fixture.Credentials.APIKey),
		Secret:     fixture.Credentials.Secret,
		Passphrase: fixture.Credentials.Passphrase,
	}

	allDomains := []client.ExchangeOrderDomain{
		{ChainID: fixture.ChainID, Exchange: client.ProductionStandardExchange, ProtocolVersion: client.ExchangeOrderProtocolVersionV2},
		{ChainID: fixture.ChainID, Exchange: client.ProductionNegRiskExchange, ProtocolVersion: client.ExchangeOrderProtocolVersionV2},
		{ChainID: fixture.ChainID, Exchange: client.ProductionExchangeV3, ProtocolVersion: client.ExchangeOrderProtocolVersionV3},
	}

	for _, tc := range fixture.OrderVectors {
		t.Run(tc.ID, func(t *testing.T) {
			// Verify realistic asset ID classification (CTF -> false, Protocol V2 -> true).
			wantIsV2 := tc.AssetKind == "PROTOCOL_V2"
			if gotIsV2 := client.IsV2PositionID(tc.TokenID); gotIsV2 != wantIsV2 {
				t.Fatalf("IsV2PositionID(%s) = %v, want %v", tc.TokenID, gotIsV2, wantIsV2)
			}

			walletAddr := signerAddr
			if tc.SignerMode == "GNOSIS_SAFE" {
				walletAddr = types.EvmAddress(fixture.SafeFunderAddress)
			}

			pub := client.NewPublicClient(client.PublicClientOptions{
				Environment: &env,
				Now:         func() time.Time { return time.Unix(tc.L2Timestamp, 0) },
				Sleep:       func(context.Context, time.Duration) error { return nil },
			})
			identity := client.ResolveAccountIdentity(pub.Environment(), signerAddr, walletAddr)
			sc := pub.NewSecureClient(creds, identity, signerObj)

			// Verify exchange address routing.
			gotExchange := ResolveOrderExchangeAddress(sc, bindings.ClobAssetId(tc.TokenID), tc.NegRisk)
			if !types.IsSameEvmAddress(gotExchange, types.EvmAddress(tc.ExpectedExchange)) {
				t.Fatalf("exchange = %s, want %s", gotExchange, tc.ExpectedExchange)
			}

			mu.Lock()
			capturedBody = ""
			capturedHdrs = nil
			mu.Unlock()

			var (
				wf  OrderPostingWorkflow
				err error
			)
			if tc.OrderKind == "LIMIT" {
				priceF, parseErr := strconv.ParseFloat(tc.Price, 64)
				if parseErr != nil {
					t.Fatalf("parse price %q: %v", tc.Price, parseErr)
				}
				sizeF, parseErr := strconv.ParseFloat(tc.Size, 64)
				if parseErr != nil {
					t.Fatalf("parse size %q: %v", tc.Size, parseErr)
				}
				wf, err = PrepareLimitOrderPosting(sc, PrepareLimitOrderRequest{
					AssetId:   tc.TokenID,
					Price:     priceF,
					Size:      sizeF,
					Side:      bindings.OrderSide(tc.Side),
					PostOnly:  tc.PostOnly,
					Salt:      tc.Salt,
					Timestamp: tc.Timestamp,
				})
			} else {
				amtF, parseErr := strconv.ParseFloat(tc.Amount, 64)
				if parseErr != nil {
					t.Fatalf("parse amount %q: %v", tc.Amount, parseErr)
				}
				req := PrepareMarketOrderRequest{
					AssetId:   tc.TokenID,
					Side:      bindings.OrderSide(tc.Side),
					OrderType: bindings.OrderType(tc.OrderType),
					Salt:      tc.Salt,
					Timestamp: tc.Timestamp,
				}
				if tc.Side == "BUY" {
					req.Amount = amtF
					if tc.Price != "" {
						pF, _ := strconv.ParseFloat(tc.Price, 64)
						req.MaxPrice = &pF
					}
				} else {
					req.Shares = amtF
					if tc.Price != "" {
						pF, _ := strconv.ParseFloat(tc.Price, 64)
						req.MinPrice = &pF
					}
				}
				wf, err = PrepareMarketOrderPosting(sc, req)
			}
			if err != nil {
				t.Fatalf("Prepare workflow error: %v", err)
			}
			if _, err := client.CompleteWith(context.Background(), signerObj, wf); err != nil {
				t.Fatalf("CompleteWith error: %v", err)
			}

			mu.Lock()
			body := capturedBody
			hdrs := capturedHdrs
			mu.Unlock()

			// 1. Decode wire body strictly with UseNumber to validate JSON types & absence of nulls.
			dec := json.NewDecoder(strings.NewReader(body))
			dec.UseNumber()
			var bodyMap map[string]any
			if err := dec.Decode(&bodyMap); err != nil {
				t.Fatalf("decode wire body: %v", err)
			}
			assertNoJSONNulls(t, bodyMap, "")

			orderMap, ok := bodyMap["order"].(map[string]any)
			if !ok {
				t.Fatalf("missing order object in wire body: %s", body)
			}
			if _, isNum := orderMap["salt"].(json.Number); !isNum {
				t.Fatalf("order.salt must be a JSON number, got %T (%v)", orderMap["salt"], orderMap["salt"])
			}
			if sideStr, isStr := orderMap["side"].(string); !isStr || sideStr != tc.Side {
				t.Fatalf("order.side = (%T)%v, want string %q", orderMap["side"], orderMap["side"], tc.Side)
			}
			if expStr, isStr := orderMap["expiration"].(string); !isStr || expStr != "0" {
				t.Fatalf("order.expiration = (%T)%v, want string \"0\"", orderMap["expiration"], orderMap["expiration"])
			}
			postOnlyVal, hasPostOnly := bodyMap["postOnly"]
			if tc.PostOnly {
				if !hasPostOnly || postOnlyVal != true {
					t.Fatalf("expected postOnly=true when postOnly set, got present=%v val=%v", hasPostOnly, postOnlyVal)
				}
			} else if hasPostOnly {
				t.Fatalf("expected postOnly omitted when not post-only, got %v", postOnlyVal)
			}

			// Canonical key-sorted JSON check against frozen fixture.
			canonicalBytes, err := json.Marshal(bodyMap)
			if err != nil {
				t.Fatalf("marshal canonical body: %v", err)
			}
			if string(canonicalBytes) != tc.ExpectedCanonicalBody {
				t.Fatalf("canonical body mismatch:\n  got:  %s\n  want: %s", string(canonicalBytes), tc.ExpectedCanonicalBody)
			}

			// 2. Verify EIP-712 digest, signature exact match, ecrecover, and negative domain isolation.
			sigType := clob.SignatureTypeEOA
			if tc.SignerMode == "GNOSIS_SAFE" {
				sigType = clob.SignatureTypePolyGnosisSafe
			}
			zero32 := client.Bytes32Zero
			orderInput := client.ExchangeOrderInput{
				Builder:       &zero32,
				Maker:         walletAddr,
				MakerAmount:   orderMap["makerAmount"].(string),
				Metadata:      &zero32,
				Salt:          tc.Salt,
				Side:          bindings.OrderSide(tc.Side),
				SignatureType: sigType,
				Signer:        signerAddr,
				TakerAmount:   orderMap["takerAmount"].(string),
				Timestamp:     tc.Timestamp,
				TokenID:       bindings.ClobAssetId(tc.TokenID),
			}
			domain := client.ExchangeOrderDomain{
				ChainID:         fixture.ChainID,
				Exchange:        gotExchange,
				ProtocolVersion: client.ExchangeOrderProtocolVersion(tc.ExpectedProtocolVersion),
			}
			digest, err := client.HashExchangeOrderTypedData(client.CreateExchangeOrderTypedDataPayloadParams{
				Domain: domain,
				Order:  orderInput,
			})
			if err != nil {
				t.Fatalf("HashExchangeOrderTypedData: %v", err)
			}
			if digest != common.HexToHash(tc.ExpectedDigest) {
				t.Fatalf("digest = %s, want %s", digest.Hex(), tc.ExpectedDigest)
			}

			gotSig := orderMap["signature"].(string)
			if gotSig != tc.ExpectedSignature {
				t.Fatalf("signature = %s, want %s", gotSig, tc.ExpectedSignature)
			}
			if rec := recoverParitySigner(t, digest, gotSig); rec != expectedSigner {
				t.Fatalf("ecrecover(digest, sig) = %s, want %s", rec.Hex(), expectedSigner.Hex())
			}

			for _, otherDom := range allDomains {
				if otherDom == domain {
					continue
				}
				otherDigest, err := client.HashExchangeOrderTypedData(client.CreateExchangeOrderTypedDataPayloadParams{
					Domain: otherDom,
					Order:  orderInput,
				})
				if err != nil {
					t.Fatalf("HashExchangeOrderTypedData(%+v): %v", otherDom, err)
				}
				if otherRec := recoverParitySigner(t, otherDigest, gotSig); otherRec == expectedSigner {
					t.Fatalf("signature unexpectedly verified under wrong domain %+v", otherDom)
				}
			}

			// 3. Verify L2 HMAC header matches expected golden HMAC and independent recomputation.
			recomputedHMAC, err := client.BuildHmacSignature(creds.Secret, tc.L2Timestamp, http.MethodPost, "/order", body)
			if err != nil {
				t.Fatalf("BuildHmacSignature: %v", err)
			}
			if gotHMAC := hdrs.Get("POLY_SIGNATURE"); gotHMAC != tc.ExpectedL2Hmac || gotHMAC != recomputedHMAC {
				t.Fatalf("POLY_SIGNATURE = %q, recomputed = %q, want %q", gotHMAC, recomputedHMAC, tc.ExpectedL2Hmac)
			}
			if hdrs.Get("POLY_ADDRESS") != string(signerAddr) ||
				hdrs.Get("POLY_API_KEY") != fixture.Credentials.APIKey ||
				hdrs.Get("POLY_PASSPHRASE") != fixture.Credentials.Passphrase ||
				hdrs.Get("POLY_TIMESTAMP") != strconv.FormatInt(tc.L2Timestamp, 10) {
				t.Fatalf("unexpected L2 headers: %+v", hdrs)
			}
		})
	}
}
