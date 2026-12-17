// 翻译自 packages/client/src/actions/events.ts
//
// 裁剪说明（按 FILE_MAP #46 与任务约束）：
//   - 仅翻译 ListEvents (:211-246，走 Gamma /events/keyset 接口)
//   - 移除 fetchEvent (:301-325，依赖未翻译的 polymarket-url.ts)、fetchEventTags (:361-373)、
//     fetchResolutions (:471-491，依赖未翻译的 bindings/data)、fetchEventLiveVolume (:543-559，依赖 bindings/data)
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

// ListEventsErrorGuard matches errors returned by ListEvents.
var ListEventsErrorGuard = client.MakeErrorGuard(
	client.IsErrorType[*client.RequestAbortedError](),
	client.IsErrorType[*client.RateLimitError](),
	client.IsErrorType[*client.RequestRejectedError](),
	client.IsErrorType[*client.TransportError](),
	client.IsErrorType[*client.UnexpectedResponseError](),
	client.IsErrorType[*client.UserInputError](),
)

// ListEventsRequest defines query parameters for GET /events/keyset.
// Closed defaults to ClosedFilterFalse ("false") when unset.
// Version defaults to [ProtocolVersionV1, ProtocolVersionV2] when nil so both V1 and V2 events
// are explicitly requested from Gamma keyset endpoints.
type ListEventsRequest struct {
	Ascending        *bool
	Closed           ClosedFilter
	Cursor           *bindings.PaginationCursor
	PageSize         *int
	Cyom             *bool
	EndDateMax       *bindings.IsoDateTimeString
	EndDateMin       *bindings.IsoDateTimeString
	Ended            *bool
	EventDate        *bindings.IsoCalendarDateString
	EventWeek        *int
	ExcludeTagIds    []int
	Featured         *bool
	FeaturedOrder    *bool
	GameIds          []int
	Ids              []int
	IncludeBestLines *bool
	IncludeChat      *bool
	IncludeChildren  *bool
	IncludeTemplate  *bool
	LiquidityMax     *float64
	LiquidityMin     *float64
	Live             *bool
	Locale           *string
	Order            *string
	ParentEventId    *int
	PartnerSlug      *string
	Recurrence       *string
	RelatedTags      *bool
	SeriesIds        []int
	Slug             []string
	StartDateMax     *bindings.IsoDateTimeString
	StartDateMin     *bindings.IsoDateTimeString
	StartTimeMax     *bindings.IsoDateTimeString
	StartTimeMin     *bindings.IsoDateTimeString
	TagIds           []int
	TagMatch         *string
	TagSlug          *string
	TitleSearch      *string
	Version          []gamma.ProtocolVersion
	VolumeMax        *float64
	VolumeMin        *float64
}

// ListEvents lists events via Gamma's keyset pagination endpoint (GET /events/keyset, events.ts:211-246).
// Returned cursors are bound to the exact query fingerprint so reusing a cursor for a different query
// fails locally with *client.UserInputError before any HTTP request is dispatched.
func ListEvents(
	c client.Client,
	request ListEventsRequest,
	options ...client.RequestOptions,
) (*client.Paginated[[]gamma.Event], error) {
	if c == nil {
		return nil, client.NewUserInputError("client is required")
	}
	reqOpts, err := resolveReadRequestOptions(nil, options)
	if err != nil {
		return nil, err
	}

	normalized, initialCursor, pageSize, err := normalizeListEventsRequest(request)
	if err != nil {
		return nil, err
	}

	return client.Paginate(
		func(ctx context.Context, cursor *bindings.PaginationCursor) (client.Page[[]gamma.Event], error) {
			var resolvedCursor *bindings.PaginationCursor
			if cursor != nil {
				cVal, err := toEventsCursor(*cursor, normalized)
				if err != nil {
					return client.Page[[]gamma.Event]{}, err
				}
				resolvedCursor = &cVal
			}

			paramMap := make(map[string]any, len(normalized)+2)
			for k, v := range normalized {
				paramMap[k] = v
			}
			if pageSize != nil {
				paramMap["pageSize"] = *pageSize
			}
			if resolvedCursor != nil {
				paramMap["cursor"] = string(*resolvedCursor)
			}

			params := ToSnakeCaseSearchParams(paramMap, SnakeCase(map[string]string{
				"cursor":        "after_cursor",
				"excludeTagIds": "exclude_tag_id",
				"gameIds":       "game_id",
				"ids":           "id",
				"pageSize":      "limit",
				"seriesIds":     "series_id",
				"tagIds":        "tag_id",
			}))

			resp, err := client.GetJSON(
				c.Gamma(),
				"/events/keyset",
				toServiceRequestOptions(ctx, reqOpts, params),
				gamma.ParseListEventsKeysetResponse,
			)
			if err != nil {
				return client.Page[[]gamma.Event]{}, err
			}

			var nextCursor *bindings.PaginationCursor
			if resp.NextCursor != nil {
				encoded, err := client.EncodeKeysetCursor(*resp.NextCursor, normalized)
				if err != nil {
					return client.Page[[]gamma.Event]{}, err
				}
				nextCursor = &encoded
			}

			return client.Page[[]gamma.Event]{
				Items:      resp.Items,
				HasMore:    resp.NextCursor != nil,
				NextCursor: nextCursor,
			}, nil
		},
		initialCursor,
		[]gamma.Event{},
	), nil
}

