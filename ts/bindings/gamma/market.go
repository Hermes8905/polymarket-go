// 翻译自 packages/bindings/src/gamma/market.ts
package gamma

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// ComboKnownStatus enumerates known Combo eligibility statuses.
type ComboKnownStatus string

// ComboStatus is a known or forward-compatible Combo eligibility status string.
type ComboStatus = ComboKnownStatus

const (
	ComboStatusPending  ComboKnownStatus = "pending"
	ComboStatusEnabled  ComboKnownStatus = "enabled"
	ComboStatusDisabled ComboKnownStatus = "disabled"
)

// ProtocolVersion identifies the protocol version used to trade a market/event.
type ProtocolVersion string

const (
	ProtocolVersionV1 ProtocolVersion = "v1"
	ProtocolVersionV2 ProtocolVersion = "v2"
)

// ParseProtocolVersion validates a ProtocolVersion string ("v1" or "v2").
func ParseProtocolVersion(value string) (ProtocolVersion, error) {
	switch ProtocolVersion(value) {
	case ProtocolVersionV1, ProtocolVersionV2:
		return ProtocolVersion(value), nil
	default:
		return "", fmt.Errorf("invalid ProtocolVersion: %q", value)
	}
}

// UmaResolutionStatus enumerates legacy UMA oracle resolution statuses.
type UmaResolutionStatus string

const (
	UmaResolutionDisputed  UmaResolutionStatus = "disputed"
	UmaResolutionProposed  UmaResolutionStatus = "proposed"
	UmaResolutionRequested UmaResolutionStatus = "requested"
	UmaResolutionResolved  UmaResolutionStatus = "resolved"
	UmaResolutionSettled   UmaResolutionStatus = "settled"
)

// ParseUmaResolutionStatus validates a UmaResolutionStatus string.
func ParseUmaResolutionStatus(value string) (UmaResolutionStatus, error) {
	switch UmaResolutionStatus(value) {
	case UmaResolutionDisputed, UmaResolutionProposed, UmaResolutionRequested, UmaResolutionResolved, UmaResolutionSettled:
		return UmaResolutionStatus(value), nil
	default:
		return "", fmt.Errorf("invalid UmaResolutionStatus: %q", value)
	}
}

// MarketResolutionStatus enumerates V2 oracle resolution states.
type MarketResolutionStatus string

const (
	MarketResolutionInactive MarketResolutionStatus = "inactive"
	MarketResolutionActive   MarketResolutionStatus = "active"
	MarketResolutionResolved MarketResolutionStatus = "resolved"
)

// ParseMarketResolutionStatus validates a MarketResolutionStatus string.
func ParseMarketResolutionStatus(value string) (MarketResolutionStatus, error) {
	switch MarketResolutionStatus(value) {
	case MarketResolutionInactive, MarketResolutionActive, MarketResolutionResolved:
		return MarketResolutionStatus(value), nil
	default:
		return "", fmt.Errorf("invalid MarketResolutionStatus: %q", value)
	}
}

// MarketInstrumentKind describes how a market's instrument partitions its event's outcome range.
type MarketInstrumentKind string

const (
	MarketInstrumentThreshold MarketInstrumentKind = "threshold"
	MarketInstrumentBucket    MarketInstrumentKind = "bucket"
	MarketInstrumentVoid      MarketInstrumentKind = "void"
)

// ParseMarketInstrumentKind validates a MarketInstrumentKind string.
func ParseMarketInstrumentKind(value string) (MarketInstrumentKind, error) {
	switch MarketInstrumentKind(value) {
	case MarketInstrumentThreshold, MarketInstrumentBucket, MarketInstrumentVoid:
		return MarketInstrumentKind(value), nil
	default:
		return "", fmt.Errorf("invalid MarketInstrumentKind: %q", value)
	}
}

// MarketInstrument identifies a market's instrument within its event.
type MarketInstrument struct {
	Kind  MarketInstrumentKind `json:"kind"`
	Index int64                `json:"index"`
}

var (
	onchainEventIDPattern = regexp.MustCompile(`^0x[0-9a-fA-F]{58}000000$`)
	v2RequestIDPattern    = regexp.MustCompile(`^0x[0-9a-fA-F]{62}00$`)
)

// ParseOnchainEventId validates a 32-byte on-chain event ID with zero bottom three bytes.
func ParseOnchainEventId(value string) (string, error) {
	if len(value) != 66 || !onchainEventIDPattern.MatchString(value) {
		return "", errors.New("Expected a 32-byte on-chain event ID with the bottom three bytes zero")
	}
	return value, nil
}

// ParseV2RequestId validates a 32-byte oracle request ID with a zero outcome byte.
func ParseV2RequestId(value string) (bindings.ResolutionRequestId, error) {
	if len(value) != 66 || !v2RequestIDPattern.MatchString(value) {
		return "", errors.New("Expected a 32-byte oracle request ID with the outcome byte zero")
	}
	return bindings.ToResolutionRequestId(value)
}

// GammaMarketEvent represents a lightweight event entry embedded in a GammaMarket.
type GammaMarketEvent struct {
	Id    bindings.EventId `json:"id"`
	Slug  *string          `json:"slug,omitempty"`
	Title *string          `json:"title,omitempty"`
}

func parseGammaMarketEvent(data []byte) (GammaMarketEvent, error) {
	raw, err := decodeObject(data, "gamma market event")
	if err != nil {
		return GammaMarketEvent{}, err
	}
	idRaw, ok := raw["id"]
	if !ok {
		return GammaMarketEvent{}, errors.New("gamma market event: missing required field id")
	}
	id, err := bindings.ParseEventIdJSON(idRaw)
	if err != nil {
		return GammaMarketEvent{}, fmt.Errorf("gamma market event: id: %w", err)
	}
	slug, err := optString(raw, "slug")
	if err != nil {
		return GammaMarketEvent{}, err
	}
	title, err := optString(raw, "title")
	if err != nil {
		return GammaMarketEvent{}, err
	}
	return GammaMarketEvent{Id: id, Slug: slug, Title: title}, nil
}

// MarketState groups lifecycle and trading-availability flags of a normalized Market.
type MarketState struct {
	Active          *bool                       `json:"active,omitempty"`
	Closed          *bool                       `json:"closed,omitempty"`
	Archived        *bool                       `json:"archived,omitempty"`
	ComboStatus     *ComboStatus                `json:"comboStatus,omitempty"`
	AcceptingOrders *bool                       `json:"acceptingOrders,omitempty"`
	EnableOrderBook *bool                       `json:"enableOrderBook,omitempty"`
	NegRisk         *bool                       `json:"negRisk,omitempty"`
	StartDate       *bindings.IsoDateTimeString `json:"startDate,omitempty"`
	EndDate         *bindings.IsoDateTimeString `json:"endDate,omitempty"`
	ClosedTime      *bindings.IsoDateTimeString `json:"closedTime,omitempty"`
}

// MarketOutcome represents one side of a normalized binary market.
type MarketOutcome struct {
	Label      string                  `json:"label"`
	TokenId    *bindings.TokenId       `json:"tokenId"`
	PositionId *bindings.PositionId    `json:"positionId"`
	Price      *bindings.DecimalString `json:"price"`
}

// MarketOutcomes holds the Yes/No outcome pair of a binary market.
type MarketOutcomes struct {
	Yes MarketOutcome `json:"yes"`
	No  MarketOutcome `json:"no"`
}

