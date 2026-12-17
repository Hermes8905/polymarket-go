// 翻译自 packages/bindings/src/data/portfolio.ts
//
// 裁剪说明：
//   - 保留 /v2/positions 所需模型与校验：PositionStatus / PositionRowStatus / PositionSortBy /
//     PositionFilterType / PositionInstrument / PositionMetadata / Position / ListPositionsResponse
//   - 移除组合盘持仓模型（ComboPosition* / ListComboPositionsResponse）、组合价值（PortfolioValue）、
//     盈亏曲线（UserPnl*）、用户成交量（UserVolume）与用户统计（UserStats）及其响应解析（全仓零调用）
package data

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/gamma"
)

// PositionStatus is the lifecycle filter vocabulary for a positions listing.
type PositionStatus string

const (
	PositionStatusOpen           PositionStatus = "OPEN"
	PositionStatusRedeemable     PositionStatus = "REDEEMABLE"
	PositionStatusRedeemableLost PositionStatus = "REDEEMABLE_LOST"
	PositionStatusMergeable      PositionStatus = "MERGEABLE"
	PositionStatusClosed         PositionStatus = "CLOSED"
)

// ParsePositionStatus validates a PositionStatus value.
func ParsePositionStatus(value string) (PositionStatus, error) {
	switch PositionStatus(value) {
	case PositionStatusOpen,
		PositionStatusRedeemable,
		PositionStatusRedeemableLost,
		PositionStatusMergeable,
		PositionStatusClosed:
		return PositionStatus(value), nil
	default:
		return "", fmt.Errorf("invalid PositionStatus: %q", value)
	}
}

// Validate checks that s is a valid PositionStatus.
func (s PositionStatus) Validate() error {
	_, err := ParsePositionStatus(string(s))
	return err
}

// UnmarshalJSON decodes and validates PositionStatus.
func (s *PositionStatus) UnmarshalJSON(raw []byte) error {
	var str string
	if err := json.Unmarshal(raw, &str); err != nil {
		return err
	}
	parsed, err := ParsePositionStatus(str)
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}

// PositionRowStatus is the narrower set of statuses a position row itself reports:
// OPEN, REDEEMABLE, or CLOSED.
type PositionRowStatus = PositionStatus

// ParsePositionRowStatus validates a PositionRowStatus value ("OPEN", "REDEEMABLE", or "CLOSED").
func ParsePositionRowStatus(value string) (PositionRowStatus, error) {
	switch PositionStatus(value) {
	case PositionStatusOpen, PositionStatusRedeemable, PositionStatusClosed:
		return PositionStatus(value), nil
	default:
		return "", fmt.Errorf("invalid PositionRowStatus: %q", value)
	}
}

// PositionSortBy is the sort key for position listings.
type PositionSortBy string

const (
	PositionSortByCurrentValue  PositionSortBy = "CURRENT_VALUE"
	PositionSortByPrice         PositionSortBy = "PRICE"
	PositionSortByTokens        PositionSortBy = "TOKENS"
	PositionSortByUnrealizedPnl PositionSortBy = "UNREALIZED_PNL"
	PositionSortByRealizedPnl   PositionSortBy = "REALIZED_PNL"
	PositionSortByTotalPnl      PositionSortBy = "TOTAL_PNL"
	PositionSortByTimestamp     PositionSortBy = "TIMESTAMP"
)

// ParsePositionSortBy validates a PositionSortBy value.
func ParsePositionSortBy(value string) (PositionSortBy, error) {
	switch PositionSortBy(value) {
	case PositionSortByCurrentValue,
		PositionSortByPrice,
		PositionSortByTokens,
		PositionSortByUnrealizedPnl,
		PositionSortByRealizedPnl,
		PositionSortByTotalPnl,
		PositionSortByTimestamp:
		return PositionSortBy(value), nil
	default:
		return "", fmt.Errorf("invalid PositionSortBy: %q", value)
	}
}

