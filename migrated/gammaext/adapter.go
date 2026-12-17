// 非 TS 翻译 / 过渡区，后续 Keyset 改动完成后删除。
package gammaext

import "fmt"

const defaultAllEventsPageSize = 100

func ptrOf[T any](v T) *T { return &v }

// GetAllEvents walks Gamma's offset-paginated GET /events endpoint until an
// empty or short page is returned.
func (gc *Client) GetAllEvents(req *EventsRequest) ([]Event, error) {
	if req == nil {
		req = &EventsRequest{}
	}
	pageSize := defaultAllEventsPageSize
	if req.Limit != nil && *req.Limit > 0 {
		pageSize = int(*req.Limit)
	}

	var allEvents []Event
	offset := int32(0)

	for {
		page := &EventsRequest{
			Active:       req.Active,
			Archived:     req.Archived,
			Featured:     req.Featured,
			Closed:       req.Closed,
			TagID:        req.TagID,
			TagSlug:      req.TagSlug,
			Order:        req.Order,
			Ascending:    req.Ascending,
			EndDateMin:   req.EndDateMin,
			EndDateMax:   req.EndDateMax,
			StartDateMin: req.StartDateMin,
			StartDateMax: req.StartDateMax,
			ID:           req.ID,
			Slug:         req.Slug,
			Limit:        ptrOf(int32(pageSize)),
			Offset:       ptrOf(offset),
		}

		events, err := gc.Events(page)
		if err != nil {
			return nil, fmt.Errorf("all events at offset %d: %w", offset, err)
		}

		if len(events) == 0 {
			break
		}

		allEvents = append(allEvents, events...)
		if len(events) < pageSize {
			break
		}
		offset += int32(pageSize)
	}

	return allEvents, nil
}
