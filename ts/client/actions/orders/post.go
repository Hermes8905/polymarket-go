// 翻译自 packages/client/src/actions/orders/post.ts
package orders

import (
	"context"
	"math/big"
	"strconv"
	"strings"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/clob"
	"github.com/Hermes8905/polymarket-go/ts/client"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

// MaxClobOrderSalt is the maximum non-negative JS safe integer accepted for CLOB order salts (2^53 - 1).
const MaxClobOrderSalt uint64 = MaxOrderSalt

// PostOrdersRequest is a batch of 1 to 15 signed orders.
type PostOrdersRequest = []SignedOrder

// SendOrderWireOrder is the exact wire representation of `payload.order` for POST /order and POST /orders.
// Salt MUST serialize as a JSON number (uint64), Side as a string ("BUY"/"SELL"), and Expiration as a decimal string.
type SendOrderWireOrder struct {
	Builder       types.HexString      `json:"builder"`
	Expiration    string               `json:"expiration"`
	Maker         types.EvmAddress     `json:"maker"`
	MakerAmount   string               `json:"makerAmount"`
	Metadata      types.HexString      `json:"metadata"`
	Salt          uint64               `json:"salt"`
	Side          bindings.OrderSide   `json:"side"`
	Signature     OrderSignature       `json:"signature"`
	SignatureType clob.SignatureType   `json:"signatureType"`
	Signer        types.EvmAddress     `json:"signer"`
	TakerAmount   string               `json:"takerAmount"`
	Timestamp     string               `json:"timestamp"`
	TokenId       bindings.ClobAssetId `json:"tokenId"`
}

// SendOrderPayload is the wire JSON payload submitted to POST /order (and each element of POST /orders).
type SendOrderPayload struct {
	DeferExec bool               `json:"deferExec"`
	Order     SendOrderWireOrder `json:"order"`
	OrderType bindings.OrderType `json:"orderType"`
	Owner     bindings.ApiKey    `json:"owner"`
	PostOnly  *bool              `json:"postOnly,omitempty"`
}

// Error guards matching packages/client/src/actions/orders/post.ts.
var (
	PostOrderErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)

	PostOrdersErrorGuard = client.MakeErrorGuard(
		client.IsErrorType[*client.RateLimitError](),
		client.IsErrorType[*client.RequestRejectedError](),
		client.IsErrorType[*client.SigningError](),
		client.IsErrorType[*client.TransportError](),
		client.IsErrorType[*client.UnexpectedResponseError](),
		client.IsErrorType[*client.UserInputError](),
	)
)

// PostOrder posts a single signed order for the authenticated account (POST /order, post.ts:87-104).
func PostOrder(
	ctx context.Context,
	c *client.SecureClient,
	order SignedOrder,
) (clob.OrderResponse, error) {
	if c == nil {
		return clob.OrderResponse{}, client.NewUserInputError("client is required")
	}
	if err := validatePostOrderInput(order); err != nil {
		return clob.OrderResponse{}, err
	}
	payload, err := CreateSendOrderPayload(c, order)
	if err != nil {
		return clob.OrderResponse{}, err
	}

	bucket := client.RateLimitBucketOrder
	resp, err := client.PostJSON(
		c.SecureClob(),
		"/order",
		&client.ServiceClientPostOptions{
			Context:         ctx,
			JSON:            payload,
			RateLimitBucket: &bucket,
		},
		clob.ParseOrderResponse,
	)
	if err != nil {
		return clob.OrderResponse{}, MapTradingRestrictionError(err)
	}
	return resp, nil
}

