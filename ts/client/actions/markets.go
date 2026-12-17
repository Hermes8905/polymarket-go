// 翻译自 packages/client/src/actions/markets.ts
//
// 裁剪说明（按 FILE_MAP #48 与任务约束）：
//   - 仅翻译 ListMarkets (:227-253，走 Gamma /markets/keyset 接口)
//   - 移除 listComboMarkets (:314-340，依赖 bindings/combos)、fetchMarket (:388-413，依赖 polymarket-url.ts)、
//     fetchMarketTags (:449-461)、listMarketHolders (:540-564，依赖 bindings/data)、
//     listPriceHistory (:736-761，依赖 bindings/data)、fetchOpenInterest (:811-827，依赖 bindings/data)
//   - 默认显式传 version=v1&version=v2（当调用方未指定 Version 时自动填充 [v1, v2]），
//     防止服务端在省略 version 时静默只返回 V1 市场。
package actions

import (
	"context"
	"fmt"
	"math"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/bindings/gamma"
	"github.com/Hermes8905/polymarket-go/ts/client"
)

// ListMarketsErrorGuard matches errors returned by ListMarkets.
var ListMarketsErrorGuard = client.MakeErrorGuard(
	client.IsErrorType[*client.RequestAbortedError](),
	client.IsErrorType[*client.RateLimitError](),
	client.IsErrorType[*client.RequestRejectedError](),
	client.IsErrorType[*client.TransportError](),
	client.IsErrorType[*client.UnexpectedResponseError](),
	client.IsErrorType[*client.UserInputError](),
)

// ListMarketsRequest defines query parameters for GET /markets/keyset.
// Passing Closed = ClosedFilterAny requires at least one non-empty identifier filter among
// Ids, Slug, ClobTokenIds, PositionIds, ConditionIds, or QuestionIds.
// Version defaults to [ProtocolVersionV1, ProtocolVersionV2] when nil.
type ListMarketsRequest struct {
	Ascending           *bool
	Closed              ClosedFilter
	ClobTokenIds        []string
	Cursor              *bindings.PaginationCursor
	PageSize            *int
	ConditionIds        []bindings.ConditionId
	Cyom                *bool
	Decimalized         *bool
	EndDateMax          *bindings.IsoDateTimeString
	EndDateMin          *bindings.IsoDateTimeString
	GameId              *string
	Ids                 []int
	IncludeTag          *bool
	LiquidityNumMax     *float64
	LiquidityNumMin     *float64
	Locale              *string
	Order               *string
	OnchainEventIds     []string
	PositionIds         []bindings.PositionId
	QuestionIds         []string
	RelatedTags         *bool
	RequestIds          []string
	ResolutionStatus    *gamma.MarketResolutionStatus
	RfqEnabled          *bool
	RewardsMinSize      *float64
	Slug                []string
	SportsMarketTypes   []string
	StartDateMax        *bindings.IsoDateTimeString
	StartDateMin        *bindings.IsoDateTimeString
	TagId               *int
	TagMatch            *string
	UmaResolutionStatus *string
	Version             []gamma.ProtocolVersion
	VolumeNumMax        *float64
	VolumeNumMin        *float64
}

// ListMarkets lists markets via Gamma's keyset pagination endpoint (GET /markets/keyset, markets.ts:227-253).
func ListMarkets(
	c client.Client,
	request ListMarketsRequest,
	options ...client.RequestOptions,
) (*client.Paginated[[]gamma.Market], error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(nil, options)
	if err != nil {
		return nil, err
	}

	baseParams, initialCursor, err := normalizeListMarketsRequest(request)
	if err != nil {
		return nil, err
	}

	return client.Paginate(
		func(ctx context.Context, cursor *bindings.PaginationCursor) (client.Page[[]gamma.Market], error) {
			paramMap := make(map[string]any, len(baseParams)+1)
			for k, v := range baseParams {
				paramMap[k] = v
			}
			activeCursor := cursor
			if activeCursor == nil {
				activeCursor = initialCursor
			}
			if activeCursor != nil {
				paramMap["cursor"] = string(*activeCursor)
			}

			params := ToSnakeCaseSearchParams(paramMap, SnakeCase(map[string]string{
				"cursor":   "after_cursor",
				"ids":      "id",
				"pageSize": "limit",
			}))

			resp, err := client.GetJSON(
				c.Gamma(),
				"/markets/keyset",
				toServiceRequestOptions(ctx, reqOpts, params),
				gamma.ParseListMarketsKeysetResponse,
			)
			if err != nil {
				return client.Page[[]gamma.Market]{}, err
			}

			return client.Page[[]gamma.Market]{
				Items:      resp.Items,
				HasMore:    resp.NextCursor != nil,
				NextCursor: resp.NextCursor,
			}, nil
		},
		initialCursor,
		[]gamma.Market{},
	), nil
}

