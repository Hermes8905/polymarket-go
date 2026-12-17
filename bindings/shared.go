// 翻译自 packages/bindings/src/shared.ts
package bindings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Hermes8905/polymarket-go/types"
	"github.com/ethereum/go-ethereum/common"
	"github.com/shopspring/decimal"
)

// Re-exported types from types/ matching packages/bindings/src/shared.ts.
type EvmAddress = types.EvmAddress
type TxHash = types.TxHash

// CommentParentEntityType enumerates parent entity types for comments.
type CommentParentEntityType string

const (
	CommentParentEntityEvent  CommentParentEntityType = "Event"
	CommentParentEntitySeries CommentParentEntityType = "Series"
)

// ParseCommentParentEntityType validates a CommentParentEntityType value.
func ParseCommentParentEntityType(value string) (CommentParentEntityType, error) {
	switch CommentParentEntityType(value) {
	case CommentParentEntityEvent, CommentParentEntitySeries:
		return CommentParentEntityType(value), nil
	default:
		return "", fmt.Errorf("invalid CommentParentEntityType: %q", value)
	}
}

// OrderSide represents BUY or SELL side of an order.
type OrderSide string

const (
	OrderSideBuy  OrderSide = "BUY"
	OrderSideSell OrderSide = "SELL"
)

// ParseOrderSide validates an OrderSide value.
func ParseOrderSide(value string) (OrderSide, error) {
	switch OrderSide(value) {
	case OrderSideBuy, OrderSideSell:
		return OrderSide(value), nil
	default:
		return "", fmt.Errorf("invalid OrderSide: %q", value)
	}
}

// Validate checks that s is a known OrderSide.
func (s OrderSide) Validate() error {
	_, err := ParseOrderSide(string(s))
	return err
}

// UnmarshalJSON decodes and validates OrderSide.
func (s *OrderSide) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := ParseOrderSide(raw)
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}

// OrderType represents order time-in-force variants.
type OrderType string

const (
	OrderTypeGTC OrderType = "GTC"
	OrderTypeFOK OrderType = "FOK"
	OrderTypeGTD OrderType = "GTD"
	OrderTypeFAK OrderType = "FAK"
)

// ParseOrderType validates an OrderType value.
func ParseOrderType(value string) (OrderType, error) {
	switch OrderType(value) {
	case OrderTypeGTC, OrderTypeFOK, OrderTypeGTD, OrderTypeFAK:
		return OrderType(value), nil
	default:
		return "", fmt.Errorf("invalid OrderType: %q", value)
	}
}

// Validate checks that t is a known OrderType.
func (t OrderType) Validate() error {
	_, err := ParseOrderType(string(t))
	return err
}

// UnmarshalJSON decodes and validates OrderType.
func (t *OrderType) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := ParseOrderType(raw)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

// TradeStatus represents the lifecycle status of a trade, from creation through on-chain settlement.
type TradeStatus string

const (
	TradeStatusMatched               TradeStatus = "TRADE_STATUS_MATCHED"
	TradeStatusMatchedNotBroadcasted TradeStatus = "TRADE_STATUS_MATCHED_NOT_BROADCASTED"
	TradeStatusMined                 TradeStatus = "TRADE_STATUS_MINED"
	TradeStatusConfirmed             TradeStatus = "TRADE_STATUS_CONFIRMED"
	TradeStatusRetrying              TradeStatus = "TRADE_STATUS_RETRYING"
	TradeStatusFailed                TradeStatus = "TRADE_STATUS_FAILED"
)

var allTradeStatuses = []TradeStatus{
	TradeStatusMatched,
	TradeStatusMatchedNotBroadcasted,
	TradeStatusMined,
	TradeStatusConfirmed,
	TradeStatusRetrying,
	TradeStatusFailed,
}

// ParseTradeStatus normalizes both REST prefixed ("TRADE_STATUS_CONFIRMED") and
// websocket plain ("CONFIRMED") trade status wire forms into TradeStatus.
func ParseTradeStatus(value string) (TradeStatus, error) {
	candidate := value
	if !strings.HasPrefix(candidate, "TRADE_STATUS_") {
		for _, status := range allTradeStatuses {
			if strings.TrimPrefix(string(status), "TRADE_STATUS_") == candidate {
				return status, nil
			}
		}
		return "", fmt.Errorf("invalid TradeStatus: %q", value)
	}
	for _, status := range allTradeStatuses {
		if string(status) == candidate {
			return status, nil
		}
	}
	return "", fmt.Errorf("invalid TradeStatus: %q", value)
}

