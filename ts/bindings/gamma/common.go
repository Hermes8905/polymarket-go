// 翻译自 packages/bindings/src/gamma/common.ts
package gamma

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// ImageOptimization holds Gamma image optimization metadata.
type ImageOptimization struct {
	Id                        bindings.ImageOptimizationId `json:"id"`
	ImageUrlSource            *string                      `json:"imageUrlSource,omitempty"`
	ImageUrlOptimized         *string                      `json:"imageUrlOptimized,omitempty"`
	ImageSizeKbSource         *float64                     `json:"imageSizeKbSource,omitempty"`
	ImageSizeKbOptimized      *float64                     `json:"imageSizeKbOptimized,omitempty"`
	ImageOptimizedComplete    *bool                        `json:"imageOptimizedComplete,omitempty"`
	ImageOptimizedLastUpdated *bindings.IsoDateTimeString  `json:"imageOptimizedLastUpdated,omitempty"`
	RelID                     *int64                       `json:"relID,omitempty"`
	Field                     *string                      `json:"field,omitempty"`
	Relname                   *string                      `json:"relname,omitempty"`
}

// ParseImageOptimization decodes wire JSON into ImageOptimization.
func ParseImageOptimization(data []byte) (ImageOptimization, error) {
	raw, err := decodeObject(data, "image optimization")
	if err != nil {
		return ImageOptimization{}, err
	}
	id, err := reqString(raw, "id")
	if err != nil {
		return ImageOptimization{}, fmt.Errorf("image optimization: %w", err)
	}
	src, err := optString(raw, "imageUrlSource")
	if err != nil {
		return ImageOptimization{}, err
	}
	opt, err := optString(raw, "imageUrlOptimized")
	if err != nil {
		return ImageOptimization{}, err
	}
	sizeSrc, err := optFloat(raw, "imageSizeKbSource")
	if err != nil {
		return ImageOptimization{}, err
	}
	sizeOpt, err := optFloat(raw, "imageSizeKbOptimized")
	if err != nil {
		return ImageOptimization{}, err
	}
	complete, err := optBool(raw, "imageOptimizedComplete")
	if err != nil {
		return ImageOptimization{}, err
	}
	lastUpdated, err := optIsoDateTime(raw, "imageOptimizedLastUpdated")
	if err != nil {
		return ImageOptimization{}, err
	}
	relID, err := optInt64(raw, "relID")
	if err != nil {
		return ImageOptimization{}, err
	}
	field, err := optString(raw, "field")
	if err != nil {
		return ImageOptimization{}, err
	}
	relname, err := optString(raw, "relname")
	if err != nil {
		return ImageOptimization{}, err
	}
	return ImageOptimization{
		Id:                        bindings.ToImageOptimizationId(id),
		ImageUrlSource:            src,
		ImageUrlOptimized:         opt,
		ImageSizeKbSource:         sizeSrc,
		ImageSizeKbOptimized:      sizeOpt,
		ImageOptimizedComplete:    complete,
		ImageOptimizedLastUpdated: lastUpdated,
		RelID:                     relID,
		Field:                     field,
		Relname:                   relname,
	}, nil
}

// UnmarshalJSON decodes wire JSON into ImageOptimization.
func (o *ImageOptimization) UnmarshalJSON(data []byte) error {
	parsed, err := ParseImageOptimization(data)
	if err != nil {
		return err
	}
	*o = parsed
	return nil
}

// FeeSchedule represents the Gamma market fee schedule.
type FeeSchedule struct {
	Exponent   float64                `json:"exponent"`
	Rate       bindings.DecimalString `json:"rate"`
	TakerOnly  bool                   `json:"takerOnly"`
	RebateRate bindings.DecimalString `json:"rebateRate"`
}

