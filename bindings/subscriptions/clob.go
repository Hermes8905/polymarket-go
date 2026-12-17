// 翻译自 packages/bindings/src/subscriptions/clob.ts
//
// 裁剪说明：
//   - 仅翻译 CLOB WebSocket 订阅事件绑定（market 与 user 主题）
//   - 同目录下的 sports.ts / perps.ts / polybolt.ts 绑定本阶段不翻译
package subscriptions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/clob"
)

// Re-exported TradeStatus matching `export { TradeStatus } from '../shared'` in clob.ts:40.
type TradeStatus = bindings.TradeStatus

const (
	TradeStatusMatched               = bindings.TradeStatusMatched
	TradeStatusMatchedNotBroadcasted = bindings.TradeStatusMatchedNotBroadcasted
	TradeStatusMined                 = bindings.TradeStatusMined
	TradeStatusConfirmed             = bindings.TradeStatusConfirmed
	TradeStatusRetrying              = bindings.TradeStatusRetrying
	TradeStatusFailed                = bindings.TradeStatusFailed
)

// Topic and event type discriminants for normalized CLOB WebSocket events.
const (
	TopicMarket = "market"
	TopicUser   = "user"

	MarketEventTypeBook           = "book"
	MarketEventTypePriceChange    = "price_change"
	MarketEventTypeLastTradePrice = "last_trade_price"
	MarketEventTypeTickSizeChange = "tick_size_change"
	MarketEventTypeBestBidAsk     = "best_bid_ask"
	MarketEventTypeNewMarket      = "new_market"
	MarketEventTypeMarketResolved = "market_resolved"

	UserEventTypeOrder = "order"
	UserEventTypeTrade = "trade"
)

// UserOrderStatus enumerates known order statuses reported on the user WebSocket,
// plus forward-compatible `CANCELED_*` reason statuses (clob.ts:42-58).
type UserOrderStatus string

// CanceledWithReasonStatus documents order cancellation statuses carrying a server reason (`CANCELED_*`).
type CanceledWithReasonStatus = UserOrderStatus

const (
	UserOrderStatusLive      UserOrderStatus = "LIVE"
	UserOrderStatusMatched   UserOrderStatus = "MATCHED"
	UserOrderStatusDelayed   UserOrderStatus = "DELAYED"
	UserOrderStatusUnmatched UserOrderStatus = "UNMATCHED"
	UserOrderStatusCanceled  UserOrderStatus = "CANCELED"
	UserOrderStatusInvalid   UserOrderStatus = "INVALID"
)

// ParseUserOrderStatus validates a UserOrderStatus value or `CANCELED_*` status string.
func ParseUserOrderStatus(value string) (UserOrderStatus, error) {
	switch UserOrderStatus(value) {
	case UserOrderStatusLive,
		UserOrderStatusMatched,
		UserOrderStatusDelayed,
		UserOrderStatusUnmatched,
		UserOrderStatusCanceled,
		UserOrderStatusInvalid:
		return UserOrderStatus(value), nil
	default:
		if strings.HasPrefix(value, "CANCELED_") {
			return UserOrderStatus(value), nil
		}
		return "", fmt.Errorf("invalid UserOrderStatus: %q", value)
	}
}

// Validate checks that s is a valid UserOrderStatus.
func (s UserOrderStatus) Validate() error {
	_, err := ParseUserOrderStatus(string(s))
	return err
}

// UnmarshalJSON decodes and validates UserOrderStatus.
func (s *UserOrderStatus) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := ParseUserOrderStatus(raw)
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}

// UserOrderEventType enumerates lifecycle actions for CLOB user order events (clob.ts:595-601).
type UserOrderEventType string

const (
	UserOrderEventTypePlacement    UserOrderEventType = "PLACEMENT"
	UserOrderEventTypeUpdate       UserOrderEventType = "UPDATE"
	UserOrderEventTypeCancellation UserOrderEventType = "CANCELLATION"
)

// ParseUserOrderEventType validates a UserOrderEventType value.
func ParseUserOrderEventType(value string) (UserOrderEventType, error) {
	switch UserOrderEventType(value) {
	case UserOrderEventTypePlacement,
		UserOrderEventTypeUpdate,
		UserOrderEventTypeCancellation:
		return UserOrderEventType(value), nil
	default:
		return "", fmt.Errorf("invalid UserOrderEventType: %q", value)
	}
}

// UnmarshalJSON decodes and validates UserOrderEventType.
func (t *UserOrderEventType) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := ParseUserOrderEventType(raw)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

// TraderSide identifies whether the authenticated account was TAKER or MAKER on a trade.
type TraderSide string

const (
	TraderSideTaker TraderSide = "TAKER"
	TraderSideMaker TraderSide = "MAKER"
)

// ParseTraderSide validates a TraderSide value ("TAKER" or "MAKER").
func ParseTraderSide(value string) (TraderSide, error) {
	switch TraderSide(value) {
	case TraderSideTaker, TraderSideMaker:
		return TraderSide(value), nil
	default:
		return "", fmt.Errorf("invalid TraderSide: %q", value)
	}
}

// UnmarshalJSON decodes and validates TraderSide.
func (s *TraderSide) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := ParseTraderSide(raw)
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}

// OrderBookLevel represents a single price/size level in a market book event (clob.ts:60-63).
type OrderBookLevel struct {
	Price bindings.DecimalString `json:"price"`
	Size  bindings.DecimalString `json:"size"`
}

// OrderBookSequence represents the position of an order book update in its update stream (clob.ts:116-121).
type OrderBookSequence struct {
	Epoch string `json:"epoch"`
	Value int64  `json:"value"`
}

// RealtimeEvent is the common sealed interface implemented by all normalized subscription events.
type RealtimeEvent interface {
	EventTopic() string
	EventType() string
	isRealtimeEvent()
}

// MarketEvent is the sealed union of StandardMarketEvent and CustomMarketEvent (clob.ts:884).
type MarketEvent interface {
	RealtimeEvent
	isMarketEvent()
}

// StandardMarketEvent is the sealed union of standard market channel events (clob.ts:857-861).
type StandardMarketEvent interface {
	MarketEvent
	isStandardMarketEvent()
}

// CustomMarketEvent is the sealed union of custom-feature market channel events (clob.ts:869-872).
type CustomMarketEvent interface {
	MarketEvent
	isCustomMarketEvent()
}

// UserEvent is the sealed union of UserOrderEvent and UserTradeEvent (clob.ts:891).
type UserEvent interface {
	RealtimeEvent
	MarketConditionId() bindings.ConditionId
	isUserEvent()
}

// MarketBookEventPayload holds normalized fields for a "book" market event (clob.ts:197-219).
type MarketBookEventPayload struct {
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId     bindings.ClobAssetId `json:"tokenId"`
	ConditionId bindings.ConditionId `json:"conditionId"`
	// Market is a deprecated alias of ConditionId, populated identically.
	Market         bindings.ConditionId        `json:"market"`
	Bids           []OrderBookLevel            `json:"bids"`
	Asks           []OrderBookLevel            `json:"asks"`
	Hash           *clob.OrderBookHash         `json:"hash,omitempty"`
	Sequence       *OrderBookSequence          `json:"sequence,omitempty"`
	Timestamp      *bindings.EpochMilliseconds `json:"timestamp,omitempty"`
	MinOrderSize   *bindings.DecimalString     `json:"minOrderSize,omitempty"`
	TickSize       *bindings.DecimalString     `json:"tickSize,omitempty"`
	NegRisk        *bool                       `json:"negRisk,omitempty"`
	LastTradePrice *bindings.DecimalString     `json:"lastTradePrice,omitempty"`
}

// MarketBookEvent is the normalized envelope for a CLOB "book" market event.
type MarketBookEvent struct {
	Topic   string                 `json:"topic"`
	Type    string                 `json:"type"`
	Payload MarketBookEventPayload `json:"payload"`
}

func (e MarketBookEvent) EventTopic() string     { return TopicMarket }
func (e MarketBookEvent) EventType() string      { return MarketEventTypeBook }
func (e MarketBookEvent) isRealtimeEvent()       {}
func (e MarketBookEvent) isMarketEvent()         {}
func (e MarketBookEvent) isStandardMarketEvent() {}

// PriceChange represents one level update inside a MarketPriceChangeEvent (clob.ts:241-254).
type PriceChange struct {
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId  bindings.ClobAssetId    `json:"tokenId"`
	Price    bindings.DecimalString  `json:"price"`
	Size     bindings.DecimalString  `json:"size"`
	Side     bindings.OrderSide      `json:"side"`
	Hash     *clob.OrderBookHash     `json:"hash,omitempty"`
	BestBid  *bindings.DecimalString `json:"bestBid,omitempty"`
	BestAsk  *bindings.DecimalString `json:"bestAsk,omitempty"`
	Sequence *OrderBookSequence      `json:"sequence,omitempty"`
}