// UnmarshalJSON decodes and normalizes TradeStatus.
func (s *TradeStatus) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := ParseTradeStatus(raw)
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}

// SessionSignerKnownScope enumerates known venue scopes accepted by session-signer APIs.
type SessionSignerKnownScope string

// SessionSignerScope is a known or forward-compatible session-signer scope string.
type SessionSignerScope = SessionSignerKnownScope

const (
	SessionSignerScopeAll       SessionSignerKnownScope = "ALL"
	SessionSignerScopeCLOB      SessionSignerKnownScope = "CLOB"
	SessionSignerScopeCombosRFQ SessionSignerKnownScope = "COMBOSRFQ"
)

// ParseSessionSignerScope validates that a session-signer scope is a non-empty string.
func ParseSessionSignerScope(value string) (SessionSignerScope, error) {
	if len(value) < 1 {
		return "", errors.New("expected a non-empty session-signer scope")
	}
	return SessionSignerScope(value), nil
}

// Branded identifier and primitive types matching packages/bindings/src/shared.ts.
type BestLineId string
type BuilderCode string
type Uuid string
type ApiKey string
type CategoryId string
type ChatId string
type ClobRewardId string
type CommentId string
type ComboActivityId string
type ComboConditionId string
type ConditionId string

// CtfConditionId is a deprecated compatibility alias for ConditionId.
type CtfConditionId = ConditionId

type CollectionId string
type EventCreatorId string
type EventExternalPartnerMappingId int64
type EpochMilliseconds int64
type EventId string

// NegRiskEventId is a Protocol V2 neg-risk event identity (bytes29), distinct from an API EventId.
type NegRiskEventId string

type ImageOptimizationId string
type InternalUserId string
type IsoCalendarDateString string
type IsoDateTimeString string

// ISODateString is an alias for IsoDateTimeString.
type ISODateString = IsoDateTimeString

// ISOCalendarDateString is an alias for IsoCalendarDateString.
type ISOCalendarDateString = IsoCalendarDateString

type MarketId string
type MixedDateTimeString string
type NotificationId int64
type OrderId string
type PartnerId int64
type PaginationCursor string
type PositionId string
type QuestionId string
type ResolutionRequestId string
type RfqId string
type RfqQuoteId string
type RfqRequestorPublicId string
type SeriesId string
type SportId int64
type TagId string
type TeamId int64
type TemplateId string
type TransactionId string
type TokenId string

// ClobAssetId represents an identifier accepted by CLOB asset fields (either a CTF TokenId or V2 PositionId).
type ClobAssetId string

// DecimalString is a string representation of a decimal number.
type DecimalString string

// BaseUnits is a string representation of integer token base units.
type BaseUnits string

// Decimal parses DecimalString into a shopspring decimal.Decimal.
func (d DecimalString) Decimal() (decimal.Decimal, error) {
	return decimal.NewFromString(string(d))
}

// ToPositionId converts ClobAssetId to PositionId.
func (id ClobAssetId) ToPositionId() PositionId { return PositionId(id) }

// ToTokenId converts ClobAssetId to TokenId.
func (id ClobAssetId) ToTokenId() TokenId { return TokenId(id) }

// ClobAssetIdFromPosition converts PositionId to ClobAssetId.
func ClobAssetIdFromPosition(id PositionId) ClobAssetId { return ClobAssetId(id) }

// ClobAssetIdFromToken converts TokenId to ClobAssetId.
func ClobAssetIdFromToken(id TokenId) ClobAssetId { return ClobAssetId(id) }

// TickSizeValue represents the 6 supported market tick sizes.
type TickSizeValue float64

const (
	TickSize0_1    TickSizeValue = 0.1
	TickSize0_01   TickSizeValue = 0.01
	TickSize0_005  TickSizeValue = 0.005
	TickSize0_0025 TickSizeValue = 0.0025
	TickSize0_001  TickSizeValue = 0.001
	TickSize0_0001 TickSizeValue = 0.0001

	// MinimumTickSizeValue is the finest tick size a market can be moved to.
	MinimumTickSizeValue TickSizeValue = TickSize0_0001
)

// IsValid reports whether t is one of the 6 supported tick sizes.
func (t TickSizeValue) IsValid() bool {
	switch t {
	case TickSize0_1, TickSize0_01, TickSize0_005, TickSize0_0025, TickSize0_001, TickSize0_0001:
		return true
	default:
		return false
	}
}