// toEventsCursor validates SDK-minted keyset cursors against query while allowing legacy raw tokens through.
func toEventsCursor(cursor bindings.PaginationCursor, query map[string]any) (bindings.PaginationCursor, error) {
	payload, ok := client.ReadCursorPayload(cursor)
	if !ok {
		return cursor, nil
	}
	extracted, err := client.KeysetCursorFromPayload(payload, query)
	if err != nil {
		return "", err
	}
	if extracted != nil {
		return *extracted, nil
	}
	return cursor, nil
}

func normalizeListEventsRequest(
	req ListEventsRequest,
) (query map[string]any, initialCursor *bindings.PaginationCursor, pageSize *int, err error) {
	closed := req.Closed
	if !closed.IsSet() {
		closed = ClosedFilterFalse
	} else if err := closed.Validate(); err != nil {
		return nil, nil, nil, client.NewUserInputError(err.Error(), err)
	}

	if req.PageSize != nil {
		if err := client.ValidatePageSize(*req.PageSize); err != nil {
			return nil, nil, nil, err
		}
		ps := *req.PageSize
		pageSize = &ps
	}

	if req.Cursor != nil {
		parsed, err := bindings.ParsePaginationCursor(string(*req.Cursor))
		if err != nil {
			return nil, nil, nil, client.NewUserInputError(err.Error(), err)
		}
		initialCursor = &parsed
	}

	versions, err := normalizeProtocolVersions(req.Version)
	if err != nil {
		return nil, nil, nil, err
	}

	if req.Recurrence != nil {
		switch *req.Recurrence {
		case "daily", "weekly", "monthly":
		default:
			return nil, nil, nil, client.NewUserInputError(fmt.Sprintf("invalid recurrence: %q", *req.Recurrence))
		}
	}
	if req.TagMatch != nil {
		switch *req.TagMatch {
		case "any", "all":
		default:
			return nil, nil, nil, client.NewUserInputError(fmt.Sprintf("invalid tagMatch: %q", *req.TagMatch))
		}
	}
	for _, pair := range []struct {
		name string
		val  *float64
	}{
		{"liquidityMax", req.LiquidityMax},
		{"liquidityMin", req.LiquidityMin},
		{"volumeMax", req.VolumeMax},
		{"volumeMin", req.VolumeMin},
	} {
		if pair.val != nil && (math.IsNaN(*pair.val) || math.IsInf(*pair.val, 0)) {
			return nil, nil, nil, client.NewUserInputError(fmt.Sprintf("%s must be finite", pair.name))
		}
	}

	query = map[string]any{
		"closed":  string(closed),
		"version": versions,
	}
	setOptionalBool(query, "ascending", req.Ascending)
	setOptionalBool(query, "cyom", req.Cyom)
	setOptionalIsoDateTime(query, "endDateMax", req.EndDateMax)
	setOptionalIsoDateTime(query, "endDateMin", req.EndDateMin)
	setOptionalBool(query, "ended", req.Ended)
	if req.EventDate != nil {
		query["eventDate"] = string(*req.EventDate)
	}
	setOptionalInt(query, "eventWeek", req.EventWeek)
	setOptionalIntSlice(query, "excludeTagIds", req.ExcludeTagIds)
	setOptionalBool(query, "featured", req.Featured)
	setOptionalBool(query, "featuredOrder", req.FeaturedOrder)
	setOptionalIntSlice(query, "gameIds", req.GameIds)
	setOptionalIntSlice(query, "ids", req.Ids)
	setOptionalBool(query, "includeBestLines", req.IncludeBestLines)
	setOptionalBool(query, "includeChat", req.IncludeChat)
	setOptionalBool(query, "includeChildren", req.IncludeChildren)
	setOptionalBool(query, "includeTemplate", req.IncludeTemplate)
	setOptionalFloat(query, "liquidityMax", req.LiquidityMax)
	setOptionalFloat(query, "liquidityMin", req.LiquidityMin)
	setOptionalBool(query, "live", req.Live)
	setOptionalString(query, "locale", req.Locale)
	setOptionalString(query, "order", req.Order)
	setOptionalInt(query, "parentEventId", req.ParentEventId)
	setOptionalString(query, "partnerSlug", req.PartnerSlug)
	setOptionalString(query, "recurrence", req.Recurrence)
	setOptionalBool(query, "relatedTags", req.RelatedTags)
	setOptionalIntSlice(query, "seriesIds", req.SeriesIds)
	setOptionalStringSlice(query, "slug", req.Slug)
	setOptionalIsoDateTime(query, "startDateMax", req.StartDateMax)
	setOptionalIsoDateTime(query, "startDateMin", req.StartDateMin)
	setOptionalIsoDateTime(query, "startTimeMax", req.StartTimeMax)
	setOptionalIsoDateTime(query, "startTimeMin", req.StartTimeMin)
	setOptionalIntSlice(query, "tagIds", req.TagIds)
	setOptionalString(query, "tagMatch", req.TagMatch)
	setOptionalString(query, "tagSlug", req.TagSlug)
	setOptionalString(query, "titleSearch", req.TitleSearch)
	setOptionalFloat(query, "volumeMax", req.VolumeMax)
	setOptionalFloat(query, "volumeMin", req.VolumeMin)

	return query, initialCursor, pageSize, nil
}

