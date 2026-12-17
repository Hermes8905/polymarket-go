package client

import (
	"encoding/hex"
	"reflect"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/types"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// Test private key from packages/client/src/viem.test.ts:23-24 (0x0000...0001).
const (
	testPrivateKeyHex = "0000000000000000000000000000000000000000000000000000000000000001"
	testSignerAddress = types.EvmAddress("0x7E5F4552091A69125d5DfCb7b8C2659029395Bdf")
)

func TestCreateApiKeyAuthTypedDataPayload(t *testing.T) {
	// Source: packages/client/src/viem.test.ts:101-114 & authentication.ts:14-42.
	payload := CreateApiKeyAuthTypedDataPayload(CreateApiKeyAuthTypedDataPayloadRequest{
		Address:   testSignerAddress,
		ChainID:   137,
		Timestamp: 1_739_491_200,
	})

	if payload.Domain.Name != "ClobAuthDomain" {
		t.Fatalf("Domain.Name = %q, want ClobAuthDomain", payload.Domain.Name)
	}
	if payload.Domain.Version != "1" {
		t.Fatalf("Domain.Version = %q, want 1", payload.Domain.Version)
	}
	if payload.Domain.ChainID == nil || *payload.Domain.ChainID != 137 {
		t.Fatalf("Domain.ChainID = %v, want 137", payload.Domain.ChainID)
	}
	if payload.Domain.VerifyingContract != nil {
		t.Fatalf("Domain.VerifyingContract must be nil for ClobAuthDomain, got %v", *payload.Domain.VerifyingContract)
	}
	if payload.Domain.Salt != nil {
		t.Fatalf("Domain.Salt must be nil for ClobAuthDomain, got %v", *payload.Domain.Salt)
	}
	if payload.PrimaryType != "ClobAuth" {
		t.Fatalf("PrimaryType = %q, want ClobAuth", payload.PrimaryType)
	}

	wantDomainTypes := []TypedDataField{
		{Name: "name", Type: "string"},
		{Name: "version", Type: "string"},
		{Name: "chainId", Type: "uint256"},
	}
	if !reflect.DeepEqual(payload.Types["EIP712Domain"], wantDomainTypes) {
		t.Fatalf("EIP712Domain types = %+v, want %+v", payload.Types["EIP712Domain"], wantDomainTypes)
	}

	wantClobAuthTypes := []TypedDataField{
		{Name: "address", Type: "address"},
		{Name: "timestamp", Type: "string"},
		{Name: "nonce", Type: "uint256"},
		{Name: "message", Type: "string"},
	}
	if !reflect.DeepEqual(payload.Types["ClobAuth"], wantClobAuthTypes) {
		t.Fatalf("ClobAuth types = %+v, want %+v", payload.Types["ClobAuth"], wantClobAuthTypes)
	}

	if payload.Message["address"] != testSignerAddress {
		t.Fatalf("Message[address] = %v, want %v", payload.Message["address"], testSignerAddress)
	}
	if payload.Message["timestamp"] != "1739491200" {
		t.Fatalf("Message[timestamp] = %v, want \"1739491200\"", payload.Message["timestamp"])
	}
	if payload.Message["nonce"] != uint64(0) {
		t.Fatalf("Message[nonce] = %v, want 0", payload.Message["nonce"])
	}
	if payload.Message["message"] != ClobAuthMessageText {
		t.Fatalf("Message[message] = %v, want %q", payload.Message["message"], ClobAuthMessageText)
	}
}

func TestClobAuthEIP712HashesAndSignature(t *testing.T) {
	// Expected EIP-712 hashes independently derived from EIP-712 spec + authentication.ts:14-42
	// using PyCryptodome Keccak-256 on viem.test.ts:103-107 fixture (chainId=137, ts=1739491200, nonce=0).
	const (
		wantDomainSep  = "0xcfc66be2a3b30464cb3b588324101f660c9a205fa76e8e5f83ee16a528e1c4cb"
		wantStructHash = "0x2203800ada8c0afb768bb7d2a33a6d46f601497d798628f4e9e9750986e38d5e"
		wantDigest     = "0x75b6ee76165337fcddeef85a802aefa805e4ef69488a27a21f217d8a64cbcf28"
	)

	req := CreateApiKeyAuthTypedDataPayloadRequest{
		Address:   testSignerAddress,
		ChainID:   137,
		Timestamp: 1_739_491_200,
	}

	domainSep, err := CreateApiKeyAuthDomainSeparator(137)
	if err != nil {
		t.Fatalf("CreateApiKeyAuthDomainSeparator() error: %v", err)
	}
	if domainSep != common.HexToHash(wantDomainSep) {
		t.Fatalf("domainSeparator = %s, want %s", domainSep.Hex(), wantDomainSep)
	}

	structHash, err := CreateApiKeyAuthStructHash(req)
	if err != nil {
		t.Fatalf("CreateApiKeyAuthStructHash() error: %v", err)
	}
	if structHash != common.HexToHash(wantStructHash) {
		t.Fatalf("structHash = %s, want %s", structHash.Hex(), wantStructHash)
	}

	digest, err := HashApiKeyAuthTypedData(req)
	if err != nil {
		t.Fatalf("HashApiKeyAuthTypedData() error: %v", err)
	}
	if digest != common.HexToHash(wantDigest) {
		t.Fatalf("digest = %s, want %s", digest.Hex(), wantDigest)
	}

	privKey, err := crypto.HexToECDSA(testPrivateKeyHex)
	if err != nil {
		t.Fatalf("HexToECDSA() error: %v", err)
	}
	if gotAddr := crypto.PubkeyToAddress(privKey.PublicKey); gotAddr != testSignerAddress.CommonAddress() {
		t.Fatalf("derived address = %s, want %s", gotAddr.Hex(), testSignerAddress)
	}

	sig, err := SignApiKeyAuthTypedData(req, privKey)
	if err != nil {
		t.Fatalf("SignApiKeyAuthTypedData() error: %v", err)
	}
	sigBytes, err := hex.DecodeString(string(sig)[2:])
	if err != nil {
		t.Fatalf("decode signature: %v", err)
	}
	if len(sigBytes) != 65 {
		t.Fatalf("signature length = %d, want 65", len(sigBytes))
	}
	if sigBytes[64] != 27 && sigBytes[64] != 28 {
		t.Fatalf("signature v = %d, want 27 or 28 (v+27 convention)", sigBytes[64])
	}

	// Recover signer address from digest and (v-27) to prove ECDSA validity.
	recoverSig := make([]byte, 65)
	copy(recoverSig, sigBytes)
	recoverSig[64] -= 27
	pubKey, err := crypto.SigToPub(digest.Bytes(), recoverSig)
	if err != nil {
		t.Fatalf("SigToPub() error: %v", err)
	}
	if recovered := crypto.PubkeyToAddress(*pubKey); recovered != testSignerAddress.CommonAddress() {
		t.Fatalf("recovered signer = %s, want %s", recovered.Hex(), testSignerAddress)
	}
}

func TestClobAuthRustSDKVector(t *testing.T) {
	// Source: rs-clob-client-v2/src/auth.rs:308-333 (l1_headers_should_succeed).
	const (
		hardhatPKHex  = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"
		hardhatAddr   = types.EvmAddress("0xf39fd6e51aad88f6f4ce6ab8827279cfffb92266")
		amoyChainID   = int64(80002)
		wantSignature = "0xf62319a987514da40e57e2f4d7529f7bac38f0355bd88bb5adbb3768d80de6c1682518e0af677d5260366425f4361e7b70c25ae232aff0ab2331e2b164a1aedc1b"
	)

	privKey, err := crypto.HexToECDSA(hardhatPKHex)
	if err != nil {
		t.Fatalf("HexToECDSA: %v", err)
	}
	if got := crypto.PubkeyToAddress(privKey.PublicKey); got != hardhatAddr.CommonAddress() {
		t.Fatalf("derived address = %s, want %s", got.Hex(), hardhatAddr)
	}

	nonce := uint64(23)
	req := CreateApiKeyAuthTypedDataPayloadRequest{
		Address:   hardhatAddr,
		ChainID:   amoyChainID,
		Nonce:     &nonce,
		Timestamp: 10_000_000,
	}

	digest, err := HashApiKeyAuthTypedData(req)
	if err != nil {
		t.Fatalf("HashApiKeyAuthTypedData: %v", err)
	}

	gotSig, err := SignApiKeyAuthTypedData(req, privKey)
	if err != nil {
		t.Fatalf("SignApiKeyAuthTypedData: %v", err)
	}
	if string(gotSig) != wantSignature {
		t.Fatalf("L1 signature = %s, want %s (rs-clob-client-v2 auth.rs:328)", gotSig, wantSignature)
	}

	// Independently verify ecrecover(Go digest, Rust expected signature) == Hardhat #0 address.
	sigBytes, err := hex.DecodeString(wantSignature[2:])
	if err != nil {
		t.Fatalf("decode wantSignature: %v", err)
	}
	rec := make([]byte, 65)
	copy(rec, sigBytes)
	rec[64] -= 27
	pubKey, err := crypto.SigToPub(digest.Bytes(), rec)
	if err != nil {
		t.Fatalf("SigToPub: %v", err)
	}
	if recovered := crypto.PubkeyToAddress(*pubKey); recovered != hardhatAddr.CommonAddress() {
		t.Fatalf("ecrecover(digest, rustSig) = %s, want %s", recovered.Hex(), hardhatAddr)
	}
}
