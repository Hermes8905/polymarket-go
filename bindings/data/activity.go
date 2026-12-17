// 翻译自 packages/bindings/src/data/activity.ts
//
// 裁剪说明：
//   - 保留 /v2/activity 所需完整 Activity 联合模型与校验（包含普通市场与混排中的 is_combo 行、
//     Range-event 行、TIP 行以及未知/未枚举类型的不透明降级）与 ListActivityResponse
//   - 移除 /v2/activity/combos（ComboActivityType / ComboActivity* / ListComboActivityResponse）
//     与 /v2/trades（Trade / TradeSchema / ListTradesResponse）（全仓零调用）
package data

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Hermes8905/polymarket-go/bindings"
	"github.com/Hermes8905/polymarket-go/bindings/protocol"
)

// ActivityBase holds the account-level fields shared by every Activity variant.
type ActivityBase struct {
	Wallet                bindings.EvmAddress        `json:"wallet"`
	Timestamp             bindings.EpochMilliseconds `json:"timestamp"`
	TransactionHash       bindings.TxHash            `json:"transactionHash"`
	Name                  *string                    `json:"name"`
	Pseudonym             *string                    `json:"pseudonym"`
	Bio                   *string                    `json:"bio"`
	ProfileImage          *string                    `json:"profileImage"`
	ProfileImageOptimized *string                    `json:"profileImageOptimized"`
}

// ClobTradeActivity represents an ordinary market TRADE activity (isCombo == false).
type ClobTradeActivity struct {
	ActivityBase
	Type         ActivityType           `json:"type"`
	IsCombo      bool                   `json:"isCombo"`
	Side         bindings.OrderSide     `json:"side"`
	Shares       bindings.DecimalString `json:"shares"`
	Amount       bindings.DecimalString `json:"amount"`
	Price        bindings.DecimalString `json:"price"`
	Title        string                 `json:"title"`
	Icon         *string                `json:"icon"`
	ConditionId  bindings.ConditionId   `json:"conditionId"`
	AssetId      bindings.ClobAssetId   `json:"assetId"`
	TokenId      bindings.ClobAssetId   `json:"tokenId"`
	Outcome      string                 `json:"outcome"`
	OutcomeIndex *int                   `json:"outcomeIndex,omitempty"`
	Slug         string                 `json:"slug"`
	EventSlug    *string                `json:"eventSlug,omitempty"`
}

// ComboTradeActivity represents a protocol v2 Combo basket TRADE activity (isCombo == true).
type ComboTradeActivity struct {
	ActivityBase
	Type         ActivityType              `json:"type"`
	IsCombo      bool                      `json:"isCombo"`
	Side         bindings.OrderSide        `json:"side"`
	Shares       bindings.DecimalString    `json:"shares"`
	Amount       bindings.DecimalString    `json:"amount"`
	Price        bindings.DecimalString    `json:"price"`
	Title        string                    `json:"title"`
	Icon         *string                   `json:"icon"`
	ConditionId  bindings.ComboConditionId `json:"conditionId"`
	PositionId   bindings.PositionId       `json:"positionId"`
	Outcome      *string                   `json:"outcome,omitempty"`
	OutcomeIndex *int                      `json:"outcomeIndex,omitempty"`
}

// OpaqueActivity represents an activity row whose served type is not listed in ActivityType.
// Only the shared ActivityBase fields and the opaque type survive normalization.
type OpaqueActivity struct {
	ActivityBase
	Type OpaqueActivityType `json:"type"`
}

