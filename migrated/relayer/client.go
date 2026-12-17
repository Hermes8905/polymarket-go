package relayer

import (
	"crypto/ecdsa"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/Hermes8905/evm-go/gnosis_safe"
)

const (
	// DefaultHost is the production Polymarket Safe Relayer v2 base URL.
	DefaultHost = "https://relayer-v2.polymarket.com"
	// DefaultChainID is Polygon mainnet (137).
	DefaultChainID uint64 = 137

	defaultHTTPTimeout  = 30 * time.Second
	defaultPollInterval = time.Second
)

// Config holds explicit configuration for constructing a Relayer Client.
// Provide Signer, PrivateKey, or PrivateKeyHex for transaction signing.
type Config struct {
	Host          string
	ChainID       uint64
	Signer        gnosis_safe.Signer
	PrivateKey    *ecdsa.PrivateKey
	PrivateKeyHex string
	APIKey        string
	APIOwner      string
	Funder        string
	HTTPClient    *http.Client
}

type Client struct {
	host         string
	chainID      uint64
	signer       gnosis_safe.Signer
	apiKey       string
	apiOwner     string
	http         *http.Client
	pollInterval time.Duration
}

// NewRelayerClient creates a new Relayer client that submits Safe transactions.
func NewRelayerClient(chainID uint64, signer gnosis_safe.Signer, apiKey, apiOwner string) *Client {
	return &Client{
		host:         DefaultHost,
		chainID:      chainID,
		signer:       signer,
		apiKey:       apiKey,
		apiOwner:     apiOwner,
		http:         &http.Client{Timeout: defaultHTTPTimeout},
		pollInterval: defaultPollInterval,
	}
}

// NewClient creates a Relayer Client from explicit configuration.
func NewClient(cfg Config) (*Client, error) {
	chainID := cfg.ChainID
	if chainID == 0 {
		chainID = DefaultChainID
	}

	apiKey := strings.TrimSpace(cfg.APIKey)
	if apiKey == "" {
		return nil, fmt.Errorf("relayer api key not configured")
	}
	apiOwner := strings.TrimSpace(cfg.APIOwner)
	if apiOwner == "" {
		return nil, fmt.Errorf("relayer api owner not configured")
	}

	signer, err := resolveSigner(cfg, chainID)
	if err != nil {
		return nil, err
	}

	if funder := strings.TrimSpace(cfg.Funder); funder != "" {
		derived, err := gnosis_safe.DeriveSafeAddress(signer.Address(), chainID)
		if err != nil {
			return nil, fmt.Errorf("derive safe: %w", err)
		}
		if !strings.EqualFold(funder, derived.Hex()) {
			return nil, fmt.Errorf("funder %s != derived safe %s", funder, derived.Hex())
		}
	}

	host := strings.TrimRight(strings.TrimSpace(cfg.Host), "/")
	if host == "" {
		host = DefaultHost
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}

	return &Client{
		host:         host,
		chainID:      chainID,
		signer:       signer,
		apiKey:       apiKey,
		apiOwner:     apiOwner,
		http:         httpClient,
		pollInterval: defaultPollInterval,
	}, nil
}

func resolveSigner(cfg Config, chainID uint64) (gnosis_safe.Signer, error) {
	if cfg.Signer != nil {
		return cfg.Signer, nil
	}
	if cfg.PrivateKey != nil {
		return gnosis_safe.NewPrivateKeySigner(cfg.PrivateKey, new(big.Int).SetUint64(chainID)), nil
	}
	pkHex := strings.TrimSpace(cfg.PrivateKeyHex)
	if pkHex == "" {
		return nil, fmt.Errorf("relayer signer or private key not configured")
	}
	pkHex = strings.TrimPrefix(strings.TrimPrefix(pkHex, "0x"), "0X")
	privateKey, err := crypto.HexToECDSA(pkHex)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}
	return gnosis_safe.NewPrivateKeySigner(privateKey, new(big.Int).SetUint64(chainID)), nil
}

// GetNonce gets the next available nonce for the signer's Safe.
func (c *Client) GetNonce() (string, error) {
	values := url.Values{}
	values.Set("address", c.signer.Address().Hex())
	values.Set("type", string(TxTypeSafe))

	var resp struct {
		Nonce string `json:"nonce"`
	}
	if err := c.doGet("/nonce", values, &resp); err != nil {
		return "", err
	}
	if resp.Nonce == "" {
		return "", fmt.Errorf("relayer returned empty nonce")
	}
	return resp.Nonce, nil
}

