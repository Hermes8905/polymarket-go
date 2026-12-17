// 翻译自 packages/client/src/actions/portfolio.ts
//
// 裁剪说明：
//   - 仅保留 ListPositions（GET /v2/positions）及其请求校验、错误守卫与枚举别名
//   - 移除 listComboPositions（/v2/positions/combos）、fetchPortfolioValue（/v2/value）、
//     fetchUserStats（/v2/user-stats）、fetchUserPnl（/v2/user-pnl）、
//     fetchUserVolume（/v2/user-volume）及其请求/错误定义（全仓零调用）
package actions

import (
	"context"
	"math"
	"unicode"
	"unicode/utf8"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/data"
	"github.com/Hermes8905/polymarket-go/client"
)

const (
	defaultDataPageSize = 100
	maxDataPageSize     = 1000
	maxDistinctCondIDs  = 20
	maxTitleRunes       = 200
)

// ListPositionsErrorGuard matches errors returned by ListPositions.
var ListPositionsErrorGuard = client.MakeErrorGuard(
	client.IsErrorType[*client.RequestAbortedError](),
	client.IsErrorType[*client.RateLimitError](),
	client.IsErrorType[*client.RequestRejectedError](),
	client.IsErrorType[*client.TransportError](),
	client.IsErrorType[*client.UnexpectedResponseError](),
	client.IsErrorType[*client.UserInputError](),
)

// ListPositionsRequest defines query parameters for GET /v2/positions
// (matching ListPositionsRequestSchema in packages/client/src/actions/portfolio.ts:63-158).
//
// At least one of User or ConditionIds is required.
// PageSize defaults to 100 (max 1000).
// Status, FilterType, and FilterAmount are optional and omitted on the wire when nil
// (leaving server defaults in effect: status=OPEN including REDEEMABLE rows, and a
// 0.1-share dust floor unless FilterType/FilterAmount override it).
type ListPositionsRequest struct {
	Cursor          *bindings.PaginationCursor
	PageSize        *int
	User            *bindings.EvmAddress
	ConditionIds    []bindings.ConditionId
	Status          *data.PositionStatus
	EventIds        []bindings.EventId
	Title           *string
	FilterType      *data.PositionFilterType
	FilterAmount    *float64
	IncludeArchived *bool
	SortBy          *data.PositionSortBy
	SortDirection   *data.SortDirection
	Window          *TimeWindow
}

// ListPositions lists positions for a wallet, or a market's holders when anchored on a single
// conditionId without a user, via GET /v2/positions (portfolio.ts:243-271).
func ListPositions(
	c client.Client,
	request ListPositionsRequest,
	options ...client.RequestOptions,
) (*client.Paginated[[]data.Position], error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(nil, options)
	if err != nil {
		return nil, err
	}

	baseParams, initialCursor, pageSize, err := normalizeListPositionsRequest(request)
	if err != nil {
		return nil, err
	}

	return client.Paginate(
		func(ctx context.Context, cursor *bindings.PaginationCursor) (client.Page[[]data.Position], error) {
			paramMap := make(map[string]any, len(baseParams)+2)
			for k, v := range baseParams {
				paramMap[k] = v
			}
			paramMap["limit"] = pageSize
			if cursor != nil {
				paramMap["cursor"] = string(*cursor)
			}

			params := ToDataSearchParams(paramMap)
			resp, err := client.GetJSON(
				c.Data(),
				"/v2/positions",
				toServiceRequestOptions(ctx, reqOpts, params),
				data.ParseListPositionsResponse,
			)
			if err != nil {
				return client.Page[[]data.Position]{}, err
			}

			return client.Page[[]data.Position]{
				Items:      resp.Items,
				HasMore:    resp.HasMore,
				NextCursor: resp.NextCursor,
			}, nil
		},
		initialCursor,
		[]data.Position{},
	), nil
}