func normalizeListMarketsRequest(
	req ListMarketsRequest,
) (map[string]any, *bindings.PaginationCursor, error) {
	if err := req.Closed.Validate(); err != nil {
		return nil, nil, client.NewUserInputError(err.Error(), err)
	}
	if req.Closed == ClosedFilterAny {
		hasIdentifier := len(req.Ids) > 0 ||
			len(req.Slug) > 0 ||
			len(req.ClobTokenIds) > 0 ||
			len(req.PositionIds) > 0 ||
			len(req.ConditionIds) > 0 ||
			len(req.QuestionIds) > 0
		if !hasIdentifier {
			return nil, nil, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: "closed: 'any' requires at least one identifier filter",
					Path:    []any{"closed"},
				}},
			})
		}
	}

	if req.PageSize != nil {
		if err := client.ValidatePageSize(*req.PageSize); err != nil {
			return nil, nil, err
		}
	}

	var initialCursor *bindings.PaginationCursor
	if req.Cursor != nil {
		parsed, err := bindings.ParsePaginationCursor(string(*req.Cursor))
		if err != nil {
			return nil, nil, client.NewUserInputError(err.Error(), err)
		}
		initialCursor = &parsed
	}

	if len(req.OnchainEventIds) > 100 {
		return nil, nil, client.NewUserInputError("onchainEventIds accepts at most 100 values")
	}
	if len(req.RequestIds) > 100 {
		return nil, nil, client.NewUserInputError("requestIds accepts at most 100 values")
	}

	var conditionIDs []string
	if req.ConditionIds != nil {
		conditionIDs = make([]string, len(req.ConditionIds))
		for i, cid := range req.ConditionIds {
			parsed, err := bindings.ParseConditionId(string(cid))
			if err != nil {
				return nil, nil, client.NewUserInputError(err.Error(), err)
			}
			conditionIDs[i] = string(parsed)
		}
	}

	if req.ResolutionStatus != nil {
		if _, err := gamma.ParseMarketResolutionStatus(string(*req.ResolutionStatus)); err != nil {
			return nil, nil, client.NewUserInputError(err.Error(), err)
		}
	}
	if req.TagMatch != nil {
		switch *req.TagMatch {
		case "any", "all":
		default:
			return nil, nil, client.NewUserInputError(fmt.Sprintf("invalid tagMatch: %q", *req.TagMatch))
		}
	}

	versions, err := normalizeProtocolVersions(req.Version)
	if err != nil {
		return nil, nil, err
	}

	for _, pair := range []struct {
		name string
		val  *float64
	}{
		{"liquidityNumMax", req.LiquidityNumMax},
		{"liquidityNumMin", req.LiquidityNumMin},
		{"rewardsMinSize", req.RewardsMinSize},
		{"volumeNumMax", req.VolumeNumMax},
		{"volumeNumMin", req.VolumeNumMin},
	} {
		if pair.val != nil && (math.IsNaN(*pair.val) || math.IsInf(*pair.val, 0)) {
			return nil, nil, client.NewUserInputError(fmt.Sprintf("%s must be finite", pair.name))
		}
	}

	params := map[string]any{
		"version": versions,
	}
	setOptionalBool(params, "ascending", req.Ascending)
	if req.Closed.IsSet() {
		params["closed"] = string(req.Closed)
	}
	setOptionalStringSlice(params, "clobTokenIds", req.ClobTokenIds)
	setOptionalInt(params, "pageSize", req.PageSize)
	if conditionIDs != nil {
		params["conditionIds"] = conditionIDs
	}
	setOptionalBool(params, "cyom", req.Cyom)
	setOptionalBool(params, "decimalized", req.Decimalized)
	setOptionalIsoDateTime(params, "endDateMax", req.EndDateMax)
	setOptionalIsoDateTime(params, "endDateMin", req.EndDateMin)
	setOptionalString(params, "gameId", req.GameId)
	setOptionalIntSlice(params, "ids", req.Ids)
	setOptionalBool(params, "includeTag", req.IncludeTag)
	setOptionalFloat(params, "liquidityNumMax", req.LiquidityNumMax)
	setOptionalFloat(params, "liquidityNumMin", req.LiquidityNumMin)
	setOptionalString(params, "locale", req.Locale)
	setOptionalString(params, "order", req.Order)
	setOptionalStringSlice(params, "onchainEventIds", req.OnchainEventIds)
	if req.PositionIds != nil {
		pos := make([]string, len(req.PositionIds))
		for i, p := range req.PositionIds {
			pos[i] = string(p)
		}
		params["positionIds"] = pos
	}
	setOptionalStringSlice(params, "questionIds", req.QuestionIds)
	setOptionalBool(params, "relatedTags", req.RelatedTags)
	setOptionalStringSlice(params, "requestIds", req.RequestIds)
	if req.ResolutionStatus != nil {
		params["resolutionStatus"] = string(*req.ResolutionStatus)
	}
	setOptionalBool(params, "rfqEnabled", req.RfqEnabled)
	setOptionalFloat(params, "rewardsMinSize", req.RewardsMinSize)
	setOptionalStringSlice(params, "slug", req.Slug)
	setOptionalStringSlice(params, "sportsMarketTypes", req.SportsMarketTypes)
	setOptionalIsoDateTime(params, "startDateMax", req.StartDateMax)
	setOptionalIsoDateTime(params, "startDateMin", req.StartDateMin)
	setOptionalInt(params, "tagId", req.TagId)
	setOptionalString(params, "tagMatch", req.TagMatch)
	setOptionalString(params, "umaResolutionStatus", req.UmaResolutionStatus)
	setOptionalFloat(params, "volumeNumMax", req.VolumeNumMax)
	setOptionalFloat(params, "volumeNumMin", req.VolumeNumMin)

	return params, initialCursor, nil
}