// ParseFeeSchedule decodes wire JSON into FeeSchedule.
func ParseFeeSchedule(data []byte) (FeeSchedule, error) {
	raw, err := decodeObject(data, "fee schedule")
	if err != nil {
		return FeeSchedule{}, err
	}
	exp, err := reqFloat(raw, "exponent")
	if err != nil {
		return FeeSchedule{}, fmt.Errorf("fee schedule: %w", err)
	}
	rate, err := reqDecimalish(raw, "rate")
	if err != nil {
		return FeeSchedule{}, fmt.Errorf("fee schedule: %w", err)
	}
	takerOnly, err := reqBool(raw, "takerOnly")
	if err != nil {
		return FeeSchedule{}, fmt.Errorf("fee schedule: %w", err)
	}
	rebateRate, err := reqDecimalish(raw, "rebateRate")
	if err != nil {
		return FeeSchedule{}, fmt.Errorf("fee schedule: %w", err)
	}
	return FeeSchedule{
		Exponent:   exp,
		Rate:       rate,
		TakerOnly:  takerOnly,
		RebateRate: rebateRate,
	}, nil
}

// UnmarshalJSON decodes wire JSON into FeeSchedule.
func (f *FeeSchedule) UnmarshalJSON(data []byte) error {
	parsed, err := ParseFeeSchedule(data)
	if err != nil {
		return err
	}
	*f = parsed
	return nil
}

// EventReference is a minimal event ID reference.
type EventReference struct {
	Id bindings.EventId `json:"id"`
}

// ParseEventReference decodes wire JSON into EventReference.
func ParseEventReference(data []byte) (EventReference, error) {
	raw, err := decodeObject(data, "event reference")
	if err != nil {
		return EventReference{}, err
	}
	idRaw, ok := raw["id"]
	if !ok {
		return EventReference{}, errors.New("event reference: missing required field id")
	}
	id, err := bindings.ParseEventIdJSON(idRaw)
	if err != nil {
		return EventReference{}, fmt.Errorf("event reference: id: %w", err)
	}
	return EventReference{Id: id}, nil
}

// CategoryReference represents a Gamma category reference.
type CategoryReference struct {
	Id             bindings.CategoryId         `json:"id"`
	Label          *string                     `json:"label,omitempty"`
	ParentCategory *string                     `json:"parentCategory,omitempty"`
	Slug           *string                     `json:"slug,omitempty"`
	PublishedAt    *bindings.IsoDateTimeString `json:"publishedAt,omitempty"`
	CreatedBy      *string                     `json:"createdBy,omitempty"`
	UpdatedBy      *string                     `json:"updatedBy,omitempty"`
	CreatedAt      *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	UpdatedAt      *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
}

// ParseCategoryReference decodes wire JSON into CategoryReference.
func ParseCategoryReference(data []byte) (CategoryReference, error) {
	raw, err := decodeObject(data, "category reference")
	if err != nil {
		return CategoryReference{}, err
	}
	id, err := reqString(raw, "id")
	if err != nil {
		return CategoryReference{}, fmt.Errorf("category reference: %w", err)
	}
	label, err := optString(raw, "label")
	if err != nil {
		return CategoryReference{}, err
	}
	parentCategory, err := optString(raw, "parentCategory")
	if err != nil {
		return CategoryReference{}, err
	}
	slug, err := optString(raw, "slug")
	if err != nil {
		return CategoryReference{}, err
	}
	publishedAt, err := optIsoDateTime(raw, "publishedAt")
	if err != nil {
		return CategoryReference{}, err
	}
	createdBy, err := optString(raw, "createdBy")
	if err != nil {
		return CategoryReference{}, err
	}
	updatedBy, err := optString(raw, "updatedBy")
	if err != nil {
		return CategoryReference{}, err
	}
	createdAt, err := optIsoDateTime(raw, "createdAt")
	if err != nil {
		return CategoryReference{}, err
	}
	updatedAt, err := optIsoDateTime(raw, "updatedAt")
	if err != nil {
		return CategoryReference{}, err
	}
	return CategoryReference{
		Id:             bindings.ToCategoryId(id),
		Label:          label,
		ParentCategory: parentCategory,
		Slug:           slug,
		PublishedAt:    publishedAt,
		CreatedBy:      createdBy,
		UpdatedBy:      updatedBy,
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
	}, nil
}