// MarketPriceChangeEventPayload holds normalized fields for a "price_change" market event (clob.ts:277-287).
type MarketPriceChangeEventPayload struct {
	ConditionId bindings.ConditionId `json:"conditionId"`
	// Market is a deprecated alias of ConditionId, populated identically.
	Market       bindings.ConditionId        `json:"market"`
	PriceChanges []PriceChange               `json:"priceChanges"`
	Timestamp    *bindings.EpochMilliseconds `json:"timestamp,omitempty"`
}

// MarketPriceChangeEvent is the normalized envelope for a CLOB "price_change" market event.
type MarketPriceChangeEvent struct {
	Topic   string                        `json:"topic"`
	Type    string                        `json:"type"`
	Payload MarketPriceChangeEventPayload `json:"payload"`
}

func (e MarketPriceChangeEvent) EventTopic() string     { return TopicMarket }
func (e MarketPriceChangeEvent) EventType() string      { return MarketEventTypePriceChange }
func (e MarketPriceChangeEvent) isRealtimeEvent()       {}
func (e MarketPriceChangeEvent) isMarketEvent()         {}
func (e MarketPriceChangeEvent) isStandardMarketEvent() {}

// MarketLastTradePriceEventPayload holds normalized fields for a "last_trade_price" market event (clob.ts:320-337).
type MarketLastTradePriceEventPayload struct {
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId     bindings.ClobAssetId `json:"tokenId"`
	ConditionId bindings.ConditionId `json:"conditionId"`
	// Market is a deprecated alias of ConditionId, populated identically.
	Market          bindings.ConditionId        `json:"market"`
	Price           bindings.DecimalString      `json:"price"`
	Side            bindings.OrderSide          `json:"side"`
	Size            *bindings.DecimalString     `json:"size,omitempty"`
	FeeRateBps      *bindings.DecimalString     `json:"feeRateBps,omitempty"`
	Timestamp       *bindings.EpochMilliseconds `json:"timestamp,omitempty"`
	TransactionHash *string                     `json:"transactionHash,omitempty"`
}

// MarketLastTradePriceEvent is the normalized envelope for a CLOB "last_trade_price" market event.
type MarketLastTradePriceEvent struct {
	Topic   string                           `json:"topic"`
	Type    string                           `json:"type"`
	Payload MarketLastTradePriceEventPayload `json:"payload"`
}

func (e MarketLastTradePriceEvent) EventTopic() string     { return TopicMarket }
func (e MarketLastTradePriceEvent) EventType() string      { return MarketEventTypeLastTradePrice }
func (e MarketLastTradePriceEvent) isRealtimeEvent()       {}
func (e MarketLastTradePriceEvent) isMarketEvent()         {}
func (e MarketLastTradePriceEvent) isStandardMarketEvent() {}

// MarketTickSizeChangeEventPayload holds normalized fields for a "tick_size_change" market event (clob.ts:367-381).
type MarketTickSizeChangeEventPayload struct {
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId     bindings.ClobAssetId `json:"tokenId"`
	ConditionId bindings.ConditionId `json:"conditionId"`
	// Market is a deprecated alias of ConditionId, populated identically.
	Market      bindings.ConditionId        `json:"market"`
	OldTickSize *bindings.DecimalString     `json:"oldTickSize,omitempty"`
	NewTickSize bindings.DecimalString      `json:"newTickSize"`
	Timestamp   *bindings.EpochMilliseconds `json:"timestamp,omitempty"`
}

// MarketTickSizeChangeEvent is the normalized envelope for a CLOB "tick_size_change" market event.
type MarketTickSizeChangeEvent struct {
	Topic   string                           `json:"topic"`
	Type    string                           `json:"type"`
	Payload MarketTickSizeChangeEventPayload `json:"payload"`
}

func (e MarketTickSizeChangeEvent) EventTopic() string     { return TopicMarket }
func (e MarketTickSizeChangeEvent) EventType() string      { return MarketEventTypeTickSizeChange }
func (e MarketTickSizeChangeEvent) isRealtimeEvent()       {}
func (e MarketTickSizeChangeEvent) isMarketEvent()         {}
func (e MarketTickSizeChangeEvent) isStandardMarketEvent() {}

// MarketBestBidAskEventPayload holds normalized fields for a "best_bid_ask" market event (clob.ts:410-425).
type MarketBestBidAskEventPayload struct {
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId     bindings.ClobAssetId `json:"tokenId"`
	ConditionId bindings.ConditionId `json:"conditionId"`
	// Market is a deprecated alias of ConditionId, populated identically.
	Market    bindings.ConditionId        `json:"market"`
	BestBid   *bindings.DecimalString     `json:"bestBid,omitempty"`
	BestAsk   *bindings.DecimalString     `json:"bestAsk,omitempty"`
	Spread    *bindings.DecimalString     `json:"spread,omitempty"`
	Timestamp *bindings.EpochMilliseconds `json:"timestamp,omitempty"`
}

// MarketBestBidAskEvent is the normalized envelope for a CLOB "best_bid_ask" custom market event.
type MarketBestBidAskEvent struct {
	Topic   string                       `json:"topic"`
	Type    string                       `json:"type"`
	Payload MarketBestBidAskEventPayload `json:"payload"`
}

func (e MarketBestBidAskEvent) EventTopic() string   { return TopicMarket }
func (e MarketBestBidAskEvent) EventType() string    { return MarketEventTypeBestBidAsk }
func (e MarketBestBidAskEvent) isRealtimeEvent()     {}
func (e MarketBestBidAskEvent) isMarketEvent()       {}
func (e MarketBestBidAskEvent) isCustomMarketEvent() {}

// MarketEventMessage carries parent event metadata embedded on new_market and market_resolved events (clob.ts:427-435).
type MarketEventMessage struct {
	Id          string  `json:"id"`
	Ticker      *string `json:"ticker,omitempty"`
	Slug        *string `json:"slug,omitempty"`
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
}

// NewMarketEventPayload holds normalized fields for a "new_market" custom market event (clob.ts:504-532).
type NewMarketEventPayload struct {
	Id       string                 `json:"id"`
	Market   string                 `json:"market"`
	AssetIds []bindings.ClobAssetId `json:"assetIds,omitempty"`
	// TokenIds is a deprecated alias of AssetIds, populated identically.
	TokenIds              []bindings.ClobAssetId      `json:"tokenIds,omitempty"`
	EventMessage          *MarketEventMessage         `json:"eventMessage,omitempty"`
	ConditionId           *bindings.ConditionId       `json:"conditionId,omitempty"`
	ClobTokenIds          []string                    `json:"clobTokenIds,omitempty"`
	SportsMarketType      *string                     `json:"sportsMarketType,omitempty"`
	GameStartTime         *bindings.IsoDateTimeString `json:"gameStartTime,omitempty"`
	OrderPriceMinTickSize *bindings.DecimalString     `json:"orderPriceMinTickSize,omitempty"`
	GroupItemTitle        *string                     `json:"groupItemTitle,omitempty"`
	TakerBaseFee          *bindings.DecimalString     `json:"takerBaseFee,omitempty"`
	FeesEnabled           *bool                       `json:"feesEnabled,omitempty"`
	FeeSchedule           any                         `json:"feeSchedule,omitempty"`
	Question              *string                     `json:"question,omitempty"`
	Slug                  *string                     `json:"slug,omitempty"`
	Description           *string                     `json:"description,omitempty"`
	Outcomes              []string                    `json:"outcomes,omitempty"`
	Timestamp             *bindings.EpochMilliseconds `json:"timestamp,omitempty"`
	Tags                  []string                    `json:"tags,omitempty"`
	Active                *bool                       `json:"active,omitempty"`
	Line                  *bindings.DecimalString     `json:"line,omitempty"`
}

// NewMarketEvent is the normalized envelope for a CLOB "new_market" custom market event.
type NewMarketEvent struct {
	Topic   string                `json:"topic"`
	Type    string                `json:"type"`
	Payload NewMarketEventPayload `json:"payload"`
}

func (e NewMarketEvent) EventTopic() string   { return TopicMarket }
func (e NewMarketEvent) EventType() string    { return MarketEventTypeNewMarket }
func (e NewMarketEvent) isRealtimeEvent()     {}
func (e NewMarketEvent) isMarketEvent()       {}
func (e NewMarketEvent) isCustomMarketEvent() {}

// MarketResolvedEventPayload holds normalized fields for a "market_resolved" custom market event (clob.ts:574-593).
type MarketResolvedEventPayload struct {
	Id          string               `json:"id"`
	ConditionId bindings.ConditionId `json:"conditionId"`
	// Market is a deprecated alias of ConditionId, populated identically.
	Market   bindings.ConditionId   `json:"market"`
	AssetIds []bindings.ClobAssetId `json:"assetIds,omitempty"`
	// TokenIds is a deprecated alias of AssetIds, populated identically.
	TokenIds       []bindings.ClobAssetId `json:"tokenIds,omitempty"`
	WinningAssetId *bindings.ClobAssetId  `json:"winningAssetId,omitempty"`
	// WinningTokenId is a deprecated alias of WinningAssetId, populated identically.
	WinningTokenId *bindings.ClobAssetId       `json:"winningTokenId,omitempty"`
	WinningOutcome *string                     `json:"winningOutcome,omitempty"`
	EventMessage   *MarketEventMessage         `json:"eventMessage,omitempty"`
	Timestamp      *bindings.EpochMilliseconds `json:"timestamp,omitempty"`
	Tags           []string                    `json:"tags,omitempty"`
}

