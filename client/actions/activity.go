// 翻译自 packages/client/src/actions/activity.ts
//
// 裁剪说明：
//   - 仅保留 ListActivity（GET /v2/activity）及其请求校验与错误守卫
//   - 移除 listTrades（/v2/trades）与 listComboActivity（/v2/activity/combos）
//     及其请求/错误定义（全仓零调用）
package actions

import (
	"context"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/data"
	"github.com/Hermes8905/polymarket-go/client"
)

// ListActivityErrorGuard matches errors returned by ListActivity.
var ListActivityErrorGuard = client.MakeErrorGuard(
	client.IsErrorType[*client.RequestAbortedError](),
	client.IsErrorType[*client.RateLimitError](),
	client.IsErrorType[*client.RequestRejectedError](),
	client.IsErrorType[*client.TransportError](),
	client.IsErrorType[*client.UnexpectedResponseError](),
	client.IsErrorType[*client.UserInputError](),
)

// ListActivityRequest defines query parameters for GET /v2/activity
// (matching ListActivityRequestSchema in packages/client/src/actions/activity.ts:171-194).
//
// User is required. PageSize defaults to 100 (max 1000).
// ListActivity unconditionally sends `exclude_deposits_withdrawals=false` so the Type filter
// controls which activity rows are returned.
type ListActivityRequest struct {
	Cursor        *bindings.PaginationCursor
	PageSize      *int
	User          bindings.EvmAddress
	ConditionIds  []bindings.ConditionId
	EventIds      []bindings.EventId
	Type          []data.ActivityType
	Side          *bindings.OrderSide
	SortDirection *data.SortDirection
	Window        *TimeWindow
}

// ListActivity lists wallet activity, newest-first by default, via GET /v2/activity
// (activity.ts:267-296). Use FirstPage(ctx) to fetch only the first page, or Pages(ctx)
// to walk cursor pagination.
func ListActivity(
	c client.Client,
	request ListActivityRequest,
	options ...client.RequestOptions,
) (*client.Paginated[[]data.Activity], error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(nil, options)
	if err != nil {
		return nil, err
	}

	baseParams, initialCursor, pageSize, err := normalizeListActivityRequest(request)
	if err != nil {
		return nil, err
	}

	return client.Paginate(
		func(ctx context.Context, cursor *bindings.PaginationCursor) (client.Page[[]data.Activity], error) {
			paramMap := make(map[string]any, len(baseParams)+3)
			for k, v := range baseParams {
				paramMap[k] = v
			}
			// The service defaults exclude_deposits_withdrawals=true; opt out
			// unconditionally and let the type filter decide which rows come back
			// (matching packages/client/src/actions/activity.ts:286-289).
			paramMap["excludeDepositsWithdrawals"] = false
			paramMap["limit"] = pageSize
			if cursor != nil {
				paramMap["cursor"] = string(*cursor)
			}

			params := ToDataSearchParams(paramMap)
			resp, err := client.GetJSON(
				c.Data(),
				"/v2/activity",
				toServiceRequestOptions(ctx, reqOpts, params),
				data.ParseListActivityResponse,
			)
			if err != nil {
				return client.Page[[]data.Activity]{}, err
			}

			return client.Page[[]data.Activity]{
				Items:      resp.Items,
				HasMore:    resp.HasMore,
				NextCursor: resp.NextCursor,
			}, nil
		},
		initialCursor,
		[]data.Activity{},
	), nil
}