// TagReference represents a Gamma tag reference.
type TagReference struct {
	Id                bindings.TagId              `json:"id"`
	Label             *string                     `json:"label,omitempty"`
	Slug              *string                     `json:"slug,omitempty"`
	ForceShow         *bool                       `json:"forceShow,omitempty"`
	PublishedAt       *bindings.IsoDateTimeString `json:"publishedAt,omitempty"`
	CreatedBy         *int64                      `json:"createdBy,omitempty"`
	UpdatedBy         *int64                      `json:"updatedBy,omitempty"`
	CreatedAt         *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	UpdatedAt         *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
	ForceHide         *bool                       `json:"forceHide,omitempty"`
	IsCarousel        *bool                       `json:"isCarousel,omitempty"`
	ActiveEventsCount *int64                      `json:"activeEventsCount,omitempty"`
}

// ParseTagReference decodes wire JSON into TagReference.
func ParseTagReference(data []byte) (TagReference, error) {
	raw, err := decodeObject(data, "tag reference")
	if err != nil {
		return TagReference{}, err
	}
	id, err := reqString(raw, "id")
	if err != nil {
		return TagReference{}, fmt.Errorf("tag reference: %w", err)
	}
	label, err := optString(raw, "label")
	if err != nil {
		return TagReference{}, err
	}
	slug, err := optString(raw, "slug")
	if err != nil {
		return TagReference{}, err
	}
	forceShow, err := optBool(raw, "forceShow")
	if err != nil {
		return TagReference{}, err
	}
	publishedAt, err := optIsoDateTime(raw, "publishedAt")
	if err != nil {
		return TagReference{}, err
	}
	createdBy, err := optInt64(raw, "createdBy")
	if err != nil {
		return TagReference{}, err
	}
	updatedBy, err := optInt64(raw, "updatedBy")
	if err != nil {
		return TagReference{}, err
	}
	createdAt, err := optIsoDateTime(raw, "createdAt")
	if err != nil {
		return TagReference{}, err
	}
	updatedAt, err := optIsoDateTime(raw, "updatedAt")
	if err != nil {
		return TagReference{}, err
	}
	forceHide, err := optBool(raw, "forceHide")
	if err != nil {
		return TagReference{}, err
	}
	isCarousel, err := optBool(raw, "isCarousel")
	if err != nil {
		return TagReference{}, err
	}
	activeEventsCount, err := optInt64(raw, "activeEventsCount")
	if err != nil {
		return TagReference{}, err
	}
	return TagReference{
		Id:                bindings.ToTagId(id),
		Label:             label,
		Slug:              slug,
		ForceShow:         forceShow,
		PublishedAt:       publishedAt,
		CreatedBy:         createdBy,
		UpdatedBy:         updatedBy,
		CreatedAt:         createdAt,
		UpdatedAt:         updatedAt,
		ForceHide:         forceHide,
		IsCarousel:        isCarousel,
		ActiveEventsCount: activeEventsCount,
	}, nil
}

// RelatedMarket represents a related market reference inside a Gamma market.
type RelatedMarket struct {
	Id            bindings.MarketId           `json:"id"`
	ConditionId   *bindings.ConditionId       `json:"conditionId,omitempty"`
	Slug          *string                     `json:"slug,omitempty"`
	Image         *string                     `json:"image,omitempty"`
	Volume        *bindings.DecimalString     `json:"volume,omitempty"`
	Question      *string                     `json:"question,omitempty"`
	Outcomes      *string                     `json:"outcomes,omitempty"`
	OutcomePrices *string                     `json:"outcomePrices,omitempty"`
	StartDate     *bindings.IsoDateTimeString `json:"startDate,omitempty"`
	EventSlug     *string                     `json:"eventSlug,omitempty"`
}