// MarketMetrics holds volume and liquidity metrics of a normalized Market.
// In addition to the TS SDK fields, Volume24hrClob / Volume1wkClob / Volume1moClob / Volume1yrClob
// are preserved from GammaMarket so callers do not lose CLOB-specific volume fields during normalization.
type MarketMetrics struct {
	Volume         *bindings.DecimalString `json:"volume,omitempty"`
	VolumeNum      *bindings.DecimalString `json:"volumeNum,omitempty"`
	Volume24hr     *bindings.DecimalString `json:"volume24hr,omitempty"`
	Volume1wk      *bindings.DecimalString `json:"volume1wk,omitempty"`
	Volume1mo      *bindings.DecimalString `json:"volume1mo,omitempty"`
	Volume1yr      *bindings.DecimalString `json:"volume1yr,omitempty"`
	VolumeClob     *bindings.DecimalString `json:"volumeClob,omitempty"`
	Volume24hrClob *bindings.DecimalString `json:"volume24hrClob,omitempty"`
	Volume1wkClob  *bindings.DecimalString `json:"volume1wkClob,omitempty"`
	Volume1moClob  *bindings.DecimalString `json:"volume1moClob,omitempty"`
	Volume1yrClob  *bindings.DecimalString `json:"volume1yrClob,omitempty"`
	Liquidity      *bindings.DecimalString `json:"liquidity,omitempty"`
	LiquidityNum   *bindings.DecimalString `json:"liquidityNum,omitempty"`
	LiquidityClob  *bindings.DecimalString `json:"liquidityClob,omitempty"`
}

// MarketPrices holds quote and price-change snapshots of a normalized Market.
type MarketPrices struct {
	BestBid             *bindings.DecimalString `json:"bestBid,omitempty"`
	BestAsk             *bindings.DecimalString `json:"bestAsk,omitempty"`
	LastTradePrice      *bindings.DecimalString `json:"lastTradePrice,omitempty"`
	Spread              *bindings.DecimalString `json:"spread,omitempty"`
	OneHourPriceChange  *bindings.DecimalString `json:"oneHourPriceChange,omitempty"`
	OneDayPriceChange   *bindings.DecimalString `json:"oneDayPriceChange,omitempty"`
	OneWeekPriceChange  *bindings.DecimalString `json:"oneWeekPriceChange,omitempty"`
	OneMonthPriceChange *bindings.DecimalString `json:"oneMonthPriceChange,omitempty"`
	OneYearPriceChange  *bindings.DecimalString `json:"oneYearPriceChange,omitempty"`
}

// MarketTrading holds trading configuration fields of a normalized Market.
type MarketTrading struct {
	MinimumOrderSize *bindings.DecimalString `json:"minimumOrderSize,omitempty"`
	MinimumTickSize  *bindings.TickSizeValue `json:"minimumTickSize,omitempty"`
	// SecondsDelay is deprecated; use TakerDelayMs instead.
	SecondsDelay *int64       `json:"secondsDelay,omitempty"`
	TakerDelayMs *int64       `json:"takerDelayMs,omitempty"`
	FeesEnabled  *bool        `json:"feesEnabled,omitempty"`
	FeeType      *string      `json:"feeType,omitempty"`
	FeeSchedule  *FeeSchedule `json:"feeSchedule,omitempty"`
}

// MarketResolution holds V2 oracle and legacy UMA resolution fields of a normalized Market.
type MarketResolution struct {
	OnchainEventId      *string                       `json:"onchainEventId"`
	RequestId           *bindings.ResolutionRequestId `json:"requestId"`
	ResolutionStatus    *MarketResolutionStatus       `json:"resolutionStatus"`
	QuestionId          *bindings.QuestionId          `json:"questionId"`
	NegRiskRequestId    *bindings.ResolutionRequestId `json:"negRiskRequestId"`
	UmaResolutionStatus *UmaResolutionStatus          `json:"umaResolutionStatus"`
	Source              *string                       `json:"source,omitempty"`
	ResolvedBy          *bindings.EvmAddress          `json:"resolvedBy"`
}

// MarketRewards holds liquidity reward metadata of a normalized Market.
type MarketRewards struct {
	ClobRewards           []ClobRewards           `json:"clobRewards,omitempty"`
	RewardsMinSize        *bindings.DecimalString `json:"rewardsMinSize,omitempty"`
	RewardsMaxSpread      *float64                `json:"rewardsMaxSpread,omitempty"`
	HoldingRewardsEnabled *bool                   `json:"holdingRewardsEnabled,omitempty"`
}

// MarketSportsMetadata holds sports-specific metadata of a normalized Market.
type MarketSportsMetadata struct {
	SportsMarketType *string                     `json:"sportsMarketType,omitempty"`
	Line             *float64                    `json:"line,omitempty"`
	GameId           *string                     `json:"gameId,omitempty"`
	GameStartTime    *bindings.IsoDateTimeString `json:"gameStartTime,omitempty"`
}

// MarketEvent is a normalized parent event reference on a Market.
type MarketEvent struct {
	Id    bindings.EventId `json:"id"`
	Slug  *string          `json:"slug"`
	Title *string          `json:"title"`
}

// MarketTag is a normalized tag entry on a Market.
type MarketTag struct {
	Id    bindings.TagId `json:"id"`
	Slug  *string        `json:"slug,omitempty"`
	Label *string        `json:"label,omitempty"`
}

// Market is the normalized binary market model.
type Market struct {
	Id             bindings.MarketId     `json:"id"`
	Version        *ProtocolVersion      `json:"version,omitempty"`
	Slug           *string               `json:"slug,omitempty"`
	ConditionId    *bindings.ConditionId `json:"conditionId"`
	Question       *string               `json:"question,omitempty"`
	GroupItemTitle *string               `json:"groupItemTitle,omitempty"`
	Description    *string               `json:"description,omitempty"`
	Category       *string               `json:"category,omitempty"`
	Image          *string               `json:"image,omitempty"`
	Icon           *string               `json:"icon,omitempty"`
	State          MarketState           `json:"state"`
	Outcomes       MarketOutcomes        `json:"outcomes"`
	Metrics        MarketMetrics         `json:"metrics"`
	Prices         MarketPrices          `json:"prices"`
	Trading        MarketTrading         `json:"trading"`
	Resolution     MarketResolution      `json:"resolution"`
	Rewards        MarketRewards         `json:"rewards"`
	Sports         MarketSportsMetadata  `json:"sports"`
	Instrument     *MarketInstrument     `json:"instrument,omitempty"`
	Events         []MarketEvent         `json:"events"`
	Tags           []MarketTag           `json:"tags"`
	// PositionIds is deprecated; use the PositionId on each outcome.
	PositionIds []bindings.PositionId `json:"positionIds"`
	// Raw preserves the full decoded GammaMarket wire payload for callers needing raw fields.
	Raw *GammaMarket `json:"-"`
}

