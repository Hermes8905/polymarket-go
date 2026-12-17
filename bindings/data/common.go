// 翻译自 packages/bindings/src/data/common.ts
//
// 裁剪说明：
//   - 保留 ActivityType / OpaqueActivityType / TipSide / SortDirection / ParseCanonicalMarketConditionId
//   - 移除 TradeFilterType / TradeFilterTypeSchema（仅用于已裁剪的 /v2/trades 成交列表）
package data

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/protocol"
	"github.com/shopspring/decimal"
)

// ActivityType enumerates activity types known to this SDK version.
// New types can appear in the activity feed before a release lists them;
// those rows parse with an unlisted raw string (see IsKnownActivityType / OpaqueActivityType).
type ActivityType string

const (
	ActivityTypeTrade              ActivityType = "TRADE"
	ActivityTypeSplit              ActivityType = "SPLIT"
	ActivityTypeMerge              ActivityType = "MERGE"
	ActivityTypeRedeem             ActivityType = "REDEEM"
	ActivityTypeReward             ActivityType = "REWARD"
	ActivityTypeConversion         ActivityType = "CONVERSION"
	ActivityTypeMigration          ActivityType = "MIGRATION"
	ActivityTypeMakerRebate        ActivityType = "MAKER_REBATE"
	ActivityTypeReferralReward     ActivityType = "REFERRAL_REWARD"
	ActivityTypeYield              ActivityType = "YIELD"
	ActivityTypeDeposit            ActivityType = "DEPOSIT"
	ActivityTypeWithdrawal         ActivityType = "WITHDRAWAL"
	ActivityTypeTakerRebate        ActivityType = "TAKER_REBATE"
	ActivityTypeTip                ActivityType = "TIP"
	ActivityTypeDirectionalSplit   ActivityType = "DIRECTIONAL_SPLIT"
	ActivityTypeDirectionalMerge   ActivityType = "DIRECTIONAL_MERGE"
	ActivityTypeThresholdCompose   ActivityType = "THRESHOLD_COMPOSE"
	ActivityTypeThresholdDecompose ActivityType = "THRESHOLD_DECOMPOSE"
)

// IsKnown reports whether t is listed in ActivityType.
func (t ActivityType) IsKnown() bool {
	switch t {
	case ActivityTypeTrade,
		ActivityTypeSplit,
		ActivityTypeMerge,
		ActivityTypeRedeem,
		ActivityTypeReward,
		ActivityTypeConversion,
		ActivityTypeMigration,
		ActivityTypeMakerRebate,
		ActivityTypeReferralReward,
		ActivityTypeYield,
		ActivityTypeDeposit,
		ActivityTypeWithdrawal,
		ActivityTypeTakerRebate,
		ActivityTypeTip,
		ActivityTypeDirectionalSplit,
		ActivityTypeDirectionalMerge,
		ActivityTypeThresholdCompose,
		ActivityTypeThresholdDecompose:
		return true
	default:
		return false
	}
}

// ParseActivityType validates that value is a known ActivityType.
func ParseActivityType(value string) (ActivityType, error) {
	t := ActivityType(value)
	if !t.IsKnown() {
		return "", fmt.Errorf("invalid ActivityType: %q", value)
	}
	return t, nil
}

// Validate checks that t is a known ActivityType.
func (t ActivityType) Validate() error {
	_, err := ParseActivityType(string(t))
	return err
}

// UnmarshalJSON decodes and validates a known ActivityType.
func (t *ActivityType) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	parsed, err := ParseActivityType(s)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

// OpaqueActivityType wraps an unlisted activity type string served by Data API v2.
// Read the served type via String().
type OpaqueActivityType struct {
	raw string
}

// NewOpaqueActivityType wraps a non-empty raw unlisted activity type string.
func NewOpaqueActivityType(raw string) OpaqueActivityType {
	return OpaqueActivityType{raw: raw}
}

// String returns the served raw activity type string.
func (o OpaqueActivityType) String() string {
	return o.raw
}

// TipSide indicates the direction of a TIP from the row wallet's perspective.
type TipSide string

const (
	TipSideIn  TipSide = "IN"
	TipSideOut TipSide = "OUT"
)

// ParseTipSide validates a TipSide value ("IN" or "OUT").
func ParseTipSide(value string) (TipSide, error) {
	switch TipSide(value) {
	case TipSideIn, TipSideOut:
		return TipSide(value), nil
	default:
		return "", fmt.Errorf("invalid TipSide: %q", value)
	}
}

// Validate checks that s is a valid TipSide.
func (s TipSide) Validate() error {
	_, err := ParseTipSide(string(s))
	return err
}

// UnmarshalJSON decodes and validates TipSide.
func (s *TipSide) UnmarshalJSON(raw []byte) error {
	var str string
	if err := json.Unmarshal(raw, &str); err != nil {
		return err
	}
	parsed, err := ParseTipSide(str)
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}

// SortDirection specifies the sort order of a listed feed.
type SortDirection string

const (
	SortDirectionAsc  SortDirection = "ASC"
	SortDirectionDesc SortDirection = "DESC"
)

// ParseSortDirection validates a SortDirection value ("ASC" or "DESC").
func ParseSortDirection(value string) (SortDirection, error) {
	switch SortDirection(value) {
	case SortDirectionAsc, SortDirectionDesc:
		return SortDirection(value), nil
	default:
		return "", fmt.Errorf("invalid SortDirection: %q", value)
	}
}

// Validate checks that d is a valid SortDirection.
func (d SortDirection) Validate() error {
	_, err := ParseSortDirection(string(d))
	return err
}