func normalizeListActivityRequest(
	req ListActivityRequest,
) (baseParams map[string]any, initialCursor *bindings.PaginationCursor, pageSize int, err error) {
	if req.Cursor != nil {
		parsed, err := bindings.ParsePaginationCursor(string(*req.Cursor))
		if err != nil {
			return nil, nil, 0, client.NewUserInputError(err.Error(), err)
		}
		initialCursor = &parsed
	}

	pageSize = defaultDataPageSize
	if req.PageSize != nil {
		if err := client.ValidatePageSize(*req.PageSize); err != nil {
			return nil, nil, 0, err
		}
		if *req.PageSize > maxDataPageSize {
			return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "too_big",
					Message: "Too big: expected number to be <=1000",
					Path:    []any{"pageSize"},
				}},
			})
		}
		pageSize = *req.PageSize
	}

	user, err := bindings.ParseEvmAddress(string(req.User))
	if err != nil {
		return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: err.Error(),
				Path:    []any{"user"},
			}},
		})
	}

	var parsedCondIDs []bindings.ConditionId
	if req.ConditionIds != nil {
		rawIDs := make([]string, len(req.ConditionIds))
		for i, cid := range req.ConditionIds {
			rawIDs[i] = string(cid)
		}
		parsedCondIDs, err = DistinctIdList(rawIDs, bindings.ParseConditionId, maxDistinctCondIDs)
		if err != nil {
			return nil, nil, 0, err
		}
	}

	var parsedEventIDs []bindings.EventId
	if req.EventIds != nil {
		if len(req.EventIds) == 0 {
			return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "too_small",
					Message: "eventId must contain at least 1 entry",
					Path:    []any{"eventId"},
				}},
			})
		}
		parsedEventIDs = make([]bindings.EventId, len(req.EventIds))
		copy(parsedEventIDs, req.EventIds)
	}

	var parsedTypes []string
	if req.Type != nil {
		if len(req.Type) == 0 {
			return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "too_small",
					Message: "type must contain at least 1 entry",
					Path:    []any{"type"},
				}},
			})
		}
		parsedTypes = make([]string, len(req.Type))
		for i, t := range req.Type {
			parsed, err := data.ParseActivityType(string(t))
			if err != nil {
				return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
					Issues: []client.ValidationIssue{{
						Code:    "custom",
						Message: err.Error(),
						Path:    []any{"type", i},
					}},
				})
			}
			parsedTypes[i] = string(parsed)
		}
	}

	var parsedSide *bindings.OrderSide
	if req.Side != nil {
		s, err := bindings.ParseOrderSide(string(*req.Side))
		if err != nil {
			return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: err.Error(),
					Path:    []any{"side"},
				}},
			})
		}
		parsedSide = &s
	}

	var parsedSortDir *data.SortDirection
	if req.SortDirection != nil {
		sd, err := data.ParseSortDirection(string(*req.SortDirection))
		if err != nil {
			return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: err.Error(),
					Path:    []any{"sortDirection"},
				}},
			})
		}
		parsedSortDir = &sd
	}

	var normWindow *NormalizedTimeWindow
	if req.Window != nil {
		w, err := NormalizeTimeWindow(*req.Window)
		if err != nil {
			return nil, nil, 0, err
		}
		normWindow = &w
	}

	if len(parsedCondIDs) > 0 && len(parsedEventIDs) > 0 {
		return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "Provide conditionId or eventId, not both",
				Path:    []any{"eventId"},
			}},
		})
	}

	baseParams = map[string]any{
		"user": string(user),
	}
	if len(parsedCondIDs) > 0 {
		conds := make([]string, len(parsedCondIDs))
		for i, c := range parsedCondIDs {
			conds[i] = string(c)
		}
		baseParams["conditionId"] = conds
	}
	if len(parsedEventIDs) > 0 {
		evs := make([]string, len(parsedEventIDs))
		for i, e := range parsedEventIDs {
			evs[i] = string(e)
		}
		baseParams["eventId"] = evs
	}
	if len(parsedTypes) > 0 {
		baseParams["type"] = parsedTypes
	}
	if parsedSide != nil {
		baseParams["side"] = string(*parsedSide)
	}
	if parsedSortDir != nil {
		baseParams["sortDirection"] = string(*parsedSortDir)
	}
	if normWindow != nil {
		if normWindow.Start != nil {
			baseParams["start"] = *normWindow.Start
		}
		if normWindow.End != nil {
			baseParams["end"] = *normWindow.End
		}
	}

	return baseParams, initialCursor, pageSize, nil
}
