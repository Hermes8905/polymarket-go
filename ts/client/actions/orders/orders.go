// 翻译自 packages/client/src/actions/orders/orders.ts
package orders

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

// MaxOrderSalt is the 53-bit JavaScript safe-integer cap (2^53 - 1 = 9007199254740991)
// ensuring lossless JSON number round-trips on the CLOB wire protocol (orders.ts:70-82).
const MaxOrderSalt uint64 = (1 << 53) - 1

// UnsignedOrderOptions provides optional deterministic overrides for CreateUnsignedOrder.
// When Salt or Timestamp is empty, crypto/rand (<= 2^53-1) and current Unix milliseconds are used.
type UnsignedOrderOptions struct {
	Salt      string
	Timestamp string
	Rand      io.Reader
	Now       func() time.Time
}

// CreateUnsignedOrder assembles an UnsignedOrder from draft and account identity (orders.ts:16-42):
//   - Selects ExchangeOrderProtocolVersion V3 for Protocol V2 position IDs, V2 otherwise
//   - Defaults metadata and absent builder to Bytes32Zero
//   - Uses Unix milliseconds for timestamp (or explicit opts.Timestamp)
//   - Generates a 53-bit cryptographically random salt <= 2^53-1 (or explicit opts.Salt)
func CreateUnsignedOrder(
	order OrderDraft,
	account client.AccountIdentity,
	options ...UnsignedOrderOptions,
) (UnsignedOrder, error) {
	if order.OfferedAmount == nil || order.RequestedAmount == nil {
		return UnsignedOrder{}, client.NewUserInputError("order draft offeredAmount and requestedAmount are required")
	}

	identity, err := client.ResolveOrderIdentity(account)
	if err != nil {
		return UnsignedOrder{}, err
	}

	var opt UnsignedOrderOptions
	if len(options) > 0 {
		opt = options[0]
	}

	salt := opt.Salt
	if salt == "" {
		reader := opt.Rand
		if reader == nil {
			reader = rand.Reader
		}
		generated, err := GenerateOrderSaltFromReader(reader)
		if err != nil {
			return UnsignedOrder{}, err
		}
		salt = strconv.FormatUint(generated, 10)
	}

	timestamp := opt.Timestamp
	if timestamp == "" {
		nowFn := opt.Now
		if nowFn == nil {
			nowFn = time.Now
		}
		timestamp = strconv.FormatInt(nowFn().UnixMilli(), 10)
	}

	builder := client.Bytes32Zero
	if order.BuilderCode != nil && *order.BuilderCode != "" {
		builder = types.HexString(*order.BuilderCode)
	}

	protocolVersion := client.ExchangeOrderProtocolVersionV2
	if client.IsV2PositionID(order.AssetId) {
		protocolVersion = client.ExchangeOrderProtocolVersionV3
	}

	return UnsignedOrder{
		Builder:         builder,
		ChainID:         order.ChainID,
		ExchangeAddress: order.ExchangeAddress,
		Expiration:      order.Expiration,
		Maker:           identity.Maker,
		MakerAmount:     order.OfferedAmount.String(),
		Metadata:        client.Bytes32Zero,
		OrderType:       order.OrderType,
		ProtocolVersion: protocolVersion,
		Salt:            salt,
		Side:            order.Side,
		SignatureType:   identity.SignatureType,
		Signer:          identity.Signer,
		TakerAmount:     order.RequestedAmount.String(),
		Timestamp:       timestamp,
		TokenId:         order.AssetId,
	}, nil
}

// CreateSignedOrder strips signing-domain metadata from order and attaches signature (orders.ts:44-59).
func CreateSignedOrder(order UnsignedOrder, signature OrderSignature) SignedOrder {
	return SignedOrder{
		Builder:       order.Builder,
		Expiration:    order.Expiration,
		Maker:         order.Maker,
		MakerAmount:   order.MakerAmount,
		Metadata:      order.Metadata,
		OrderType:     order.OrderType,
		Salt:          order.Salt,
		Side:          order.Side,
		SignatureType: order.SignatureType,
		Signer:        order.Signer,
		TakerAmount:   order.TakerAmount,
		Timestamp:     order.Timestamp,
		TokenId:       order.TokenId,
		Signature:     signature,
	}
}

// GenerateOrderSalt generates a cryptographically random 53-bit order salt (<= 2^53 - 1).
func GenerateOrderSalt() (uint64, error) {
	return GenerateOrderSaltFromReader(rand.Reader)
}

// GenerateOrderSaltFromReader reads 8 random bytes from r and masks them to 53 bits (orders.ts:61-83).
func GenerateOrderSaltFromReader(r io.Reader) (uint64, error) {
	if r == nil {
		return 0, fmt.Errorf("random reader must not be nil")
	}
	var buf [8]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return 0, fmt.Errorf("failed to generate order salt: %w", err)
	}
	return binary.BigEndian.Uint64(buf[:]) & MaxOrderSalt, nil
}