// MarketResolvedEvent is the normalized envelope for a CLOB "market_resolved" custom market event.
type MarketResolvedEvent struct {
	Topic   string                     `json:"topic"`
	Type    string                     `json:"type"`
	Payload MarketResolvedEventPayload `json:"payload"`
}

func (e MarketResolvedEvent) EventTopic() string   { return TopicMarket }
func (e MarketResolvedEvent) EventType() string    { return MarketEventTypeMarketResolved }
func (e MarketResolvedEvent) isRealtimeEvent()     {}
func (e MarketResolvedEvent) isMarketEvent()       {}
func (e MarketResolvedEvent) isCustomMarketEvent() {}

// UserOrderEventPayload holds normalized fields for a user "order" event (clob.ts:664-691).
type UserOrderEventPayload struct {
	Id      string               `json:"id"`
	Owner   string               `json:"owner"`
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId     bindings.ClobAssetId `json:"tokenId"`
	ConditionId bindings.ConditionId `json:"conditionId"`
	// Market is a deprecated alias of ConditionId, populated identically.
	Market          bindings.ConditionId        `json:"market"`
	Side            bindings.OrderSide          `json:"side"`
	OrderOwner      *string                     `json:"orderOwner,omitempty"`
	OriginalSize    bindings.DecimalString      `json:"originalSize"`
	SizeMatched     bindings.DecimalString      `json:"sizeMatched"`
	Price           bindings.DecimalString      `json:"price"`
	AssociateTrades []string                    `json:"associateTrades,omitempty"`
	Outcome         *string                     `json:"outcome,omitempty"`
	OrderEventType  UserOrderEventType          `json:"orderEventType"`
	CreatedAt       *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	ExpiresAt       *bindings.IsoDateTimeString `json:"expiresAt,omitempty"`
	OrderType       *bindings.OrderType         `json:"orderType,omitempty"`
	Status          *UserOrderStatus            `json:"status,omitempty"`
	MakerAddress    *string                     `json:"makerAddress,omitempty"`
	Timestamp       bindings.EpochMilliseconds  `json:"timestamp"`
}

// UserOrderEvent is the normalized envelope for a CLOB user "order" event.
type UserOrderEvent struct {
	Topic   string                `json:"topic"`
	Type    string                `json:"type"`
	Payload UserOrderEventPayload `json:"payload"`
}

func (e UserOrderEvent) EventTopic() string                      { return TopicUser }
func (e UserOrderEvent) EventType() string                       { return UserEventTypeOrder }
func (e UserOrderEvent) MarketConditionId() bindings.ConditionId { return e.Payload.ConditionId }
func (e UserOrderEvent) isRealtimeEvent()                        {}
func (e UserOrderEvent) isUserEvent()                            {}

// TradeMakerOrder represents a maker order fill entry inside a UserTradeEvent (clob.ts:727-740).
type TradeMakerOrder struct {
	OrderId string               `json:"orderId"`
	Owner   string               `json:"owner"`
	AssetId bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId       bindings.ClobAssetId    `json:"tokenId"`
	MakerAddress  *string                 `json:"makerAddress,omitempty"`
	MatchedAmount bindings.DecimalString  `json:"matchedAmount"`
	Price         bindings.DecimalString  `json:"price"`
	FeeRateBps    *bindings.DecimalString `json:"feeRateBps,omitempty"`
	Outcome       *string                 `json:"outcome,omitempty"`
	OutcomeIndex  *int                    `json:"outcomeIndex,omitempty"`
	Side          bindings.OrderSide      `json:"side"`
}

// UserTradeEventPayload holds normalized fields for a user "trade" event (clob.ts:815-848).
type UserTradeEventPayload struct {
	Id           string               `json:"id"`
	TakerOrderId string               `json:"takerOrderId"`
	AssetId      bindings.ClobAssetId `json:"assetId"`
	// TokenId is a deprecated alias of AssetId, populated identically.
	TokenId     bindings.ClobAssetId `json:"tokenId"`
	ConditionId bindings.ConditionId `json:"conditionId"`
	// Market is a deprecated alias of ConditionId, populated identically.
	Market     bindings.ConditionId    `json:"market"`
	Side       bindings.OrderSide      `json:"side"`
	Size       bindings.DecimalString  `json:"size"`
	FeeRateBps *bindings.DecimalString `json:"feeRateBps,omitempty"`
	Price      bindings.DecimalString  `json:"price"`
	Status     TradeStatus             `json:"status"`
	// MatchedAt carries six fractional digits (microsecond precision when available,
	// otherwise second precision zero-padded to `.000000Z`).
	MatchedAt       *bindings.IsoDateTimeString `json:"matchedAt,omitempty"`
	UpdatedAt       *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
	Outcome         *string                     `json:"outcome,omitempty"`
	Owner           string                      `json:"owner"`
	TradeOwner      *string                     `json:"tradeOwner,omitempty"`
	MakerAddress    *string                     `json:"makerAddress,omitempty"`
	TransactionHash *string                     `json:"transactionHash,omitempty"`
	BucketIndex     *int                        `json:"bucketIndex,omitempty"`
	MakerOrders     []TradeMakerOrder           `json:"makerOrders,omitempty"`
	TraderSide      *TraderSide                 `json:"traderSide,omitempty"`
	Timestamp       bindings.EpochMilliseconds  `json:"timestamp"`
}

// UserTradeEvent is the normalized envelope for a CLOB user "trade" event.
type UserTradeEvent struct {
	Topic   string                `json:"topic"`
	Type    string                `json:"type"`
	Payload UserTradeEventPayload `json:"payload"`
}

func (e UserTradeEvent) EventTopic() string                      { return TopicUser }
func (e UserTradeEvent) EventType() string                       { return UserEventTypeTrade }
func (e UserTradeEvent) MarketConditionId() bindings.ConditionId { return e.Payload.ConditionId }
func (e UserTradeEvent) isRealtimeEvent()                        {}
func (e UserTradeEvent) isUserEvent()                            {}

// ParseMarketEvent decodes and validates any CLOB market WebSocket event discriminated by `event_type` (clob.ts:874-882).
func ParseMarketEvent(data []byte) (MarketEvent, error) {
	raw, err := decodeObject(data, "market event")
	if err != nil {
		return nil, err
	}
	eventType, err := decodeRequiredString(raw, "event_type")
	if err != nil {
		return nil, fmt.Errorf("market event: %w", err)
	}
	switch eventType {
	case MarketEventTypeBook:
		return parseMarketBookEventMap(raw)
	case MarketEventTypePriceChange:
		return parseMarketPriceChangeEventMap(raw)
	case MarketEventTypeLastTradePrice:
		return parseMarketLastTradePriceEventMap(raw)
	case MarketEventTypeTickSizeChange:
		return parseMarketTickSizeChangeEventMap(raw)
	case MarketEventTypeBestBidAsk:
		return parseMarketBestBidAskEventMap(raw)
	case MarketEventTypeNewMarket:
		return parseNewMarketEventMap(raw)
	case MarketEventTypeMarketResolved:
		return parseMarketResolvedEventMap(raw)
	default:
		return nil, fmt.Errorf("market event: unknown event_type %q", eventType)
	}
}

// ParseStandardMarketEvent decodes and validates a standard CLOB market event (clob.ts:850-855).
func ParseStandardMarketEvent(data []byte) (StandardMarketEvent, error) {
	ev, err := ParseMarketEvent(data)
	if err != nil {
		return nil, err
	}
	std, ok := ev.(StandardMarketEvent)
	if !ok {
		return nil, fmt.Errorf("standard market event: unexpected event_type %q", ev.EventType())
	}
	return std, nil
}

// ParseCustomMarketEvent decodes and validates a custom-feature CLOB market event (clob.ts:863-867).
func ParseCustomMarketEvent(data []byte) (CustomMarketEvent, error) {
	ev, err := ParseMarketEvent(data)
	if err != nil {
		return nil, err
	}
	custom, ok := ev.(CustomMarketEvent)
	if !ok {
		return nil, fmt.Errorf("custom market event: unexpected event_type %q", ev.EventType())
	}
	return custom, nil
}

// ParseUserEvent decodes and validates a CLOB user WebSocket event discriminated by `event_type` (clob.ts:886-889).
func ParseUserEvent(data []byte) (UserEvent, error) {
	raw, err := decodeObject(data, "user event")
	if err != nil {
		return nil, err
	}
	eventType, err := decodeRequiredString(raw, "event_type")
	if err != nil {
		return nil, fmt.Errorf("user event: %w", err)
	}
	switch eventType {
	case UserEventTypeOrder:
		return parseUserOrderEventMap(raw)
	case UserEventTypeTrade:
		return parseUserTradeEventMap(raw)
	default:
		return nil, fmt.Errorf("user event: unknown event_type %q", eventType)
	}
}