// Validate checks that s is a valid PositionSortBy.
func (s PositionSortBy) Validate() error {
	_, err := ParsePositionSortBy(string(s))
	return err
}

// UnmarshalJSON decodes and validates PositionSortBy.
func (s *PositionSortBy) UnmarshalJSON(raw []byte) error {
	var str string
	if err := json.Unmarshal(raw, &str); err != nil {
		return err
	}
	parsed, err := ParsePositionSortBy(str)
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}

// PositionFilterType is the unit the positions dust filter applies to.
type PositionFilterType string

const (
	PositionFilterTypeCash   PositionFilterType = "CASH"
	PositionFilterTypeTokens PositionFilterType = "TOKENS"
)

// ParsePositionFilterType validates a PositionFilterType value ("CASH" or "TOKENS").
func ParsePositionFilterType(value string) (PositionFilterType, error) {
	switch PositionFilterType(value) {
	case PositionFilterTypeCash, PositionFilterTypeTokens:
		return PositionFilterType(value), nil
	default:
		return "", fmt.Errorf("invalid PositionFilterType: %q", value)
	}
}

// Validate checks that f is a valid PositionFilterType.
func (f PositionFilterType) Validate() error {
	_, err := ParsePositionFilterType(string(f))
	return err
}

// UnmarshalJSON decodes and validates PositionFilterType.
func (f *PositionFilterType) UnmarshalJSON(raw []byte) error {
	var str string
	if err := json.Unmarshal(raw, &str); err != nil {
		return err
	}
	parsed, err := ParsePositionFilterType(str)
	if err != nil {
		return err
	}
	*f = parsed
	return nil
}

// PositionInstrument identifies a directional instrument and the event's bucket count.
type PositionInstrument struct {
	Kind        gamma.MarketInstrumentKind `json:"kind"`
	Index       int                        `json:"index"`
	BucketCount int                        `json:"bucketCount"`
}

// ParsePositionInstrument decodes wire JSON into PositionInstrument.
func ParsePositionInstrument(rawBytes []byte) (PositionInstrument, error) {
	raw, err := decodeObject(rawBytes, "position instrument")
	if err != nil {
		return PositionInstrument{}, err
	}
	kindStr, err := reqString(raw, "kind")
	if err != nil {
		return PositionInstrument{}, fmt.Errorf("position instrument: %w", err)
	}
	kind, err := gamma.ParseMarketInstrumentKind(kindStr)
	if err != nil {
		return PositionInstrument{}, fmt.Errorf("position instrument: kind: %w", err)
	}
	index, err := reqInt64(raw, "index")
	if err != nil {
		return PositionInstrument{}, fmt.Errorf("position instrument: %w", err)
	}
	if index < 0 || index > 65535 {
		return PositionInstrument{}, fmt.Errorf("position instrument: index %d out of range [0, 65535]", index)
	}
	bucketCount, err := reqInt64(raw, "bucket_count")
	if err != nil {
		return PositionInstrument{}, fmt.Errorf("position instrument: %w", err)
	}
	if bucketCount < 0 || bucketCount > 65535 {
		return PositionInstrument{}, fmt.Errorf("position instrument: bucket_count %d out of range [0, 65535]", bucketCount)
	}
	return PositionInstrument{
		Kind:        kind,
		Index:       int(index),
		BucketCount: int(bucketCount),
	}, nil
}

// UnmarshalJSON decodes wire JSON into PositionInstrument.
func (i *PositionInstrument) UnmarshalJSON(raw []byte) error {
	parsed, err := ParsePositionInstrument(raw)
	if err != nil {
		return err
	}
	*i = parsed
	return nil
}

// PositionMetadata identifies the contract family and, for directional modules, the optional instrument.
type PositionMetadata struct {
	Module     TokenModule         `json:"module"`
	ModuleId   int                 `json:"moduleId"`
	Instrument *PositionInstrument `json:"instrument,omitempty"`
}