// GammaMarket represents the raw Gamma market wire model (GammaMarketSchema).
type GammaMarket struct {
	Id                           bindings.MarketId               `json:"id"`
	Version                      *ProtocolVersion                `json:"version,omitempty"`
	OnchainEventId               *string                         `json:"onchainEventId,omitempty"`
	RequestId                    *bindings.ResolutionRequestId   `json:"requestId,omitempty"`
	ResolutionStatus             *MarketResolutionStatus         `json:"resolutionStatus,omitempty"`
	Question                     *string                         `json:"question,omitempty"`
	ConditionId                  *bindings.ConditionId           `json:"conditionId"`
	Slug                         *string                         `json:"slug,omitempty"`
	TwitterCardImage             *string                         `json:"twitterCardImage,omitempty"`
	ResolutionSource             *string                         `json:"resolutionSource,omitempty"`
	EndDate                      *bindings.IsoDateTimeString     `json:"endDate,omitempty"`
	Category                     *string                         `json:"category,omitempty"`
	Liquidity                    *bindings.DecimalString         `json:"liquidity,omitempty"`
	SponsorName                  *string                         `json:"sponsorName,omitempty"`
	SponsorImage                 *string                         `json:"sponsorImage,omitempty"`
	StartDate                    *bindings.IsoDateTimeString     `json:"startDate,omitempty"`
	XAxisValue                   *string                         `json:"xAxisValue,omitempty"`
	YAxisValue                   *string                         `json:"yAxisValue,omitempty"`
	DenominationToken            *string                         `json:"denominationToken,omitempty"`
	Fee                          *bindings.DecimalString         `json:"fee,omitempty"`
	Image                        *string                         `json:"image,omitempty"`
	Icon                         *string                         `json:"icon,omitempty"`
	LowerBound                   *bindings.DecimalString         `json:"lowerBound,omitempty"`
	UpperBound                   *bindings.DecimalString         `json:"upperBound,omitempty"`
	Description                  *string                         `json:"description,omitempty"`
	Outcomes                     []string                        `json:"outcomes"`
	OutcomePrices                []bindings.DecimalString        `json:"outcomePrices"`
	Volume                       *bindings.DecimalString         `json:"volume,omitempty"`
	Active                       *bool                           `json:"active,omitempty"`
	MarketType                   *string                         `json:"marketType,omitempty"`
	FormatType                   *string                         `json:"formatType,omitempty"`
	LowerBoundDate               *bindings.IsoCalendarDateString `json:"lowerBoundDate,omitempty"`
	UpperBoundDate               *bindings.IsoCalendarDateString `json:"upperBoundDate,omitempty"`
	Closed                       *bool                           `json:"closed,omitempty"`
	CreatedBy                    *int64                          `json:"createdBy,omitempty"`
	UpdatedBy                    *int64                          `json:"updatedBy,omitempty"`
	CreatedAt                    *bindings.IsoDateTimeString     `json:"createdAt,omitempty"`
	UpdatedAt                    *bindings.IsoDateTimeString     `json:"updatedAt,omitempty"`
	ClosedTime                   *bindings.IsoDateTimeString     `json:"closedTime,omitempty"`
	WideFormat                   *bool                           `json:"wideFormat,omitempty"`
	New                          *bool                           `json:"new,omitempty"`
	SentDiscord                  *bool                           `json:"sentDiscord,omitempty"`
	MailchimpTag                 *string                         `json:"mailchimpTag,omitempty"`
	Featured                     *bool                           `json:"featured,omitempty"`
	SubmittedBy                  *string                         `json:"submitted_by,omitempty"`
	Subcategory                  *string                         `json:"subcategory,omitempty"`
	CategoryMailchimpTag         *string                         `json:"categoryMailchimpTag,omitempty"`
	TwitterCardLocation          *string                         `json:"twitterCardLocation,omitempty"`
	TwitterCardLastRefreshed     *bindings.IsoDateTimeString     `json:"twitterCardLastRefreshed,omitempty"`
	TwitterCardLastValidated     *bindings.IsoDateTimeString     `json:"twitterCardLastValidated,omitempty"`
	Archived                     *bool                           `json:"archived,omitempty"`
	ResolvedBy                   *bindings.EvmAddress            `json:"resolvedBy"`
	Restricted                   *bool                           `json:"restricted,omitempty"`
	MarketGroup                  *int64                          `json:"marketGroup,omitempty"`
	GroupItemTitle               *string                         `json:"groupItemTitle,omitempty"`
	GroupItemThreshold           *bindings.DecimalString         `json:"groupItemThreshold,omitempty"`
	QuestionID                   *bindings.QuestionId            `json:"questionID"`
	UmaEndDate                   *bindings.MixedDateTimeString   `json:"umaEndDate,omitempty"`
	EnableOrderBook              *bool                           `json:"enableOrderBook,omitempty"`
	OrderPriceMinTickSize        *bindings.TickSizeValue         `json:"orderPriceMinTickSize,omitempty"`
	OrderMinSize                 *bindings.DecimalString         `json:"orderMinSize,omitempty"`
	UmaResolutionStatus          *UmaResolutionStatus            `json:"umaResolutionStatus"`
	CurationOrder                *int64                          `json:"curationOrder,omitempty"`
	VolumeNum                    *bindings.DecimalString         `json:"volumeNum,omitempty"`
	LiquidityNum                 *bindings.DecimalString         `json:"liquidityNum,omitempty"`
	EndDateIso                   *bindings.IsoCalendarDateString `json:"endDateIso,omitempty"`
	StartDateIso                 *bindings.IsoCalendarDateString `json:"startDateIso,omitempty"`
	UmaEndDateIso                *bindings.IsoCalendarDateString `json:"umaEndDateIso,omitempty"`
	HasReviewedDates             *bool                           `json:"hasReviewedDates,omitempty"`
	ReadyForCron                 *bool                           `json:"readyForCron,omitempty"`
	CommentsEnabled              *bool                           `json:"commentsEnabled,omitempty"`
	Volume24hr                   *bindings.DecimalString         `json:"volume24hr,omitempty"`
	Volume1wk                    *bindings.DecimalString         `json:"volume1wk,omitempty"`
	Volume1mo                    *bindings.DecimalString         `json:"volume1mo,omitempty"`
	Volume1yr                    *bindings.DecimalString         `json:"volume1yr,omitempty"`
	GameStartTime                *bindings.IsoDateTimeString     `json:"gameStartTime,omitempty"`
	SecondsDelay                 *int64                          `json:"secondsDelay,omitempty"`
	TakerDelayMs                 *int64                          `json:"takerDelayMs,omitempty"`
	ClobTokenIds                 []bindings.TokenId              `json:"clobTokenIds"`
	ComboStatus                  *ComboStatus                    `json:"comboStatus,omitempty"`
	PositionIds                  []bindings.PositionId           `json:"positionIds"`
	DisqusThread                 *string                         `json:"disqusThread,omitempty"`
	ShortOutcomes                *string                         `json:"shortOutcomes,omitempty"`
	TeamAID                      *string                         `json:"teamAID,omitempty"`
	TeamBID                      *string                         `json:"teamBID,omitempty"`
	UmaBond                      *bindings.DecimalString         `json:"umaBond,omitempty"`
	UmaReward                    *bindings.DecimalString         `json:"umaReward,omitempty"`
	Volume24hrClob               *bindings.DecimalString         `json:"volume24hrClob,omitempty"`
	Volume1wkClob                *bindings.DecimalString         `json:"volume1wkClob,omitempty"`
	Volume1moClob                *bindings.DecimalString         `json:"volume1moClob,omitempty"`
	Volume1yrClob                *bindings.DecimalString         `json:"volume1yrClob,omitempty"`
	VolumeClob                   *bindings.DecimalString         `json:"volumeClob,omitempty"`
	LiquidityClob                *bindings.DecimalString         `json:"liquidityClob,omitempty"`
	MakerBaseFee                 *float64                        `json:"makerBaseFee,omitempty"`
	TakerBaseFee                 *float64                        `json:"takerBaseFee,omitempty"`
	CustomLiveness               *int64                          `json:"customLiveness,omitempty"`
	AcceptingOrders              *bool                           `json:"acceptingOrders,omitempty"`
	NegRisk                      *bool                           `json:"negRisk,omitempty"`
	NegRiskMarketID              *string                         `json:"negRiskMarketID,omitempty"`
	NegRiskRequestID             *bindings.ResolutionRequestId   `json:"negRiskRequestID"`
	NotificationsEnabled         *bool                           `json:"notificationsEnabled,omitempty"`
	Score                        *int64                          `json:"score,omitempty"`
	ImageOptimized               *ImageOptimization              `json:"imageOptimized,omitempty"`
	IconOptimized                *ImageOptimization              `json:"iconOptimized,omitempty"`
	Events                       []GammaMarketEvent              `json:"events,omitempty"`
	Categories                   []any                           `json:"categories,omitempty"`
	Markets                      []RelatedMarket                 `json:"markets,omitempty"`
	Creator                      *string                         `json:"creator,omitempty"`
	Ready                        *bool                           `json:"ready,omitempty"`
	Funded                       *bool                           `json:"funded,omitempty"`
	PastSlugs                    *string                         `json:"pastSlugs,omitempty"`
	ReadyTimestamp               *bindings.IsoDateTimeString     `json:"readyTimestamp,omitempty"`
	FundedTimestamp              *bindings.IsoDateTimeString     `json:"fundedTimestamp,omitempty"`
	AcceptingOrdersTimestamp     *bindings.IsoDateTimeString     `json:"acceptingOrdersTimestamp,omitempty"`
	Tags                         []TagReference                  `json:"tags,omitempty"`
	Cyom                         *bool                           `json:"cyom,omitempty"`
	Competitive                  *float64                        `json:"competitive,omitempty"`
	Approved                     *bool                           `json:"approved,omitempty"`
	ClobRewards                  []ClobRewards                   `json:"clobRewards,omitempty"`
	RewardsMinSize               *bindings.DecimalString         `json:"rewardsMinSize,omitempty"`
	RewardsMaxSpread             *float64                        `json:"rewardsMaxSpread,omitempty"`
	Spread                       *bindings.DecimalString         `json:"spread,omitempty"`
	AutomaticallyResolved        *bool                           `json:"automaticallyResolved,omitempty"`
	OneDayPriceChange            *bindings.DecimalString         `json:"oneDayPriceChange,omitempty"`
	OneHourPriceChange           *bindings.DecimalString         `json:"oneHourPriceChange,omitempty"`
	OneWeekPriceChange           *bindings.DecimalString         `json:"oneWeekPriceChange,omitempty"`
	OneMonthPriceChange          *bindings.DecimalString         `json:"oneMonthPriceChange,omitempty"`
	OneYearPriceChange           *bindings.DecimalString         `json:"oneYearPriceChange,omitempty"`
	LastTradePrice               *bindings.DecimalString         `json:"lastTradePrice,omitempty"`
	BestBid                      *bindings.DecimalString         `json:"bestBid,omitempty"`
	BestAsk                      *bindings.DecimalString         `json:"bestAsk,omitempty"`
	AutomaticallyActive          *bool                           `json:"automaticallyActive,omitempty"`
	ClearBookOnStart             *bool                           `json:"clearBookOnStart,omitempty"`
	ChartColor                   *string                         `json:"chartColor,omitempty"`
	SeriesColor                  *string                         `json:"seriesColor,omitempty"`
	ShowGmpSeries                *bool                           `json:"showGmpSeries,omitempty"`
	ShowGmpOutcome               *bool                           `json:"showGmpOutcome,omitempty"`
	ManualActivation             *bool                           `json:"manualActivation,omitempty"`
	NegRiskOther                 *bool                           `json:"negRiskOther,omitempty"`
	GameId                       *string                         `json:"gameId,omitempty"`
	GroupItemRange               *string                         `json:"groupItemRange,omitempty"`
	SportsMarketType             *string                         `json:"sportsMarketType,omitempty"`
	Line                         *float64                        `json:"line,omitempty"`
	UmaResolutionStatuses        *string                         `json:"umaResolutionStatuses,omitempty"`
	PendingDeployment            *bool                           `json:"pendingDeployment,omitempty"`
	Deploying                    *bool                           `json:"deploying,omitempty"`
	DeployingTimestamp           *bindings.IsoDateTimeString     `json:"deployingTimestamp,omitempty"`
	ScheduledDeploymentTimestamp *bindings.IsoDateTimeString     `json:"scheduledDeploymentTimestamp,omitempty"`
	RfqEnabled                   *bool                           `json:"rfqEnabled,omitempty"`
	EventStartTime               *bindings.IsoDateTimeString     `json:"eventStartTime,omitempty"`
	InternalUsers                []InternalUser                  `json:"internalUsers,omitempty"`
	HoldingRewardsEnabled        *bool                           `json:"holdingRewardsEnabled,omitempty"`
	FeesEnabled                  *bool                           `json:"feesEnabled,omitempty"`
	MakerRebatesFeeShareBps      *float64                        `json:"makerRebatesFeeShareBps,omitempty"`
	FeeType                      *string                         `json:"feeType,omitempty"`
	FeeSchedule                  *FeeSchedule                    `json:"feeSchedule,omitempty"`
	InstrumentKind               *MarketInstrumentKind           `json:"instrumentKind,omitempty"`
	InstrumentIndex              *int64                          `json:"instrumentIndex,omitempty"`
}

