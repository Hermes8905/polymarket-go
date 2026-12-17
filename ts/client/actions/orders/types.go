// 翻译自 packages/client/src/actions/orders/types.ts
package orders

import (
	"math/big"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

// PrepareMarketOrderRequest defines inputs for preparing a BUY or SELL market order.
// AssetId and deprecated TokenId are mutually exclusive.
// For BUY: set Side=BUY, Amount (>0), optional MaxSpend, optional MaxPrice.
// For SELL: set Side=SELL, Shares (>0), optional MinPrice.
// OrderType defaults to OrderTypeFAK when empty (only FAK or FOK allowed).
type PrepareMarketOrderRequest struct {
	AssetId     string
	TokenId     string
	Side        bindings.OrderSide
	Amount      float64
	MaxSpend    *float64
	MaxPrice    *float64
	Shares      float64
	MinPrice    *float64
	BuilderCode *bindings.BuilderCode
	OrderType   bindings.OrderType

	// Salt optionally overrides random 53-bit salt generation for deterministic signing / shadow comparison.
	Salt string
	// Timestamp optionally overrides current Unix millisecond timestamp generation.
	Timestamp string
}

// PrepareLimitOrderRequest defines inputs for preparing a GTC or GTD limit order.
// AssetId and deprecated TokenId are mutually exclusive.
// When Expiration is non-nil, it must be at least 180 seconds in the future and produces a GTD order.
type PrepareLimitOrderRequest struct {
	AssetId     string
	TokenId     string
	Price       float64
	Size        float64
	Side        bindings.OrderSide
	BuilderCode *bindings.BuilderCode
	PostOnly    bool
	Expiration  *int64

	// Salt optionally overrides random 53-bit salt generation for deterministic signing / shadow comparison.
	Salt string
	// Timestamp optionally overrides current Unix millisecond timestamp generation.
	Timestamp string
	// Now optionally overrides the clock used for GTD minimum-expiration validation (defaults to time.Now).
	Now func() time.Time
}

// OrderDraft represents resolved, quantized order parameters ready for unsigned order assembly.
type OrderDraft struct {
	AssetId         bindings.ClobAssetId
	BuilderCode     *bindings.BuilderCode
	ChainID         int64
	ExchangeAddress types.EvmAddress
	Expiration      int64
	FunderAddress   types.EvmAddress
	OfferedAmount   *big.Int
	OrderType       bindings.OrderType
	Side            bindings.OrderSide
	Signer          types.EvmAddress
	RequestedAmount *big.Int
}

// UnsignedOrder holds the 11 exchange order fields plus signing domain context.
type UnsignedOrder struct {
	ChainID         int64
	Builder         types.HexString
	ExchangeAddress types.EvmAddress
	Expiration      int64
	Maker           types.EvmAddress
	MakerAmount     string
	Metadata        types.HexString
	OrderType       bindings.OrderType
	ProtocolVersion client.ExchangeOrderProtocolVersion
	Salt            string
	Side            bindings.OrderSide
	SignatureType   clob.SignatureType
	Signer          types.EvmAddress
	TakerAmount     string
	Timestamp       string
	TokenId         bindings.ClobAssetId
}

// OrderSignature carries a raw 65-byte EVM signature, ERC-7739 contract signature, or session-signer envelope.
type OrderSignature = types.HexString

// SignedOrder is a signed order ready to submit via PostOrder / PostOrders.
type SignedOrder struct {
	Builder       types.HexString      `json:"builder"`
	Expiration    int64                `json:"expiration"`
	Maker         types.EvmAddress     `json:"maker"`
	MakerAmount   string               `json:"makerAmount"`
	Metadata      types.HexString      `json:"metadata"`
	OrderType     bindings.OrderType   `json:"orderType"`
	Salt          string               `json:"salt"`
	Side          bindings.OrderSide   `json:"side"`
	SignatureType clob.SignatureType   `json:"signatureType"`
	Signer        types.EvmAddress     `json:"signer"`
	TakerAmount   string               `json:"takerAmount"`
	Timestamp     string               `json:"timestamp"`
	TokenId       bindings.ClobAssetId `json:"tokenId"`
	Signature     OrderSignature       `json:"signature"`
	PostOnly      *bool                `json:"postOnly,omitempty"`
}

// OrderWorkflowRequest is the signing request emitted during order preparation.
type OrderWorkflowRequest = client.WorkflowRequest

// OrderWorkflow drives order preparation and signing to produce a SignedOrder.
type OrderWorkflow = client.WorkflowFunc[SignedOrder]

// OrderPostingWorkflow drives order preparation, signing, and posting to produce an OrderResponse.
type OrderPostingWorkflow = client.WorkflowFunc[clob.OrderResponse]

// SignOrder constructs a signOrder WorkflowRequest for payload (types.ts:243-248).
func SignOrder(payload client.TypedDataPayload) OrderWorkflowRequest {
	return client.SignOrder(payload)
}