// Activity represents a discriminated wallet account history row from GET /v2/activity
// (matching Activity and ActivitySchema in packages/bindings/src/data/activity.ts:412-435,616-942).
//
// For rows whose type is not listed in ActivityType, IsKnownType() returns false,
// OpaqueType() returns the served opaque type, and only ActivityBase fields are populated.
type Activity struct {
	ActivityBase

	Type ActivityType `json:"type"`

	// Variant-specific fields (only populated for variants that define them).
	IsCombo          bool                         `json:"isCombo,omitempty"`
	Side             *bindings.OrderSide          `json:"side,omitempty"`
	TipSide          *TipSide                     `json:"tipSide,omitempty"`
	Shares           *bindings.DecimalString      `json:"shares,omitempty"`
	Amount           *bindings.DecimalString      `json:"amount,omitempty"`
	Price            *bindings.DecimalString      `json:"price,omitempty"`
	ConditionId      *bindings.ConditionId        `json:"conditionId,omitempty"`
	ComboConditionId *bindings.ComboConditionId   `json:"comboConditionId,omitempty"`
	AssetId          *bindings.ClobAssetId        `json:"assetId,omitempty"`
	TokenId          *bindings.ClobAssetId        `json:"tokenId,omitempty"`
	PositionId       *bindings.PositionId         `json:"positionId,omitempty"`
	EventId          *protocol.DirectionalEventId `json:"eventId,omitempty"`
	Title            *string                      `json:"title,omitempty"`
	Slug             *string                      `json:"slug,omitempty"`
	Icon             *string                      `json:"icon,omitempty"`
	EventSlug        *string                      `json:"eventSlug,omitempty"`
	Outcome          *string                      `json:"outcome,omitempty"`
	OutcomeIndex     *int                         `json:"outcomeIndex,omitempty"`
}

// IsKnownType reports whether this activity's Type is listed in ActivityType.
func (a Activity) IsKnownType() bool {
	return a.Type.IsKnown()
}

// OpaqueType returns the OpaqueActivityType when this activity's Type is not listed in ActivityType.
func (a Activity) OpaqueType() (OpaqueActivityType, bool) {
	if a.Type.IsKnown() || a.Type == "" {
		return OpaqueActivityType{}, false
	}
	return NewOpaqueActivityType(string(a.Type)), true
}

// AsOpaque narrows this activity to OpaqueActivity when its Type is unlisted.
func (a Activity) AsOpaque() (*OpaqueActivity, bool) {
	ot, ok := a.OpaqueType()
	if !ok {
		return nil, false
	}
	return &OpaqueActivity{
		ActivityBase: a.ActivityBase,
		Type:         ot,
	}, true
}

// AsClobTrade narrows this activity to ClobTradeActivity when Type == TRADE and !IsCombo.
func (a Activity) AsClobTrade() (*ClobTradeActivity, bool) {
	if a.Type != ActivityTypeTrade || a.IsCombo {
		return nil, false
	}
	if a.Side == nil || a.Shares == nil || a.Amount == nil || a.Price == nil ||
		a.Title == nil || a.ConditionId == nil || a.AssetId == nil ||
		a.Outcome == nil || a.Slug == nil {
		return nil, false
	}
	tokenID := *a.AssetId
	if a.TokenId != nil {
		tokenID = *a.TokenId
	}
	return &ClobTradeActivity{
		ActivityBase: a.ActivityBase,
		Type:         ActivityTypeTrade,
		IsCombo:      false,
		Side:         *a.Side,
		Shares:       *a.Shares,
		Amount:       *a.Amount,
		Price:        *a.Price,
		Title:        *a.Title,
		Icon:         a.Icon,
		ConditionId:  *a.ConditionId,
		AssetId:      *a.AssetId,
		TokenId:      tokenID,
		Outcome:      *a.Outcome,
		OutcomeIndex: a.OutcomeIndex,
		Slug:         *a.Slug,
		EventSlug:    a.EventSlug,
	}, true
}

// AsComboTrade narrows this activity to ComboTradeActivity when Type == TRADE and IsCombo.
func (a Activity) AsComboTrade() (*ComboTradeActivity, bool) {
	if a.Type != ActivityTypeTrade || !a.IsCombo {
		return nil, false
	}
	if a.Side == nil || a.Shares == nil || a.Amount == nil || a.Price == nil ||
		a.Title == nil || a.ComboConditionId == nil || a.PositionId == nil {
		return nil, false
	}
	return &ComboTradeActivity{
		ActivityBase: a.ActivityBase,
		Type:         ActivityTypeTrade,
		IsCombo:      true,
		Side:         *a.Side,
		Shares:       *a.Shares,
		Amount:       *a.Amount,
		Price:        *a.Price,
		Title:        *a.Title,
		Icon:         a.Icon,
		ConditionId:  *a.ComboConditionId,
		PositionId:   *a.PositionId,
		Outcome:      a.Outcome,
		OutcomeIndex: a.OutcomeIndex,
	}, true
}

