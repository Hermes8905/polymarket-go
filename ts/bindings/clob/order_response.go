// 翻译自 packages/bindings/src/clob/order-response.ts
package clob

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

// OrderPostStatus is the placement outcome of an accepted order.
type OrderPostStatus string

const (
	// OrderPostStatusLive indicates the order rests on the book without matching.
	OrderPostStatusLive OrderPostStatus = "live"
	// OrderPostStatusMatched indicates the order matched, fully or partially, at placement.
	OrderPostStatusMatched OrderPostStatus = "matched"
	// OrderPostStatusDelayed indicates the market imposes a matching delay and the order is queued.
	OrderPostStatusDelayed OrderPostStatus = "delayed"
)

// IsValid reports whether s is a valid OrderPostStatus.
func (s OrderPostStatus) IsValid() bool {
	return s == OrderPostStatusLive || s == OrderPostStatusMatched || s == OrderPostStatusDelayed
}

// OrderResponseErrorCode enumerates structured rejection reasons for order placement.
type OrderResponseErrorCode string

const (
	OrderResponseErrorUnmatched                      OrderResponseErrorCode = "unmatched"
	OrderResponseErrorMarketNotReady                 OrderResponseErrorCode = "market_not_ready"
	OrderResponseErrorInsufficientBalanceOrAllowance OrderResponseErrorCode = "insufficient_balance_or_allowance"
	OrderResponseErrorInvalidNonce                   OrderResponseErrorCode = "invalid_nonce"
	OrderResponseErrorInvalidExpiration              OrderResponseErrorCode = "invalid_expiration"
	OrderResponseErrorPostOnlyWouldCross             OrderResponseErrorCode = "post_only_would_cross"
	OrderResponseErrorPostOnlyMode                   OrderResponseErrorCode = "post_only_mode"
	OrderResponseErrorFokNotFilled                   OrderResponseErrorCode = "fok_not_filled"
	OrderResponseErrorFakNotFilled                   OrderResponseErrorCode = "fak_not_filled"
	// OrderResponseErrorCanceled indicates the venue canceled the order at placement without filling it.
	OrderResponseErrorCanceled OrderResponseErrorCode = "canceled"
	OrderResponseErrorUnknown  OrderResponseErrorCode = "unknown"
)

// AcceptedOrderResponse represents a successfully placed order.
type AcceptedOrderResponse struct {
	Ok                 bool                   `json:"ok"`
	OrderId            bindings.OrderId       `json:"orderId"`
	Status             OrderPostStatus        `json:"status"`
	MakingAmount       bindings.DecimalString `json:"makingAmount"`
	TakingAmount       bindings.DecimalString `json:"takingAmount"`
	TransactionsHashes []bindings.TxHash      `json:"transactionsHashes"`
	TradeIds           []string               `json:"tradeIds"`
}

// RejectedOrderResponse represents an order the venue refused to place.
type RejectedOrderResponse struct {
	Ok      bool                   `json:"ok"`
	Code    OrderResponseErrorCode `json:"code"`
	Message string                 `json:"message"`
}

// OrderResponse is the result of posting an order, discriminated on Ok.
type OrderResponse struct {
	Ok bool `json:"ok"`

	// Populated when Ok is true.
	OrderId            bindings.OrderId       `json:"orderId,omitempty"`
	Status             OrderPostStatus        `json:"status,omitempty"`
	MakingAmount       bindings.DecimalString `json:"makingAmount,omitempty"`
	TakingAmount       bindings.DecimalString `json:"takingAmount,omitempty"`
	TransactionsHashes []bindings.TxHash      `json:"transactionsHashes,omitempty"`
	TradeIds           []string               `json:"tradeIds,omitempty"`

	// Populated when Ok is false.
	Code    OrderResponseErrorCode `json:"code,omitempty"`
	Message string                 `json:"message,omitempty"`
}

// AsAccepted returns the accepted variant when Ok is true.
func (r OrderResponse) AsAccepted() (*AcceptedOrderResponse, bool) {
	if !r.Ok {
		return nil, false
	}
	return &AcceptedOrderResponse{
		Ok:                 true,
		OrderId:            r.OrderId,
		Status:             r.Status,
		MakingAmount:       r.MakingAmount,
		TakingAmount:       r.TakingAmount,
		TransactionsHashes: r.TransactionsHashes,
		TradeIds:           r.TradeIds,
	}, true
}