// GetTransaction gets the current status of a transaction.
func (c *Client) GetTransaction(txID string) (*TransactionStatus, error) {
	values := url.Values{}
	values.Set("id", txID)

	var resp []TransactionStatus
	if err := c.doGet("/transaction", values, &resp); err != nil {
		return nil, err
	}
	if len(resp) == 0 {
		return nil, fmt.Errorf("relayer returned no transaction for id %s", txID)
	}
	return &resp[0], nil
}

// Execute submits a batch of transactions via the Polymarket Safe Relayer.
func (c *Client) Execute(txs []Transaction, description string) (*ExecutionResult, error) {
	if len(txs) == 0 {
		return nil, fmt.Errorf("no transactions to execute")
	}

	nonceStr, err := c.GetNonce()
	if err != nil {
		return nil, fmt.Errorf("get nonce: %w", err)
	}
	nonce := new(big.Int)
	if _, ok := nonce.SetString(nonceStr, 10); !ok {
		return nil, fmt.Errorf("invalid nonce: %s", nonceStr)
	}

	gsTxs := make([]gnosis_safe.Transaction, len(txs))
	for i, tx := range txs {
		gsTxs[i] = gnosis_safe.Transaction(tx)
	}

	signerAddr := c.signer.Address()
	safeAddr, err := gnosis_safe.DeriveSafeAddress(signerAddr, c.chainID)
	if err != nil {
		return nil, fmt.Errorf("derive safe: %w", err)
	}

	safe, err := gnosis_safe.NewSafe(safeAddr, c.chainID)
	if err != nil {
		return nil, fmt.Errorf("init safe: %w", err)
	}

	safeTx, err := safe.CreateTransaction(gsTxs, nonce)
	if err != nil {
		return nil, fmt.Errorf("create safe tx: %w", err)
	}

	signature, err := safe.SignTransaction(safeTx, c.signer)
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}

	req := SubmitRequest{
		From:        signerAddr.Hex(),
		To:          safeTx.Data.To.Hex(),
		ProxyWallet: safeAddr.Hex(),
		Data:        hexutil.Encode(safeTx.Data.Data),
		Nonce:       nonceStr,
		Signature:   hexutil.Encode(signature),
		SignatureParams: SubmitSignatureParams{
			GasPrice:       "0",
			Operation:      fmt.Sprintf("%d", safeTx.Data.Operation),
			SafeTxnGas:     "0",
			BaseGas:        "0",
			GasToken:       "0x0000000000000000000000000000000000000000",
			RefundReceiver: "0x0000000000000000000000000000000000000000",
		},
		Type: string(TxTypeSafe),
	}

	var resp SubmitResponse
	if err := c.doPost("/submit", req, &resp); err != nil {
		return nil, err
	}
	if resp.TransactionID == "" {
		return nil, fmt.Errorf("relayer returned empty transaction id")
	}
	return &ExecutionResult{
		TransactionID: resp.TransactionID,
		State:         resp.State,
	}, nil
}

// ExecuteAndWait submits and waits for confirmation.
func (c *Client) ExecuteAndWait(txs []Transaction, description string, timeout ...time.Duration) (*ExecutionResult, error) {
	result, err := c.Execute(txs, description)
	if err != nil {
		return nil, err
	}
	status, err := c.Wait(result.TransactionID, timeout...)
	if err != nil {
		return nil, err
	}
	result.State = status.State
	result.TransactionHash = status.TransactionHash
	return result, nil
}

// Wait polls for transaction completion.
func (c *Client) Wait(txID string, timeout ...time.Duration) (*TransactionStatus, error) {
	waitDur := 60 * time.Second
	if len(timeout) > 0 && timeout[0] > 0 {
		waitDur = timeout[0]
	}
	interval := c.pollInterval
	if interval <= 0 {
		interval = defaultPollInterval
	}
	deadline := time.Now().Add(waitDur)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for time.Now().Before(deadline) {
		tx, err := c.GetTransaction(txID)
		if err != nil {
			return nil, err
		}
		switch tx.State {
		case StateConfirmed, StateFailed, StateInvalid:
			return tx, nil
		}
		<-ticker.C
	}
	return nil, fmt.Errorf("wait timeout after %v for tx %s", waitDur, txID)
}