type rawActivity struct {
	proxyWallet           bindings.EvmAddress
	timestamp             bindings.EpochMilliseconds
	conditionId           *bindings.ConditionId
	eventId               *protocol.DirectionalEventId
	actType               string
	size                  bindings.DecimalString
	usdcSize              bindings.DecimalString
	transactionHash       bindings.TxHash
	price                 bindings.DecimalString
	tokenId               *bindings.ClobAssetId
	side                  *string
	isCombo               bool
	outcomeIndex          *int
	title                 *string
	slug                  *string
	icon                  *string
	eventSlug             *string
	outcome               *string
	name                  *string
	pseudonym             *string
	bio                   *string
	profileImage          *string
	profileImageOptimized *string
}

// ParseActivity decodes, validates, and normalizes a wire snake_case /v2/activity row into Activity.
func ParseActivity(rawBytes []byte) (Activity, error) {
	raw, err := decodeObject(rawBytes, "activity")
	if err != nil {
		return Activity{}, err
	}

	// moveEventIdFromConditionId (activity.ts:608-614):
	// Event-level rows carry the 29-byte protocol event ID (60 chars) in `condition_id`.
	if condRaw, hasCond := raw["condition_id"]; hasCond {
		var condStr string
		if err := json.Unmarshal(condRaw, &condStr); err == nil && len(condStr) == 60 {
			raw["event_id"] = condRaw
			delete(raw, "condition_id")
		}
	}

	parsed, err := parseRawActivity(raw)
	if err != nil {
		return Activity{}, err
	}
	return normalizeActivity(parsed)
}