func normalizeListPositionsRequest(
	req ListPositionsRequest,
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

	var parsedUser *bindings.EvmAddress
	if req.User != nil {
		u, err := bindings.ParseEvmAddress(string(*req.User))
		if err != nil {
			return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: err.Error(),
					Path:    []any{"user"},
				}},
			})
		}
		parsedUser = &u
	}

	var parsedCondIDs []bindings.ConditionId
	if req.ConditionIds != nil {
		rawIDs := make([]string, len(req.ConditionIds))
		for i, cid := range req.ConditionIds {
			rawIDs[i] = string(cid)
		}
		parsedCondIDs, err = DistinctIdList(rawIDs, data.ParseCanonicalMarketConditionId, maxDistinctCondIDs)
		if err != nil {
			return nil, nil, 0, err
		}
	}

	var parsedStatus *data.PositionStatus
	if req.Status != nil {
		st, err := data.ParsePositionStatus(string(*req.Status))
		if err != nil {
			return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: err.Error(),
					Path:    []any{"status"},
				}},
			})
		}
		parsedStatus = &st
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

	var normalizedTitle *string
	if req.Title != nil && !isUnicodeBlank(*req.Title) {
		if utf8.RuneCountInString(*req.Title) > maxTitleRunes {
			return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: "title must contain at most 200 characters",
					Path:    []any{"title"},
				}},
			})
		}
		t := *req.Title
		normalizedTitle = &t
	}

	var parsedFilterType *data.PositionFilterType
	if req.FilterType != nil {
		ft, err := data.ParsePositionFilterType(string(*req.FilterType))
		if err != nil {
			return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: err.Error(),
					Path:    []any{"filterType"},
				}},
			})
		}
		parsedFilterType = &ft
	}

	if req.FilterAmount != nil {
		v := *req.FilterAmount
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "too_small",
					Message: "filterAmount must be a finite number >= 0",
					Path:    []any{"filterAmount"},
				}},
			})
		}
	}

	var parsedSortBy *data.PositionSortBy
	if req.SortBy != nil {
		sb, err := data.ParsePositionSortBy(string(*req.SortBy))
		if err != nil {
			return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
				Issues: []client.ValidationIssue{{
					Code:    "custom",
					Message: err.Error(),
					Path:    []any{"sortBy"},
				}},
			})
		}
		parsedSortBy = &sb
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

	// Cross-field refinements matching ListPositionsRequestSchema (portfolio.ts:118-158).
	if parsedUser == nil && len(parsedCondIDs) == 0 {
		return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "Provide user or conditionId",
				Path:    []any{"user"},
			}},
		})
	}
	if parsedUser == nil && len(parsedCondIDs) != 1 {
		return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "Without user, provide exactly one conditionId",
				Path:    []any{"conditionId"},
			}},
		})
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
	if parsedUser == nil && len(parsedEventIDs) > 0 {
		return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "eventId requires user",
				Path:    []any{"eventId"},
			}},
		})
	}
	if req.IncludeArchived != nil && *req.IncludeArchived && parsedStatus != nil && *parsedStatus == data.PositionStatusClosed {
		return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "includeArchived does not apply to CLOSED positions",
				Path:    []any{"includeArchived"},
			}},
		})
	}
	if parsedStatus != nil && *parsedStatus == data.PositionStatusRedeemableLost && parsedUser == nil {
		return nil, nil, 0, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "REDEEMABLE_LOST requires user",
				Path:    []any{"user"},
			}},
		})
	}

	baseParams = make(map[string]any, 12)
	if parsedUser != nil {
		baseParams["user"] = string(*parsedUser)
	}
	if len(parsedCondIDs) > 0 {
		conds := make([]string, len(parsedCondIDs))
		for i, c := range parsedCondIDs {
			conds[i] = string(c)
		}
		baseParams["conditionId"] = conds
	}
	if parsedStatus != nil {
		baseParams["status"] = string(*parsedStatus)
	}
	if len(parsedEventIDs) > 0 {
		evs := make([]string, len(parsedEventIDs))
		for i, e := range parsedEventIDs {
			evs[i] = string(e)
		}
		baseParams["eventId"] = evs
	}
	if normalizedTitle != nil {
		baseParams["title"] = *normalizedTitle
	}
	if parsedFilterType != nil {
		baseParams["filterType"] = string(*parsedFilterType)
	}
	if req.FilterAmount != nil {
		baseParams["filterAmount"] = *req.FilterAmount
	}
	if req.IncludeArchived != nil {
		baseParams["includeArchived"] = *req.IncludeArchived
	}
	if parsedSortBy != nil {
		baseParams["sortBy"] = string(*parsedSortBy)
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

func isUnicodeBlank(s string) bool {
	for _, r := range s {
		if !unicode.Is(unicode.White_Space, r) {
			return false
		}
	}
	return true
}