// Validate checks that t is a supported TickSizeValue.
func (t TickSizeValue) Validate() error {
	if !t.IsValid() {
		return fmt.Errorf("unsupported tick size: %v", float64(t))
	}
	return nil
}

// Decimal returns the exact decimal representation of TickSizeValue.
func (t TickSizeValue) Decimal() decimal.Decimal {
	switch t {
	case TickSize0_1:
		return decimal.RequireFromString("0.1")
	case TickSize0_01:
		return decimal.RequireFromString("0.01")
	case TickSize0_005:
		return decimal.RequireFromString("0.005")
	case TickSize0_0025:
		return decimal.RequireFromString("0.0025")
	case TickSize0_001:
		return decimal.RequireFromString("0.001")
	case TickSize0_0001:
		return decimal.RequireFromString("0.0001")
	default:
		return decimal.NewFromFloat(float64(t))
	}
}

// String returns the canonical decimal string for TickSizeValue.
func (t TickSizeValue) String() string {
	switch t {
	case TickSize0_1:
		return "0.1"
	case TickSize0_01:
		return "0.01"
	case TickSize0_005:
		return "0.005"
	case TickSize0_0025:
		return "0.0025"
	case TickSize0_001:
		return "0.001"
	case TickSize0_0001:
		return "0.0001"
	default:
		return strconv.FormatFloat(float64(t), 'f', -1, 64)
	}
}

// ParseTickSizeValue validates a float64 against the 6 supported tick sizes.
func ParseTickSizeValue(value float64) (TickSizeValue, error) {
	ts := TickSizeValue(value)
	if err := ts.Validate(); err != nil {
		return 0, err
	}
	return ts, nil
}

// ParseTickSizeValueFromString parses a decimal string into a supported TickSizeValue.
func ParseTickSizeValueFromString(value string) (TickSizeValue, error) {
	f, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid tick size %q: %w", value, err)
	}
	return ParseTickSizeValue(f)
}