// ParseRelatedMarket decodes wire JSON into RelatedMarket.
func ParseRelatedMarket(data []byte) (RelatedMarket, error) {
	raw, err := decodeObject(data, "related market")
	if err != nil {
		return RelatedMarket{}, err
	}
	id, err := reqString(raw, "id")
	if err != nil {
		return RelatedMarket{}, fmt.Errorf("related market: %w", err)
	}
	var condID *bindings.ConditionId
	if cidRaw, has := raw["conditionId"]; has {
		trimmed := bytes.TrimSpace(cidRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			var s string
			if err := json.Unmarshal(trimmed, &s); err != nil {
				return RelatedMarket{}, fmt.Errorf("related market: conditionId: %w", err)
			}
			if s != "" {
				parsed, err := bindings.ParseConditionIdResponse(s)
				if err != nil {
					return RelatedMarket{}, fmt.Errorf("related market: conditionId: %w", err)
				}
				condID = &parsed
			}
		}
	}
	slug, err := optString(raw, "slug")
	if err != nil {
		return RelatedMarket{}, err
	}
	image, err := optString(raw, "image")
	if err != nil {
		return RelatedMarket{}, err
	}
	volume, err := optDecimalString(raw, "volume")
	if err != nil {
		return RelatedMarket{}, err
	}
	question, err := optString(raw, "question")
	if err != nil {
		return RelatedMarket{}, err
	}
	outcomes, err := optString(raw, "outcomes")
	if err != nil {
		return RelatedMarket{}, err
	}
	outcomePrices, err := optString(raw, "outcomePrices")
	if err != nil {
		return RelatedMarket{}, err
	}
	startDate, err := optIsoDateTime(raw, "startDate")
	if err != nil {
		return RelatedMarket{}, err
	}
	eventSlug, err := optString(raw, "eventSlug")
	if err != nil {
		return RelatedMarket{}, err
	}
	return RelatedMarket{
		Id:            bindings.ToMarketId(id),
		ConditionId:   condID,
		Slug:          slug,
		Image:         image,
		Volume:        volume,
		Question:      question,
		Outcomes:      outcomes,
		OutcomePrices: outcomePrices,
		StartDate:     startDate,
		EventSlug:     eventSlug,
	}, nil
}

// ClobRewards represents CLOB liquidity reward parameters on a market.
type ClobRewards struct {
	Id               bindings.ClobRewardId           `json:"id"`
	ConditionId      bindings.ConditionId            `json:"conditionId"`
	AssetAddress     string                          `json:"assetAddress"`
	RewardsAmount    bindings.DecimalString          `json:"rewardsAmount"`
	RewardsDailyRate bindings.DecimalString          `json:"rewardsDailyRate"`
	StartDate        bindings.IsoCalendarDateString  `json:"startDate"`
	EndDate          *bindings.IsoCalendarDateString `json:"endDate,omitempty"`
}

// ParseClobRewards decodes wire JSON into ClobRewards.
func ParseClobRewards(data []byte) (ClobRewards, error) {
	raw, err := decodeObject(data, "clob rewards")
	if err != nil {
		return ClobRewards{}, err
	}
	id, err := reqString(raw, "id")
	if err != nil {
		return ClobRewards{}, fmt.Errorf("clob rewards: %w", err)
	}
	cidStr, err := reqString(raw, "conditionId")
	if err != nil {
		return ClobRewards{}, fmt.Errorf("clob rewards: %w", err)
	}
	cid, err := bindings.ParseConditionIdResponse(cidStr)
	if err != nil {
		return ClobRewards{}, fmt.Errorf("clob rewards: conditionId: %w", err)
	}
	assetAddress, err := reqString(raw, "assetAddress")
	if err != nil {
		return ClobRewards{}, fmt.Errorf("clob rewards: %w", err)
	}
	amount, err := reqDecimalish(raw, "rewardsAmount")
	if err != nil {
		return ClobRewards{}, fmt.Errorf("clob rewards: %w", err)
	}
	dailyRate, err := reqDecimalish(raw, "rewardsDailyRate")
	if err != nil {
		return ClobRewards{}, fmt.Errorf("clob rewards: %w", err)
	}
	startDate, err := reqString(raw, "startDate")
	if err != nil {
		return ClobRewards{}, fmt.Errorf("clob rewards: %w", err)
	}
	endDate, err := optIsoCalendarDate(raw, "endDate")
	if err != nil {
		return ClobRewards{}, err
	}
	return ClobRewards{
		Id:               bindings.ToClobRewardId(id),
		ConditionId:      cid,
		AssetAddress:     assetAddress,
		RewardsAmount:    amount,
		RewardsDailyRate: dailyRate,
		StartDate:        bindings.ToIsoCalendarDateString(startDate),
		EndDate:          endDate,
	}, nil
}