// ListMarketsResponse is a list of normalized binary markets.
type ListMarketsResponse = []Market

// ListMarketsKeysetResponse is a keyset-paginated list of normalized binary markets.
type ListMarketsKeysetResponse struct {
	Items      []Market                   `json:"items"`
	NextCursor *bindings.PaginationCursor `json:"nextCursor,omitempty"`
}

// FetchMarketTagsResponse is a list of TagReference items.
type FetchMarketTagsResponse = []TagReference

// parseJSONEncodedStringSlice handles Gamma fields serialized either as a JSON-encoded string
// (`"[\"Yes\",\"No\"]"`) or as a direct JSON string array (`["Yes","No"]`), returning [] on null/absent.
func parseJSONEncodedStringSlice(raw map[string]json.RawMessage, field string) ([]string, error) {
	v, ok := raw[field]
	if !ok || isNullOrEmpty(v) {
		return []string{}, nil
	}
	trimmed := bytes.TrimSpace(v)
	if trimmed[0] == '"' {
		var inner string
		if err := json.Unmarshal(trimmed, &inner); err != nil {
			return nil, fmt.Errorf("field %s: %w", field, err)
		}
		trimmed = bytes.TrimSpace([]byte(inner))
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			return []string{}, nil
		}
	}
	var list []string
	if err := json.Unmarshal(trimmed, &list); err != nil {
		return nil, fmt.Errorf("field %s: expected string array: %w", field, err)
	}
	if list == nil {
		return []string{}, nil
	}
	return list, nil
}