// UnmarshalJSON decodes a JSON number into a validated TickSizeValue.
func (t *TickSizeValue) UnmarshalJSON(data []byte) error {
	var f float64
	if err := json.Unmarshal(data, &f); err != nil {
		return fmt.Errorf("expected numeric tick size: %w", err)
	}
	parsed, err := ParseTickSizeValue(f)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

// UnmarshalJSON decodes and validates EvmAddress (unused directly via alias; use ParseEvmAddress).

var (
	negRiskEventIDPattern = regexp.MustCompile(`^0x02[0-9a-fA-F]{56}(?:000000)?$`)
	sixteenZerosPattern   = regexp.MustCompile(`^0{16}$`)
	digitsOnlyPattern     = regexp.MustCompile(`^\d+$`)
	calendarDatePattern   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	postgresDateTimeRegex = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})([ T])(\d{2}:\d{2}:\d{2}(?:\.\d{1,6})?)([+-]\d{2})(?::?(\d{2}))?$`)
)

// ParseNegRiskEventId parses a Protocol V2 neg-risk event ID, accepting its native
// bytes29 or zero-padded bytes32 form and normalizing it to lowercase bytes29.
func ParseNegRiskEventId(value string) (NegRiskEventId, error) {
	if !negRiskEventIDPattern.MatchString(value) {
		return "", errors.New("Expected a protocol V2 neg-risk event ID (bytes29 or zero-padded bytes32)")
	}
	if !sixteenZerosPattern.MatchString(value[40:56]) {
		return "", errors.New("Event ID reserved bits must be zero")
	}
	condCount, err := strconv.ParseUint(value[36:40], 16, 16)
	if err != nil || condCount < 2 {
		return "", errors.New("Event ID must encode at least two real conditions")
	}
	return NegRiskEventId(strings.ToLower(value[:60])), nil
}

// Constructor / conversion helpers mirroring packages/bindings/src/shared.ts.
func ToBestLineId(value string) BestLineId     { return BestLineId(value) }
func ToUuid(value string) Uuid                 { return Uuid(value) }
func ToApiKey(value string) ApiKey             { return ApiKey(value) }
func ToCategoryId(value string) CategoryId     { return CategoryId(value) }
func ToChatId(value string) ChatId             { return ChatId(value) }
func ToClobRewardId(value string) ClobRewardId { return ClobRewardId(value) }
func ToCommentId(value string) CommentId       { return CommentId(value) }
func ToComboActivityId(value string) ComboActivityId {
	return ComboActivityId(value)
}
func ToCollectionId(value string) CollectionId { return CollectionId(value) }
func ToEventCreatorId(value string) EventCreatorId {
	return EventCreatorId(value)
}
func ToEventExternalPartnerMappingId(value int64) EventExternalPartnerMappingId {
	return EventExternalPartnerMappingId(value)
}
func ToEpochMilliseconds(value int64) EpochMilliseconds {
	return EpochMilliseconds(value)
}
func ToEventId(value string) EventId { return EventId(value) }
func ToImageOptimizationId(value string) ImageOptimizationId {
	return ImageOptimizationId(value)
}
func ToInternalUserId(value string) InternalUserId { return InternalUserId(value) }
func ToIsoCalendarDateString(value string) IsoCalendarDateString {
	return IsoCalendarDateString(value)
}
func ToIsoDateTimeString(value string) IsoDateTimeString { return IsoDateTimeString(value) }
func ToMixedDateTimeString(value string) MixedDateTimeString {
	return MixedDateTimeString(value)
}
func ToMarketId(value string) MarketId            { return MarketId(value) }
func ToNotificationId(value int64) NotificationId { return NotificationId(value) }
func ToOrderId(value string) OrderId              { return OrderId(value) }
func ToPartnerId(value int64) PartnerId           { return PartnerId(value) }
func ToPaginationCursor(value string) PaginationCursor {
	return PaginationCursor(value)
}
func ToPositionId(value string) PositionId { return PositionId(value) }
func ToRfqId(value string) RfqId           { return RfqId(value) }
func ToRfqQuoteId(value string) RfqQuoteId { return RfqQuoteId(value) }
func ToRfqRequestorPublicId(value string) RfqRequestorPublicId {
	return RfqRequestorPublicId(value)
}
func ToSeriesId(value string) SeriesId     { return SeriesId(value) }
func ToSportId(value int64) SportId        { return SportId(value) }
func ToTagId(value string) TagId           { return TagId(value) }
func ToTeamId(value int64) TeamId          { return TeamId(value) }
func ToTemplateId(value string) TemplateId { return TemplateId(value) }
func ToTransactionId(value string) TransactionId {
	return TransactionId(value)
}
func ToTokenId(value string) TokenId             { return TokenId(value) }
func ToDecimalString(value string) DecimalString { return DecimalString(value) }
func ToBaseUnits(value string) BaseUnits         { return BaseUnits(value) }

func to32ByteHexString(value string) (types.HexString, error) {
	if !types.IsHexString(value) || len(value) != 66 {
		return "", fmt.Errorf("Expected a 32-byte hex string, received: %s", value)
	}
	return types.HexString(value), nil
}

// ToBuilderCode validates and converts a 32-byte hex string to BuilderCode.
func ToBuilderCode(value string) (BuilderCode, error) {
	h, err := to32ByteHexString(value)
	if err != nil {
		return "", err
	}
	return BuilderCode(h), nil
}

// ToConditionId validates and converts a 31-byte or 32-byte hex string to ConditionId.
func ToConditionId(value string) (ConditionId, error) {
	if !types.IsHexString(value) || (len(value) != 64 && len(value) != 66) {
		return "", fmt.Errorf("Expected a 31-byte or 32-byte hex string, received: %s", value)
	}
	return ConditionId(value), nil
}

// ParseConditionId validates a 31-byte or 32-byte hex ConditionId.
func ParseConditionId(value string) (ConditionId, error) {
	if !types.IsHexString(value) || (len(value) != 64 && len(value) != 66) {
		return "", errors.New("Expected a 31-byte or 32-byte hex string")
	}
	return ConditionId(value), nil
}

// ParseConditionIdResponse validates hex syntax without constraining byte length.
func ParseConditionIdResponse(value string) (ConditionId, error) {
	if !types.IsHexString(value) {
		return "", errors.New("Expected a hex-encoded market condition ID")
	}
	return ConditionId(value), nil
}

func normalizeComboConditionId(value string) (string, bool) {
	if !types.IsHexString(value) {
		return "", false
	}
	normalized := strings.ToLower(value)
	if len(normalized) == 64 && strings.HasPrefix(normalized, "0x03") {
		return normalized, true
	}
	if len(normalized) == 66 && strings.HasPrefix(normalized, "0x03") &&
		(strings.HasSuffix(normalized, "00") || strings.HasSuffix(normalized, "01")) {
		return normalized[:len(normalized)-2], true
	}
	return "", false
}

// ToComboConditionId validates and normalizes a protocol v2 combo condition ID to canonical bytes31.
func ToComboConditionId(value string) (ComboConditionId, error) {
	if normalized, ok := normalizeComboConditionId(value); ok {
		return ComboConditionId(normalized), nil
	}
	return "", fmt.Errorf("Expected a protocol v2 combo condition ID, received: %s", value)
}

// ParseComboConditionId parses and normalizes a protocol v2 combo condition ID.
func ParseComboConditionId(value string) (ComboConditionId, error) {
	if normalized, ok := normalizeComboConditionId(value); ok {
		return ComboConditionId(normalized), nil
	}
	return "", errors.New("Expected a protocol v2 combo condition ID")
}

// ToQuestionId validates a 32-byte hex QuestionId.
func ToQuestionId(value string) (QuestionId, error) {
	h, err := to32ByteHexString(value)
	if err != nil {
		return "", err
	}
	return QuestionId(h), nil
}

// ParseQuestionId validates a 32-byte hex QuestionId.
func ParseQuestionId(value string) (QuestionId, error) {
	if !types.IsHexString(value) || len(value) != 66 {
		return "", errors.New("Expected a 32-byte hex string")
	}
	return QuestionId(value), nil
}

// ToResolutionRequestId validates a 32-byte hex ResolutionRequestId.
func ToResolutionRequestId(value string) (ResolutionRequestId, error) {
	h, err := to32ByteHexString(value)
	if err != nil {
		return "", err
	}
	return ResolutionRequestId(h), nil
}

// ParseEvmAddress validates a 20-byte 0x-prefixed EVM address.
func ParseEvmAddress(value string) (EvmAddress, error) {
	if !types.IsHexString(value) || len(value) != 42 {
		return "", errors.New("Expected an EVM address")
	}
	return EvmAddress(value), nil
}

// ParseCommonAddress validates an EVM address string and converts it to common.Address.
func ParseCommonAddress(value string) (common.Address, error) {
	addr, err := ParseEvmAddress(value)
	if err != nil {
		return common.Address{}, err
	}
	return addr.CommonAddress(), nil
}

// ParseTxHash validates a 32-byte 0x-prefixed transaction hash.
func ParseTxHash(value string) (TxHash, error) {
	if !types.IsHexString(value) || len(value) != 66 {
		return "", errors.New("Expected a transaction hash")
	}
	return TxHash(value), nil
}

// ParsePaginationCursor validates a non-empty pagination cursor string.
func ParsePaginationCursor(value string) (PaginationCursor, error) {
	if len(value) == 0 {
		return "", errors.New("Expected a non-empty pagination cursor")
	}
	return PaginationCursor(value), nil
}

// ParseTransactionId validates a non-empty transaction ID.
func ParseTransactionId(value string) (TransactionId, error) {
	if len(value) == 0 {
		return "", errors.New("Expected a non-empty transaction ID")
	}
	return TransactionId(value), nil
}

// ParseEpochMillisecondsString parses an unsigned decimal digit string as EpochMilliseconds.
func ParseEpochMillisecondsString(value string) (EpochMilliseconds, error) {
	if !digitsOnlyPattern.MatchString(value) {
		return 0, fmt.Errorf("expected epoch milliseconds digit string, received: %q", value)
	}
	v, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid epoch milliseconds %q: %w", value, err)
	}
	return EpochMilliseconds(v), nil
}

// ParseE6BigIntStringToDecimalString converts a 6-decimal-scaled unsigned integer string
// (e.g. "1500000") into a canonical DecimalString ("1.5").
func ParseE6BigIntStringToDecimalString(value string) (DecimalString, error) {
	if !digitsOnlyPattern.MatchString(value) {
		return "", fmt.Errorf("expected unsigned integer string for e6 value, received: %q", value)
	}
	scaled, ok := new(big.Int).SetString(value, 10)
	if !ok {
		return "", fmt.Errorf("invalid integer string: %q", value)
	}
	divisor := big.NewInt(1_000_000)
	whole, rem := new(big.Int).QuoRem(scaled, divisor, new(big.Int))
	frac := fmt.Sprintf("%06s", rem.String())
	frac = strings.TrimRight(frac, "0")
	if frac == "" {
		return DecimalString(whole.String()), nil
	}
	return DecimalString(whole.String() + "." + frac), nil
}

// FormatJSNumber formats a finite float64 consistently with JS String(number) for Decimalish values.
func FormatJSNumber(value float64) (DecimalString, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "", fmt.Errorf("expected finite number, received: %v", value)
	}
	if value == 0 {
		return "0", nil
	}
	abs := math.Abs(value)
	if abs >= 1e-6 && abs < 1e21 {
		return DecimalString(strconv.FormatFloat(value, 'f', -1, 64)), nil
	}
	return DecimalString(strconv.FormatFloat(value, 'e', -1, 64)), nil
}

// ParseEpochSecondsToMillisecondsJSON decodes a JSON integer epoch-seconds value into EpochMilliseconds
// (matching EpochSecondsToMillisecondsSchema in packages/bindings/src/shared.ts:394-397).
func ParseEpochSecondsToMillisecondsJSON(data []byte) (EpochMilliseconds, error) {
	sec, err := ParseJSONInt64(data)
	if err != nil {
		return 0, fmt.Errorf("expected epoch seconds integer: %w", err)
	}
	if sec > math.MaxInt64/1000 || sec < math.MinInt64/1000 {
		return 0, fmt.Errorf("epoch seconds %d overflows milliseconds", sec)
	}
	return ToEpochMilliseconds(sec * 1000), nil
}

// ParseDecimalishJSON decodes either a JSON string or JSON number into a DecimalString
// without converting JSON numbers through float64, preserving exact base-10 precision.
func ParseDecimalishJSON(data []byte) (DecimalString, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return "", errors.New("expected decimal string or number")
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", err
		}
		return DecimalString(s), nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var tok any
	if err := dec.Decode(&tok); err != nil {
		return "", fmt.Errorf("expected decimal string or number: %w", err)
	}
	num, ok := tok.(json.Number)
	if !ok {
		return "", fmt.Errorf("expected decimal string or number, got %s", string(trimmed))
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return "", fmt.Errorf("expected single JSON number, got %s", string(trimmed))
	}
	d, err := decimal.NewFromString(string(num))
	if err != nil {
		return "", fmt.Errorf("expected finite decimal number: %w", err)
	}
	return DecimalString(d.String()), nil
}

// ParsePositiveDecimalNumberJSON decodes a JSON number or numeric string and requires it to be > 0.
func ParsePositiveDecimalNumberJSON(data []byte) (float64, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return 0, errors.New("expected positive decimal number")
	}
	var f float64
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return 0, err
		}
		parsed, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return 0, fmt.Errorf("expected positive decimal number: %w", err)
		}
		f = parsed
	} else {
		if err := json.Unmarshal(trimmed, &f); err != nil {
			return 0, fmt.Errorf("expected positive decimal number: %w", err)
		}
	}
	if math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
		return 0, fmt.Errorf("expected positive decimal number, got %v", f)
	}
	return f, nil
}

// ParseEventIdJSON decodes either a JSON string or JSON integer into EventId.
func ParseEventIdJSON(data []byte) (EventId, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return "", errors.New("expected string or integer event ID")
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", err
		}
		return EventId(s), nil
	}
	if n, ok := parseJSONInt64(trimmed); ok {
		return EventId(strconv.FormatInt(n, 10)), nil
	}
	return "", fmt.Errorf("expected string or integer event ID, got %s", string(trimmed))
}

// ParseJSONInt64 parses a JSON integer token (rejecting floats, strings, booleans, null).
func ParseJSONInt64(data []byte) (int64, error) {
	if n, ok := parseJSONInt64(bytes.TrimSpace(data)); ok {
		return n, nil
	}
	return 0, fmt.Errorf("expected JSON integer, got %s", string(bytes.TrimSpace(data)))
}

func parseJSONInt64(trimmed []byte) (int64, bool) {
	if len(trimmed) == 0 {
		return 0, false
	}
	if trimmed[0] == '"' || trimmed[0] == '{' || trimmed[0] == '[' || trimmed[0] == 't' || trimmed[0] == 'f' || trimmed[0] == 'n' {
		return 0, false
	}
	// Fast path for plain integer tokens.
	if v, err := strconv.ParseInt(string(trimmed), 10, 64); err == nil {
		return v, true
	}
	// Handle scientific/decimal integers like 1e3 if finite and exact integer.
	f, err := strconv.ParseFloat(string(trimmed), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f {
		return 0, false
	}
	if f < math.MinInt64 || f > math.MaxInt64 {
		return 0, false
	}
	return int64(f), true
}

func parseJSONBigInt(trimmed []byte) (*big.Int, bool) {
	if len(trimmed) == 0 {
		return nil, false
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return nil, false
		}
		if !digitsOnlyPattern.MatchString(s) {
			return nil, false
		}
		v, ok := new(big.Int).SetString(s, 10)
		return v, ok
	}
	if n, ok := parseJSONInt64(trimmed); ok {
		return big.NewInt(n), true
	}
	// Support very large non-string JSON integers.
	s := string(trimmed)
	if digitsOnlyPattern.MatchString(s) || (len(s) > 1 && s[0] == '-' && digitsOnlyPattern.MatchString(s[1:])) {
		v, ok := new(big.Int).SetString(s, 10)
		return v, ok
	}
	return nil, false
}

func formatUTCMilliseconds(t time.Time) IsoDateTimeString {
	u := t.UTC()
	return IsoDateTimeString(u.Format("2006-01-02T15:04:05") + fmt.Sprintf(".%03dZ", u.Nanosecond()/1_000_000))
}

func millisToIsoDateTimeString(ms int64) IsoDateTimeString {
	return formatUTCMilliseconds(time.UnixMilli(ms))
}

// ParseDateLikeStringToIsoDateTimeString normalizes YYYY-MM-DD and Postgres-style
// datetime strings (space separator or short timezone offset like "+00") to UTC
// ISO 8601 strings while leaving already-valid ISO 8601 strings unchanged.
func ParseDateLikeStringToIsoDateTimeString(value string) (IsoDateTimeString, error) {
	if calendarDatePattern.MatchString(value) {
		parsed, err := time.Parse("2006-01-02", value)
		if err != nil {
			return "", fmt.Errorf("Invalid datetime: %s", value)
		}
		return formatUTCMilliseconds(parsed), nil
	}

	if match := postgresDateTimeRegex.FindStringSubmatch(value); match != nil {
		datePart := match[1]
		separator := match[2]
		timePart := match[3]
		hours := match[4]
		minutes := match[5]
		if separator == " " || minutes == "" {
			if minutes == "" {
				minutes = "00"
			}
			rebuilt := datePart + "T" + timePart + hours + ":" + minutes
			parsed, err := time.Parse(time.RFC3339Nano, rebuilt)
			if err != nil {
				return "", fmt.Errorf("Invalid datetime: %s", value)
			}
			// Also ensure timezone offset hours/minutes are in valid bounds (00..23, 00..59).
			oh, _ := strconv.Atoi(hours[1:])
			om, _ := strconv.Atoi(minutes)
			if oh > 23 || om > 59 {
				return "", fmt.Errorf("Invalid datetime: %s", value)
			}
			return formatUTCMilliseconds(parsed), nil
		}
	}

	return IsoDateTimeString(value), nil
}

// ParseDateLikeToIsoDateTimeStringJSON decodes an epoch-millisecond integer/digit-string
// or date-like string into an IsoDateTimeString.
func ParseDateLikeToIsoDateTimeStringJSON(data []byte) (IsoDateTimeString, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return "", errors.New("expected date-like value")
	}
	if n, ok := parseJSONInt64(trimmed); ok {
		return millisToIsoDateTimeString(n), nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", err
		}
		if digitsOnlyPattern.MatchString(s) {
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return "", fmt.Errorf("invalid epoch milliseconds %q: %w", s, err)
			}
			return millisToIsoDateTimeString(n), nil
		}
		return ParseDateLikeStringToIsoDateTimeString(s)
	}
	return "", fmt.Errorf("expected date-like string or epoch integer, got %s", string(trimmed))
}

var (
	epochMillisecondsMin = big.NewInt(1_000_000_000_000)
	epochMicrosecondsMin = big.NewInt(1_000_000_000_000_000)
	bigOneThousand       = big.NewInt(1_000)
	bigOneMillion        = big.NewInt(1_000_000)
)

// EpochToIsoDateTimeString converts a seconds (<1e12), milliseconds (<1e15),
// or microseconds (>=1e15) epoch timestamp into an ISO 8601 UTC string.
func EpochToIsoDateTimeString(value *big.Int) IsoDateTimeString {
	if value.Cmp(epochMicrosecondsMin) < 0 {
		ms := new(big.Int).Set(value)
		if value.Cmp(epochMillisecondsMin) < 0 {
			ms.Mul(ms, bigOneThousand)
		}
		return millisToIsoDateTimeString(ms.Int64())
	}
	secs, micros := new(big.Int).QuoRem(value, bigOneMillion, new(big.Int))
	if micros.Sign() < 0 {
		micros.Add(micros, bigOneMillion)
		secs.Sub(secs, big.NewInt(1))
	}
	t := time.Unix(secs.Int64(), 0).UTC()
	return IsoDateTimeString(t.Format("2006-01-02T15:04:05") + fmt.Sprintf(".%06dZ", micros.Int64()))
}

// ParseEpochLikeToIsoDateTimeStringJSON decodes epoch seconds/milliseconds/microseconds
// (as JSON number or digit string) or a date-like string into an IsoDateTimeString.
func ParseEpochLikeToIsoDateTimeStringJSON(data []byte) (IsoDateTimeString, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return "", errors.New("expected epoch or date-like value")
	}
	if v, ok := parseJSONBigInt(trimmed); ok {
		return EpochToIsoDateTimeString(v), nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", err
		}
		return ParseDateLikeStringToIsoDateTimeString(s)
	}
	return "", fmt.Errorf("expected epoch or date-like value, got %s", string(trimmed))
}

// ParseOptionalDateLikeToIsoDateTimeStringJSON mirrors OptionalDateLikeToIsoDateTimeStringSchema:
// numeric/string 0 yields nil; otherwise converts ms epoch or date-like string.
func ParseOptionalDateLikeToIsoDateTimeStringJSON(data []byte) (*IsoDateTimeString, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("expected optional date-like value")
	}
	if n, ok := parseJSONInt64(trimmed); ok {
		if n == 0 {
			return nil, nil
		}
		iso := millisToIsoDateTimeString(n)
		return &iso, nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return nil, err
		}
		if digitsOnlyPattern.MatchString(s) {
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("invalid epoch milliseconds %q: %w", s, err)
			}
			if n == 0 {
				return nil, nil
			}
			iso := millisToIsoDateTimeString(n)
			return &iso, nil
		}
		iso, err := ParseDateLikeStringToIsoDateTimeString(s)
		if err != nil {
			return nil, err
		}
		return &iso, nil
	}
	return nil, fmt.Errorf("expected optional date-like value, got %s", string(trimmed))
}

// ParseOptionalEpochLikeToIsoDateTimeStringJSON mirrors OptionalEpochLikeToIsoDateTimeStringSchema:
// numeric/string 0 yields nil; <1e12 treated as seconds, otherwise ms; or date-like string.
func ParseOptionalEpochLikeToIsoDateTimeStringJSON(data []byte) (*IsoDateTimeString, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("expected optional epoch-like value")
	}
	if n, ok := parseJSONInt64(trimmed); ok {
		if n == 0 {
			return nil, nil
		}
		ms := n
		if ms < 1_000_000_000_000 {
			ms *= 1000
		}
		iso := millisToIsoDateTimeString(ms)
		return &iso, nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return nil, err
		}
		if digitsOnlyPattern.MatchString(s) {
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("invalid epoch value %q: %w", s, err)
			}
			if n == 0 {
				return nil, nil
			}
			ms := n
			if ms < 1_000_000_000_000 {
				ms *= 1000
			}
			iso := millisToIsoDateTimeString(ms)
			return &iso, nil
		}
		iso, err := ParseDateLikeStringToIsoDateTimeString(s)
		if err != nil {
			return nil, err
		}
		return &iso, nil
	}
	return nil, fmt.Errorf("expected optional epoch-like value, got %s", string(trimmed))
}

// EmptyStringToNull normalizes an empty string pointer to nil.
func EmptyStringToNull(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	return value
}

// EmptyStringToUndefined normalizes an empty string pointer to nil (Go equivalent of undefined).
func EmptyStringToUndefined(value *string) *string {
	return EmptyStringToNull(value)
}

// ParseOptionalDecimalStringJSON normalizes missing, null, or empty string "" to nil.
func ParseOptionalDecimalStringJSON(data []byte) (*DecimalString, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return nil, fmt.Errorf("expected optional decimal string: %w", err)
	}
	if s == "" {
		return nil, nil
	}
	ds := DecimalString(s)
	return &ds, nil
}