// ParsePositionMetadata decodes and validates PositionMetadata according to PositionMetadataSchema
// (matching packages/bindings/src/data/portfolio.ts:148-170).
func ParsePositionMetadata(rawBytes []byte) (PositionMetadata, error) {
	raw, err := decodeObject(rawBytes, "position metadata")
	if err != nil {
		return PositionMetadata{}, err
	}
	moduleStr, err := reqString(raw, "module")
	if err != nil {
		return PositionMetadata{}, fmt.Errorf("position metadata: %w", err)
	}
	module, err := ParseTokenModule(moduleStr)
	if err != nil {
		return PositionMetadata{}, fmt.Errorf("position metadata: module: %w", err)
	}
	moduleID, err := reqInt64(raw, "module_id")
	if err != nil {
		return PositionMetadata{}, fmt.Errorf("position metadata: %w", err)
	}

	var expectedID int64
	switch module {
	case TokenModuleV1Ctf:
		expectedID = 0
	case TokenModuleBinary:
		expectedID = 1
	case TokenModuleNegRisk:
		expectedID = 2
	case TokenModuleCombo:
		expectedID = 3
	case TokenModuleDirectional:
		expectedID = 4
	}
	if moduleID != expectedID {
		return PositionMetadata{}, fmt.Errorf("position metadata: module %q requires module_id %d, got %d", module, expectedID, moduleID)
	}

	instRaw, hasInst := raw["instrument"]
	if module != TokenModuleDirectional {
		if hasInst {
			return PositionMetadata{}, fmt.Errorf("position metadata: module %q must not include instrument", module)
		}
		return PositionMetadata{
			Module:   module,
			ModuleId: int(moduleID),
		}, nil
	}

	var inst *PositionInstrument
	if hasInst {
		parsedInst, err := ParsePositionInstrument(instRaw)
		if err != nil {
			return PositionMetadata{}, fmt.Errorf("position metadata: instrument: %w", err)
		}
		inst = &parsedInst
	}
	return PositionMetadata{
		Module:     module,
		ModuleId:   int(moduleID),
		Instrument: inst,
	}, nil
}

