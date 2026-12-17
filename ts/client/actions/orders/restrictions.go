// 翻译自 packages/client/src/actions/orders/restrictions.ts
package orders

import (
	"errors"
	"net/http"

	"github.com/Hermes8905/polymarket-go/ts/client"
)

// MapTradingRestrictionError attaches structured TradingRestriction metadata onto venue
// RequestRejectedErrors for HTTP 425 (RESTARTING) and HTTP 503 with code "post_only_mode" (POST_ONLY),
// leaving all other errors unchanged (restrictions.ts:9-51).
func MapTradingRestrictionError(err error) error {
	if err == nil {
		return nil
	}
	var rejected *client.RequestRejectedError
	if !errors.As(err, &rejected) {
		return err
	}

	restriction := parseTradingRestriction(rejected)
	if restriction == nil {
		return err
	}

	return client.NewRequestRejectedError(rejected.Message, client.RequestRejectedErrorOptions{
		Cause:       err,
		Code:        rejected.Code,
		Restriction: restriction,
		RetryAfter:  rejected.RetryAfter,
		Status:      rejected.Status,
	})
}

func parseTradingRestriction(err *client.RequestRejectedError) *client.TradingRestriction {
	if err.Status == http.StatusTooEarly {
		r := client.TradingRestrictionRestarting
		return &r
	}
	if err.Status == http.StatusServiceUnavailable && err.Code != nil && *err.Code == "post_only_mode" {
		r := client.TradingRestrictionPostOnly
		return &r
	}
	return nil
}