// ParseMarketBookEvent decodes and validates a "book" market event.
func ParseMarketBookEvent(data []byte) (MarketBookEvent, error) {
	raw, err := decodeObject(data, "market book event")
	if err != nil {
		return MarketBookEvent{}, err
	}
	return parseMarketBookEventMap(raw)
}

// UnmarshalJSON decodes wire JSON into MarketBookEvent.
func (e *MarketBookEvent) UnmarshalJSON(data []byte) error {
	parsed, err := ParseMarketBookEvent(data)
	if err != nil {
		return err
	}
	*e = parsed
	return nil
}

func parseMarketBookEventMap(raw map[string]json.RawMessage) (MarketBookEvent, error) {
	if err := requireLiteral(raw, "event_type", MarketEventTypeBook); err != nil {
		return MarketBookEvent{}, fmt.Errorf("market book event: %w", err)
	}
	conditionID, err := decodeRequiredConditionID(raw, "market")
	if err != nil {
		return MarketBookEvent{}, fmt.Errorf("market book event: %w", err)
	}
	assetID, err := decodeRequiredClobAssetID(raw, "asset_id")
	if err != nil {
		return MarketBookEvent{}, fmt.Errorf("market book event: %w", err)
	}
	bids, err := decodeOrderBookLevels(raw, "bids")
	if err != nil {
		return MarketBookEvent{}, fmt.Errorf("market book event: %w", err)
	}
	asks, err := decodeOrderBookLevels(raw, "asks")
	if err != nil {
		return MarketBookEvent{}, fmt.Errorf("market book event: %w", err)
	}
	timestamp, err := decodeOptionalEpochMillis(raw, "timestamp")
	if err != nil {
		return MarketBookEvent{}, fmt.Errorf("market book event: %w", err)
	}
	minOrderSize, err := decodeOptionalDecimal(raw, "min_order_size")
	if err != nil {
		return MarketBookEvent{}, fmt.Errorf("market book event: %w", err)
	}
	tickSize, err := decodeOptionalDecimal(raw, "tick_size")
	if err != nil {
		return MarketBookEvent{}, fmt.Errorf("market book event: %w", err)
	}
	negRisk, err := decodeOptionalBool(raw, "neg_risk")
	if err != nil {
		return MarketBookEvent{}, fmt.Errorf("market book event: %w", err)
	}
	lastTradePrice, err := decodeOptionalDecimal(raw, "last_trade_price")
	if err != nil {
		return MarketBookEvent{}, fmt.Errorf("market book event: %w", err)
	}
	return MarketBookEvent{
		Topic: TopicMarket,
		Type:  MarketEventTypeBook,
		Payload: MarketBookEventPayload{
			AssetId:        assetID,
			TokenId:        assetID,
			ConditionId:    conditionID,
			Market:         conditionID,
			Bids:           bids,
			Asks:           asks,
			Hash:           clob.ParseOptionalOrderBookHashJSON(raw["hash"]),
			Sequence:       parseOrderBookSequence(raw),
			Timestamp:      timestamp,
			MinOrderSize:   minOrderSize,
			TickSize:       tickSize,
			NegRisk:        negRisk,
			LastTradePrice: lastTradePrice,
		},
	}, nil
}

// ParseMarketPriceChangeEvent decodes and validates a "price_change" market event.
func ParseMarketPriceChangeEvent(data []byte) (MarketPriceChangeEvent, error) {
	raw, err := decodeObject(data, "market price_change event")
	if err != nil {
		return MarketPriceChangeEvent{}, err
	}
	return parseMarketPriceChangeEventMap(raw)
}

// UnmarshalJSON decodes wire JSON into MarketPriceChangeEvent.
func (e *MarketPriceChangeEvent) UnmarshalJSON(data []byte) error {
	parsed, err := ParseMarketPriceChangeEvent(data)
	if err != nil {
		return err
	}
	*e = parsed
	return nil
}

func parseMarketPriceChangeEventMap(raw map[string]json.RawMessage) (MarketPriceChangeEvent, error) {
	if err := requireLiteral(raw, "event_type", MarketEventTypePriceChange); err != nil {
		return MarketPriceChangeEvent{}, fmt.Errorf("market price_change event: %w", err)
	}
	conditionID, err := decodeRequiredConditionID(raw, "market")
	if err != nil {
		return MarketPriceChangeEvent{}, fmt.Errorf("market price_change event: %w", err)
	}
	changesRaw, err := decodeRequiredArray(raw, "price_changes")
	if err != nil {
		return MarketPriceChangeEvent{}, fmt.Errorf("market price_change event: %w", err)
	}
	changes := make([]PriceChange, len(changesRaw))
	for i, item := range changesRaw {
		ch, err := parsePriceChange(item)
		if err != nil {
			return MarketPriceChangeEvent{}, fmt.Errorf("market price_change event: price_changes[%d]: %w", i, err)
		}
		changes[i] = ch
	}
	timestamp, err := decodeOptionalEpochMillis(raw, "timestamp")
	if err != nil {
		return MarketPriceChangeEvent{}, fmt.Errorf("market price_change event: %w", err)
	}
	return MarketPriceChangeEvent{
		Topic: TopicMarket,
		Type:  MarketEventTypePriceChange,
		Payload: MarketPriceChangeEventPayload{
			ConditionId:  conditionID,
			Market:       conditionID,
			PriceChanges: changes,
			Timestamp:    timestamp,
		},
	}, nil
}

func parsePriceChange(data []byte) (PriceChange, error) {
	raw, err := decodeObject(data, "price_change")
	if err != nil {
		return PriceChange{}, err
	}
	assetID, err := decodeRequiredClobAssetID(raw, "asset_id")
	if err != nil {
		return PriceChange{}, err
	}
	price, err := decodeRequiredDecimal(raw, "price")
	if err != nil {
		return PriceChange{}, err
	}
	size, err := decodeRequiredDecimal(raw, "size")
	if err != nil {
		return PriceChange{}, err
	}
	side, err := decodeRequiredNormalizedOrderSide(raw, "side")
	if err != nil {
		return PriceChange{}, err
	}
	bestBid, err := decodeOptionalDecimal(raw, "best_bid")
	if err != nil {
		return PriceChange{}, err
	}
	bestAsk, err := decodeOptionalDecimal(raw, "best_ask")
	if err != nil {
		return PriceChange{}, err
	}
	return PriceChange{
		AssetId:  assetID,
		TokenId:  assetID,
		Price:    price,
		Size:     size,
		Side:     side,
		Hash:     clob.ParseOptionalOrderBookHashJSON(raw["hash"]),
		BestBid:  bestBid,
		BestAsk:  bestAsk,
		Sequence: parseOrderBookSequence(raw),
	}, nil
}

// ParseMarketLastTradePriceEvent decodes and validates a "last_trade_price" market event.
func ParseMarketLastTradePriceEvent(data []byte) (MarketLastTradePriceEvent, error) {
	raw, err := decodeObject(data, "market last_trade_price event")
	if err != nil {
		return MarketLastTradePriceEvent{}, err
	}
	return parseMarketLastTradePriceEventMap(raw)
}

// UnmarshalJSON decodes wire JSON into MarketLastTradePriceEvent.
func (e *MarketLastTradePriceEvent) UnmarshalJSON(data []byte) error {
	parsed, err := ParseMarketLastTradePriceEvent(data)
	if err != nil {
		return err
	}
	*e = parsed
	return nil
}

func parseMarketLastTradePriceEventMap(raw map[string]json.RawMessage) (MarketLastTradePriceEvent, error) {
	if err := requireLiteral(raw, "event_type", MarketEventTypeLastTradePrice); err != nil {
		return MarketLastTradePriceEvent{}, fmt.Errorf("market last_trade_price event: %w", err)
	}
	conditionID, err := decodeRequiredConditionID(raw, "market")
	if err != nil {
		return MarketLastTradePriceEvent{}, fmt.Errorf("market last_trade_price event: %w", err)
	}
	assetID, err := decodeRequiredClobAssetID(raw, "asset_id")
	if err != nil {
		return MarketLastTradePriceEvent{}, fmt.Errorf("market last_trade_price event: %w", err)
	}
	price, err := decodeRequiredDecimal(raw, "price")
	if err != nil {
		return MarketLastTradePriceEvent{}, fmt.Errorf("market last_trade_price event: %w", err)
	}
	size, err := decodeOptionalDecimal(raw, "size")
	if err != nil {
		return MarketLastTradePriceEvent{}, fmt.Errorf("market last_trade_price event: %w", err)
	}
	feeRateBps, err := decodeOptionalDecimal(raw, "fee_rate_bps")
	if err != nil {
		return MarketLastTradePriceEvent{}, fmt.Errorf("market last_trade_price event: %w", err)
	}
	side, err := decodeRequiredNormalizedOrderSide(raw, "side")
	if err != nil {
		return MarketLastTradePriceEvent{}, fmt.Errorf("market last_trade_price event: %w", err)
	}
	timestamp, err := decodeOptionalEpochMillis(raw, "timestamp")
	if err != nil {
		return MarketLastTradePriceEvent{}, fmt.Errorf("market last_trade_price event: %w", err)
	}
	txHash, err := decodeOptionalString(raw, "transaction_hash")
	if err != nil {
		return MarketLastTradePriceEvent{}, fmt.Errorf("market last_trade_price event: %w", err)
	}
	return MarketLastTradePriceEvent{
		Topic: TopicMarket,
		Type:  MarketEventTypeLastTradePrice,
		Payload: MarketLastTradePriceEventPayload{
			AssetId:         assetID,
			TokenId:         assetID,
			ConditionId:     conditionID,
			Market:          conditionID,
			Price:           price,
			Side:            side,
			Size:            size,
			FeeRateBps:      feeRateBps,
			Timestamp:       timestamp,
			TransactionHash: txHash,
		},
	}, nil
}