// ParseGammaMarket decodes and validates a raw Gamma market wire JSON payload.
func ParseGammaMarket(data []byte) (GammaMarket, error) {
	raw, err := decodeObject(data, "gamma market")
	if err != nil {
		return GammaMarket{}, err
	}

	idStr, err := reqString(raw, "id")
	if err != nil {
		return GammaMarket{}, fmt.Errorf("gamma market: %w", err)
	}
	m := GammaMarket{Id: bindings.ToMarketId(idStr)}

	if vStr, err := optString(raw, "version"); err != nil {
		return GammaMarket{}, err
	} else if vStr != nil {
		pv, err := ParseProtocolVersion(*vStr)
		if err != nil {
			return GammaMarket{}, fmt.Errorf("gamma market: version: %w", err)
		}
		m.Version = &pv
	}

	if oeStr, err := optString(raw, "onchainEventId"); err != nil {
		return GammaMarket{}, err
	} else if oeStr != nil && *oeStr != "" {
		validated, err := ParseOnchainEventId(*oeStr)
		if err != nil {
			return GammaMarket{}, fmt.Errorf("gamma market: onchainEventId: %w", err)
		}
		m.OnchainEventId = &validated
	}

	if reqStr, err := optString(raw, "requestId"); err != nil {
		return GammaMarket{}, err
	} else if reqStr != nil && *reqStr != "" {
		validated, err := ParseV2RequestId(*reqStr)
		if err != nil {
			return GammaMarket{}, fmt.Errorf("gamma market: requestId: %w", err)
		}
		m.RequestId = &validated
	}

	if rsStr, err := optString(raw, "resolutionStatus"); err != nil {
		return GammaMarket{}, err
	} else if rsStr != nil && *rsStr != "" {
		rs, err := ParseMarketResolutionStatus(*rsStr)
		if err != nil {
			return GammaMarket{}, fmt.Errorf("gamma market: resolutionStatus: %w", err)
		}
		m.ResolutionStatus = &rs
	}

	if m.Question, err = optString(raw, "question"); err != nil {
		return GammaMarket{}, err
	}

	if cidStr, err := optString(raw, "conditionId"); err != nil {
		return GammaMarket{}, err
	} else if cidStr != nil && *cidStr != "" {
		cid, err := bindings.ParseConditionIdResponse(*cidStr)
		if err != nil {
			return GammaMarket{}, fmt.Errorf("gamma market: conditionId: %w", err)
		}
		m.ConditionId = &cid
	}

	if m.Slug, err = optString(raw, "slug"); err != nil {
		return GammaMarket{}, err
	}
	if m.TwitterCardImage, err = optString(raw, "twitterCardImage"); err != nil {
		return GammaMarket{}, err
	}
	if m.ResolutionSource, err = optString(raw, "resolutionSource"); err != nil {
		return GammaMarket{}, err
	}
	if m.EndDate, err = optIsoDateTime(raw, "endDate"); err != nil {
		return GammaMarket{}, err
	}
	if m.Category, err = optString(raw, "category"); err != nil {
		return GammaMarket{}, err
	}
	if m.Liquidity, err = optDecimalString(raw, "liquidity"); err != nil {
		return GammaMarket{}, err
	}
	if m.SponsorName, err = optString(raw, "sponsorName"); err != nil {
		return GammaMarket{}, err
	}
	if m.SponsorImage, err = optString(raw, "sponsorImage"); err != nil {
		return GammaMarket{}, err
	}
	if m.StartDate, err = optIsoDateTime(raw, "startDate"); err != nil {
		return GammaMarket{}, err
	}
	if m.XAxisValue, err = optString(raw, "xAxisValue"); err != nil {
		return GammaMarket{}, err
	}
	if m.YAxisValue, err = optString(raw, "yAxisValue"); err != nil {
		return GammaMarket{}, err
	}
	if m.DenominationToken, err = optString(raw, "denominationToken"); err != nil {
		return GammaMarket{}, err
	}
	if m.Fee, err = optDecimalString(raw, "fee"); err != nil {
		return GammaMarket{}, err
	}
	if m.Image, err = optString(raw, "image"); err != nil {
		return GammaMarket{}, err
	}
	if m.Icon, err = optString(raw, "icon"); err != nil {
		return GammaMarket{}, err
	}
	if m.LowerBound, err = optDecimalString(raw, "lowerBound"); err != nil {
		return GammaMarket{}, err
	}
	if m.UpperBound, err = optDecimalString(raw, "upperBound"); err != nil {
		return GammaMarket{}, err
	}
	if m.Description, err = optString(raw, "description"); err != nil {
		return GammaMarket{}, err
	}

	if m.Outcomes, err = parseJSONEncodedStringSlice(raw, "outcomes"); err != nil {
		return GammaMarket{}, err
	}
	rawPrices, err := parseJSONEncodedStringSlice(raw, "outcomePrices")
	if err != nil {
		return GammaMarket{}, err
	}
	m.OutcomePrices = make([]bindings.DecimalString, len(rawPrices))
	for i, p := range rawPrices {
		m.OutcomePrices[i] = bindings.ToDecimalString(p)
	}

	if m.Volume, err = optDecimalString(raw, "volume"); err != nil {
		return GammaMarket{}, err
	}
	if m.Active, err = optBool(raw, "active"); err != nil {
		return GammaMarket{}, err
	}
	if m.MarketType, err = optString(raw, "marketType"); err != nil {
		return GammaMarket{}, err
	}
	if m.FormatType, err = optString(raw, "formatType"); err != nil {
		return GammaMarket{}, err
	}
	if m.LowerBoundDate, err = optIsoCalendarDate(raw, "lowerBoundDate"); err != nil {
		return GammaMarket{}, err
	}
	if m.UpperBoundDate, err = optIsoCalendarDate(raw, "upperBoundDate"); err != nil {
		return GammaMarket{}, err
	}
	if m.Closed, err = optBool(raw, "closed"); err != nil {
		return GammaMarket{}, err
	}
	if m.CreatedBy, err = optInt64(raw, "createdBy"); err != nil {
		return GammaMarket{}, err
	}
	if m.UpdatedBy, err = optInt64(raw, "updatedBy"); err != nil {
		return GammaMarket{}, err
	}
	if m.CreatedAt, err = optIsoDateTime(raw, "createdAt"); err != nil {
		return GammaMarket{}, err
	}
	if m.UpdatedAt, err = optIsoDateTime(raw, "updatedAt"); err != nil {
		return GammaMarket{}, err
	}
	if m.ClosedTime, err = optIsoDateTime(raw, "closedTime"); err != nil {
		return GammaMarket{}, err
	}
	if m.WideFormat, err = optBool(raw, "wideFormat"); err != nil {
		return GammaMarket{}, err
	}
	if m.New, err = optBool(raw, "new"); err != nil {
		return GammaMarket{}, err
	}
	if m.SentDiscord, err = optBool(raw, "sentDiscord"); err != nil {
		return GammaMarket{}, err
	}
	if m.MailchimpTag, err = optString(raw, "mailchimpTag"); err != nil {
		return GammaMarket{}, err
	}
	if m.Featured, err = optBool(raw, "featured"); err != nil {
		return GammaMarket{}, err
	}
	if m.SubmittedBy, err = optString(raw, "submitted_by"); err != nil {
		return GammaMarket{}, err
	}
	if m.Subcategory, err = optString(raw, "subcategory"); err != nil {
		return GammaMarket{}, err
	}
	if m.CategoryMailchimpTag, err = optString(raw, "categoryMailchimpTag"); err != nil {
		return GammaMarket{}, err
	}
	if m.TwitterCardLocation, err = optString(raw, "twitterCardLocation"); err != nil {
		return GammaMarket{}, err
	}
	if m.TwitterCardLastRefreshed, err = optIsoDateTime(raw, "twitterCardLastRefreshed"); err != nil {
		return GammaMarket{}, err
	}
	if m.TwitterCardLastValidated, err = optIsoDateTime(raw, "twitterCardLastValidated"); err != nil {
		return GammaMarket{}, err
	}
	if m.Archived, err = optBool(raw, "archived"); err != nil {
		return GammaMarket{}, err
	}

	if rbStr, err := optString(raw, "resolvedBy"); err != nil {
		return GammaMarket{}, err
	} else if rbStr != nil && *rbStr != "" {
		addr, err := bindings.ParseEvmAddress(*rbStr)
		if err != nil {
			return GammaMarket{}, fmt.Errorf("gamma market: resolvedBy: %w", err)
		}
		m.ResolvedBy = &addr
	}

	if m.Restricted, err = optBool(raw, "restricted"); err != nil {
		return GammaMarket{}, err
	}
	if m.MarketGroup, err = optInt64(raw, "marketGroup"); err != nil {
		return GammaMarket{}, err
	}
	if m.GroupItemTitle, err = optString(raw, "groupItemTitle"); err != nil {
		return GammaMarket{}, err
	}
	if m.GroupItemThreshold, err = optDecimalString(raw, "groupItemThreshold"); err != nil {
		return GammaMarket{}, err
	}

	if qidStr, err := optString(raw, "questionID"); err != nil {
		return GammaMarket{}, err
	} else if qidStr != nil && *qidStr != "" {
		qid, err := bindings.ParseQuestionId(*qidStr)
		if err != nil {
			return GammaMarket{}, fmt.Errorf("gamma market: questionID: %w", err)
		}
		m.QuestionID = &qid
	}

	if m.UmaEndDate, err = optMixedDateTime(raw, "umaEndDate"); err != nil {
		return GammaMarket{}, err
	}
	if m.EnableOrderBook, err = optBool(raw, "enableOrderBook"); err != nil {
		return GammaMarket{}, err
	}
	if tsRaw, ok := raw["orderPriceMinTickSize"]; ok && !isNullOrEmpty(tsRaw) {
		var ts bindings.TickSizeValue
		if err := json.Unmarshal(tsRaw, &ts); err != nil {
			return GammaMarket{}, fmt.Errorf("gamma market: orderPriceMinTickSize: %w", err)
		}
		m.OrderPriceMinTickSize = &ts
	}
	if m.OrderMinSize, err = optDecimalish(raw, "orderMinSize"); err != nil {
		return GammaMarket{}, err
	}

	if umaStr, err := optString(raw, "umaResolutionStatus"); err != nil {
		return GammaMarket{}, err
	} else if umaStr != nil && *umaStr != "" {
		urs, err := ParseUmaResolutionStatus(*umaStr)
		if err != nil {
			return GammaMarket{}, fmt.Errorf("gamma market: umaResolutionStatus: %w", err)
		}
		m.UmaResolutionStatus = &urs
	}

	if m.CurationOrder, err = optInt64(raw, "curationOrder"); err != nil {
		return GammaMarket{}, err
	}
	if m.VolumeNum, err = optDecimalish(raw, "volumeNum"); err != nil {
		return GammaMarket{}, err
	}
	if m.LiquidityNum, err = optDecimalish(raw, "liquidityNum"); err != nil {
		return GammaMarket{}, err
	}
	if m.EndDateIso, err = optIsoCalendarDate(raw, "endDateIso"); err != nil {
		return GammaMarket{}, err
	}
	if m.StartDateIso, err = optIsoCalendarDate(raw, "startDateIso"); err != nil {
		return GammaMarket{}, err
	}
	if m.UmaEndDateIso, err = optIsoCalendarDate(raw, "umaEndDateIso"); err != nil {
		return GammaMarket{}, err
	}
	if m.HasReviewedDates, err = optBool(raw, "hasReviewedDates"); err != nil {
		return GammaMarket{}, err
	}
	if m.ReadyForCron, err = optBool(raw, "readyForCron"); err != nil {
		return GammaMarket{}, err
	}
	if m.CommentsEnabled, err = optBool(raw, "commentsEnabled"); err != nil {
		return GammaMarket{}, err
	}
	if m.Volume24hr, err = optDecimalish(raw, "volume24hr"); err != nil {
		return GammaMarket{}, err
	}
	if m.Volume1wk, err = optDecimalish(raw, "volume1wk"); err != nil {
		return GammaMarket{}, err
	}
	if m.Volume1mo, err = optDecimalish(raw, "volume1mo"); err != nil {
		return GammaMarket{}, err
	}
	if m.Volume1yr, err = optDecimalish(raw, "volume1yr"); err != nil {
		return GammaMarket{}, err
	}
	if m.GameStartTime, err = optIsoDateTime(raw, "gameStartTime"); err != nil {
		return GammaMarket{}, err
	}
	if m.SecondsDelay, err = optInt64(raw, "secondsDelay"); err != nil {
		return GammaMarket{}, err
	}
	if m.TakerDelayMs, err = optInt64(raw, "takerDelayMs"); err != nil {
		return GammaMarket{}, err
	}

	rawTokens, err := parseJSONEncodedStringSlice(raw, "clobTokenIds")
	if err != nil {
		return GammaMarket{}, err
	}
	m.ClobTokenIds = make([]bindings.TokenId, len(rawTokens))
	for i, tid := range rawTokens {
		m.ClobTokenIds[i] = bindings.ToTokenId(tid)
	}

	if csStr, err := optString(raw, "comboStatus"); err != nil {
		return GammaMarket{}, err
	} else if csStr != nil {
		cs := ComboStatus(*csStr)
		m.ComboStatus = &cs
	}

	rawPosIDs, err := parseJSONEncodedStringSlice(raw, "positionIds")
	if err != nil {
		return GammaMarket{}, err
	}
	m.PositionIds = make([]bindings.PositionId, len(rawPosIDs))
	for i, pid := range rawPosIDs {
		m.PositionIds[i] = bindings.ToPositionId(pid)
	}

	if m.DisqusThread, err = optString(raw, "disqusThread"); err != nil {
		return GammaMarket{}, err
	}
	if m.ShortOutcomes, err = optString(raw, "shortOutcomes"); err != nil {
		return GammaMarket{}, err
	}
	if m.TeamAID, err = optString(raw, "teamAID"); err != nil {
		return GammaMarket{}, err
	}
	if m.TeamBID, err = optString(raw, "teamBID"); err != nil {
		return GammaMarket{}, err
	}
	if m.UmaBond, err = optDecimalString(raw, "umaBond"); err != nil {
		return GammaMarket{}, err
	}
	if m.UmaReward, err = optDecimalString(raw, "umaReward"); err != nil {
		return GammaMarket{}, err
	}
	if m.Volume24hrClob, err = optDecimalish(raw, "volume24hrClob"); err != nil {
		return GammaMarket{}, err
	}
	if m.Volume1wkClob, err = optDecimalish(raw, "volume1wkClob"); err != nil {
		return GammaMarket{}, err
	}
	if m.Volume1moClob, err = optDecimalish(raw, "volume1moClob"); err != nil {
		return GammaMarket{}, err
	}
	if m.Volume1yrClob, err = optDecimalish(raw, "volume1yrClob"); err != nil {
		return GammaMarket{}, err
	}
	if m.VolumeClob, err = optDecimalish(raw, "volumeClob"); err != nil {
		return GammaMarket{}, err
	}
	if m.LiquidityClob, err = optDecimalish(raw, "liquidityClob"); err != nil {
		return GammaMarket{}, err
	}
	if m.MakerBaseFee, err = optFloat(raw, "makerBaseFee"); err != nil {
		return GammaMarket{}, err
	}
	if m.TakerBaseFee, err = optFloat(raw, "takerBaseFee"); err != nil {
		return GammaMarket{}, err
	}
	if m.CustomLiveness, err = optInt64(raw, "customLiveness"); err != nil {
		return GammaMarket{}, err
	}
	if m.AcceptingOrders, err = optBool(raw, "acceptingOrders"); err != nil {
		return GammaMarket{}, err
	}
	if m.NegRisk, err = optBool(raw, "negRisk"); err != nil {
		return GammaMarket{}, err
	}
	if m.NegRiskMarketID, err = optString(raw, "negRiskMarketID"); err != nil {
		return GammaMarket{}, err
	}

	if nrReqStr, err := optString(raw, "negRiskRequestID"); err != nil {
		return GammaMarket{}, err
	} else if nrReqStr != nil && *nrReqStr != "" {
		rr, err := bindings.ToResolutionRequestId(*nrReqStr)
		if err != nil {
			return GammaMarket{}, fmt.Errorf("gamma market: negRiskRequestID: %w", err)
		}
		m.NegRiskRequestID = &rr
	}

	if m.NotificationsEnabled, err = optBool(raw, "notificationsEnabled"); err != nil {
		return GammaMarket{}, err
	}
	if m.Score, err = optInt64(raw, "score"); err != nil {
		return GammaMarket{}, err
	}
	if m.ImageOptimized, err = parseOptObject(raw, "imageOptimized", ParseImageOptimization); err != nil {
		return GammaMarket{}, err
	}
	if m.IconOptimized, err = parseOptObject(raw, "iconOptimized", ParseImageOptimization); err != nil {
		return GammaMarket{}, err
	}
	if m.Events, err = parseSlice(raw, "events", parseGammaMarketEvent); err != nil {
		return GammaMarket{}, err
	}
	if catsRaw, ok := raw["categories"]; ok && !isNullOrEmpty(catsRaw) {
		var cats []any
		if err := json.Unmarshal(catsRaw, &cats); err != nil {
			return GammaMarket{}, fmt.Errorf("gamma market: categories: %w", err)
		}
		m.Categories = cats
	}
	if m.Markets, err = parseSlice(raw, "markets", ParseRelatedMarket); err != nil {
		return GammaMarket{}, err
	}
	if m.Creator, err = optString(raw, "creator"); err != nil {
		return GammaMarket{}, err
	}
	if m.Ready, err = optBool(raw, "ready"); err != nil {
		return GammaMarket{}, err
	}
	if m.Funded, err = optBool(raw, "funded"); err != nil {
		return GammaMarket{}, err
	}
	if m.PastSlugs, err = optString(raw, "pastSlugs"); err != nil {
		return GammaMarket{}, err
	}
	if m.ReadyTimestamp, err = optIsoDateTime(raw, "readyTimestamp"); err != nil {
		return GammaMarket{}, err
	}
	if m.FundedTimestamp, err = optIsoDateTime(raw, "fundedTimestamp"); err != nil {
		return GammaMarket{}, err
	}
	if m.AcceptingOrdersTimestamp, err = optIsoDateTime(raw, "acceptingOrdersTimestamp"); err != nil {
		return GammaMarket{}, err
	}
	if m.Tags, err = parseSlice(raw, "tags", ParseTagReference); err != nil {
		return GammaMarket{}, err
	}
	if m.Cyom, err = optBool(raw, "cyom"); err != nil {
		return GammaMarket{}, err
	}
	if m.Competitive, err = optFloat(raw, "competitive"); err != nil {
		return GammaMarket{}, err
	}
	if m.Approved, err = optBool(raw, "approved"); err != nil {
		return GammaMarket{}, err
	}
	if m.ClobRewards, err = parseSlice(raw, "clobRewards", ParseClobRewards); err != nil {
		return GammaMarket{}, err
	}
	if m.RewardsMinSize, err = optDecimalish(raw, "rewardsMinSize"); err != nil {
		return GammaMarket{}, err
	}
	if m.RewardsMaxSpread, err = optFloat(raw, "rewardsMaxSpread"); err != nil {
		return GammaMarket{}, err
	}
	if m.Spread, err = optDecimalish(raw, "spread"); err != nil {
		return GammaMarket{}, err
	}
	if m.AutomaticallyResolved, err = optBool(raw, "automaticallyResolved"); err != nil {
		return GammaMarket{}, err
	}
	if m.OneDayPriceChange, err = optDecimalish(raw, "oneDayPriceChange"); err != nil {
		return GammaMarket{}, err
	}
	if m.OneHourPriceChange, err = optDecimalish(raw, "oneHourPriceChange"); err != nil {
		return GammaMarket{}, err
	}
	if m.OneWeekPriceChange, err = optDecimalish(raw, "oneWeekPriceChange"); err != nil {
		return GammaMarket{}, err
	}
	if m.OneMonthPriceChange, err = optDecimalish(raw, "oneMonthPriceChange"); err != nil {
		return GammaMarket{}, err
	}
	if m.OneYearPriceChange, err = optDecimalish(raw, "oneYearPriceChange"); err != nil {
		return GammaMarket{}, err
	}
	if m.LastTradePrice, err = optDecimalish(raw, "lastTradePrice"); err != nil {
		return GammaMarket{}, err
	}
	if m.BestBid, err = optDecimalish(raw, "bestBid"); err != nil {
		return GammaMarket{}, err
	}
	if m.BestAsk, err = optDecimalish(raw, "bestAsk"); err != nil {
		return GammaMarket{}, err
	}
	if m.AutomaticallyActive, err = optBool(raw, "automaticallyActive"); err != nil {
		return GammaMarket{}, err
	}
	if m.ClearBookOnStart, err = optBool(raw, "clearBookOnStart"); err != nil {
		return GammaMarket{}, err
	}
	if m.ChartColor, err = optString(raw, "chartColor"); err != nil {
		return GammaMarket{}, err
	}
	if m.SeriesColor, err = optString(raw, "seriesColor"); err != nil {
		return GammaMarket{}, err
	}
	if m.ShowGmpSeries, err = optBool(raw, "showGmpSeries"); err != nil {
		return GammaMarket{}, err
	}
	if m.ShowGmpOutcome, err = optBool(raw, "showGmpOutcome"); err != nil {
		return GammaMarket{}, err
	}
	if m.ManualActivation, err = optBool(raw, "manualActivation"); err != nil {
		return GammaMarket{}, err
	}
	if m.NegRiskOther, err = optBool(raw, "negRiskOther"); err != nil {
		return GammaMarket{}, err
	}
	if m.GameId, err = optString(raw, "gameId"); err != nil {
		return GammaMarket{}, err
	}
	if m.GroupItemRange, err = optString(raw, "groupItemRange"); err != nil {
		return GammaMarket{}, err
	}
	if m.SportsMarketType, err = optString(raw, "sportsMarketType"); err != nil {
		return GammaMarket{}, err
	}
	if m.Line, err = optFloat(raw, "line"); err != nil {
		return GammaMarket{}, err
	}
	if m.UmaResolutionStatuses, err = optString(raw, "umaResolutionStatuses"); err != nil {
		return GammaMarket{}, err
	}
	if m.PendingDeployment, err = optBool(raw, "pendingDeployment"); err != nil {
		return GammaMarket{}, err
	}
	if m.Deploying, err = optBool(raw, "deploying"); err != nil {
		return GammaMarket{}, err
	}
	if m.DeployingTimestamp, err = optIsoDateTime(raw, "deployingTimestamp"); err != nil {
		return GammaMarket{}, err
	}
	if m.ScheduledDeploymentTimestamp, err = optIsoDateTime(raw, "scheduledDeploymentTimestamp"); err != nil {
		return GammaMarket{}, err
	}
	if m.RfqEnabled, err = optBool(raw, "rfqEnabled"); err != nil {
		return GammaMarket{}, err
	}
	if m.EventStartTime, err = optIsoDateTime(raw, "eventStartTime"); err != nil {
		return GammaMarket{}, err
	}
	if m.InternalUsers, err = parseSlice(raw, "internalUsers", ParseInternalUser); err != nil {
		return GammaMarket{}, err
	}
	if m.HoldingRewardsEnabled, err = optBool(raw, "holdingRewardsEnabled"); err != nil {
		return GammaMarket{}, err
	}
	if m.FeesEnabled, err = optBool(raw, "feesEnabled"); err != nil {
		return GammaMarket{}, err
	}
	if m.MakerRebatesFeeShareBps, err = optFloat(raw, "makerRebatesFeeShareBps"); err != nil {
		return GammaMarket{}, err
	}
	if m.FeeType, err = optString(raw, "feeType"); err != nil {
		return GammaMarket{}, err
	}
	if m.FeeSchedule, err = parseOptObject(raw, "feeSchedule", ParseFeeSchedule); err != nil {
		return GammaMarket{}, err
	}

	if ikStr, err := optString(raw, "instrumentKind"); err != nil {
		return GammaMarket{}, err
	} else if ikStr != nil && *ikStr != "" {
		ik, err := ParseMarketInstrumentKind(*ikStr)
		if err != nil {
			return GammaMarket{}, fmt.Errorf("gamma market: instrumentKind: %w", err)
		}
		m.InstrumentKind = &ik
	}
	if m.InstrumentIndex, err = optInt64(raw, "instrumentIndex"); err != nil {
		return GammaMarket{}, err
	}

	return m, nil
}