// InternalUser represents an internal Gamma user reference.
type InternalUser struct {
	Id       bindings.InternalUserId `json:"id"`
	Username *string                 `json:"username,omitempty"`
}

// ParseInternalUser decodes wire JSON into InternalUser.
func ParseInternalUser(data []byte) (InternalUser, error) {
	raw, err := decodeObject(data, "internal user")
	if err != nil {
		return InternalUser{}, err
	}
	id, err := reqString(raw, "id")
	if err != nil {
		return InternalUser{}, fmt.Errorf("internal user: %w", err)
	}
	username, err := optString(raw, "username")
	if err != nil {
		return InternalUser{}, err
	}
	return InternalUser{
		Id:       bindings.ToInternalUserId(id),
		Username: username,
	}, nil
}

// Shared unexported JSON decoding helpers for the gamma package.

func isNullOrEmpty(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null"))
}

func decodeObject(data []byte, name string) (map[string]json.RawMessage, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if raw == nil {
		return nil, fmt.Errorf("%s: expected JSON object", name)
	}
	return raw, nil
}

func reqString(raw map[string]json.RawMessage, field string) (string, error) {
	v, ok := raw[field]
	if !ok {
		return "", fmt.Errorf("missing required field %s", field)
	}
	var s string
	if err := json.Unmarshal(v, &s); err != nil {
		return "", fmt.Errorf("field %s must be string: %w", field, err)
	}
	return s, nil
}

func reqFloat(raw map[string]json.RawMessage, field string) (float64, error) {
	v, ok := raw[field]
	if !ok {
		return 0, fmt.Errorf("missing required field %s", field)
	}
	var f float64
	if err := json.Unmarshal(v, &f); err != nil {
		return 0, fmt.Errorf("field %s must be number: %w", field, err)
	}
	return f, nil
}

func reqBool(raw map[string]json.RawMessage, field string) (bool, error) {
	v, ok := raw[field]
	if !ok {
		return false, fmt.Errorf("missing required field %s", field)
	}
	var b bool
	if err := json.Unmarshal(v, &b); err != nil {
		return false, fmt.Errorf("field %s must be boolean: %w", field, err)
	}
	return b, nil
}

func reqInt64(raw map[string]json.RawMessage, field string) (int64, error) {
	v, ok := raw[field]
	if !ok {
		return 0, fmt.Errorf("missing required field %s", field)
	}
	n, err := bindings.ParseJSONInt64(v)
	if err != nil {
		return 0, fmt.Errorf("field %s: %w", field, err)
	}
	return n, nil
}

func reqDecimalish(raw map[string]json.RawMessage, field string) (bindings.DecimalString, error) {
	v, ok := raw[field]
	if !ok {
		return "", fmt.Errorf("missing required field %s", field)
	}
	d, err := bindings.ParseDecimalishJSON(v)
	if err != nil {
		return "", fmt.Errorf("field %s: %w", field, err)
	}
	return d, nil
}

func optString(raw map[string]json.RawMessage, field string) (*string, error) {
	v, ok := raw[field]
	if !ok || isNullOrEmpty(v) {
		return nil, nil
	}
	var s string
	if err := json.Unmarshal(v, &s); err != nil {
		return nil, fmt.Errorf("field %s must be string: %w", field, err)
	}
	return &s, nil
}