// ParseMarketTickSizeChangeEvent decodes and validates a "tick_size_change" market event.
func ParseMarketTickSizeChangeEvent(data []byte) (MarketTickSizeChangeEvent, error) {
	raw, err := decodeObject(data, "market tick_size_change event")
	if err != nil {
		return MarketTickSizeChangeEvent{}, err
	}
	return parseMarketTickSizeChangeEventMap(raw)
}

// UnmarshalJSON decodes wire JSON into MarketTickSizeChangeEvent.
func (e *MarketTickSizeChangeEvent) UnmarshalJSON(data []byte) error {
	parsed, err := ParseMarketTickSizeChangeEvent(data)
	if err != nil {
		return err
	}
	*e = parsed
	return nil
}

func parseMarketTickSizeChangeEventMap(raw map[string]json.RawMessage) (MarketTickSizeChangeEvent, error) {
	if err := requireLiteral(raw, "event_type", MarketEventTypeTickSizeChange); err != nil {
		return MarketTickSizeChangeEvent{}, fmt.Errorf("market tick_size_change event: %w", err)
	}
	conditionID, err := decodeRequiredConditionID(raw, "market")
	if err != nil {
		return MarketTickSizeChangeEvent{}, fmt.Errorf("market tick_size_change event: %w", err)
	}
	assetID, err := decodeRequiredClobAssetID(raw, "asset_id")
	if err != nil {
		return MarketTickSizeChangeEvent{}, fmt.Errorf("market tick_size_change event: %w", err)
	}
	oldTickSize, err := decodeOptionalDecimal(raw, "old_tick_size")
	if err != nil {
		return MarketTickSizeChangeEvent{}, fmt.Errorf("market tick_size_change event: %w", err)
	}
	newTickSize, err := decodeRequiredDecimal(raw, "new_tick_size")
	if err != nil {
		return MarketTickSizeChangeEvent{}, fmt.Errorf("market tick_size_change event: %w", err)
	}
	timestamp, err := decodeOptionalEpochMillis(raw, "timestamp")
	if err != nil {
		return MarketTickSizeChangeEvent{}, fmt.Errorf("market tick_size_change event: %w", err)
	}
	return MarketTickSizeChangeEvent{
		Topic: TopicMarket,
		Type:  MarketEventTypeTickSizeChange,
		Payload: MarketTickSizeChangeEventPayload{
			AssetId:     assetID,
			TokenId:     assetID,
			ConditionId: conditionID,
			Market:      conditionID,
			OldTickSize: oldTickSize,
			NewTickSize: newTickSize,
			Timestamp:   timestamp,
		},
	}, nil
}

// ParseMarketBestBidAskEvent decodes and validates a "best_bid_ask" custom market event.
func ParseMarketBestBidAskEvent(data []byte) (MarketBestBidAskEvent, error) {
	raw, err := decodeObject(data, "market best_bid_ask event")
	if err != nil {
		return MarketBestBidAskEvent{}, err
	}
	return parseMarketBestBidAskEventMap(raw)
}

// UnmarshalJSON decodes wire JSON into MarketBestBidAskEvent.
func (e *MarketBestBidAskEvent) UnmarshalJSON(data []byte) error {
	parsed, err := ParseMarketBestBidAskEvent(data)
	if err != nil {
		return err
	}
	*e = parsed
	return nil
}

func parseMarketBestBidAskEventMap(raw map[string]json.RawMessage) (MarketBestBidAskEvent, error) {
	if err := requireLiteral(raw, "event_type", MarketEventTypeBestBidAsk); err != nil {
		return MarketBestBidAskEvent{}, fmt.Errorf("market best_bid_ask event: %w", err)
	}
	conditionID, err := decodeRequiredConditionID(raw, "market")
	if err != nil {
		return MarketBestBidAskEvent{}, fmt.Errorf("market best_bid_ask event: %w", err)
	}
	assetID, err := decodeRequiredClobAssetID(raw, "asset_id")
	if err != nil {
		return MarketBestBidAskEvent{}, fmt.Errorf("market best_bid_ask event: %w", err)
	}
	bestBid, err := decodeOptionalDecimal(raw, "best_bid")
	if err != nil {
		return MarketBestBidAskEvent{}, fmt.Errorf("market best_bid_ask event: %w", err)
	}
	bestAsk, err := decodeOptionalDecimal(raw, "best_ask")
	if err != nil {
		return MarketBestBidAskEvent{}, fmt.Errorf("market best_bid_ask event: %w", err)
	}
	spread, err := decodeOptionalDecimal(raw, "spread")
	if err != nil {
		return MarketBestBidAskEvent{}, fmt.Errorf("market best_bid_ask event: %w", err)
	}
	timestamp, err := decodeOptionalEpochMillis(raw, "timestamp")
	if err != nil {
		return MarketBestBidAskEvent{}, fmt.Errorf("market best_bid_ask event: %w", err)
	}
	return MarketBestBidAskEvent{
		Topic: TopicMarket,
		Type:  MarketEventTypeBestBidAsk,
		Payload: MarketBestBidAskEventPayload{
			AssetId:     assetID,
			TokenId:     assetID,
			ConditionId: conditionID,
			Market:      conditionID,
			BestBid:     bestBid,
			BestAsk:     bestAsk,
			Spread:      spread,
			Timestamp:   timestamp,
		},
	}, nil
}

// ParseNewMarketEvent decodes and validates a "new_market" custom market event.
func ParseNewMarketEvent(data []byte) (NewMarketEvent, error) {
	raw, err := decodeObject(data, "new_market event")
	if err != nil {
		return NewMarketEvent{}, err
	}
	return parseNewMarketEventMap(raw)
}

// UnmarshalJSON decodes wire JSON into NewMarketEvent.
func (e *NewMarketEvent) UnmarshalJSON(data []byte) error {
	parsed, err := ParseNewMarketEvent(data)
	if err != nil {
		return err
	}
	*e = parsed
	return nil
}

func parseNewMarketEventMap(raw map[string]json.RawMessage) (NewMarketEvent, error) {
	if err := requireLiteral(raw, "event_type", MarketEventTypeNewMarket); err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	id, err := decodeRequiredString(raw, "id")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	market, err := decodeRequiredString(raw, "market")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	question, err := decodeOptionalString(raw, "question")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	slug, err := decodeOptionalString(raw, "slug")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	description, err := decodeOptionalString(raw, "description")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	assetIDs, err := decodeOptionalClobAssetIDSlice(raw, "assets_ids")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	outcomes, err := decodeOptionalStringSlice(raw, "outcomes")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	eventMessage, err := decodeOptionalMarketEventMessage(raw, "event_message")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	timestamp, err := decodeOptionalEpochMillis(raw, "timestamp")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	tags, err := decodeOptionalStringSlice(raw, "tags")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	conditionID, err := decodeOptionalConditionID(raw, "condition_id")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	active, err := decodeOptionalBool(raw, "active")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	clobTokenIDs, err := decodeOptionalStringSlice(raw, "clob_token_ids")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	sportsMarketType, err := decodeOptionalString(raw, "sports_market_type")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	line, err := decodeOptionalDecimal(raw, "line")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	gameStartTime, err := decodeOptionalGameStartTime(raw, "game_start_time")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	orderPriceMinTickSize, err := decodeOptionalDecimal(raw, "order_price_min_tick_size")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	groupItemTitle, err := decodeOptionalString(raw, "group_item_title")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	takerBaseFee, err := decodeOptionalDecimal(raw, "taker_base_fee")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	feesEnabled, err := decodeOptionalBool(raw, "fees_enabled")
	if err != nil {
		return NewMarketEvent{}, fmt.Errorf("new_market event: %w", err)
	}
	var feeSchedule any
	if fsRaw, ok := raw["fee_schedule"]; ok {
		trimmed := bytes.TrimSpace(fsRaw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			if err := json.Unmarshal(trimmed, &feeSchedule); err != nil {
				return NewMarketEvent{}, fmt.Errorf("new_market event: fee_schedule: %w", err)
			}
		}
	}
	return NewMarketEvent{
		Topic: TopicMarket,
		Type:  MarketEventTypeNewMarket,
		Payload: NewMarketEventPayload{
			Id:                    id,
			Market:                market,
			AssetIds:              assetIDs,
			TokenIds:              assetIDs,
			EventMessage:          eventMessage,
			ConditionId:           conditionID,
			ClobTokenIds:          clobTokenIDs,
			SportsMarketType:      sportsMarketType,
			GameStartTime:         gameStartTime,
			OrderPriceMinTickSize: orderPriceMinTickSize,
			GroupItemTitle:        groupItemTitle,
			TakerBaseFee:          takerBaseFee,
			FeesEnabled:           feesEnabled,
			FeeSchedule:           feeSchedule,
			Question:              question,
			Slug:                  slug,
			Description:           description,
			Outcomes:              outcomes,
			Timestamp:             timestamp,
			Tags:                  tags,
			Active:                active,
			Line:                  line,
		},
	}, nil
}

