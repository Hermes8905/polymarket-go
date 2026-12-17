// 翻译自 packages/client/src/actions/orders/typed-data.ts
package orders

import (
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

// CreateOrderTypedDataPayload builds the EIP-712 TypedDataPayload for an UnsignedOrder (typed-data.ts:9-16).
func CreateOrderTypedDataPayload(order UnsignedOrder) (client.TypedDataPayload, error) {
	return client.CreateExchangeOrderTypedDataPayload(client.CreateExchangeOrderTypedDataPayloadParams{
		Domain: createOrderExchangeDomain(order),
		Order:  toExchangeOrderInput(order),
	})
}

// CreateOrderSignature returns signature unchanged for non-POLY_1271 orders, or wraps it in
// the ERC-7739 contract signature envelope for POLY_1271 orders (typed-data.ts:18-27).
func CreateOrderSignature(order UnsignedOrder, signature types.EvmSignature) (OrderSignature, error) {
	return client.CreateExchangeOrderSignature(client.CreateExchangeOrderSignatureParams{
		Domain:    createOrderExchangeDomain(order),
		Order:     toExchangeOrderInput(order),
		Signature: signature,
	})
}

func createOrderExchangeDomain(order UnsignedOrder) client.ExchangeOrderDomain {
	return client.ExchangeOrderDomain{
		ChainID:         order.ChainID,
		Exchange:        order.ExchangeAddress,
		ProtocolVersion: order.ProtocolVersion,
	}
}

func toExchangeOrderInput(order UnsignedOrder) client.ExchangeOrderInput {
	builder := order.Builder
	metadata := order.Metadata
	return client.ExchangeOrderInput{
		Builder:       &builder,
		Maker:         order.Maker,
		MakerAmount:   order.MakerAmount,
		Metadata:      &metadata,
		Salt:          order.Salt,
		Side:          order.Side,
		SignatureType: order.SignatureType,
		Signer:        order.Signer,
		TakerAmount:   order.TakerAmount,
		Timestamp:     order.Timestamp,
		TokenID:       order.TokenId,
	}
}