// normalizeProtocolVersions defaults nil to [v1, v2] (per FILE_MAP #46/#48) and validates
// explicit slices as 1..2 valid ProtocolVersion entries.
func normalizeProtocolVersions(versions []gamma.ProtocolVersion) ([]string, error) {
	if versions == nil {
		return []string{string(gamma.ProtocolVersionV1), string(gamma.ProtocolVersionV2)}, nil
	}
	if len(versions) < 1 || len(versions) > 2 {
		return nil, client.NewUserInputErrorFromValidation(&client.ValidationError{
			Issues: []client.ValidationIssue{{
				Code:    "custom",
				Message: "version must contain 1 or 2 protocol versions",
				Path:    []any{"version"},
			}},
		})
	}
	out := make([]string, len(versions))
	for i, v := range versions {
		parsed, err := gamma.ParseProtocolVersion(string(v))
		if err != nil {
			return nil, client.NewUserInputError(err.Error(), err)
		}
		out[i] = string(parsed)
	}
	return out, nil
}

func setOptionalBool(m map[string]any, key string, v *bool) {
	if v != nil {
		m[key] = *v
	}
}

func setOptionalInt(m map[string]any, key string, v *int) {
	if v != nil {
		m[key] = *v
	}
}

func setOptionalFloat(m map[string]any, key string, v *float64) {
	if v != nil {
		m[key] = *v
	}
}

func setOptionalString(m map[string]any, key string, v *string) {
	if v != nil {
		m[key] = *v
	}
}

func setOptionalIsoDateTime(m map[string]any, key string, v *bindings.IsoDateTimeString) {
	if v != nil {
		m[key] = string(*v)
	}
}

func setOptionalIntSlice(m map[string]any, key string, v []int) {
	if v != nil {
		copied := make([]int, len(v))
		copy(copied, v)
		m[key] = copied
	}
}

func setOptionalStringSlice(m map[string]any, key string, v []string) {
	if v != nil {
		copied := make([]string, len(v))
		copy(copied, v)
		m[key] = copied
	}
}
