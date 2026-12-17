package clob

import (
	"strings"
	"testing"
)

func TestOrderResponse(t *testing.T) {
	t.Run("normalizes_empty_making_taking_amounts_on_live_order_to_zero", func(t *testing.T) {
		resp, err := ParseOrderResponse([]byte(`{
			"errorMsg": "",
			"makingAmount": "",
			"orderID": "order-1",
			"status": "live",
			"success": true,
			"takingAmount": ""
		}`))
		if err != nil {
			t.Fatalf("ParseOrderResponse error: %v", err)
		}
		if !resp.Ok {
			t.Fatalf("expected Ok=true, got %+v", resp)
		}
		if resp.OrderId != "order-1" || resp.Status != OrderPostStatusLive || resp.MakingAmount != "0" || resp.TakingAmount != "0" {
			t.Fatalf("unexpected resp: %+v", resp)
		}
		if len(resp.TradeIds) != 0 || len(resp.TransactionsHashes) != 0 {
			t.Fatalf("expected defaulted empty slices, got %+v", resp)
		}
	})

	t.Run("passes_populated_making_taking_amounts_unchanged", func(t *testing.T) {
		txHash := "0x" + strings.Repeat("ab", 32)
		resp, err := ParseOrderResponse([]byte(`{
			"errorMsg": "",
			"makingAmount": "10.5",
			"orderID": "order-2",
			"status": "matched",
			"success": true,
			"takingAmount": "21",
			"tradeIDs": ["trade-1"],
			"transactionsHashes": ["` + txHash + `"]
		}`))
		if err != nil {
			t.Fatalf("ParseOrderResponse error: %v", err)
		}
		if !resp.Ok || resp.MakingAmount != "10.5" || resp.TakingAmount != "21" {
			t.Fatalf("unexpected resp: %+v", resp)
		}
		if len(resp.TradeIds) != 1 || resp.TradeIds[0] != "trade-1" {
			t.Fatalf("unexpected TradeIds: %v", resp.TradeIds)
		}
		if len(resp.TransactionsHashes) != 1 || string(resp.TransactionsHashes[0]) != txHash {
			t.Fatalf("unexpected TransactionsHashes: %v", resp.TransactionsHashes)
		}
	})

	t.Run("maps_order_canceled_at_placement_to_canceled_code", func(t *testing.T) {
		resp, err := ParseOrderResponse([]byte(`{
			"errorMsg": "",
			"makingAmount": "0",
			"orderID": "order-3",
			"status": "canceled",
			"success": true,
			"takingAmount": "0",
			"tradeIDs": []
		}`))
		if err != nil {
			t.Fatalf("ParseOrderResponse error: %v", err)
		}
		if resp.Ok || resp.Code != OrderResponseErrorCanceled || resp.Message != "Order canceled at placement" {
			t.Fatalf("unexpected resp: %+v", resp)
		}
	})

	t.Run("keeps_venue_message_of_order_canceled_after_hold", func(t *testing.T) {
		resp, err := ParseOrderResponse([]byte(`{
			"errorMsg": "order was canceled while held",
			"makingAmount": "0",
			"orderID": "order-4",
			"status": "canceled",
			"success": true,
			"takingAmount": "0"
		}`))
		if err != nil {
			t.Fatalf("ParseOrderResponse error: %v", err)
		}
		if resp.Ok || resp.Code != OrderResponseErrorCanceled || resp.Message != "order was canceled while held" {
			t.Fatalf("unexpected resp: %+v", resp)
		}
	})

	t.Run("prefers_specific_code_over_canceled_when_message_names_it", func(t *testing.T) {
		resp, err := ParseOrderResponse([]byte(`{
			"errorMsg": "order couldn't be fully filled. FOK orders are fully filled or killed.",
			"makingAmount": "0",
			"orderID": "order-5",
			"status": "canceled",
			"success": true,
			"takingAmount": "0"
		}`))
		if err != nil {
			t.Fatalf("ParseOrderResponse error: %v", err)
		}
		if resp.Ok || resp.Code != OrderResponseErrorFokNotFilled {
			t.Fatalf("unexpected resp: %+v", resp)
		}
	})

	t.Run("maps_post_only_mode_and_batch_rejections", func(t *testing.T) {
		rawSingle := `{"errorMsg":"post-only mode: only post-only orders and cancels are allowed","makingAmount":"","orderID":"","status":"","success":true,"takingAmount":""}`
		resp, err := ParseOrderResponse([]byte(rawSingle))
		if err != nil || resp.Ok || resp.Code != OrderResponseErrorPostOnlyMode {
			t.Fatalf("single post-only mismatch: (%+v, %v)", resp, err)
		}

		batch, err := ParseOrderResponses([]byte(`[` + rawSingle + `,` + rawSingle + `]`))
		if err != nil || len(batch) != 2 {
			t.Fatalf("batch mismatch: (%+v, %v)", batch, err)
		}
		for _, r := range batch {
			if r.Ok || r.Code != OrderResponseErrorPostOnlyMode {
				t.Fatalf("batch item mismatch: %+v", r)
			}
		}
	})

	t.Run("tolerates_omitted_optional_fields_and_maps_error_codes", func(t *testing.T) {
		cases := []struct {
			name     string
			input    string
			wantCode OrderResponseErrorCode
			wantMsg  string
		}{
			{
				name:     "insufficient balance substring",
				input:    `{"errorMsg":"order rejected: not enough balance / allowance","success":false}`,
				wantCode: OrderResponseErrorInsufficientBalanceOrAllowance,
				wantMsg:  "order rejected: not enough balance / allowance",
			},
			{
				name:     "unmatched status",
				input:    `{"status":"unmatched","success":false}`,
				wantCode: OrderResponseErrorUnmatched,
				wantMsg:  "Unknown order failure",
			},
			{
				name:     "post-only would cross",
				input:    `{"errorMsg":"invalid post-only order: order crosses book","success":false}`,
				wantCode: OrderResponseErrorPostOnlyWouldCross,
				wantMsg:  "invalid post-only order: order crosses book",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				resp, err := ParseOrderResponse([]byte(tc.input))
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if resp.Ok || resp.Code != tc.wantCode || resp.Message != tc.wantMsg {
					t.Fatalf("got %+v, want code=%q msg=%q", resp, tc.wantCode, tc.wantMsg)
				}
			})
		}
	})
}