// ParseMarketResolvedEvent decodes and validates a "market_resolved" custom market event.
func ParseMarketResolvedEvent(data []byte) (MarketResolvedEvent, error) {
	raw, err := decodeObject(data, "market_resolved event")
	if err != nil {
		return MarketResolvedEvent{}, err
	}
	return parseMarketResolvedEventMap(raw)
}

// UnmarshalJSON decodes wire JSON into MarketResolvedEvent.
func (e *MarketResolvedEvent) UnmarshalJSON(data []byte) error {
	parsed, err := ParseMarketResolvedEvent(data)
	if err != nil {
		return err
	}
	*e = parsed
	return nil
}

func parseMarketResolvedEventMap(raw map[string]json.RawMessage) (MarketResolvedEvent, error) {
	if err := requireLiteral(raw, "event_type", MarketEventTypeMarketResolved); err != nil {
		return MarketResolvedEvent{}, fmt.Errorf("market_resolved event: %w", err)
	}
	id, err := decodeRequiredString(raw, "id")
	if err != nil {
		return MarketResolvedEvent{}, fmt.Errorf("market_resolved event: %w", err)
	}
	conditionID, err := decodeRequiredConditionID(raw, "market")
	if err != nil {
		return MarketResolvedEvent{}, fmt.Errorf("market_resolved event: %w", err)
	}
	assetIDs, err := decodeOptionalClobAssetIDSlice(raw, "assets_ids")
	if err != nil {
		return MarketResolvedEvent{}, fmt.Errorf("market_resolved event: %w", err)
	}
	winningAssetID, err := decodeOptionalClobAssetID(raw, "winning_asset_id")
	if err != nil {
		return MarketResolvedEvent{}, fmt.Errorf("market_resolved event: %w", err)
	}
	winningOutcome, err := decodeOptionalString(raw, "winning_outcome")
	if err != nil {
		return MarketResolvedEvent{}, fmt.Errorf("market_resolved event: %w", err)
	}
	eventMessage, err := decodeOptionalMarketEventMessage(raw, "event_message")
	if err != nil {
		return MarketResolvedEvent{}, fmt.Errorf("market_resolved event: %w", err)
	}
	timestamp, err := decodeOptionalEpochMillis(raw, "timestamp")
	if err != nil {
		return MarketResolvedEvent{}, fmt.Errorf("market_resolved event: %w", err)
	}
	tags, err := decodeOptionalStringSlice(raw, "tags")
	if err != nil {
		return MarketResolvedEvent{}, fmt.Errorf("market_resolved event: %w", err)
	}
	return MarketResolvedEvent{
		Topic: TopicMarket,
		Type:  MarketEventTypeMarketResolved,
		Payload: MarketResolvedEventPayload{
			Id:             id,
			ConditionId:    conditionID,
			Market:         conditionID,
			AssetIds:       assetIDs,
			TokenIds:       assetIDs,
			WinningAssetId: winningAssetID,
			WinningTokenId: winningAssetID,
			WinningOutcome: winningOutcome,
			EventMessage:   eventMessage,
			Timestamp:      timestamp,
			Tags:           tags,
		},
	}, nil
}

// ParseUserOrderEvent decodes and validates a CLOB user "order" event (clob.ts:603-662).
func ParseUserOrderEvent(data []byte) (UserOrderEvent, error) {
	raw, err := decodeObject(data, "user order event")
	if err != nil {
		return UserOrderEvent{}, err
	}
	return parseUserOrderEventMap(raw)
}

// UnmarshalJSON decodes wire JSON into UserOrderEvent.
func (e *UserOrderEvent) UnmarshalJSON(data []byte) error {
	parsed, err := ParseUserOrderEvent(data)
	if err != nil {
		return err
	}
	*e = parsed
	return nil
}

func parseUserOrderEventMap(raw map[string]json.RawMessage) (UserOrderEvent, error) {
	if err := requireLiteral(raw, "event_type", UserEventTypeOrder); err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	id, err := decodeRequiredString(raw, "id")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	owner, err := decodeRequiredString(raw, "owner")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	conditionID, err := decodeRequiredConditionID(raw, "market")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	assetID, err := decodeRequiredClobAssetID(raw, "asset_id")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	side, err := decodeRequiredNormalizedOrderSide(raw, "side")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	orderOwner, err := decodeOptionalString(raw, "order_owner")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	originalSize, err := decodeRequiredDecimal(raw, "original_size")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	sizeMatched, err := decodeRequiredDecimal(raw, "size_matched")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	price, err := decodeRequiredDecimal(raw, "price")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	associateTrades, err := decodeOptionalStringSlice(raw, "associate_trades")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	outcome, err := decodeOptionalString(raw, "outcome")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	typeStr, err := decodeRequiredString(raw, "type")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	orderEventType, err := ParseUserOrderEventType(typeStr)
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: type: %w", err)
	}
	createdAt, err := decodeOptionalEpochSecondsISO(raw, "created_at")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	expiresAt, err := decodeOptionalExpirationISO(raw, "expiration")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	orderType, err := decodeOptionalOrderType(raw, "order_type")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	status, err := decodeOptionalUserOrderStatus(raw, "status")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	makerAddress, err := decodeOptionalString(raw, "maker_address")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	timestamp, err := decodeRequiredEpochMillis(raw, "timestamp")
	if err != nil {
		return UserOrderEvent{}, fmt.Errorf("user order event: %w", err)
	}
	return UserOrderEvent{
		Topic: TopicUser,
		Type:  UserEventTypeOrder,
		Payload: UserOrderEventPayload{
			Id:              id,
			Owner:           owner,
			AssetId:         assetID,
			TokenId:         assetID,
			ConditionId:     conditionID,
			Market:          conditionID,
			Side:            side,
			OrderOwner:      orderOwner,
			OriginalSize:    originalSize,
			SizeMatched:     sizeMatched,
			Price:           price,
			AssociateTrades: associateTrades,
			Outcome:         outcome,
			OrderEventType:  orderEventType,
			CreatedAt:       createdAt,
			ExpiresAt:       expiresAt,
			OrderType:       orderType,
			Status:          status,
			MakerAddress:    makerAddress,
			Timestamp:       timestamp,
		},
	}, nil
}

// ParseUserTradeEvent decodes and validates a CLOB user "trade" event (clob.ts:742-813).
func ParseUserTradeEvent(data []byte) (UserTradeEvent, error) {
	raw, err := decodeObject(data, "user trade event")
	if err != nil {
		return UserTradeEvent{}, err
	}
	return parseUserTradeEventMap(raw)
}

// UnmarshalJSON decodes wire JSON into UserTradeEvent.
func (e *UserTradeEvent) UnmarshalJSON(data []byte) error {
	parsed, err := ParseUserTradeEvent(data)
	if err != nil {
		return err
	}
	*e = parsed
	return nil
}