func parseRawActivity(raw map[string]json.RawMessage) (rawActivity, error) {
	walletStr, err := reqString(raw, "proxy_wallet")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	wallet, err := bindings.ParseEvmAddress(walletStr)
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: proxy_wallet: %w", err)
	}

	tsRaw, ok := raw["timestamp"]
	if !ok {
		return rawActivity{}, errors.New("activity: missing required field timestamp")
	}
	ts, err := bindings.ParseEpochSecondsToMillisecondsJSON(tsRaw)
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: timestamp: %w", err)
	}

	condStr, err := optText(raw, "condition_id")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	var condID *bindings.ConditionId
	if condStr != nil {
		parsedCond, err := bindings.ParseConditionId(*condStr)
		if err != nil {
			return rawActivity{}, fmt.Errorf("activity: condition_id: %w", err)
		}
		condID = &parsedCond
	}

	// Unrecognized event_id drops eventId instead of failing the page (activity.ts:625).
	var eventID *protocol.DirectionalEventId
	if evRaw, hasEv := raw["event_id"]; hasEv {
		var evStr string
		if err := json.Unmarshal(evRaw, &evStr); err == nil {
			if parsedEv, err := protocol.ParseDirectionalEventId(evStr); err == nil {
				eventID = &parsedEv
			}
		}
	}

	actType, err := reqString(raw, "type")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	if len(actType) == 0 {
		return rawActivity{}, errors.New("activity: field type must be non-empty")
	}

	size, err := reqDecimalish(raw, "size")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	usdcSize, err := reqDecimalish(raw, "usdc_size")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}

	txHashStr, err := reqString(raw, "transaction_hash")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	txHash, err := bindings.ParseTxHash(txHashStr)
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: transaction_hash: %w", err)
	}

	price, err := reqDecimalish(raw, "price")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}

	tokStr, err := optText(raw, "token_id")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	var tokenID *bindings.ClobAssetId
	if tokStr != nil {
		v := bindings.ClobAssetId(*tokStr)
		tokenID = &v
	}

	sideStr, err := optText(raw, "side")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	if sideStr != nil {
		_, errOrder := bindings.ParseOrderSide(*sideStr)
		_, errTip := ParseTipSide(*sideStr)
		if errOrder != nil && errTip != nil {
			return rawActivity{}, fmt.Errorf("activity: side: invalid side %q", *sideStr)
		}
	}

	isComboPtr, err := optBool(raw, "is_combo")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	isCombo := isComboPtr != nil && *isComboPtr

	outcomeIndex, err := optUnknownOutcomeIndex(raw, "outcome_index")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	title, err := optText(raw, "title")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	slug, err := optText(raw, "slug")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	icon, err := optText(raw, "icon")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	eventSlug, err := optText(raw, "event_slug")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	outcome, err := optText(raw, "outcome")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	name, err := optText(raw, "name")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	pseudonym, err := optText(raw, "pseudonym")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	bio, err := optText(raw, "bio")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	profileImage, err := optText(raw, "profile_image")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}
	profileImageOptimized, err := optText(raw, "profile_image_optimized")
	if err != nil {
		return rawActivity{}, fmt.Errorf("activity: %w", err)
	}

	// superRefine (activity.ts:658-675): reject malformed Combo condition IDs before normalization.
	if isCombo && (ActivityType(actType) == ActivityTypeTrade ||
		ActivityType(actType) == ActivityTypeRedeem ||
		ActivityType(actType) == ActivityTypeSplit ||
		ActivityType(actType) == ActivityTypeMerge) {
		if condID == nil {
			return rawActivity{}, errors.New("activity: condition_id: Expected a protocol v2 combo condition ID")
		}
		if _, err := bindings.ParseComboConditionId(string(*condID)); err != nil {
			return rawActivity{}, fmt.Errorf("activity: condition_id: %w", err)
		}
	}

	return rawActivity{
		proxyWallet:           wallet,
		timestamp:             ts,
		conditionId:           condID,
		eventId:               eventID,
		actType:               actType,
		size:                  size,
		usdcSize:              usdcSize,
		transactionHash:       txHash,
		price:                 price,
		tokenId:               tokenID,
		side:                  sideStr,
		isCombo:               isCombo,
		outcomeIndex:          outcomeIndex,
		title:                 title,
		slug:                  slug,
		icon:                  icon,
		eventSlug:             eventSlug,
		outcome:               outcome,
		name:                  name,
		pseudonym:             pseudonym,
		bio:                   bio,
		profileImage:          profileImage,
		profileImageOptimized: profileImageOptimized,
	}, nil
}