// AsRejected returns the rejected variant when Ok is false.
func (r OrderResponse) AsRejected() (*RejectedOrderResponse, bool) {
	if r.Ok {
		return nil, false
	}
	return &RejectedOrderResponse{
		Ok:      false,
		Code:    r.Code,
		Message: r.Message,
	}, true
}

// OrderResponses is a batch of OrderResponse results in request order.
type OrderResponses []OrderResponse

type orderResponsePayload struct {
	errorMsg           string
	makingAmount       bindings.DecimalString
	orderID            string
	status             string
	success            bool
	takingAmount       bindings.DecimalString
	tradeIDs           []string
	transactionsHashes []string
}

func decodeOrderResponseAmount(raw map[string]json.RawMessage, field string) (bindings.DecimalString, error) {
	valRaw, ok := raw[field]
	if !ok {
		return "0", nil
	}
	trimmed := bytes.TrimSpace(valRaw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "0", nil
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return "", fmt.Errorf("field %s must be string: %w", field, err)
	}
	if s == "" {
		return "0", nil
	}
	return bindings.ToDecimalString(s), nil
}

func decodeOptionalStringField(raw map[string]json.RawMessage, field string) (string, error) {
	valRaw, ok := raw[field]
	if !ok {
		return "", nil
	}
	trimmed := bytes.TrimSpace(valRaw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return "", fmt.Errorf("field %s must be string: %w", field, err)
	}
	return s, nil
}

func decodeDefaultStringSlice(raw map[string]json.RawMessage, field string) ([]string, error) {
	valRaw, ok := raw[field]
	if !ok {
		return []string{}, nil
	}
	trimmed := bytes.TrimSpace(valRaw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return []string{}, nil
	}
	var list []string
	if err := json.Unmarshal(trimmed, &list); err != nil {
		return nil, fmt.Errorf("field %s must be string array: %w", field, err)
	}
	if list == nil {
		return []string{}, nil
	}
	return list, nil
}

// ParseOrderResponse decodes and normalizes a CLOB order placement response payload.
func ParseOrderResponse(data []byte) (OrderResponse, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return OrderResponse{}, fmt.Errorf("order response: %w", err)
	}
	if raw == nil {
		return OrderResponse{}, errors.New("order response: expected JSON object")
	}

	errorMsg, err := decodeOptionalStringField(raw, "errorMsg")
	if err != nil {
		return OrderResponse{}, fmt.Errorf("order response: %w", err)
	}
	makingAmount, err := decodeOrderResponseAmount(raw, "makingAmount")
	if err != nil {
		return OrderResponse{}, fmt.Errorf("order response: %w", err)
	}
	takingAmount, err := decodeOrderResponseAmount(raw, "takingAmount")
	if err != nil {
		return OrderResponse{}, fmt.Errorf("order response: %w", err)
	}
	orderID, err := decodeOptionalStringField(raw, "orderID")
	if err != nil {
		return OrderResponse{}, fmt.Errorf("order response: %w", err)
	}
	status, err := decodeOptionalStringField(raw, "status")
	if err != nil {
		return OrderResponse{}, fmt.Errorf("order response: %w", err)
	}

	var success bool
	if successRaw, ok := raw["success"]; ok {
		if err := json.Unmarshal(successRaw, &success); err != nil {
			return OrderResponse{}, fmt.Errorf("order response: success must be boolean: %w", err)
		}
	}

	tradeIDs, err := decodeDefaultStringSlice(raw, "tradeIDs")
	if err != nil {
		return OrderResponse{}, fmt.Errorf("order response: %w", err)
	}
	txHashes, err := decodeDefaultStringSlice(raw, "transactionsHashes")
	if err != nil {
		return OrderResponse{}, fmt.Errorf("order response: %w", err)
	}

	return normalizeOrderResponse(orderResponsePayload{
		errorMsg:           errorMsg,
		makingAmount:       makingAmount,
		orderID:            orderID,
		status:             status,
		success:            success,
		takingAmount:       takingAmount,
		tradeIDs:           tradeIDs,
		transactionsHashes: txHashes,
	})
}