// UnmarshalJSON decodes wire JSON into GammaMarket.
func (m *GammaMarket) UnmarshalJSON(data []byte) error {
	parsed, err := ParseGammaMarket(data)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// HasBinaryOutcomes reports whether market has exactly the two outcomes required by the binary Market model.
func HasBinaryOutcomes(market GammaMarket) bool {
	return len(market.Outcomes) == 2
}

// NormalizeMarket transforms a binary GammaMarket into a normalized Market.
// Returns an error if market does not have exactly two outcomes.
func NormalizeMarket(market GammaMarket) (Market, error) {
	outcomes, err := normalizeOutcomes(market)
	if err != nil {
		return Market{}, err
	}

	var instrument *MarketInstrument
	if market.InstrumentKind != nil && market.InstrumentIndex != nil {
		instrument = &MarketInstrument{
			Kind:  *market.InstrumentKind,
			Index: *market.InstrumentIndex,
		}
	}

	events := make([]MarketEvent, len(market.Events))
	for i, ev := range market.Events {
		events[i] = MarketEvent{
			Id:    ev.Id,
			Slug:  ev.Slug,
			Title: ev.Title,
		}
	}

	tags := make([]MarketTag, len(market.Tags))
	for i, tag := range market.Tags {
		tags[i] = MarketTag{
			Id:    tag.Id,
			Slug:  tag.Slug,
			Label: tag.Label,
		}
	}

	posIDs := market.PositionIds
	if posIDs == nil {
		posIDs = []bindings.PositionId{}
	}

	rawCopy := market
	return Market{
		Id:             market.Id,
		Version:        market.Version,
		Slug:           market.Slug,
		ConditionId:    market.ConditionId,
		Question:       market.Question,
		GroupItemTitle: market.GroupItemTitle,
		Description:    market.Description,
		Category:       market.Category,
		Image:          market.Image,
		Icon:           market.Icon,
		State: MarketState{
			Active:          market.Active,
			Closed:          market.Closed,
			Archived:        market.Archived,
			ComboStatus:     market.ComboStatus,
			AcceptingOrders: market.AcceptingOrders,
			EnableOrderBook: market.EnableOrderBook,
			NegRisk:         market.NegRisk,
			StartDate:       market.StartDate,
			EndDate:         market.EndDate,
			ClosedTime:      market.ClosedTime,
		},
		Outcomes: outcomes,
		Metrics: MarketMetrics{
			Volume:         market.Volume,
			VolumeNum:      market.VolumeNum,
			Volume24hr:     market.Volume24hr,
			Volume1wk:      market.Volume1wk,
			Volume1mo:      market.Volume1mo,
			Volume1yr:      market.Volume1yr,
			VolumeClob:     market.VolumeClob,
			Volume24hrClob: market.Volume24hrClob,
			Volume1wkClob:  market.Volume1wkClob,
			Volume1moClob:  market.Volume1moClob,
			Volume1yrClob:  market.Volume1yrClob,
			Liquidity:      market.Liquidity,
			LiquidityNum:   market.LiquidityNum,
			LiquidityClob:  market.LiquidityClob,
		},
		Prices: MarketPrices{
			BestBid:             market.BestBid,
			BestAsk:             market.BestAsk,
			LastTradePrice:      market.LastTradePrice,
			Spread:              market.Spread,
			OneHourPriceChange:  market.OneHourPriceChange,
			OneDayPriceChange:   market.OneDayPriceChange,
			OneWeekPriceChange:  market.OneWeekPriceChange,
			OneMonthPriceChange: market.OneMonthPriceChange,
			OneYearPriceChange:  market.OneYearPriceChange,
		},
		Trading: MarketTrading{
			MinimumOrderSize: market.OrderMinSize,
			MinimumTickSize:  market.OrderPriceMinTickSize,
			SecondsDelay:     market.SecondsDelay,
			TakerDelayMs:     market.TakerDelayMs,
			FeesEnabled:      market.FeesEnabled,
			FeeType:          market.FeeType,
			FeeSchedule:      market.FeeSchedule,
		},
		Resolution: MarketResolution{
			OnchainEventId:      market.OnchainEventId,
			RequestId:           market.RequestId,
			ResolutionStatus:    market.ResolutionStatus,
			QuestionId:          market.QuestionID,
			NegRiskRequestId:    market.NegRiskRequestID,
			UmaResolutionStatus: market.UmaResolutionStatus,
			Source:              market.ResolutionSource,
			ResolvedBy:          market.ResolvedBy,
		},
		Rewards: MarketRewards{
			ClobRewards:           market.ClobRewards,
			RewardsMinSize:        market.RewardsMinSize,
			RewardsMaxSpread:      market.RewardsMaxSpread,
			HoldingRewardsEnabled: market.HoldingRewardsEnabled,
		},
		Sports: MarketSportsMetadata{
			SportsMarketType: market.SportsMarketType,
			Line:             market.Line,
			GameId:           market.GameId,
			GameStartTime:    market.GameStartTime,
		},
		Instrument:  instrument,
		Events:      events,
		Tags:        tags,
		PositionIds: posIDs,
		Raw:         &rawCopy,
	}, nil
}

func normalizeOutcomes(market GammaMarket) (MarketOutcomes, error) {
	if !HasBinaryOutcomes(market) {
		return MarketOutcomes{}, fmt.Errorf("Expected binary market outcomes, received %d", len(market.Outcomes))
	}

	buildOutcome := func(idx int) MarketOutcome {
		var tokenID *bindings.TokenId
		if idx < len(market.ClobTokenIds) {
			t := market.ClobTokenIds[idx]
			tokenID = &t
		}
		var posID *bindings.PositionId
		if idx < len(market.PositionIds) {
			p := market.PositionIds[idx]
			posID = &p
		}
		var price *bindings.DecimalString
		if idx < len(market.OutcomePrices) {
			pr := market.OutcomePrices[idx]
			price = &pr
		}
		return MarketOutcome{
			Label:      market.Outcomes[idx],
			TokenId:    tokenID,
			PositionId: posID,
			Price:      price,
		}
	}

	return MarketOutcomes{
		Yes: buildOutcome(0),
		No:  buildOutcome(1),
	}, nil
}

// ParseMarket decodes a single Gamma market into a normalized binary Market.
// Returns an error if the market does not have exactly two outcomes.
func ParseMarket(data []byte) (Market, error) {
	gm, err := ParseGammaMarket(data)
	if err != nil {
		return Market{}, err
	}
	return NormalizeMarket(gm)
}

// UnmarshalJSON decodes wire JSON into Market via ParseMarket.
func (m *Market) UnmarshalJSON(data []byte) error {
	parsed, err := ParseMarket(data)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// parseSkippableMarket parses a GammaMarket and normalizes it if binary, or returns (nil, nil) if multi-outcome.
func parseSkippableMarket(data []byte) (*Market, error) {
	gm, err := ParseGammaMarket(data)
	if err != nil {
		return nil, err
	}
	if !HasBinaryOutcomes(gm) {
		return nil, nil
	}
	m, err := NormalizeMarket(gm)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// ParseListMarketsResponse decodes a JSON array of markets, omitting non-binary markets without failing.
func ParseListMarketsResponse(data []byte) (ListMarketsResponse, error) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil {
		return nil, fmt.Errorf("list markets response: %w", err)
	}
	if rawItems == nil {
		return nil, errors.New("list markets response: expected JSON array")
	}
	out := make(ListMarketsResponse, 0, len(rawItems))
	for i, item := range rawItems {
		m, err := parseSkippableMarket(item)
		if err != nil {
			return nil, fmt.Errorf("list markets response[%d]: %w", i, err)
		}
		if m != nil {
			out = append(out, *m)
		}
	}
	return out, nil
}

// ParseListMarketsKeysetResponse decodes a keyset-paginated markets response ({markets, next_cursor?}).
func ParseListMarketsKeysetResponse(data []byte) (ListMarketsKeysetResponse, error) {
	raw, err := decodeObject(data, "list markets keyset response")
	if err != nil {
		return ListMarketsKeysetResponse{}, err
	}

	marketsRaw, ok := raw["markets"]
	if !ok {
		return ListMarketsKeysetResponse{}, errors.New("list markets keyset response: missing required field markets")
	}
	items, err := ParseListMarketsResponse(marketsRaw)
	if err != nil {
		return ListMarketsKeysetResponse{}, fmt.Errorf("list markets keyset response: %w", err)
	}

	var nextCursor *bindings.PaginationCursor
	if cursorRaw, has := raw["next_cursor"]; has {
		var cursorStr string
		if err := json.Unmarshal(cursorRaw, &cursorStr); err != nil {
			return ListMarketsKeysetResponse{}, fmt.Errorf("list markets keyset response: next_cursor: %w", err)
		}
		c, err := bindings.ParsePaginationCursor(cursorStr)
		if err != nil {
			return ListMarketsKeysetResponse{}, fmt.Errorf("list markets keyset response: next_cursor: %w", err)
		}
		nextCursor = &c
	}

	return ListMarketsKeysetResponse{
		Items:      items,
		NextCursor: nextCursor,
	}, nil
}

// ParseFetchMarketTagsResponse decodes a JSON array of TagReference items.
func ParseFetchMarketTagsResponse(data []byte) (FetchMarketTagsResponse, error) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil {
		return nil, fmt.Errorf("fetch market tags response: %w", err)
	}
	if rawItems == nil {
		return nil, errors.New("fetch market tags response: expected JSON array")
	}
	out := make(FetchMarketTagsResponse, len(rawItems))
	for i, item := range rawItems {
		tag, err := ParseTagReference(item)
		if err != nil {
			return nil, fmt.Errorf("fetch market tags response[%d]: %w", i, err)
		}
		out[i] = tag
	}
	return out, nil
}