func normalizeActivity(a rawActivity) (Activity, error) {
	base := ActivityBase{
		Wallet:                a.proxyWallet,
		Timestamp:             a.timestamp,
		TransactionHash:       a.transactionHash,
		Name:                  a.name,
		Pseudonym:             a.pseudonym,
		Bio:                   a.bio,
		ProfileImage:          a.profileImage,
		ProfileImageOptimized: a.profileImageOptimized,
	}

	switch ActivityType(a.actType) {
	case ActivityTypeTrade:
		return normalizeTradeActivity(a, base)
	case ActivityTypeRedeem:
		return normalizeRedeemActivity(a, base)
	case ActivityTypeSplit, ActivityTypeMerge:
		amount := a.usdcSize
		if a.isCombo {
			cid, err := expectComboConditionID(a.conditionId)
			if err != nil {
				return Activity{}, err
			}
			return Activity{
				ActivityBase:     base,
				Type:             ActivityType(a.actType),
				IsCombo:          true,
				ComboConditionId: &cid,
				Amount:           &amount,
				Title:            a.title,
				Icon:             a.icon,
			}, nil
		}
		if a.conditionId == nil {
			return Activity{}, expectPresentErr("condition_id")
		}
		if a.title == nil {
			return Activity{}, expectPresentErr("title")
		}
		if a.slug == nil {
			return Activity{}, expectPresentErr("slug")
		}
		if a.eventSlug == nil {
			return Activity{}, expectPresentErr("event_slug")
		}
		return Activity{
			ActivityBase: base,
			Type:         ActivityType(a.actType),
			IsCombo:      false,
			ConditionId:  a.conditionId,
			Amount:       &amount,
			Title:        a.title,
			Slug:         a.slug,
			Icon:         a.icon,
			EventSlug:    a.eventSlug,
		}, nil
	case ActivityTypeConversion:
		if a.conditionId == nil {
			return Activity{}, expectPresentErr("condition_id")
		}
		if a.title == nil {
			return Activity{}, expectPresentErr("title")
		}
		if a.slug == nil {
			return Activity{}, expectPresentErr("slug")
		}
		if a.eventSlug == nil {
			return Activity{}, expectPresentErr("event_slug")
		}
		amount := a.usdcSize
		return Activity{
			ActivityBase: base,
			Type:         ActivityTypeConversion,
			ConditionId:  a.conditionId,
			Amount:       &amount,
			Title:        a.title,
			Slug:         a.slug,
			Icon:         a.icon,
			EventSlug:    a.eventSlug,
		}, nil
	case ActivityTypeMigration,
		ActivityTypeReward,
		ActivityTypeMakerRebate,
		ActivityTypeReferralReward,
		ActivityTypeYield,
		ActivityTypeDeposit,
		ActivityTypeWithdrawal,
		ActivityTypeTakerRebate:
		amount := a.usdcSize
		return Activity{
			ActivityBase: base,
			Type:         ActivityType(a.actType),
			Amount:       &amount,
		}, nil
	case ActivityTypeTip:
		amount := a.usdcSize
		var tipSide *TipSide
		if a.side != nil {
			ts, err := ParseTipSide(*a.side)
			if err != nil {
				return Activity{}, fmt.Errorf("activity: side: %w", err)
			}
			tipSide = &ts
		}
		return Activity{
			ActivityBase: base,
			Type:         ActivityTypeTip,
			Amount:       &amount,
			TipSide:      tipSide,
		}, nil
	case ActivityTypeDirectionalSplit, ActivityTypeDirectionalMerge:
		amount := a.usdcSize
		return Activity{
			ActivityBase: base,
			Type:         ActivityType(a.actType),
			EventId:      a.eventId,
			Amount:       &amount,
			Title:        a.title,
			Icon:         a.icon,
			EventSlug:    a.eventSlug,
		}, nil
	case ActivityTypeThresholdCompose, ActivityTypeThresholdDecompose:
		if a.conditionId == nil {
			return Activity{}, expectPresentErr("condition_id")
		}
		shares := a.size
		return Activity{
			ActivityBase: base,
			Type:         ActivityType(a.actType),
			ConditionId:  a.conditionId,
			Shares:       &shares,
			Title:        a.title,
			Slug:         a.slug,
			Icon:         a.icon,
			EventSlug:    a.eventSlug,
			Outcome:      a.outcome,
			OutcomeIndex: a.outcomeIndex,
		}, nil
	default:
		// Unlisted activity type: only the shared ActivityBase fields and the served
		// raw type survive (matching activity.ts:834-840).
		return Activity{
			ActivityBase: base,
			Type:         ActivityType(a.actType),
		}, nil
	}
}