// UnmarshalJSON decodes wire JSON into PositionMetadata.
func (m *PositionMetadata) UnmarshalJSON(raw []byte) error {
	parsed, err := ParsePositionMetadata(raw)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// Position is a normalized Data API v2 positions row
// (matching Position and PositionSchema in packages/bindings/src/data/portfolio.ts:175-345).
type Position struct {
	Wallet             bindings.EvmAddress             `json:"wallet"`
	AssetId            bindings.ClobAssetId            `json:"assetId"`
	TokenId            bindings.ClobAssetId            `json:"tokenId"`
	ConditionId        bindings.ConditionId            `json:"conditionId"`
	CurrentSize        bindings.DecimalString          `json:"currentSize"`
	AvgPrice           bindings.DecimalString          `json:"avgPrice"`
	EntryCostUsdc      bindings.DecimalString          `json:"entryCostUsdc"`
	EntryFeesUsdc      bindings.DecimalString          `json:"entryFeesUsdc"`
	TotalCostUsdc      bindings.DecimalString          `json:"totalCostUsdc"`
	CurrentPrice       bindings.DecimalString          `json:"currentPrice"`
	CurrentValue       bindings.DecimalString          `json:"currentValue"`
	TotalSize          bindings.DecimalString          `json:"totalSize"`
	RealizedPnl        bindings.DecimalString          `json:"realizedPnl"`
	UnrealizedPnl      bindings.DecimalString          `json:"unrealizedPnl"`
	TotalPnl           bindings.DecimalString          `json:"totalPnl"`
	PercentPnl         bindings.DecimalString          `json:"percentPnl"`
	PercentRealizedPnl bindings.DecimalString          `json:"percentRealizedPnl"`
	Status             PositionRowStatus               `json:"status"`
	Redeemable         bool                            `json:"redeemable"`
	Mergeable          bool                            `json:"mergeable"`
	NegativeRisk       bool                            `json:"negativeRisk"`
	Metadata           *PositionMetadata               `json:"metadata,omitempty"`
	Archived           bool                            `json:"archived"`
	Title              *string                         `json:"title,omitempty"`
	Slug               *string                         `json:"slug,omitempty"`
	Icon               *string                         `json:"icon,omitempty"`
	EventId            *string                         `json:"eventId,omitempty"`
	EventSlug          *string                         `json:"eventSlug,omitempty"`
	Outcome            *string                         `json:"outcome,omitempty"`
	OutcomeIndex       *int                            `json:"outcomeIndex,omitempty"`
	OppositeOutcome    *string                         `json:"oppositeOutcome,omitempty"`
	OppositeAssetId    *bindings.ClobAssetId           `json:"oppositeAssetId,omitempty"`
	OppositeTokenId    *bindings.ClobAssetId           `json:"oppositeTokenId,omitempty"`
	EndDate            *bindings.IsoCalendarDateString `json:"endDate,omitempty"`
	LastEventAt        *bindings.EpochMilliseconds     `json:"lastEventAt,omitempty"`
	FirstEntryAt       *bindings.EpochMilliseconds     `json:"firstEntryAt,omitempty"`
	Name               *string                         `json:"name,omitempty"`
	ProfileImage       *string                         `json:"profileImage,omitempty"`
	Verified           bool                            `json:"verified"`
}

// ParsePosition decodes and validates a wire snake_case /v2/positions row into Position.
func ParsePosition(rawBytes []byte) (Position, error) {
	raw, err := decodeObject(rawBytes, "position")
	if err != nil {
		return Position{}, err
	}

	walletStr, err := reqString(raw, "proxy_wallet")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	wallet, err := bindings.ParseEvmAddress(walletStr)
	if err != nil {
		return Position{}, fmt.Errorf("position: proxy_wallet: %w", err)
	}

	tokenIDStr, err := reqString(raw, "token_id")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	assetID := bindings.ClobAssetId(tokenIDStr)

	condIDStr, err := reqString(raw, "condition_id")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	condID, err := bindings.ParseConditionId(condIDStr)
	if err != nil {
		return Position{}, fmt.Errorf("position: condition_id: %w", err)
	}

	currentSize, err := reqDecimalish(raw, "current_size")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	avgPrice, err := reqDecimalish(raw, "avg_price")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	entryCostUsdc, err := reqDecimalish(raw, "entry_cost_usdc")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	entryFeesUsdc, err := reqDecimalish(raw, "entry_fees_usdc")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	totalCostUsdc, err := reqDecimalish(raw, "total_cost_usdc")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	currentPrice, err := reqDecimalish(raw, "current_price")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	currentValue, err := reqDecimalish(raw, "current_value")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	totalSize, err := reqDecimalish(raw, "total_size")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	realizedPnl, err := reqDecimalish(raw, "realized_pnl")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	unrealizedPnl, err := reqDecimalish(raw, "unrealized_pnl")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	totalPnl, err := reqDecimalish(raw, "total_pnl")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	percentPnl, err := reqDecimalish(raw, "percent_pnl")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	percentRealizedPnl, err := reqDecimalish(raw, "percent_realized_pnl")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}

	statusStr, err := reqString(raw, "status")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	status, err := ParsePositionRowStatus(statusStr)
	if err != nil {
		return Position{}, fmt.Errorf("position: status: %w", err)
	}

	redeemable, err := reqBool(raw, "redeemable")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	mergeable, err := reqBool(raw, "mergeable")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	negativeRisk, err := reqBool(raw, "negative_risk")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}

	var metadata *PositionMetadata
	if metaRaw, hasMeta := raw["metadata"]; hasMeta {
		trimmed := bytes.TrimSpace(metaRaw)
		if len(trimmed) > 0 {
			parsedMeta, err := ParsePositionMetadata(trimmed)
			if err != nil {
				return Position{}, fmt.Errorf("position: metadata: %w", err)
			}
			metadata = &parsedMeta
		}
	}

	archived, err := reqBool(raw, "archived")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}

	title, err := optText(raw, "title")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	slug, err := optText(raw, "slug")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	icon, err := optText(raw, "icon")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	eventId, err := optText(raw, "event_id")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	eventSlug, err := optText(raw, "event_slug")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	outcome, err := optText(raw, "outcome")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	outcomeIndex, err := optUnknownOutcomeIndex(raw, "outcome_index")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	oppositeOutcome, err := optText(raw, "opposite_outcome")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	oppTokStr, err := optText(raw, "opposite_token_id")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	var oppAssetID *bindings.ClobAssetId
	var oppTokenID *bindings.ClobAssetId
	if oppTokStr != nil {
		v := bindings.ClobAssetId(*oppTokStr)
		v2 := v
		oppAssetID = &v
		oppTokenID = &v2
	}

	endDateStr, err := optText(raw, "end_date")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	var endDate *bindings.IsoCalendarDateString
	if endDateStr != nil {
		d := bindings.ToIsoCalendarDateString(*endDateStr)
		endDate = &d
	}

	lastEventAt, err := optEpochSecondsToMs(raw, "last_event_at")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	firstEntryAt, err := optEpochSecondsToMs(raw, "first_entry_at")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	name, err := optText(raw, "name")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	profileImage, err := optText(raw, "profile_image")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}
	verified, err := reqBool(raw, "verified")
	if err != nil {
		return Position{}, fmt.Errorf("position: %w", err)
	}

	return Position{
		Wallet:             wallet,
		AssetId:            assetID,
		TokenId:            assetID,
		ConditionId:        condID,
		CurrentSize:        currentSize,
		AvgPrice:           avgPrice,
		EntryCostUsdc:      entryCostUsdc,
		EntryFeesUsdc:      entryFeesUsdc,
		TotalCostUsdc:      totalCostUsdc,
		CurrentPrice:       currentPrice,
		CurrentValue:       currentValue,
		TotalSize:          totalSize,
		RealizedPnl:        realizedPnl,
		UnrealizedPnl:      unrealizedPnl,
		TotalPnl:           totalPnl,
		PercentPnl:         percentPnl,
		PercentRealizedPnl: percentRealizedPnl,
		Status:             status,
		Redeemable:         redeemable,
		Mergeable:          mergeable,
		NegativeRisk:       negativeRisk,
		Metadata:           metadata,
		Archived:           archived,
		Title:              title,
		Slug:               slug,
		Icon:               icon,
		EventId:            eventId,
		EventSlug:          eventSlug,
		Outcome:            outcome,
		OutcomeIndex:       outcomeIndex,
		OppositeOutcome:    oppositeOutcome,
		OppositeAssetId:    oppAssetID,
		OppositeTokenId:    oppTokenID,
		EndDate:            endDate,
		LastEventAt:        lastEventAt,
		FirstEntryAt:       firstEntryAt,
		Name:               name,
		ProfileImage:       profileImage,
		Verified:           verified,
	}, nil
}

// UnmarshalJSON decodes wire JSON into Position.
func (p *Position) UnmarshalJSON(raw []byte) error {
	parsed, err := ParsePosition(raw)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}

// ListPositionsResponse is the normalized cursor-paginated response from GET /v2/positions.
type ListPositionsResponse = DataPage[Position]

// ParseListPositionsResponse decodes a wire GET /v2/positions page response.
func ParseListPositionsResponse(rawBytes []byte) (ListPositionsResponse, error) {
	return ParseDataPage(rawBytes, ParsePosition)
}