// UnmarshalJSON decodes wire JSON into OrderResponse.
func (r *OrderResponse) UnmarshalJSON(data []byte) error {
	parsed, err := ParseOrderResponse(data)
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}

// ParseOrderResponses decodes a JSON array of OrderResponse payloads.
func ParseOrderResponses(data []byte) (OrderResponses, error) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil {
		return nil, fmt.Errorf("order responses: %w", err)
	}
	if rawItems == nil {
		return nil, errors.New("order responses: expected JSON array")
	}
	out := make(OrderResponses, len(rawItems))
	for i, item := range rawItems {
		resp, err := ParseOrderResponse(item)
		if err != nil {
			return nil, fmt.Errorf("order responses[%d]: %w", i, err)
		}
		out[i] = resp
	}
	return out, nil
}

func isAcceptedOrderResponse(p orderResponsePayload) bool {
	return p.success &&
		p.errorMsg == "" &&
		p.orderID != "" &&
		OrderPostStatus(p.status).IsValid()
}

func parseOrderPostStatus(status string) (OrderPostStatus, error) {
	switch OrderPostStatus(status) {
	case OrderPostStatusLive:
		return OrderPostStatusLive, nil
	case OrderPostStatusMatched:
		return OrderPostStatusMatched, nil
	case OrderPostStatusDelayed:
		return OrderPostStatusDelayed, nil
	default:
		return "", types.Never(fmt.Sprintf("Unexpected order post status: %s", status))
	}
}

func normalizeOrderResponse(p orderResponsePayload) (OrderResponse, error) {
	if isAcceptedOrderResponse(p) {
		postStatus, err := parseOrderPostStatus(p.status)
		if err != nil {
			return OrderResponse{}, err
		}
		hashes := make([]bindings.TxHash, len(p.transactionsHashes))
		for i, rawHash := range p.transactionsHashes {
			h, err := bindings.ParseTxHash(rawHash)
			if err != nil {
				return OrderResponse{}, fmt.Errorf("order response: transactionsHashes[%d]: %w", i, err)
			}
			hashes[i] = h
		}
		return OrderResponse{
			Ok:                 true,
			OrderId:            bindings.ToOrderId(p.orderID),
			Status:             postStatus,
			MakingAmount:       p.makingAmount,
			TakingAmount:       p.takingAmount,
			TradeIds:           p.tradeIDs,
			TransactionsHashes: hashes,
		}, nil
	}

	msg := p.errorMsg
	if msg == "" {
		msg = defaultRejectionMessage(p)
	}
	return OrderResponse{
		Ok:      false,
		Code:    inferOrderResponseErrorCode(p),
		Message: msg,
	}, nil
}

func defaultRejectionMessage(p orderResponsePayload) string {
	if p.status == "canceled" {
		return "Order canceled at placement"
	}
	return "Unknown order failure"
}

func inferOrderResponseErrorCode(p orderResponsePayload) OrderResponseErrorCode {
	if p.status == "unmatched" {
		return OrderResponseErrorUnmatched
	}

	switch p.errorMsg {
	case "the market is not yet ready to process new orders":
		return OrderResponseErrorMarketNotReady
	case "invalid nonce":
		return OrderResponseErrorInvalidNonce
	case "invalid expiration":
		return OrderResponseErrorInvalidExpiration
	case "invalid post-only order: order crosses book":
		return OrderResponseErrorPostOnlyWouldCross
	case "post-only mode: only post-only orders and cancels are allowed":
		return OrderResponseErrorPostOnlyMode
	case "order couldn't be fully filled. FOK orders are fully filled or killed.":
		return OrderResponseErrorFokNotFilled
	case "no orders found to match with FAK order. FAK orders are partially filled or killed if no match is found.":
		return OrderResponseErrorFakNotFilled
	}

	if strings.Contains(p.errorMsg, "not enough balance / allowance") {
		return OrderResponseErrorInsufficientBalanceOrAllowance
	}

	if p.status == "canceled" {
		return OrderResponseErrorCanceled
	}

	return OrderResponseErrorUnknown
}
