package data

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const activityPath = "/v2/activity"

type v2ActivityPage struct {
	Data []v2Activity `json:"data"`
}

// v2Activity matches the Polymarket Data API v2 Activity schema. Numeric fields
// decode via json.Number to preserve exact base-10 precision.
type v2Activity struct {
	ProxyWallet     string      `json:"proxy_wallet"`
	Timestamp       int64       `json:"timestamp"`
	ConditionID     string      `json:"condition_id"`
	Type            string      `json:"type"`
	Size            json.Number `json:"size"`
	UsdcSize        json.Number `json:"usdc_size"`
	TransactionHash string      `json:"transaction_hash"`
	Price           json.Number `json:"price"`
	TokenID         string      `json:"token_id"`
	Side            string      `json:"side"`
	OutcomeIndex    int32       `json:"outcome_index"`
	Title           string      `json:"title"`
	Slug            string      `json:"slug"`
	EventSlug       string      `json:"event_slug"`
	Outcome         string      `json:"outcome"`
	Name            string      `json:"name"`
}

// Activity represents a single wallet activity entry from Data API v2
// GET /v2/activity.
type Activity struct {
	ProxyWallet     string      `json:"proxy_wallet"`
	Timestamp       int64       `json:"timestamp"`
	ConditionID     string      `json:"condition_id"`
	Type            string      `json:"type"`
	Size            json.Number `json:"size"`
	UsdcSize        json.Number `json:"usdc_size"`
	TransactionHash string      `json:"transaction_hash"`
	Price           json.Number `json:"price"`
	TokenID         string      `json:"token_id"`
	Side            string      `json:"side"`
	OutcomeIndex    int32       `json:"outcome_index"`
	Title           string      `json:"title"`
	Slug            string      `json:"slug"`
	EventSlug       string      `json:"event_slug"`
	Outcome         string      `json:"outcome"`
	Name            string      `json:"name"`
}

// ActivityRequest specifies query filters for GET /v2/activity.
type ActivityRequest struct {
	User  string
	Type  string
	Limit int
}

// Activity fetches the first page of activity records for req.User from Data API v2.
func (c *Client) Activity(req *ActivityRequest) ([]Activity, error) {
	if c == nil || c.http == nil {
		return nil, fmt.Errorf("data: client is not initialized")
	}
	if req == nil {
		return nil, fmt.Errorf("data: activity request is nil")
	}

	user, err := normalizeAddress(req.User)
	if err != nil {
		return nil, err
	}
	if req.Limit < 0 {
		return nil, fmt.Errorf("data: invalid limit %d: must be non-negative", req.Limit)
	}

	q := url.Values{}
	q.Set("user", user)
	if actType := strings.TrimSpace(req.Type); actType != "" {
		q.Set("type", actType)
	}
	if req.Limit > 0 {
		q.Set("limit", strconv.Itoa(req.Limit))
	}

	var page v2ActivityPage
	if err := c.get(activityPath, q, &page); err != nil {
		return nil, err
	}

	activities := make([]Activity, 0, len(page.Data))
	for _, row := range page.Data {
		activities = append(activities, Activity{
			ProxyWallet:     row.ProxyWallet,
			Timestamp:       row.Timestamp,
			ConditionID:     row.ConditionID,
			Type:            row.Type,
			Size:            row.Size,
			UsdcSize:        row.UsdcSize,
			TransactionHash: row.TransactionHash,
			Price:           row.Price,
			TokenID:         row.TokenID,
			Side:            row.Side,
			OutcomeIndex:    row.OutcomeIndex,
			Title:           row.Title,
			Slug:            row.Slug,
			EventSlug:       row.EventSlug,
			Outcome:         row.Outcome,
			Name:            row.Name,
		})
	}
	return activities, nil
}