func optBool(raw map[string]json.RawMessage, field string) (*bool, error) {
	v, ok := raw[field]
	if !ok || isNullOrEmpty(v) {
		return nil, nil
	}
	var b bool
	if err := json.Unmarshal(v, &b); err != nil {
		return nil, fmt.Errorf("field %s must be boolean: %w", field, err)
	}
	return &b, nil
}

func optFloat(raw map[string]json.RawMessage, field string) (*float64, error) {
	v, ok := raw[field]
	if !ok || isNullOrEmpty(v) {
		return nil, nil
	}
	var f float64
	if err := json.Unmarshal(v, &f); err != nil {
		return nil, fmt.Errorf("field %s must be number: %w", field, err)
	}
	return &f, nil
}

func optInt64(raw map[string]json.RawMessage, field string) (*int64, error) {
	v, ok := raw[field]
	if !ok || isNullOrEmpty(v) {
		return nil, nil
	}
	n, err := bindings.ParseJSONInt64(v)
	if err != nil {
		return nil, fmt.Errorf("field %s: %w", field, err)
	}
	return &n, nil
}

func optDecimalString(raw map[string]json.RawMessage, field string) (*bindings.DecimalString, error) {
	s, err := optString(raw, field)
	if err != nil || s == nil {
		return nil, err
	}
	ds := bindings.ToDecimalString(*s)
	return &ds, nil
}

func optDecimalish(raw map[string]json.RawMessage, field string) (*bindings.DecimalString, error) {
	v, ok := raw[field]
	if !ok || isNullOrEmpty(v) {
		return nil, nil
	}
	ds, err := bindings.ParseDecimalishJSON(v)
	if err != nil {
		return nil, fmt.Errorf("field %s: %w", field, err)
	}
	return &ds, nil
}

func optIsoDateTime(raw map[string]json.RawMessage, field string) (*bindings.IsoDateTimeString, error) {
	s, err := optString(raw, field)
	if err != nil || s == nil {
		return nil, err
	}
	ts := bindings.ToIsoDateTimeString(*s)
	return &ts, nil
}

func optIsoCalendarDate(raw map[string]json.RawMessage, field string) (*bindings.IsoCalendarDateString, error) {
	s, err := optString(raw, field)
	if err != nil || s == nil {
		return nil, err
	}
	ts := bindings.ToIsoCalendarDateString(*s)
	return &ts, nil
}

func optMixedDateTime(raw map[string]json.RawMessage, field string) (*bindings.MixedDateTimeString, error) {
	s, err := optString(raw, field)
	if err != nil || s == nil {
		return nil, err
	}
	ts := bindings.ToMixedDateTimeString(*s)
	return &ts, nil
}

func optStringSlice(raw map[string]json.RawMessage, field string) ([]string, error) {
	v, ok := raw[field]
	if !ok || isNullOrEmpty(v) {
		return nil, nil
	}
	var out []string
	if err := json.Unmarshal(v, &out); err != nil {
		return nil, fmt.Errorf("field %s must be string array: %w", field, err)
	}
	return out, nil
}

func parseSlice[T any](raw map[string]json.RawMessage, field string, fn func([]byte) (T, error)) ([]T, error) {
	v, ok := raw[field]
	if !ok || isNullOrEmpty(v) {
		return nil, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(v, &items); err != nil {
		return nil, fmt.Errorf("field %s must be array: %w", field, err)
	}
	out := make([]T, len(items))
	for i, item := range items {
		parsed, err := fn(item)
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", field, i, err)
		}
		out[i] = parsed
	}
	return out, nil
}

func parseOptObject[T any](raw map[string]json.RawMessage, field string, fn func([]byte) (T, error)) (*T, error) {
	v, ok := raw[field]
	if !ok || isNullOrEmpty(v) {
		return nil, nil
	}
	parsed, err := fn(v)
	if err != nil {
		return nil, fmt.Errorf("field %s: %w", field, err)
	}
	return &parsed, nil
}