// UnmarshalJSON decodes and validates SortDirection.
func (d *SortDirection) UnmarshalJSON(raw []byte) error {
	var str string
	if err := json.Unmarshal(raw, &str); err != nil {
		return err
	}
	parsed, err := ParseSortDirection(str)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

func isSupportedMarketConditionId(conditionId bindings.ConditionId) bool {
	if len(conditionId) == 66 {
		return true
	}
	normalized := strings.ToLower(string(conditionId))
	return strings.HasPrefix(normalized, "0x01") ||
		strings.HasPrefix(normalized, "0x02") ||
		protocol.IsDirectionalConditionId(normalized)
}

func toCanonicalMarketConditionId(conditionId bindings.ConditionId) (bindings.ConditionId, error) {
	padded := string(conditionId)
	if len(padded) == 64 {
		padded += "00"
	}
	return bindings.ToConditionId(strings.ToLower(padded))
}

// ParseCanonicalMarketConditionId validates a canonical 32-byte market condition ID
// or a 31-byte protocol v2 market condition ID (right-padded to 32 bytes and lowercased).
// Combo condition IDs (31-byte 0x03...) are rejected.
// Matches CanonicalMarketConditionIdSchema in packages/bindings/src/data/common.ts:111-114.
func ParseCanonicalMarketConditionId(value string) (bindings.ConditionId, error) {
	cid, err := bindings.ParseConditionId(value)
	if err != nil {
		return "", err
	}
	if !isSupportedMarketConditionId(cid) {
		return "", errors.New("Expected a 32-byte condition ID or a 31-byte protocol v2 market condition ID")
	}
	return toCanonicalMarketConditionId(cid)
}

// Shared unexported JSON decoding helpers for the data package.

func isNullOrEmpty(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null"))
}

func decodeObject(rawBytes []byte, name string) (map[string]json.RawMessage, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rawBytes, &raw); err != nil {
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
	trimmed := bytes.TrimSpace(v)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", fmt.Errorf("field %s must be string", field)
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return "", fmt.Errorf("field %s must be string: %w", field, err)
	}
	return s, nil
}

func reqBool(raw map[string]json.RawMessage, field string) (bool, error) {
	v, ok := raw[field]
	if !ok {
		return false, fmt.Errorf("missing required field %s", field)
	}
	trimmed := bytes.TrimSpace(v)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return false, fmt.Errorf("field %s must be boolean", field)
	}
	var b bool
	if err := json.Unmarshal(trimmed, &b); err != nil {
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

// reqDecimalish decodes a required Decimalish field (JSON number or numeric string)
// into a DecimalString while verifying exact base-10 numeric syntax (never via float64).
func reqDecimalish(raw map[string]json.RawMessage, field string) (bindings.DecimalString, error) {
	v, ok := raw[field]
	if !ok {
		return "", fmt.Errorf("missing required field %s", field)
	}
	ds, err := bindings.ParseDecimalishJSON(v)
	if err != nil {
		return "", fmt.Errorf("field %s: %w", field, err)
	}
	if _, err := decimal.NewFromString(string(ds)); err != nil {
		return "", fmt.Errorf("field %s: invalid decimal value %q: %w", field, ds, err)
	}
	return ds, nil
}

// optText implements OptionalTextSchema: missing or "" -> nil; non-empty string -> *string.
// Rejects JSON null and non-string values to match z.string().optional().
func optText(raw map[string]json.RawMessage, field string) (*string, error) {
	v, ok := raw[field]
	if !ok {
		return nil, nil
	}
	trimmed := bytes.TrimSpace(v)
	if len(trimmed) == 0 {
		return nil, nil
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return nil, fmt.Errorf("field %s must be string", field)
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return nil, fmt.Errorf("field %s must be string: %w", field, err)
	}
	if s == "" {
		return nil, nil
	}
	return &s, nil
}

// optUnknownOutcomeIndex implements UnknownOutcomeIndexToUndefinedSchema:
// missing or sentinel 999 -> nil; otherwise integer -> *int.
func optUnknownOutcomeIndex(raw map[string]json.RawMessage, field string) (*int, error) {
	v, ok := raw[field]
	if !ok {
		return nil, nil
	}
	trimmed := bytes.TrimSpace(v)
	if len(trimmed) == 0 {
		return nil, nil
	}
	n, err := bindings.ParseJSONInt64(trimmed)
	if err != nil {
		return nil, fmt.Errorf("field %s: %w", field, err)
	}
	if n == 999 {
		return nil, nil
	}
	idx := int(n)
	return &idx, nil
}

// optEpochSecondsToMs implements `z.preprocess(v => v === 0 ? undefined : v, EpochSecondsToMillisecondsSchema.optional())`.
func optEpochSecondsToMs(raw map[string]json.RawMessage, field string) (*bindings.EpochMilliseconds, error) {
	v, ok := raw[field]
	if !ok {
		return nil, nil
	}
	trimmed := bytes.TrimSpace(v)
	if len(trimmed) == 0 {
		return nil, nil
	}
	sec, err := bindings.ParseJSONInt64(trimmed)
	if err != nil {
		return nil, fmt.Errorf("field %s: %w", field, err)
	}
	if sec == 0 {
		return nil, nil
	}
	ms, err := bindings.ParseEpochSecondsToMillisecondsJSON(trimmed)
	if err != nil {
		return nil, fmt.Errorf("field %s: %w", field, err)
	}
	return &ms, nil
}

func optBool(raw map[string]json.RawMessage, field string) (*bool, error) {
	v, ok := raw[field]
	if !ok {
		return nil, nil
	}
	trimmed := bytes.TrimSpace(v)
	if len(trimmed) == 0 {
		return nil, nil
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return nil, fmt.Errorf("field %s must be boolean", field)
	}
	var b bool
	if err := json.Unmarshal(trimmed, &b); err != nil {
		return nil, fmt.Errorf("field %s must be boolean: %w", field, err)
	}
	return &b, nil
}