func parseUserTradeEventMap(raw map[string]json.RawMessage) (UserTradeEvent, error) {
	if err := requireLiteral(raw, "event_type", UserEventTypeTrade); err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	if err := requireLiteral(raw, "type", "TRADE"); err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	id, err := decodeRequiredString(raw, "id")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	takerOrderID, err := decodeRequiredString(raw, "taker_order_id")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	conditionID, err := decodeRequiredConditionID(raw, "market")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	assetID, err := decodeRequiredClobAssetID(raw, "asset_id")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	side, err := decodeRequiredNormalizedOrderSide(raw, "side")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	size, err := decodeRequiredDecimal(raw, "size")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	feeRateBps, err := decodeOptionalDecimal(raw, "fee_rate_bps")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	price, err := decodeRequiredDecimal(raw, "price")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	statusStr, err := decodeRequiredString(raw, "status")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	status, err := bindings.ParseTradeStatus(statusStr)
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: status: %w", err)
	}
	matchTime, err := decodeOptionalEpochSecondsISO(raw, "match_time")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	matchTimeAlt, err := decodeOptionalEpochSecondsISO(raw, "matchtime")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	matchTimeMicro, err := decodeOptionalEpochLikeISO(raw, "match_time_micro")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	updatedAt, err := decodeOptionalEpochSecondsISO(raw, "last_update")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	outcome, err := decodeOptionalString(raw, "outcome")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	owner, err := decodeRequiredString(raw, "owner")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	tradeOwner, err := decodeOptionalString(raw, "trade_owner")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	makerAddress, err := decodeOptionalString(raw, "maker_address")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	txHash, err := decodeOptionalString(raw, "transaction_hash")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	bucketIndex, err := decodeOptionalInt(raw, "bucket_index")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	makerOrders, err := decodeOptionalTradeMakerOrders(raw, "maker_orders")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	traderSide, err := decodeOptionalTraderSide(raw, "trader_side")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}
	timestamp, err := decodeRequiredEpochMillis(raw, "timestamp")
	if err != nil {
		return UserTradeEvent{}, fmt.Errorf("user trade event: %w", err)
	}

	var matchedAt *bindings.IsoDateTimeString
	if matchTimeMicro != nil {
		matchedAt = matchTimeMicro
	} else if matchTime != nil {
		padded := toMicrosecondIsoDateTimeString(*matchTime)
		matchedAt = &padded
	} else if matchTimeAlt != nil {
		padded := toMicrosecondIsoDateTimeString(*matchTimeAlt)
		matchedAt = &padded
	}

	return UserTradeEvent{
		Topic: TopicUser,
		Type:  UserEventTypeTrade,
		Payload: UserTradeEventPayload{
			Id:              id,
			TakerOrderId:    takerOrderID,
			AssetId:         assetID,
			TokenId:         assetID,
			ConditionId:     conditionID,
			Market:          conditionID,
			Side:            side,
			Size:            size,
			FeeRateBps:      feeRateBps,
			Price:           price,
			Status:          status,
			MatchedAt:       matchedAt,
			UpdatedAt:       updatedAt,
			Outcome:         outcome,
			Owner:           owner,
			TradeOwner:      tradeOwner,
			MakerAddress:    makerAddress,
			TransactionHash: txHash,
			BucketIndex:     bucketIndex,
			MakerOrders:     makerOrders,
			TraderSide:      traderSide,
			Timestamp:       timestamp,
		},
	}, nil
}

func parseTradeMakerOrder(data []byte) (TradeMakerOrder, error) {
	raw, err := decodeObject(data, "maker_order")
	if err != nil {
		return TradeMakerOrder{}, err
	}
	orderID, err := decodeRequiredString(raw, "order_id")
	if err != nil {
		return TradeMakerOrder{}, err
	}
	owner, err := decodeRequiredString(raw, "owner")
	if err != nil {
		return TradeMakerOrder{}, err
	}
	makerAddress, err := decodeOptionalString(raw, "maker_address")
	if err != nil {
		return TradeMakerOrder{}, err
	}
	matchedAmount, err := decodeRequiredDecimal(raw, "matched_amount")
	if err != nil {
		return TradeMakerOrder{}, err
	}
	price, err := decodeRequiredDecimal(raw, "price")
	if err != nil {
		return TradeMakerOrder{}, err
	}
	feeRateBps, err := decodeOptionalDecimal(raw, "fee_rate_bps")
	if err != nil {
		return TradeMakerOrder{}, err
	}
	assetID, err := decodeRequiredClobAssetID(raw, "asset_id")
	if err != nil {
		return TradeMakerOrder{}, err
	}
	outcome, err := decodeOptionalString(raw, "outcome")
	if err != nil {
		return TradeMakerOrder{}, err
	}
	outcomeIndex, err := decodeOptionalInt(raw, "outcome_index")
	if err != nil {
		return TradeMakerOrder{}, err
	}
	side, err := decodeRequiredNormalizedOrderSide(raw, "side")
	if err != nil {
		return TradeMakerOrder{}, err
	}
	return TradeMakerOrder{
		OrderId:       orderID,
		Owner:         owner,
		AssetId:       assetID,
		TokenId:       assetID,
		MakerAddress:  makerAddress,
		MatchedAmount: matchedAmount,
		Price:         price,
		FeeRateBps:    feeRateBps,
		Outcome:       outcome,
		OutcomeIndex:  outcomeIndex,
		Side:          side,
	}, nil
}

// --- low-level JSON decoding helpers ---

const maxSafeInteger int64 = (1 << 53) - 1 // Number.MAX_SAFE_INTEGER = 9007199254740991

var (
	digitsOnlyRegex    = regexp.MustCompile(`^\d+$`)
	isoFracSuffixRegex = regexp.MustCompile(`(?:\.(\d{1,6}))?Z$`)
)

func toMicrosecondIsoDateTimeString(value bindings.IsoDateTimeString) bindings.IsoDateTimeString {
	s := string(value)
	replaced := isoFracSuffixRegex.ReplaceAllStringFunc(s, func(match string) string {
		sub := isoFracSuffixRegex.FindStringSubmatch(match)
		frac := ""
		if len(sub) > 1 {
			frac = sub[1]
		}
		if len(frac) < 6 {
			frac += strings.Repeat("0", 6-len(frac))
		}
		return "." + frac + "Z"
	})
	return bindings.ToIsoDateTimeString(replaced)
}

func formatEpochSecondsUTC(sec int64) bindings.IsoDateTimeString {
	u := time.Unix(sec, 0).UTC()
	return bindings.ToIsoDateTimeString(u.Format("2006-01-02T15:04:05") + ".000Z")
}

func isAbsentOrNull(raw map[string]json.RawMessage, field string) (json.RawMessage, bool) {
	v, ok := raw[field]
	if !ok {
		return nil, true
	}
	trimmed := bytes.TrimSpace(v)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, true
	}
	return trimmed, false
}

func decodeObject(data []byte, label string) (map[string]json.RawMessage, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	if raw == nil {
		return nil, fmt.Errorf("%s: expected JSON object", label)
	}
	return raw, nil
}

func requireLiteral(raw map[string]json.RawMessage, field, expected string) error {
	val, err := decodeRequiredString(raw, field)
	if err != nil {
		return err
	}
	if val != expected {
		return fmt.Errorf("%s: expected %q, got %q", field, expected, val)
	}
	return nil
}

func decodeRequiredString(raw map[string]json.RawMessage, field string) (string, error) {
	v, ok := raw[field]
	if !ok {
		return "", fmt.Errorf("missing required field %s", field)
	}
	trimmed := bytes.TrimSpace(v)
	if len(trimmed) == 0 || trimmed[0] != '"' {
		return "", fmt.Errorf("%s must be a string", field)
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return "", fmt.Errorf("%s must be a string: %w", field, err)
	}
	return s, nil
}

func decodeOptionalString(raw map[string]json.RawMessage, field string) (*string, error) {
	trimmed, absent := isAbsentOrNull(raw, field)
	if absent {
		return nil, nil
	}
	if trimmed[0] != '"' {
		return nil, fmt.Errorf("%s must be a string", field)
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return nil, fmt.Errorf("%s must be a string: %w", field, err)
	}
	return &s, nil
}

func decodeOptionalBool(raw map[string]json.RawMessage, field string) (*bool, error) {
	trimmed, absent := isAbsentOrNull(raw, field)
	if absent {
		return nil, nil
	}
	var b bool
	if err := json.Unmarshal(trimmed, &b); err != nil {
		return nil, fmt.Errorf("%s must be a boolean: %w", field, err)
	}
	return &b, nil
}

func decodeOptionalInt(raw map[string]json.RawMessage, field string) (*int, error) {
	trimmed, absent := isAbsentOrNull(raw, field)
	if absent {
		return nil, nil
	}
	n, err := bindings.ParseJSONInt64(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	if n < math.MinInt || n > math.MaxInt {
		return nil, fmt.Errorf("%s: integer out of range: %d", field, n)
	}
	v := int(n)
	return &v, nil
}

func decodeRequiredDecimal(raw map[string]json.RawMessage, field string) (bindings.DecimalString, error) {
	s, err := decodeRequiredString(raw, field)
	if err != nil {
		return "", err
	}
	return bindings.ToDecimalString(s), nil
}

func decodeOptionalDecimal(raw map[string]json.RawMessage, field string) (*bindings.DecimalString, error) {
	v, ok := raw[field]
	if !ok {
		return nil, nil
	}
	ds, err := bindings.ParseOptionalDecimalStringJSON(v)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return ds, nil
}

func decodeRequiredConditionID(raw map[string]json.RawMessage, field string) (bindings.ConditionId, error) {
	s, err := decodeRequiredString(raw, field)
	if err != nil {
		return "", err
	}
	cid, err := bindings.ParseConditionId(s)
	if err != nil {
		return "", fmt.Errorf("%s: %w", field, err)
	}
	return cid, nil
}

func decodeOptionalConditionID(raw map[string]json.RawMessage, field string) (*bindings.ConditionId, error) {
	s, err := decodeOptionalString(raw, field)
	if err != nil || s == nil {
		return nil, err
	}
	cid, err := bindings.ParseConditionId(*s)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return &cid, nil
}

func decodeRequiredClobAssetID(raw map[string]json.RawMessage, field string) (bindings.ClobAssetId, error) {
	s, err := decodeRequiredString(raw, field)
	if err != nil {
		return "", err
	}
	return bindings.ClobAssetId(s), nil
}

func decodeOptionalClobAssetID(raw map[string]json.RawMessage, field string) (*bindings.ClobAssetId, error) {
	s, err := decodeOptionalString(raw, field)
	if err != nil || s == nil {
		return nil, err
	}
	id := bindings.ClobAssetId(*s)
	return &id, nil
}

func decodeRequiredNormalizedOrderSide(raw map[string]json.RawMessage, field string) (bindings.OrderSide, error) {
	s, err := decodeRequiredString(raw, field)
	if err != nil {
		return "", err
	}
	side, err := bindings.ParseOrderSide(strings.ToUpper(s))
	if err != nil {
		return "", fmt.Errorf("%s: %w", field, err)
	}
	return side, nil
}

func decodeRequiredEpochMillis(raw map[string]json.RawMessage, field string) (bindings.EpochMilliseconds, error) {
	s, err := decodeRequiredString(raw, field)
	if err != nil {
		return 0, err
	}
	ms, err := bindings.ParseEpochMillisecondsString(s)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", field, err)
	}
	return ms, nil
}