func normalizeTradeActivity(a rawActivity, base ActivityBase) (Activity, error) {
	if a.side == nil {
		return Activity{}, expectPresentErr("side")
	}
	orderSide, err := bindings.ParseOrderSide(*a.side)
	if err != nil {
		return Activity{}, fmt.Errorf("activity: side: %w", err)
	}
	if a.title == nil {
		return Activity{}, expectPresentErr("title")
	}
	shares := a.size
	amount := a.usdcSize
	price := a.price

	if a.isCombo {
		cid, err := expectComboConditionID(a.conditionId)
		if err != nil {
			return Activity{}, err
		}
		if a.tokenId == nil {
			return Activity{}, expectPresentErr("token_id")
		}
		posID := bindings.ToPositionId(string(*a.tokenId))
		return Activity{
			ActivityBase:     base,
			Type:             ActivityTypeTrade,
			IsCombo:          true,
			Side:             &orderSide,
			Shares:           &shares,
			Amount:           &amount,
			Price:            &price,
			Title:            a.title,
			Icon:             a.icon,
			ComboConditionId: &cid,
			PositionId:       &posID,
			Outcome:          a.outcome,
			OutcomeIndex:     a.outcomeIndex,
		}, nil
	}

	if a.tokenId == nil {
		return Activity{}, expectPresentErr("token_id")
	}
	if a.conditionId == nil {
		return Activity{}, expectPresentErr("condition_id")
	}
	if a.outcome == nil {
		return Activity{}, expectPresentErr("outcome")
	}
	if a.slug == nil {
		return Activity{}, expectPresentErr("slug")
	}
	assetID := *a.tokenId
	tokenID := assetID

	return Activity{
		ActivityBase: base,
		Type:         ActivityTypeTrade,
		IsCombo:      false,
		Side:         &orderSide,
		Shares:       &shares,
		Amount:       &amount,
		Price:        &price,
		Title:        a.title,
		Icon:         a.icon,
		ConditionId:  a.conditionId,
		AssetId:      &assetID,
		TokenId:      &tokenID,
		Outcome:      a.outcome,
		OutcomeIndex: a.outcomeIndex,
		Slug:         a.slug,
		EventSlug:    a.eventSlug,
	}, nil
}

func normalizeRedeemActivity(a rawActivity, base ActivityBase) (Activity, error) {
	amount := a.usdcSize
	if a.isCombo {
		cid, err := expectComboConditionID(a.conditionId)
		if err != nil {
			return Activity{}, err
		}
		return Activity{
			ActivityBase:     base,
			Type:             ActivityTypeRedeem,
			IsCombo:          true,
			ComboConditionId: &cid,
			Amount:           &amount,
			Title:            a.title,
			Icon:             a.icon,
			Outcome:          a.outcome,
			OutcomeIndex:     a.outcomeIndex,
		}, nil
	}
	if a.title == nil {
		return Activity{}, expectPresentErr("title")
	}
	if a.conditionId == nil {
		return Activity{}, expectPresentErr("condition_id")
	}
	if a.slug == nil {
		return Activity{}, expectPresentErr("slug")
	}
	if a.eventSlug == nil {
		return Activity{}, expectPresentErr("event_slug")
	}
	return Activity{
		ActivityBase: base,
		Type:         ActivityTypeRedeem,
		IsCombo:      false,
		ConditionId:  a.conditionId,
		Amount:       &amount,
		Title:        a.title,
		Slug:         a.slug,
		Icon:         a.icon,
		EventSlug:    a.eventSlug,
		Outcome:      a.outcome,
		OutcomeIndex: a.outcomeIndex,
	}, nil
}

func expectComboConditionID(condID *bindings.ConditionId) (bindings.ComboConditionId, error) {
	if condID == nil {
		return "", expectPresentErr("condition_id")
	}
	cid, err := bindings.ParseComboConditionId(string(*condID))
	if err != nil {
		return "", fmt.Errorf("activity: condition_id: %w", err)
	}
	return cid, nil
}

func expectPresentErr(field string) error {
	return fmt.Errorf("Expected activity.%s to be present", field)
}

// UnmarshalJSON decodes wire JSON into Activity.
func (a *Activity) UnmarshalJSON(raw []byte) error {
	parsed, err := ParseActivity(raw)
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

// ListActivityResponse is the normalized cursor-paginated response from GET /v2/activity.
type ListActivityResponse = DataPage[Activity]

// ParseListActivityResponse decodes a wire GET /v2/activity page response.
func ParseListActivityResponse(rawBytes []byte) (ListActivityResponse, error) {
	return ParseDataPage(rawBytes, ParseActivity)
}