// PostOrders posts between 1 and 15 signed orders for the authenticated account (POST /orders, post.ts:122-144).
func PostOrders(
	ctx context.Context,
	c *client.SecureClient,
	orders PostOrdersRequest,
) (clob.OrderResponses, error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	if len(orders) < 1 || len(orders) > 15 {
		return nil, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "Expected between 1 and 15 orders",
			}},
		})
	}
	payload := make([]SendOrderPayload, len(orders))
	for i, order := range orders {
		if err := validatePostOrderInput(order); err != nil {
			return nil, err
		}
		item, err := CreateSendOrderPayload(c, order)
		if err != nil {
			return nil, err
		}
		payload[i] = item
	}

	bucket := client.RateLimitBucketOrder
	resp, err := client.PostJSON(
		c.SecureClob(),
		"/orders",
		&client.ServiceClientPostOptions{
			Context:         ctx,
			JSON:            payload,
			RateLimitBucket: &bucket,
		},
		clob.ParseOrderResponses,
	)
	if err != nil {
		return nil, MapTradingRestrictionError(err)
	}
	return resp, nil
}

// CreateSendOrderPayload constructs the exact CLOB POST /order wire payload (post.ts:146-175).
// Enforces that postOnly is only set on GTC/GTD orders and encodes salt as a JSON number (uint64).
func CreateSendOrderPayload(c *client.SecureClient, order SignedOrder) (SendOrderPayload, error) {
	if c == nil {
		return SendOrderPayload{}, client.NewUserInputError("client is required")
	}
	isPostOnly := order.PostOnly != nil && *order.PostOnly
	if err := types.Invariant(
		!isPostOnly ||
			order.OrderType == bindings.OrderTypeGTC ||
			order.OrderType == bindings.OrderTypeGTD,
		"Post-only orders are only supported for GTC and GTD order types.",
	); err != nil {
		return SendOrderPayload{}, err
	}

	saltNum, ok := parseClobSafeSalt(order.Salt)
	if !ok {
		return SendOrderPayload{}, client.NewUserInputError("Order salt must be a non-negative JavaScript-safe integer.")
	}

	var postOnlyPtr *bool
	if isPostOnly {
		v := true
		postOnlyPtr = &v
	}

	return SendOrderPayload{
		DeferExec: false,
		Order: SendOrderWireOrder{
			Builder:       order.Builder,
			Expiration:    strconv.FormatInt(order.Expiration, 10),
			Maker:         order.Maker,
			MakerAmount:   order.MakerAmount,
			Metadata:      order.Metadata,
			Salt:          saltNum,
			Side:          order.Side,
			Signature:     order.Signature,
			SignatureType: order.SignatureType,
			Signer:        order.Signer,
			TakerAmount:   order.TakerAmount,
			Timestamp:     order.Timestamp,
			TokenId:       order.TokenId,
		},
		OrderType: order.OrderType,
		Owner:     c.Credentials().Key,
		PostOnly:  postOnlyPtr,
	}, nil
}

// IsClobSafeSalt reports whether value parses to an integer in [0, 2^53 - 1] (post.ts:177-185).
func IsClobSafeSalt(value string) bool {
	_, ok := parseClobSafeSalt(value)
	return ok
}

func validatePostOrderInput(order SignedOrder) error {
	if !IsClobSafeSalt(order.Salt) {
		return client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "Order salt must be a non-negative JavaScript-safe integer.",
				Path:    []any{"salt"},
			}},
		})
	}
	return nil
}

func parseClobSafeSalt(value string) (uint64, bool) {
	s := strings.TrimSpace(value)
	if s == "" {
		return 0, false
	}
	base := 10
	digits := s
	if len(s) >= 2 && s[0] == '0' {
		switch s[1] {
		case 'x', 'X':
			base = 16
			digits = s[2:]
		case 'b', 'B':
			base = 2
			digits = s[2:]
		case 'o', 'O':
			base = 8
			digits = s[2:]
		}
	}
	if digits == "" {
		return 0, false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] == '_' || digits[i] == '+' || digits[i] == '-' {
			return 0, false
		}
	}
	n, ok := new(big.Int).SetString(digits, base)
	if !ok || n.Sign() < 0 || !n.IsUint64() {
		return 0, false
	}
	u := n.Uint64()
	if u > MaxClobOrderSalt {
		return 0, false
	}
	return u, true
}