func decodeOptionalEpochMillis(raw map[string]json.RawMessage, field string) (*bindings.EpochMilliseconds, error) {
	s, err := decodeOptionalString(raw, field)
	if err != nil || s == nil {
		return nil, err
	}
	ms, err := bindings.ParseEpochMillisecondsString(*s)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return &ms, nil
}

func decodeOptionalEpochSecondsISO(raw map[string]json.RawMessage, field string) (*bindings.IsoDateTimeString, error) {
	s, err := decodeOptionalString(raw, field)
	if err != nil || s == nil {
		return nil, err
	}
	if !digitsOnlyRegex.MatchString(*s) {
		return nil, fmt.Errorf("%s: expected digit-only epoch seconds string, got %q", field, *s)
	}
	sec, err := strconv.ParseInt(*s, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid epoch seconds %q: %w", field, *s, err)
	}
	iso := formatEpochSecondsUTC(sec)
	return &iso, nil
}

func decodeOptionalExpirationISO(raw map[string]json.RawMessage, field string) (*bindings.IsoDateTimeString, error) {
	s, err := decodeOptionalString(raw, field)
	if err != nil || s == nil {
		return nil, err
	}
	if !digitsOnlyRegex.MatchString(*s) {
		return nil, fmt.Errorf("%s: expected digit-only expiration string, got %q", field, *s)
	}
	if *s == "0" {
		return nil, nil
	}
	sec, err := strconv.ParseInt(*s, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid expiration %q: %w", field, *s, err)
	}
	iso := formatEpochSecondsUTC(sec)
	return &iso, nil
}

func decodeOptionalEpochLikeISO(raw map[string]json.RawMessage, field string) (*bindings.IsoDateTimeString, error) {
	trimmed, absent := isAbsentOrNull(raw, field)
	if absent {
		return nil, nil
	}
	iso, err := bindings.ParseEpochLikeToIsoDateTimeStringJSON(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return &iso, nil
}

func decodeOptionalGameStartTime(raw map[string]json.RawMessage, field string) (*bindings.IsoDateTimeString, error) {
	trimmed, absent := isAbsentOrNull(raw, field)
	if absent {
		return nil, nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return nil, fmt.Errorf("%s: %w", field, err)
		}
		if s == "" {
			return nil, nil
		}
	}
	iso, err := bindings.ParseDateLikeToIsoDateTimeStringJSON(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return &iso, nil
}

func decodeOptionalOrderType(raw map[string]json.RawMessage, field string) (*bindings.OrderType, error) {
	s, err := decodeOptionalString(raw, field)
	if err != nil || s == nil {
		return nil, err
	}
	ot, err := bindings.ParseOrderType(*s)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return &ot, nil
}

func decodeOptionalUserOrderStatus(raw map[string]json.RawMessage, field string) (*UserOrderStatus, error) {
	s, err := decodeOptionalString(raw, field)
	if err != nil || s == nil {
		return nil, err
	}
	st, err := ParseUserOrderStatus(*s)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return &st, nil
}

func decodeOptionalTraderSide(raw map[string]json.RawMessage, field string) (*TraderSide, error) {
	s, err := decodeOptionalString(raw, field)
	if err != nil || s == nil {
		return nil, err
	}
	ts, err := ParseTraderSide(*s)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return &ts, nil
}

func decodeRequiredArray(raw map[string]json.RawMessage, field string) ([]json.RawMessage, error) {
	v, ok := raw[field]
	if !ok {
		return nil, fmt.Errorf("missing required field %s", field)
	}
	var items []json.RawMessage
	if err := json.Unmarshal(v, &items); err != nil {
		return nil, fmt.Errorf("%s must be array: %w", field, err)
	}
	if items == nil {
		return nil, fmt.Errorf("%s must be array, got null", field)
	}
	return items, nil
}

func decodeOptionalStringSlice(raw map[string]json.RawMessage, field string) ([]string, error) {
	trimmed, absent := isAbsentOrNull(raw, field)
	if absent {
		return nil, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(trimmed, &items); err != nil {
		return nil, fmt.Errorf("%s must be string array: %w", field, err)
	}
	out := make([]string, len(items))
	for i, item := range items {
		it := bytes.TrimSpace(item)
		if len(it) == 0 || it[0] != '"' {
			return nil, fmt.Errorf("%s[%d] must be a string", field, i)
		}
		if err := json.Unmarshal(it, &out[i]); err != nil {
			return nil, fmt.Errorf("%s[%d] must be a string: %w", field, i, err)
		}
	}
	return out, nil
}

func decodeOptionalClobAssetIDSlice(raw map[string]json.RawMessage, field string) ([]bindings.ClobAssetId, error) {
	strs, err := decodeOptionalStringSlice(raw, field)
	if err != nil || strs == nil {
		return nil, err
	}
	out := make([]bindings.ClobAssetId, len(strs))
	for i, s := range strs {
		out[i] = bindings.ClobAssetId(s)
	}
	return out, nil
}

func decodeOrderBookLevels(raw map[string]json.RawMessage, field string) ([]OrderBookLevel, error) {
	items, err := decodeRequiredArray(raw, field)
	if err != nil {
		return nil, err
	}
	levels := make([]OrderBookLevel, len(items))
	for i, item := range items {
		obj, err := decodeObject(item, fmt.Sprintf("%s[%d]", field, i))
		if err != nil {
			return nil, err
		}
		price, err := decodeRequiredDecimal(obj, "price")
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", field, i, err)
		}
		size, err := decodeRequiredDecimal(obj, "size")
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", field, i, err)
		}
		levels[i] = OrderBookLevel{Price: price, Size: size}
	}
	return levels, nil
}

func decodeOptionalMarketEventMessage(raw map[string]json.RawMessage, field string) (*MarketEventMessage, error) {
	trimmed, absent := isAbsentOrNull(raw, field)
	if absent {
		return nil, nil
	}
	obj, err := decodeObject(trimmed, field)
	if err != nil {
		return nil, err
	}
	id, err := decodeRequiredString(obj, "id")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	ticker, err := decodeOptionalString(obj, "ticker")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	slug, err := decodeOptionalString(obj, "slug")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	title, err := decodeOptionalString(obj, "title")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	description, err := decodeOptionalString(obj, "description")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return &MarketEventMessage{
		Id:          id,
		Ticker:      ticker,
		Slug:        slug,
		Title:       title,
		Description: description,
	}, nil
}

func decodeOptionalTradeMakerOrders(raw map[string]json.RawMessage, field string) ([]TradeMakerOrder, error) {
	trimmed, absent := isAbsentOrNull(raw, field)
	if absent {
		return nil, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(trimmed, &items); err != nil {
		return nil, fmt.Errorf("%s must be array: %w", field, err)
	}
	out := make([]TradeMakerOrder, len(items))
	for i, item := range items {
		mo, err := parseTradeMakerOrder(item)
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", field, i, err)
		}
		out[i] = mo
	}
	return out, nil
}

// parseOrderBookSequence parses optional tolerant (epoch, seq) fields per OrderBookSequenceFieldsSchema (clob.ts:125-145).
// Malformed or missing fields return nil rather than failing the enclosing event.
func parseOrderBookSequence(raw map[string]json.RawMessage) *OrderBookSequence {
	epochRaw, epochAbsent := isAbsentOrNull(raw, "epoch")
	seqRaw, seqAbsent := isAbsentOrNull(raw, "seq")
	if epochAbsent || seqAbsent || epochRaw[0] != '"' {
		return nil
	}
	var epoch string
	if err := json.Unmarshal(epochRaw, &epoch); err != nil || epoch == "" {
		return nil
	}

	seq, ok := parseTolerantSafeNonNegativeInt(seqRaw)
	if !ok {
		return nil
	}
	return &OrderBookSequence{
		Epoch: epoch,
		Value: seq,
	}
}

func parseTolerantSafeNonNegativeInt(trimmed []byte) (int64, bool) {
	if len(trimmed) == 0 {
		return 0, false
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return 0, false
		}
		if !digitsOnlyRegex.MatchString(s) {
			return 0, false
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 0 || n > maxSafeInteger {
			return 0, false
		}
		return n, true
	}
	n, err := bindings.ParseJSONInt64(trimmed)
	if err != nil || n < 0 || n > maxSafeInteger {
		return 0, false
	}
	return n, true
}
