// 翻译自 packages/bindings/src/gamma/event.ts
package gamma

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
)

// ParseSeriesIdJSON decodes either a JSON string or JSON integer into SeriesId.
func ParseSeriesIdJSON(data []byte) (bindings.SeriesId, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return "", errors.New("expected string or integer series ID")
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", err
		}
		return bindings.ToSeriesId(s), nil
	}
	n, err := bindings.ParseJSONInt64(trimmed)
	if err != nil {
		return "", fmt.Errorf("expected string or integer series ID: %w", err)
	}
	return bindings.ToSeriesId(strconv.FormatInt(n, 10)), nil
}

// TeamOrdering represents home vs away team ordering on sports events.
type TeamOrdering string

const (
	TeamOrderingHome TeamOrdering = "home"
	TeamOrderingAway TeamOrdering = "away"
)

// ParseTeamOrdering validates a TeamOrdering value.
func ParseTeamOrdering(value string) (TeamOrdering, error) {
	switch TeamOrdering(value) {
	case TeamOrderingHome, TeamOrderingAway:
		return TeamOrdering(value), nil
	default:
		return "", fmt.Errorf("invalid TeamOrdering: %q", value)
	}
}

// CollectionReference represents a Gamma collection reference.
type CollectionReference struct {
	Id                bindings.CollectionId       `json:"id"`
	Ticker            *string                     `json:"ticker,omitempty"`
	Slug              *string                     `json:"slug,omitempty"`
	Title             *string                     `json:"title,omitempty"`
	Subtitle          *string                     `json:"subtitle,omitempty"`
	CollectionType    *string                     `json:"collectionType,omitempty"`
	Description       *string                     `json:"description,omitempty"`
	Tags              *string                     `json:"tags,omitempty"`
	Image             *string                     `json:"image,omitempty"`
	Icon              *string                     `json:"icon,omitempty"`
	HeaderImage       *string                     `json:"headerImage,omitempty"`
	Layout            *string                     `json:"layout,omitempty"`
	Active            *bool                       `json:"active,omitempty"`
	Closed            *bool                       `json:"closed,omitempty"`
	Archived          *bool                       `json:"archived,omitempty"`
	New               *bool                       `json:"new,omitempty"`
	Featured          *bool                       `json:"featured,omitempty"`
	Restricted        *bool                       `json:"restricted,omitempty"`
	IsTemplate        *bool                       `json:"isTemplate,omitempty"`
	TemplateVariables *string                     `json:"templateVariables,omitempty"`
	PublishedAt       *bindings.IsoDateTimeString `json:"publishedAt,omitempty"`
	CreatedBy         *string                     `json:"createdBy,omitempty"`
	UpdatedBy         *string                     `json:"updatedBy,omitempty"`
	CreatedAt         *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	UpdatedAt         *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
	DisqusThread      *string                     `json:"disqusThread,omitempty"`
	CommentsEnabled   *bool                       `json:"commentsEnabled,omitempty"`
}

// ParseCollectionReference decodes wire JSON into CollectionReference.
func ParseCollectionReference(data []byte) (CollectionReference, error) {
	raw, err := decodeObject(data, "collection reference")
	if err != nil {
		return CollectionReference{}, err
	}
	id, err := reqString(raw, "id")
	if err != nil {
		return CollectionReference{}, fmt.Errorf("collection reference: %w", err)
	}
	c := CollectionReference{Id: bindings.ToCollectionId(id)}
	if c.Ticker, err = optString(raw, "ticker"); err != nil {
		return c, err
	}
	if c.Slug, err = optString(raw, "slug"); err != nil {
		return c, err
	}
	if c.Title, err = optString(raw, "title"); err != nil {
		return c, err
	}
	if c.Subtitle, err = optString(raw, "subtitle"); err != nil {
		return c, err
	}
	if c.CollectionType, err = optString(raw, "collectionType"); err != nil {
		return c, err
	}
	if c.Description, err = optString(raw, "description"); err != nil {
		return c, err
	}
	if c.Tags, err = optString(raw, "tags"); err != nil {
		return c, err
	}
	if c.Image, err = optString(raw, "image"); err != nil {
		return c, err
	}
	if c.Icon, err = optString(raw, "icon"); err != nil {
		return c, err
	}
	if c.HeaderImage, err = optString(raw, "headerImage"); err != nil {
		return c, err
	}
	if c.Layout, err = optString(raw, "layout"); err != nil {
		return c, err
	}
	if c.Active, err = optBool(raw, "active"); err != nil {
		return c, err
	}
	if c.Closed, err = optBool(raw, "closed"); err != nil {
		return c, err
	}
	if c.Archived, err = optBool(raw, "archived"); err != nil {
		return c, err
	}
	if c.New, err = optBool(raw, "new"); err != nil {
		return c, err
	}
	if c.Featured, err = optBool(raw, "featured"); err != nil {
		return c, err
	}
	if c.Restricted, err = optBool(raw, "restricted"); err != nil {
		return c, err
	}
	if c.IsTemplate, err = optBool(raw, "isTemplate"); err != nil {
		return c, err
	}
	if c.TemplateVariables, err = optString(raw, "templateVariables"); err != nil {
		return c, err
	}
	if c.PublishedAt, err = optIsoDateTime(raw, "publishedAt"); err != nil {
		return c, err
	}
	if c.CreatedBy, err = optString(raw, "createdBy"); err != nil {
		return c, err
	}
	if c.UpdatedBy, err = optString(raw, "updatedBy"); err != nil {
		return c, err
	}
	if c.CreatedAt, err = optIsoDateTime(raw, "createdAt"); err != nil {
		return c, err
	}
	if c.UpdatedAt, err = optIsoDateTime(raw, "updatedAt"); err != nil {
		return c, err
	}
	if c.DisqusThread, err = optString(raw, "disqusThread"); err != nil {
		return c, err
	}
	if c.CommentsEnabled, err = optBool(raw, "commentsEnabled"); err != nil {
		return c, err
	}
	return c, nil
}

// SeriesReference represents a Gamma series reference.
type SeriesReference struct {
	Id                bindings.SeriesId           `json:"id"`
	Ticker            *string                     `json:"ticker,omitempty"`
	Slug              *string                     `json:"slug,omitempty"`
	Title             *string                     `json:"title,omitempty"`
	Subtitle          *string                     `json:"subtitle,omitempty"`
	SeriesType        *string                     `json:"seriesType,omitempty"`
	Recurrence        *string                     `json:"recurrence,omitempty"`
	Description       *string                     `json:"description,omitempty"`
	Image             *string                     `json:"image,omitempty"`
	Icon              *string                     `json:"icon,omitempty"`
	Layout            *string                     `json:"layout,omitempty"`
	Active            *bool                       `json:"active,omitempty"`
	Closed            *bool                       `json:"closed,omitempty"`
	Archived          *bool                       `json:"archived,omitempty"`
	New               *bool                       `json:"new,omitempty"`
	Featured          *bool                       `json:"featured,omitempty"`
	Restricted        *bool                       `json:"restricted,omitempty"`
	IsTemplate        *bool                       `json:"isTemplate,omitempty"`
	TemplateVariables *bool                       `json:"templateVariables,omitempty"`
	PublishedAt       *bindings.IsoDateTimeString `json:"publishedAt,omitempty"`
	CreatedBy         *string                     `json:"createdBy,omitempty"`
	UpdatedBy         *string                     `json:"updatedBy,omitempty"`
	CreatedAt         *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	UpdatedAt         *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
	CommentsEnabled   *bool                       `json:"commentsEnabled,omitempty"`
	Competitive       *string                     `json:"competitive,omitempty"`
	Volume24hr        *bindings.DecimalString     `json:"volume24hr,omitempty"`
	Volume            *bindings.DecimalString     `json:"volume,omitempty"`
	Liquidity         *bindings.DecimalString     `json:"liquidity,omitempty"`
	StartDate         *bindings.IsoDateTimeString `json:"startDate,omitempty"`
	PythTokenID       *string                     `json:"pythTokenID,omitempty"`
	CgAssetName       *string                     `json:"cgAssetName,omitempty"`
	Score             *int64                      `json:"score,omitempty"`
	CommentCount      *int64                      `json:"commentCount,omitempty"`
}

// ParseSeriesReference decodes wire JSON into SeriesReference.
func ParseSeriesReference(data []byte) (SeriesReference, error) {
	raw, err := decodeObject(data, "series reference")
	if err != nil {
		return SeriesReference{}, err
	}
	idRaw, ok := raw["id"]
	if !ok {
		return SeriesReference{}, errors.New("series reference: missing required field id")
	}
	id, err := ParseSeriesIdJSON(idRaw)
	if err != nil {
		return SeriesReference{}, fmt.Errorf("series reference: id: %w", err)
	}
	s := SeriesReference{Id: id}
	if s.Ticker, err = optString(raw, "ticker"); err != nil {
		return s, err
	}
	if s.Slug, err = optString(raw, "slug"); err != nil {
		return s, err
	}
	if s.Title, err = optString(raw, "title"); err != nil {
		return s, err
	}
	if s.Subtitle, err = optString(raw, "subtitle"); err != nil {
		return s, err
	}
	if s.SeriesType, err = optString(raw, "seriesType"); err != nil {
		return s, err
	}
	if s.Recurrence, err = optString(raw, "recurrence"); err != nil {
		return s, err
	}
	if s.Description, err = optString(raw, "description"); err != nil {
		return s, err
	}
	if s.Image, err = optString(raw, "image"); err != nil {
		return s, err
	}
	if s.Icon, err = optString(raw, "icon"); err != nil {
		return s, err
	}
	if s.Layout, err = optString(raw, "layout"); err != nil {
		return s, err
	}
	if s.Active, err = optBool(raw, "active"); err != nil {
		return s, err
	}
	if s.Closed, err = optBool(raw, "closed"); err != nil {
		return s, err
	}
	if s.Archived, err = optBool(raw, "archived"); err != nil {
		return s, err
	}
	if s.New, err = optBool(raw, "new"); err != nil {
		return s, err
	}
	if s.Featured, err = optBool(raw, "featured"); err != nil {
		return s, err
	}
	if s.Restricted, err = optBool(raw, "restricted"); err != nil {
		return s, err
	}
	if s.IsTemplate, err = optBool(raw, "isTemplate"); err != nil {
		return s, err
	}
	if s.TemplateVariables, err = optBool(raw, "templateVariables"); err != nil {
		return s, err
	}
	if s.PublishedAt, err = optIsoDateTime(raw, "publishedAt"); err != nil {
		return s, err
	}
	if s.CreatedBy, err = optString(raw, "createdBy"); err != nil {
		return s, err
	}
	if s.UpdatedBy, err = optString(raw, "updatedBy"); err != nil {
		return s, err
	}
	if s.CreatedAt, err = optIsoDateTime(raw, "createdAt"); err != nil {
		return s, err
	}
	if s.UpdatedAt, err = optIsoDateTime(raw, "updatedAt"); err != nil {
		return s, err
	}
	if s.CommentsEnabled, err = optBool(raw, "commentsEnabled"); err != nil {
		return s, err
	}
	if s.Competitive, err = optString(raw, "competitive"); err != nil {
		return s, err
	}
	if s.Volume24hr, err = optDecimalish(raw, "volume24hr"); err != nil {
		return s, err
	}
	if s.Volume, err = optDecimalish(raw, "volume"); err != nil {
		return s, err
	}
	if s.Liquidity, err = optDecimalish(raw, "liquidity"); err != nil {
		return s, err
	}
	if s.StartDate, err = optIsoDateTime(raw, "startDate"); err != nil {
		return s, err
	}
	if s.PythTokenID, err = optString(raw, "pythTokenID"); err != nil {
		return s, err
	}
	if s.CgAssetName, err = optString(raw, "cgAssetName"); err != nil {
		return s, err
	}
	if s.Score, err = optInt64(raw, "score"); err != nil {
		return s, err
	}
	if s.CommentCount, err = optInt64(raw, "commentCount"); err != nil {
		return s, err
	}
	return s, nil
}

// TemplateReference represents a Gamma event template reference.
type TemplateReference struct {
	Id                      bindings.TemplateId         `json:"id"`
	DisplayName             *string                     `json:"displayName,omitempty"`
	EventTitle              *string                     `json:"eventTitle,omitempty"`
	EventSlug               *string                     `json:"eventSlug,omitempty"`
	Description             *string                     `json:"description,omitempty"`
	ResolutionSource        *string                     `json:"resolutionSource,omitempty"`
	MarketsOrder            *string                     `json:"marketsOrder,omitempty"`
	MarketsNegRisk          *bool                       `json:"marketsNegRisk,omitempty"`
	MarketsAugmentedNegRisk *bool                       `json:"marketsAugmentedNegRisk,omitempty"`
	MarketsShowImages       *bool                       `json:"marketsShowImages,omitempty"`
	Markets                 *string                     `json:"markets,omitempty"`
	UserVariables           *string                     `json:"userVariables,omitempty"`
	CreatorUserId           *string                     `json:"creatorUserId,omitempty"`
	CreatedAt               *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	UpdatedAt               *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
}

// ParseTemplateReference decodes wire JSON into TemplateReference.
func ParseTemplateReference(data []byte) (TemplateReference, error) {
	raw, err := decodeObject(data, "template reference")
	if err != nil {
		return TemplateReference{}, err
	}
	id, err := reqString(raw, "id")
	if err != nil {
		return TemplateReference{}, fmt.Errorf("template reference: %w", err)
	}
	t := TemplateReference{Id: bindings.ToTemplateId(id)}
	if t.DisplayName, err = optString(raw, "displayName"); err != nil {
		return t, err
	}
	if t.EventTitle, err = optString(raw, "eventTitle"); err != nil {
		return t, err
	}
	if t.EventSlug, err = optString(raw, "eventSlug"); err != nil {
		return t, err
	}
	if t.Description, err = optString(raw, "description"); err != nil {
		return t, err
	}
	if t.ResolutionSource, err = optString(raw, "resolutionSource"); err != nil {
		return t, err
	}
	if t.MarketsOrder, err = optString(raw, "marketsOrder"); err != nil {
		return t, err
	}
	if t.MarketsNegRisk, err = optBool(raw, "marketsNegRisk"); err != nil {
		return t, err
	}
	if t.MarketsAugmentedNegRisk, err = optBool(raw, "marketsAugmentedNegRisk"); err != nil {
		return t, err
	}
	if t.MarketsShowImages, err = optBool(raw, "marketsShowImages"); err != nil {
		return t, err
	}
	if t.Markets, err = optString(raw, "markets"); err != nil {
		return t, err
	}
	if t.UserVariables, err = optString(raw, "userVariables"); err != nil {
		return t, err
	}
	if t.CreatorUserId, err = optString(raw, "creatorUserId"); err != nil {
		return t, err
	}
	if t.CreatedAt, err = optIsoDateTime(raw, "createdAt"); err != nil {
		return t, err
	}
	if t.UpdatedAt, err = optIsoDateTime(raw, "updatedAt"); err != nil {
		return t, err
	}
	return t, nil
}

// Chat represents a Gamma chat channel reference.
type Chat struct {
	Id           bindings.ChatId             `json:"id"`
	ChannelId    *string                     `json:"channelId,omitempty"`
	ChannelName  *string                     `json:"channelName,omitempty"`
	ChannelImage *string                     `json:"channelImage,omitempty"`
	Live         *bool                       `json:"live,omitempty"`
	StartTime    *bindings.IsoDateTimeString `json:"startTime,omitempty"`
	EndTime      *bindings.IsoDateTimeString `json:"endTime,omitempty"`
}

// ParseChat decodes wire JSON into Chat.
func ParseChat(data []byte) (Chat, error) {
	raw, err := decodeObject(data, "chat")
	if err != nil {
		return Chat{}, err
	}
	id, err := reqString(raw, "id")
	if err != nil {
		return Chat{}, fmt.Errorf("chat: %w", err)
	}
	c := Chat{Id: bindings.ToChatId(id)}
	if c.ChannelId, err = optString(raw, "channelId"); err != nil {
		return c, err
	}
	if c.ChannelName, err = optString(raw, "channelName"); err != nil {
		return c, err
	}
	if c.ChannelImage, err = optString(raw, "channelImage"); err != nil {
		return c, err
	}
	if c.Live, err = optBool(raw, "live"); err != nil {
		return c, err
	}
	if c.StartTime, err = optIsoDateTime(raw, "startTime"); err != nil {
		return c, err
	}
	if c.EndTime, err = optIsoDateTime(raw, "endTime"); err != nil {
		return c, err
	}
	return c, nil
}

// GammaEventCreator represents the wire shape of an event creator (EventCreatorSchema).
type GammaEventCreator struct {
	Id            bindings.EventCreatorId     `json:"id"`
	CreatorName   *string                     `json:"creatorName,omitempty"`
	CreatorHandle *string                     `json:"creatorHandle,omitempty"`
	CreatorUrl    *string                     `json:"creatorUrl,omitempty"`
	CreatorURL    *string                     `json:"creatorURL,omitempty"`
	CreatorImage  *string                     `json:"creatorImage,omitempty"`
	CreatedAt     *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	UpdatedAt     *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
}

// ParseGammaEventCreator decodes wire JSON into GammaEventCreator.
func ParseGammaEventCreator(data []byte) (GammaEventCreator, error) {
	raw, err := decodeObject(data, "event creator")
	if err != nil {
		return GammaEventCreator{}, err
	}
	id, err := reqString(raw, "id")
	if err != nil {
		return GammaEventCreator{}, fmt.Errorf("event creator: %w", err)
	}
	ec := GammaEventCreator{Id: bindings.ToEventCreatorId(id)}
	if ec.CreatorName, err = optString(raw, "creatorName"); err != nil {
		return ec, err
	}
	if ec.CreatorHandle, err = optString(raw, "creatorHandle"); err != nil {
		return ec, err
	}
	if ec.CreatorUrl, err = optString(raw, "creatorUrl"); err != nil {
		return ec, err
	}
	if ec.CreatorURL, err = optString(raw, "creatorURL"); err != nil {
		return ec, err
	}
	if ec.CreatorImage, err = optString(raw, "creatorImage"); err != nil {
		return ec, err
	}
	if ec.CreatedAt, err = optIsoDateTime(raw, "createdAt"); err != nil {
		return ec, err
	}
	if ec.UpdatedAt, err = optIsoDateTime(raw, "updatedAt"); err != nil {
		return ec, err
	}
	return ec, nil
}

// Partner represents a Gamma external partner.
type Partner struct {
	Id        bindings.PartnerId          `json:"id"`
	Slug      string                      `json:"slug"`
	Name      string                      `json:"name"`
	CreatedAt *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	UpdatedAt *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
}

// ParsePartner decodes wire JSON into Partner.
func ParsePartner(data []byte) (Partner, error) {
	raw, err := decodeObject(data, "partner")
	if err != nil {
		return Partner{}, err
	}
	id, err := reqInt64(raw, "id")
	if err != nil {
		return Partner{}, fmt.Errorf("partner: %w", err)
	}
	slug, err := reqString(raw, "slug")
	if err != nil {
		return Partner{}, fmt.Errorf("partner: %w", err)
	}
	name, err := reqString(raw, "name")
	if err != nil {
		return Partner{}, fmt.Errorf("partner: %w", err)
	}
	createdAt, err := optIsoDateTime(raw, "createdAt")
	if err != nil {
		return Partner{}, err
	}
	updatedAt, err := optIsoDateTime(raw, "updatedAt")
	if err != nil {
		return Partner{}, err
	}
	return Partner{
		Id:        bindings.ToPartnerId(id),
		Slug:      slug,
		Name:      name,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}, nil
}

// EventExternalPartnerMapping maps an event to an external partner identifier.
type EventExternalPartnerMapping struct {
	Id         bindings.EventExternalPartnerMappingId `json:"id"`
	EventId    bindings.EventId                       `json:"eventId"`
	PartnerId  bindings.PartnerId                     `json:"partnerId"`
	ExternalId string                                 `json:"externalId"`
	Partner    *Partner                               `json:"partner,omitempty"`
	CreatedAt  *bindings.IsoDateTimeString            `json:"createdAt,omitempty"`
	UpdatedAt  *bindings.IsoDateTimeString            `json:"updatedAt,omitempty"`
}

// ParseEventExternalPartnerMapping decodes wire JSON into EventExternalPartnerMapping.
func ParseEventExternalPartnerMapping(data []byte) (EventExternalPartnerMapping, error) {
	raw, err := decodeObject(data, "event external partner mapping")
	if err != nil {
		return EventExternalPartnerMapping{}, err
	}
	id, err := reqInt64(raw, "id")
	if err != nil {
		return EventExternalPartnerMapping{}, fmt.Errorf("event external partner mapping: %w", err)
	}
	eventIDRaw, ok := raw["eventId"]
	if !ok {
		return EventExternalPartnerMapping{}, errors.New("event external partner mapping: missing required field eventId")
	}
	eventID, err := bindings.ParseEventIdJSON(eventIDRaw)
	if err != nil {
		return EventExternalPartnerMapping{}, fmt.Errorf("event external partner mapping: eventId: %w", err)
	}
	partnerID, err := reqInt64(raw, "partnerId")
	if err != nil {
		return EventExternalPartnerMapping{}, fmt.Errorf("event external partner mapping: %w", err)
	}
	externalID, err := reqString(raw, "externalId")
	if err != nil {
		return EventExternalPartnerMapping{}, fmt.Errorf("event external partner mapping: %w", err)
	}
	partner, err := parseOptObject(raw, "partner", ParsePartner)
	if err != nil {
		return EventExternalPartnerMapping{}, err
	}
	createdAt, err := optIsoDateTime(raw, "createdAt")
	if err != nil {
		return EventExternalPartnerMapping{}, err
	}
	updatedAt, err := optIsoDateTime(raw, "updatedAt")
	if err != nil {
		return EventExternalPartnerMapping{}, err
	}
	return EventExternalPartnerMapping{
		Id:         bindings.ToEventExternalPartnerMappingId(id),
		EventId:    eventID,
		PartnerId:  bindings.ToPartnerId(partnerID),
		ExternalId: externalID,
		Partner:    partner,
		CreatedAt:  createdAt,
		UpdatedAt:  updatedAt,
	}, nil
}

// BestLine represents a sports best-line entry.
type BestLine struct {
	Id       bindings.BestLineId `json:"id"`
	LineType *string             `json:"lineType,omitempty"`
	Line     *float64            `json:"line,omitempty"`
}

// ParseBestLine decodes wire JSON into BestLine.
func ParseBestLine(data []byte) (BestLine, error) {
	raw, err := decodeObject(data, "best line")
	if err != nil {
		return BestLine{}, err
	}
	id, err := reqString(raw, "id")
	if err != nil {
		return BestLine{}, fmt.Errorf("best line: %w", err)
	}
	lineType, err := optString(raw, "lineType")
	if err != nil {
		return BestLine{}, err
	}
	line, err := optFloat(raw, "line")
	if err != nil {
		return BestLine{}, err
	}
	return BestLine{
		Id:       bindings.ToBestLineId(id),
		LineType: lineType,
		Line:     line,
	}, nil
}

// Team represents a sports team attached to an event.
type Team struct {
	Id           bindings.TeamId             `json:"id"`
	Name         *string                     `json:"name,omitempty"`
	League       *string                     `json:"league,omitempty"`
	Record       *string                     `json:"record,omitempty"`
	Logo         *string                     `json:"logo,omitempty"`
	Abbreviation *string                     `json:"abbreviation,omitempty"`
	Alias        *string                     `json:"alias,omitempty"`
	CreatedAt    *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	UpdatedAt    *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
	ProviderId   *int64                      `json:"providerId,omitempty"`
	Color        *string                     `json:"color,omitempty"`
	Ordering     *TeamOrdering               `json:"ordering,omitempty"`
}

// ParseTeam decodes wire JSON into Team.
func ParseTeam(data []byte) (Team, error) {
	raw, err := decodeObject(data, "team")
	if err != nil {
		return Team{}, err
	}
	id, err := reqInt64(raw, "id")
	if err != nil {
		return Team{}, fmt.Errorf("team: %w", err)
	}
	t := Team{Id: bindings.ToTeamId(id)}
	if t.Name, err = optString(raw, "name"); err != nil {
		return t, err
	}
	if t.League, err = optString(raw, "league"); err != nil {
		return t, err
	}
	if t.Record, err = optString(raw, "record"); err != nil {
		return t, err
	}
	if t.Logo, err = optString(raw, "logo"); err != nil {
		return t, err
	}
	if t.Abbreviation, err = optString(raw, "abbreviation"); err != nil {
		return t, err
	}
	if t.Alias, err = optString(raw, "alias"); err != nil {
		return t, err
	}
	if t.CreatedAt, err = optIsoDateTime(raw, "createdAt"); err != nil {
		return t, err
	}
	if t.UpdatedAt, err = optIsoDateTime(raw, "updatedAt"); err != nil {
		return t, err
	}
	if t.ProviderId, err = optInt64(raw, "providerId"); err != nil {
		return t, err
	}
	if t.Color, err = optString(raw, "color"); err != nil {
		return t, err
	}
	if ordStr, err := optString(raw, "ordering"); err != nil {
		return t, err
	} else if ordStr != nil {
		ord, err := ParseTeamOrdering(*ordStr)
		if err != nil {
			return t, fmt.Errorf("team: ordering: %w", err)
		}
		t.Ordering = &ord
	}
	return t, nil
}

// SportsMetadata represents sport-level metadata.
type SportsMetadata struct {
	Id         bindings.SportId            `json:"id"`
	Sport      string                      `json:"sport"`
	Name       *string                     `json:"name,omitempty"`
	Image      string                      `json:"image"`
	Resolution string                      `json:"resolution"`
	Ordering   string                      `json:"ordering"`
	Tags       string                      `json:"tags"`
	Series     string                      `json:"series"`
	CreatedAt  *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	UpdatedAt  *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
}

// ParseSportsMetadata decodes wire JSON into SportsMetadata.
func ParseSportsMetadata(data []byte) (SportsMetadata, error) {
	raw, err := decodeObject(data, "sports metadata")
	if err != nil {
		return SportsMetadata{}, err
	}
	id, err := reqInt64(raw, "id")
	if err != nil {
		return SportsMetadata{}, fmt.Errorf("sports metadata: %w", err)
	}
	sport, err := reqString(raw, "sport")
	if err != nil {
		return SportsMetadata{}, fmt.Errorf("sports metadata: %w", err)
	}
	name, err := optString(raw, "name")
	if err != nil {
		return SportsMetadata{}, err
	}
	image, err := reqString(raw, "image")
	if err != nil {
		return SportsMetadata{}, fmt.Errorf("sports metadata: %w", err)
	}
	resolution, err := reqString(raw, "resolution")
	if err != nil {
		return SportsMetadata{}, fmt.Errorf("sports metadata: %w", err)
	}
	ordering, err := reqString(raw, "ordering")
	if err != nil {
		return SportsMetadata{}, fmt.Errorf("sports metadata: %w", err)
	}
	tags, err := reqString(raw, "tags")
	if err != nil {
		return SportsMetadata{}, fmt.Errorf("sports metadata: %w", err)
	}
	series, err := reqString(raw, "series")
	if err != nil {
		return SportsMetadata{}, fmt.Errorf("sports metadata: %w", err)
	}
	createdAt, err := optIsoDateTime(raw, "createdAt")
	if err != nil {
		return SportsMetadata{}, err
	}
	updatedAt, err := optIsoDateTime(raw, "updatedAt")
	if err != nil {
		return SportsMetadata{}, err
	}
	return SportsMetadata{
		Id:         bindings.ToSportId(id),
		Sport:      sport,
		Name:       name,
		Image:      image,
		Resolution: resolution,
		Ordering:   ordering,
		Tags:       tags,
		Series:     series,
		CreatedAt:  createdAt,
		UpdatedAt:  updatedAt,
	}, nil
}

// ListTeamsResponse is a list of Team entries.
type ListTeamsResponse = []Team

// ListSportsMetadataResponse is a list of SportsMetadata entries.
type ListSportsMetadataResponse = []SportsMetadata

// SportsMarketTypesResponse holds the list of sports market types.
type SportsMarketTypesResponse struct {
	MarketTypes []string `json:"marketTypes,omitempty"`
}

// EventState groups lifecycle flags of a normalized Event.
type EventState struct {
	Active              *bool `json:"active,omitempty"`
	Closed              *bool `json:"closed,omitempty"`
	Archived            *bool `json:"archived,omitempty"`
	New                 *bool `json:"new,omitempty"`
	Featured            *bool `json:"featured,omitempty"`
	Restricted          *bool `json:"restricted,omitempty"`
	Cyom                *bool `json:"cyom,omitempty"`
	Live                *bool `json:"live,omitempty"`
	Ended               *bool `json:"ended,omitempty"`
	AutomaticallyActive *bool `json:"automaticallyActive,omitempty"`
	CommentsEnabled     *bool `json:"commentsEnabled,omitempty"`
}

// EventSchedule groups date and schedule fields of a normalized Event.
type EventSchedule struct {
	StartDate    *bindings.IsoDateTimeString     `json:"startDate,omitempty"`
	CreationDate *bindings.IsoDateTimeString     `json:"creationDate,omitempty"`
	EndDate      *bindings.IsoDateTimeString     `json:"endDate,omitempty"`
	ClosedTime   *bindings.IsoDateTimeString     `json:"closedTime,omitempty"`
	StartTime    *bindings.IsoDateTimeString     `json:"startTime,omitempty"`
	EventDate    *bindings.IsoCalendarDateString `json:"eventDate,omitempty"`
	EventWeek    *int64                          `json:"eventWeek,omitempty"`
	FinishedAt   *bindings.IsoDateTimeString     `json:"finishedAt,omitempty"`
}

// EventMetrics groups volume, liquidity, and social metrics of a normalized Event.
type EventMetrics struct {
	Liquidity     *bindings.DecimalString `json:"liquidity,omitempty"`
	LiquidityClob *bindings.DecimalString `json:"liquidityClob,omitempty"`
	Volume        *bindings.DecimalString `json:"volume,omitempty"`
	Volume24hr    *bindings.DecimalString `json:"volume24hr,omitempty"`
	Volume1wk     *bindings.DecimalString `json:"volume1wk,omitempty"`
	Volume1mo     *bindings.DecimalString `json:"volume1mo,omitempty"`
	Volume1yr     *bindings.DecimalString `json:"volume1yr,omitempty"`
	OpenInterest  *bindings.DecimalString `json:"openInterest,omitempty"`
	Competitive   *float64                `json:"competitive,omitempty"`
	CommentCount  *int64                  `json:"commentCount,omitempty"`
	TweetCount    *int64                  `json:"tweetCount,omitempty"`
}

// EventDisplay groups display metadata of a normalized Event.
type EventDisplay struct {
	SortBy                 *string            `json:"sortBy,omitempty"`
	ShowAllOutcomes        *bool              `json:"showAllOutcomes,omitempty"`
	ShowMarketImages       *bool              `json:"showMarketImages,omitempty"`
	GmpChartMode           *string            `json:"gmpChartMode,omitempty"`
	Color                  *string            `json:"color,omitempty"`
	FeaturedOrder          *int64             `json:"featuredOrder,omitempty"`
	CountryName            *string            `json:"countryName,omitempty"`
	ElectionType           *string            `json:"electionType,omitempty"`
	ImageOptimized         *ImageOptimization `json:"imageOptimized,omitempty"`
	IconOptimized          *ImageOptimization `json:"iconOptimized,omitempty"`
	FeaturedImageOptimized *ImageOptimization `json:"featuredImageOptimized,omitempty"`
}

// EventTrading groups trading settings of a normalized Event.
type EventTrading struct {
	EnableOrderBook   *bool    `json:"enableOrderBook,omitempty"`
	NegRisk           *bool    `json:"negRisk,omitempty"`
	NegRiskMarketId   *string  `json:"negRiskMarketId,omitempty"`
	NegRiskFeeBips    *float64 `json:"negRiskFeeBips,omitempty"`
	EnableNegRisk     *bool    `json:"enableNegRisk,omitempty"`
	NegRiskAugmented  *bool    `json:"negRiskAugmented,omitempty"`
	CumulativeMarkets *bool    `json:"cumulativeMarkets,omitempty"`
}

// EventResolution groups resolution metadata of a normalized Event.
type EventResolution struct {
	Source                *string `json:"source,omitempty"`
	AutomaticallyResolved *bool   `json:"automaticallyResolved,omitempty"`
}

// EventEstimation groups estimation fields of a normalized Event.
type EventEstimation struct {
	EstimateValue  *bool                   `json:"estimateValue,omitempty"`
	CantEstimate   *bool                   `json:"cantEstimate,omitempty"`
	EstimatedValue *bindings.DecimalString `json:"estimatedValue,omitempty"`
}

// EventSportsMetadata groups sports fields of a normalized Event.
type EventSportsMetadata struct {
	SeriesSlug            *string                     `json:"seriesSlug,omitempty"`
	Score                 *string                     `json:"score,omitempty"`
	Elapsed               *string                     `json:"elapsed,omitempty"`
	Period                *string                     `json:"period,omitempty"`
	GameStatus            *string                     `json:"gameStatus,omitempty"`
	GameId                *int64                      `json:"gameId,omitempty"`
	RescheduledFromGameId *int64                      `json:"rescheduledFromGameId,omitempty"`
	SportsradarMatchId    *string                     `json:"sportsradarMatchId,omitempty"`
	HomeTeamName          *string                     `json:"homeTeamName,omitempty"`
	AwayTeamName          *string                     `json:"awayTeamName,omitempty"`
	SpreadsMainLine       *float64                    `json:"spreadsMainLine,omitempty"`
	TotalsMainLine        *float64                    `json:"totalsMainLine,omitempty"`
	BestLines             []BestLine                  `json:"bestLines"`
	Teams                 []Team                      `json:"teams"`
	Sport                 *SportsMetadata             `json:"sport,omitempty"`
	LastHighlight         *string                     `json:"lastHighlight,omitempty"`
	LastHighlightType     *string                     `json:"lastHighlightType,omitempty"`
	LastHighlightAt       *bindings.IsoDateTimeString `json:"lastHighlightAt,omitempty"`
}

// EventSeries is a normalized series entry on an Event.
type EventSeries struct {
	Id          bindings.SeriesId           `json:"id"`
	Slug        *string                     `json:"slug,omitempty"`
	Title       *string                     `json:"title,omitempty"`
	Subtitle    *string                     `json:"subtitle,omitempty"`
	Description *string                     `json:"description,omitempty"`
	Image       *string                     `json:"image,omitempty"`
	Icon        *string                     `json:"icon,omitempty"`
	Active      *bool                       `json:"active,omitempty"`
	Closed      *bool                       `json:"closed,omitempty"`
	Archived    *bool                       `json:"archived,omitempty"`
	Volume      *bindings.DecimalString     `json:"volume,omitempty"`
	Liquidity   *bindings.DecimalString     `json:"liquidity,omitempty"`
	StartDate   *bindings.IsoDateTimeString `json:"startDate,omitempty"`
}

// EventTag is a normalized tag entry on an Event.
type EventTag struct {
	Id    bindings.TagId `json:"id"`
	Slug  *string        `json:"slug,omitempty"`
	Label *string        `json:"label,omitempty"`
}

// EventCreator is a normalized creator entry on an Event.
type EventCreator struct {
	Id        bindings.EventCreatorId     `json:"id"`
	Name      *string                     `json:"name,omitempty"`
	Handle    *string                     `json:"handle,omitempty"`
	Url       *string                     `json:"url,omitempty"`
	Image     *string                     `json:"image,omitempty"`
	CreatedAt *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	UpdatedAt *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
}

// EventPartnerSummary is the partner summary embedded inside EventPartner.
type EventPartnerSummary struct {
	Id   bindings.PartnerId `json:"id"`
	Slug string             `json:"slug"`
	Name string             `json:"name"`
}

// EventPartner is a normalized external partner mapping on an Event.
type EventPartner struct {
	Id         bindings.EventExternalPartnerMappingId `json:"id"`
	ExternalId string                                 `json:"externalId"`
	Partner    *EventPartnerSummary                   `json:"partner"`
	CreatedAt  *bindings.IsoDateTimeString            `json:"createdAt,omitempty"`
	UpdatedAt  *bindings.IsoDateTimeString            `json:"updatedAt,omitempty"`
}

// Event is the normalized Gamma event model.
type Event struct {
	Id            bindings.EventId            `json:"id"`
	Version       *ProtocolVersion            `json:"version,omitempty"`
	ParentEventId *bindings.EventId           `json:"parentEventId,omitempty"`
	ModuleType    *string                     `json:"moduleType,omitempty"`
	Ticker        *string                     `json:"ticker,omitempty"`
	Slug          *string                     `json:"slug,omitempty"`
	Title         *string                     `json:"title,omitempty"`
	Subtitle      *string                     `json:"subtitle,omitempty"`
	Description   *string                     `json:"description,omitempty"`
	Category      *string                     `json:"category,omitempty"`
	Subcategory   *string                     `json:"subcategory,omitempty"`
	Image         *string                     `json:"image,omitempty"`
	Icon          *string                     `json:"icon,omitempty"`
	FeaturedImage *string                     `json:"featuredImage,omitempty"`
	CreatedAt     *bindings.IsoDateTimeString `json:"createdAt,omitempty"`
	UpdatedAt     *bindings.IsoDateTimeString `json:"updatedAt,omitempty"`
	PublishedAt   *bindings.IsoDateTimeString `json:"publishedAt,omitempty"`
	State         EventState                  `json:"state"`
	Schedule      EventSchedule               `json:"schedule"`
	Metrics       EventMetrics                `json:"metrics"`
	Display       EventDisplay                `json:"display"`
	Trading       EventTrading                `json:"trading"`
	Resolution    EventResolution             `json:"resolution"`
	Estimation    EventEstimation             `json:"estimation"`
	Sports        EventSportsMetadata         `json:"sports"`
	Partners      []EventPartner              `json:"partners"`
	Metadata      map[string]any              `json:"metadata"`
	Markets       []Market                    `json:"markets"`
	Series        []EventSeries               `json:"series"`
	Tags          []EventTag                  `json:"tags"`
	Creators      []EventCreator              `json:"creators"`
}

// GammaEvent represents the raw Gamma event wire model (GammaEventSchema).
type GammaEvent struct {
	Id                           bindings.EventId                `json:"id"`
	Version                      *ProtocolVersion                `json:"version,omitempty"`
	ModuleType                   *string                         `json:"moduleType,omitempty"`
	Ticker                       *string                         `json:"ticker,omitempty"`
	Slug                         *string                         `json:"slug,omitempty"`
	Title                        *string                         `json:"title,omitempty"`
	Subtitle                     *string                         `json:"subtitle,omitempty"`
	Description                  *string                         `json:"description,omitempty"`
	ResolutionSource             *string                         `json:"resolutionSource,omitempty"`
	StartDate                    *bindings.IsoDateTimeString     `json:"startDate,omitempty"`
	CreationDate                 *bindings.IsoDateTimeString     `json:"creationDate,omitempty"`
	EndDate                      *bindings.IsoDateTimeString     `json:"endDate,omitempty"`
	Image                        *string                         `json:"image,omitempty"`
	Icon                         *string                         `json:"icon,omitempty"`
	Active                       *bool                           `json:"active,omitempty"`
	Closed                       *bool                           `json:"closed,omitempty"`
	Archived                     *bool                           `json:"archived,omitempty"`
	New                          *bool                           `json:"new,omitempty"`
	Featured                     *bool                           `json:"featured,omitempty"`
	Restricted                   *bool                           `json:"restricted,omitempty"`
	Liquidity                    *bindings.DecimalString         `json:"liquidity,omitempty"`
	Volume                       *bindings.DecimalString         `json:"volume,omitempty"`
	OpenInterest                 *bindings.DecimalString         `json:"openInterest,omitempty"`
	SortBy                       *string                         `json:"sortBy,omitempty"`
	Category                     *string                         `json:"category,omitempty"`
	Subcategory                  *string                         `json:"subcategory,omitempty"`
	IsTemplate                   *bool                           `json:"isTemplate,omitempty"`
	TemplateVariables            *string                         `json:"templateVariables,omitempty"`
	PublishedAt                  *bindings.IsoDateTimeString     `json:"published_at,omitempty"`
	CreatedBy                    *string                         `json:"createdBy,omitempty"`
	UpdatedBy                    *string                         `json:"updatedBy,omitempty"`
	CreatedAt                    *bindings.IsoDateTimeString     `json:"createdAt,omitempty"`
	UpdatedAt                    *bindings.IsoDateTimeString     `json:"updatedAt,omitempty"`
	CommentsEnabled              *bool                           `json:"commentsEnabled,omitempty"`
	Competitive                  *float64                        `json:"competitive,omitempty"`
	Volume24hr                   *bindings.DecimalString         `json:"volume24hr,omitempty"`
	Volume1wk                    *bindings.DecimalString         `json:"volume1wk,omitempty"`
	Volume1mo                    *bindings.DecimalString         `json:"volume1mo,omitempty"`
	Volume1yr                    *bindings.DecimalString         `json:"volume1yr,omitempty"`
	FeaturedImage                *string                         `json:"featuredImage,omitempty"`
	DisqusThread                 *string                         `json:"disqusThread,omitempty"`
	ParentEventId                *bindings.EventId               `json:"parentEventId,omitempty"`
	EnableOrderBook              *bool                           `json:"enableOrderBook,omitempty"`
	LiquidityClob                *bindings.DecimalString         `json:"liquidityClob,omitempty"`
	NegRisk                      *bool                           `json:"negRisk,omitempty"`
	NegRiskMarketID              *string                         `json:"negRiskMarketID,omitempty"`
	NegRiskFeeBips               *float64                        `json:"negRiskFeeBips,omitempty"`
	CommentCount                 *int64                          `json:"commentCount,omitempty"`
	ImageOptimized               *ImageOptimization              `json:"imageOptimized,omitempty"`
	IconOptimized                *ImageOptimization              `json:"iconOptimized,omitempty"`
	FeaturedImageOptimized       *ImageOptimization              `json:"featuredImageOptimized,omitempty"`
	SubEvents                    []string                        `json:"subEvents,omitempty"`
	Markets                      []Market                        `json:"markets,omitempty"`
	Series                       []SeriesReference               `json:"series,omitempty"`
	Categories                   []CategoryReference             `json:"categories,omitempty"`
	Collections                  []CollectionReference           `json:"collections,omitempty"`
	Tags                         []TagReference                  `json:"tags,omitempty"`
	TagLabels                    []string                        `json:"tag_labels,omitempty"`
	TagSlugs                     []string                        `json:"tag_slugs,omitempty"`
	Cyom                         *bool                           `json:"cyom,omitempty"`
	ClosedTime                   *bindings.IsoDateTimeString     `json:"closedTime,omitempty"`
	ShowAllOutcomes              *bool                           `json:"showAllOutcomes,omitempty"`
	ShowMarketImages             *bool                           `json:"showMarketImages,omitempty"`
	AutomaticallyResolved        *bool                           `json:"automaticallyResolved,omitempty"`
	EnableNegRisk                *bool                           `json:"enableNegRisk,omitempty"`
	AutomaticallyActive          *bool                           `json:"automaticallyActive,omitempty"`
	EventDate                    *bindings.IsoCalendarDateString `json:"eventDate,omitempty"`
	StartTime                    *bindings.IsoDateTimeString     `json:"startTime,omitempty"`
	EventWeek                    *int64                          `json:"eventWeek,omitempty"`
	SeriesSlug                   *string                         `json:"seriesSlug,omitempty"`
	Score                        *string                         `json:"score,omitempty"`
	Elapsed                      *string                         `json:"elapsed,omitempty"`
	Period                       *string                         `json:"period,omitempty"`
	Live                         *bool                           `json:"live,omitempty"`
	Ended                        *bool                           `json:"ended,omitempty"`
	FinishedTimestamp            *bindings.IsoDateTimeString     `json:"finishedTimestamp,omitempty"`
	GmpChartMode                 *string                         `json:"gmpChartMode,omitempty"`
	EventCreators                []GammaEventCreator             `json:"eventCreators,omitempty"`
	NegRiskAugmented             *bool                           `json:"negRiskAugmented,omitempty"`
	CountryName                  *string                         `json:"countryName,omitempty"`
	ElectionType                 *string                         `json:"electionType,omitempty"`
	Color                        *string                         `json:"color,omitempty"`
	TweetCount                   *int64                          `json:"tweetCount,omitempty"`
	Chats                        []Chat                          `json:"chats,omitempty"`
	FeaturedOrder                *int64                          `json:"featuredOrder,omitempty"`
	EstimateValue                *bool                           `json:"estimateValue,omitempty"`
	CantEstimate                 *bool                           `json:"cantEstimate,omitempty"`
	EstimatedValue               *bindings.DecimalString         `json:"estimatedValue,omitempty"`
	CumulativeMarkets            *bool                           `json:"cumulativeMarkets,omitempty"`
	Templates                    []TemplateReference             `json:"templates,omitempty"`
	SpreadsMainLine              *float64                        `json:"spreadsMainLine,omitempty"`
	TotalsMainLine               *float64                        `json:"totalsMainLine,omitempty"`
	CarouselMap                  *string                         `json:"carouselMap,omitempty"`
	PendingDeployment            *bool                           `json:"pendingDeployment,omitempty"`
	Deploying                    *bool                           `json:"deploying,omitempty"`
	DeployingTimestamp           *bindings.IsoDateTimeString     `json:"deployingTimestamp,omitempty"`
	ScheduledDeploymentTimestamp *bindings.IsoDateTimeString     `json:"scheduledDeploymentTimestamp,omitempty"`
	GameStatus                   *string                         `json:"gameStatus,omitempty"`
	InternalUsers                []InternalUser                  `json:"internalUsers,omitempty"`
	GameId                       *int64                          `json:"gameId,omitempty"`
	RescheduledFromGameId        *int64                          `json:"rescheduledFromGameId,omitempty"`
	SportsradarMatchId           *string                         `json:"sportsradarMatchId,omitempty"`
	BestLines                    []BestLine                      `json:"bestLines,omitempty"`
	HomeTeamName                 *string                         `json:"homeTeamName,omitempty"`
	AwayTeamName                 *string                         `json:"awayTeamName,omitempty"`
	TurnProviderId               *string                         `json:"turnProviderId,omitempty"`
	LastHighlight                *string                         `json:"lastHighlight,omitempty"`
	LastHighlightType            *string                         `json:"lastHighlightType,omitempty"`
	LastHighlightAt              *bindings.IsoDateTimeString     `json:"lastHighlightAt,omitempty"`
	EventMetadata                map[string]any                  `json:"eventMetadata,omitempty"`
	Teams                        []Team                          `json:"teams,omitempty"`
	Sport                        *SportsMetadata                 `json:"sport,omitempty"`
	ExternalPartners             []EventExternalPartnerMapping   `json:"externalPartners,omitempty"`
}

// ListEventsResponse is a list of normalized Event records.
type ListEventsResponse = []Event

// ListEventsKeysetResponse is a keyset-paginated list of normalized Event records.
type ListEventsKeysetResponse struct {
	Items      []Event                    `json:"items"`
	NextCursor *bindings.PaginationCursor `json:"nextCursor,omitempty"`
}

// FetchEventTagsResponse is a list of TagReference records.
type FetchEventTagsResponse = []TagReference

// ParseGammaEvent decodes and validates a raw GammaEvent JSON payload.
func ParseGammaEvent(data []byte) (GammaEvent, error) {
	raw, err := decodeObject(data, "gamma event")
	if err != nil {
		return GammaEvent{}, err
	}
	idRaw, ok := raw["id"]
	if !ok {
		return GammaEvent{}, errors.New("gamma event: missing required field id")
	}
	id, err := bindings.ParseEventIdJSON(idRaw)
	if err != nil {
		return GammaEvent{}, fmt.Errorf("gamma event: id: %w", err)
	}
	ev := GammaEvent{Id: id}

	if vStr, err := optString(raw, "version"); err != nil {
		return GammaEvent{}, err
	} else if vStr != nil {
		pv, err := ParseProtocolVersion(*vStr)
		if err != nil {
			return GammaEvent{}, fmt.Errorf("gamma event: version: %w", err)
		}
		ev.Version = &pv
	}

	if ev.ModuleType, err = optString(raw, "moduleType"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Ticker, err = optString(raw, "ticker"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Slug, err = optString(raw, "slug"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Title, err = optString(raw, "title"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Subtitle, err = optString(raw, "subtitle"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Description, err = optString(raw, "description"); err != nil {
		return GammaEvent{}, err
	}
	if ev.ResolutionSource, err = optString(raw, "resolutionSource"); err != nil {
		return GammaEvent{}, err
	}
	if ev.StartDate, err = optIsoDateTime(raw, "startDate"); err != nil {
		return GammaEvent{}, err
	}
	if ev.CreationDate, err = optIsoDateTime(raw, "creationDate"); err != nil {
		return GammaEvent{}, err
	}
	if ev.EndDate, err = optIsoDateTime(raw, "endDate"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Image, err = optString(raw, "image"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Icon, err = optString(raw, "icon"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Active, err = optBool(raw, "active"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Closed, err = optBool(raw, "closed"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Archived, err = optBool(raw, "archived"); err != nil {
		return GammaEvent{}, err
	}
	if ev.New, err = optBool(raw, "new"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Featured, err = optBool(raw, "featured"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Restricted, err = optBool(raw, "restricted"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Liquidity, err = optDecimalish(raw, "liquidity"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Volume, err = optDecimalish(raw, "volume"); err != nil {
		return GammaEvent{}, err
	}
	if ev.OpenInterest, err = optDecimalish(raw, "openInterest"); err != nil {
		return GammaEvent{}, err
	}
	if ev.SortBy, err = optString(raw, "sortBy"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Category, err = optString(raw, "category"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Subcategory, err = optString(raw, "subcategory"); err != nil {
		return GammaEvent{}, err
	}
	if ev.IsTemplate, err = optBool(raw, "isTemplate"); err != nil {
		return GammaEvent{}, err
	}
	if ev.TemplateVariables, err = optString(raw, "templateVariables"); err != nil {
		return GammaEvent{}, err
	}
	if ev.PublishedAt, err = optIsoDateTime(raw, "published_at"); err != nil {
		return GammaEvent{}, err
	}
	if ev.CreatedBy, err = optString(raw, "createdBy"); err != nil {
		return GammaEvent{}, err
	}
	if ev.UpdatedBy, err = optString(raw, "updatedBy"); err != nil {
		return GammaEvent{}, err
	}
	if ev.CreatedAt, err = optIsoDateTime(raw, "createdAt"); err != nil {
		return GammaEvent{}, err
	}
	if ev.UpdatedAt, err = optIsoDateTime(raw, "updatedAt"); err != nil {
		return GammaEvent{}, err
	}
	if ev.CommentsEnabled, err = optBool(raw, "commentsEnabled"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Competitive, err = optFloat(raw, "competitive"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Volume24hr, err = optDecimalish(raw, "volume24hr"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Volume1wk, err = optDecimalish(raw, "volume1wk"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Volume1mo, err = optDecimalish(raw, "volume1mo"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Volume1yr, err = optDecimalish(raw, "volume1yr"); err != nil {
		return GammaEvent{}, err
	}
	if ev.FeaturedImage, err = optString(raw, "featuredImage"); err != nil {
		return GammaEvent{}, err
	}
	if ev.DisqusThread, err = optString(raw, "disqusThread"); err != nil {
		return GammaEvent{}, err
	}
	if parentRaw, ok := raw["parentEventId"]; ok && !isNullOrEmpty(parentRaw) {
		pid, err := bindings.ParseEventIdJSON(parentRaw)
		if err != nil {
			return GammaEvent{}, fmt.Errorf("gamma event: parentEventId: %w", err)
		}
		ev.ParentEventId = &pid
	}
	if ev.EnableOrderBook, err = optBool(raw, "enableOrderBook"); err != nil {
		return GammaEvent{}, err
	}
	if ev.LiquidityClob, err = optDecimalish(raw, "liquidityClob"); err != nil {
		return GammaEvent{}, err
	}
	if ev.NegRisk, err = optBool(raw, "negRisk"); err != nil {
		return GammaEvent{}, err
	}
	if ev.NegRiskMarketID, err = optString(raw, "negRiskMarketID"); err != nil {
		return GammaEvent{}, err
	}
	if ev.NegRiskFeeBips, err = optFloat(raw, "negRiskFeeBips"); err != nil {
		return GammaEvent{}, err
	}
	if ev.CommentCount, err = optInt64(raw, "commentCount"); err != nil {
		return GammaEvent{}, err
	}
	if ev.ImageOptimized, err = parseOptObject(raw, "imageOptimized", ParseImageOptimization); err != nil {
		return GammaEvent{}, err
	}
	if ev.IconOptimized, err = parseOptObject(raw, "iconOptimized", ParseImageOptimization); err != nil {
		return GammaEvent{}, err
	}
	if ev.FeaturedImageOptimized, err = parseOptObject(raw, "featuredImageOptimized", ParseImageOptimization); err != nil {
		return GammaEvent{}, err
	}
	if ev.SubEvents, err = optStringSlice(raw, "subEvents"); err != nil {
		return GammaEvent{}, err
	}
	if mktsRaw, ok := raw["markets"]; ok && !isNullOrEmpty(mktsRaw) {
		mkts, err := ParseListMarketsResponse(mktsRaw)
		if err != nil {
			return GammaEvent{}, fmt.Errorf("gamma event: markets: %w", err)
		}
		ev.Markets = mkts
	}
	if ev.Series, err = parseSlice(raw, "series", ParseSeriesReference); err != nil {
		return GammaEvent{}, err
	}
	if ev.Categories, err = parseSlice(raw, "categories", ParseCategoryReference); err != nil {
		return GammaEvent{}, err
	}
	if ev.Collections, err = parseSlice(raw, "collections", ParseCollectionReference); err != nil {
		return GammaEvent{}, err
	}
	if ev.Tags, err = parseSlice(raw, "tags", ParseTagReference); err != nil {
		return GammaEvent{}, err
	}
	if ev.TagLabels, err = optStringSlice(raw, "tag_labels"); err != nil {
		return GammaEvent{}, err
	}
	if ev.TagSlugs, err = optStringSlice(raw, "tag_slugs"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Cyom, err = optBool(raw, "cyom"); err != nil {
		return GammaEvent{}, err
	}
	if ev.ClosedTime, err = optIsoDateTime(raw, "closedTime"); err != nil {
		return GammaEvent{}, err
	}
	if ev.ShowAllOutcomes, err = optBool(raw, "showAllOutcomes"); err != nil {
		return GammaEvent{}, err
	}
	if ev.ShowMarketImages, err = optBool(raw, "showMarketImages"); err != nil {
		return GammaEvent{}, err
	}
	if ev.AutomaticallyResolved, err = optBool(raw, "automaticallyResolved"); err != nil {
		return GammaEvent{}, err
	}
	if ev.EnableNegRisk, err = optBool(raw, "enableNegRisk"); err != nil {
		return GammaEvent{}, err
	}
	if ev.AutomaticallyActive, err = optBool(raw, "automaticallyActive"); err != nil {
		return GammaEvent{}, err
	}
	if ev.EventDate, err = optIsoCalendarDate(raw, "eventDate"); err != nil {
		return GammaEvent{}, err
	}
	if ev.StartTime, err = optIsoDateTime(raw, "startTime"); err != nil {
		return GammaEvent{}, err
	}
	if ev.EventWeek, err = optInt64(raw, "eventWeek"); err != nil {
		return GammaEvent{}, err
	}
	if ev.SeriesSlug, err = optString(raw, "seriesSlug"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Score, err = optString(raw, "score"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Elapsed, err = optString(raw, "elapsed"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Period, err = optString(raw, "period"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Live, err = optBool(raw, "live"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Ended, err = optBool(raw, "ended"); err != nil {
		return GammaEvent{}, err
	}
	if ev.FinishedTimestamp, err = optIsoDateTime(raw, "finishedTimestamp"); err != nil {
		return GammaEvent{}, err
	}
	if ev.GmpChartMode, err = optString(raw, "gmpChartMode"); err != nil {
		return GammaEvent{}, err
	}
	if ev.EventCreators, err = parseSlice(raw, "eventCreators", ParseGammaEventCreator); err != nil {
		return GammaEvent{}, err
	}
	if ev.NegRiskAugmented, err = optBool(raw, "negRiskAugmented"); err != nil {
		return GammaEvent{}, err
	}
	if ev.CountryName, err = optString(raw, "countryName"); err != nil {
		return GammaEvent{}, err
	}
	if ev.ElectionType, err = optString(raw, "electionType"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Color, err = optString(raw, "color"); err != nil {
		return GammaEvent{}, err
	}
	if ev.TweetCount, err = optInt64(raw, "tweetCount"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Chats, err = parseSlice(raw, "chats", ParseChat); err != nil {
		return GammaEvent{}, err
	}
	if ev.FeaturedOrder, err = optInt64(raw, "featuredOrder"); err != nil {
		return GammaEvent{}, err
	}
	if ev.EstimateValue, err = optBool(raw, "estimateValue"); err != nil {
		return GammaEvent{}, err
	}
	if ev.CantEstimate, err = optBool(raw, "cantEstimate"); err != nil {
		return GammaEvent{}, err
	}
	if ev.EstimatedValue, err = optDecimalString(raw, "estimatedValue"); err != nil {
		return GammaEvent{}, err
	}
	if ev.CumulativeMarkets, err = optBool(raw, "cumulativeMarkets"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Templates, err = parseSlice(raw, "templates", ParseTemplateReference); err != nil {
		return GammaEvent{}, err
	}
	if ev.SpreadsMainLine, err = optFloat(raw, "spreadsMainLine"); err != nil {
		return GammaEvent{}, err
	}
	if ev.TotalsMainLine, err = optFloat(raw, "totalsMainLine"); err != nil {
		return GammaEvent{}, err
	}
	if ev.CarouselMap, err = optString(raw, "carouselMap"); err != nil {
		return GammaEvent{}, err
	}
	if ev.PendingDeployment, err = optBool(raw, "pendingDeployment"); err != nil {
		return GammaEvent{}, err
	}
	if ev.Deploying, err = optBool(raw, "deploying"); err != nil {
		return GammaEvent{}, err
	}
	if ev.DeployingTimestamp, err = optIsoDateTime(raw, "deployingTimestamp"); err != nil {
		return GammaEvent{}, err
	}
	if ev.ScheduledDeploymentTimestamp, err = optIsoDateTime(raw, "scheduledDeploymentTimestamp"); err != nil {
		return GammaEvent{}, err
	}
	if ev.GameStatus, err = optString(raw, "gameStatus"); err != nil {
		return GammaEvent{}, err
	}
	if ev.InternalUsers, err = parseSlice(raw, "internalUsers", ParseInternalUser); err != nil {
		return GammaEvent{}, err
	}
	if ev.GameId, err = optInt64(raw, "gameId"); err != nil {
		return GammaEvent{}, err
	}
	if ev.RescheduledFromGameId, err = optInt64(raw, "rescheduledFromGameId"); err != nil {
		return GammaEvent{}, err
	}
	if ev.SportsradarMatchId, err = optString(raw, "sportsradarMatchId"); err != nil {
		return GammaEvent{}, err
	}
	if ev.BestLines, err = parseSlice(raw, "bestLines", ParseBestLine); err != nil {
		return GammaEvent{}, err
	}
	if ev.HomeTeamName, err = optString(raw, "homeTeamName"); err != nil {
		return GammaEvent{}, err
	}
	if ev.AwayTeamName, err = optString(raw, "awayTeamName"); err != nil {
		return GammaEvent{}, err
	}
	if ev.TurnProviderId, err = optString(raw, "turnProviderId"); err != nil {
		return GammaEvent{}, err
	}
	if ev.LastHighlight, err = optString(raw, "lastHighlight"); err != nil {
		return GammaEvent{}, err
	}
	if ev.LastHighlightType, err = optString(raw, "lastHighlightType"); err != nil {
		return GammaEvent{}, err
	}
	if ev.LastHighlightAt, err = optIsoDateTime(raw, "lastHighlightAt"); err != nil {
		return GammaEvent{}, err
	}
	if metaRaw, ok := raw["eventMetadata"]; ok && !isNullOrEmpty(metaRaw) {
		var meta map[string]any
		if err := json.Unmarshal(metaRaw, &meta); err != nil {
			return GammaEvent{}, fmt.Errorf("gamma event: eventMetadata: %w", err)
		}
		ev.EventMetadata = meta
	}
	if ev.Teams, err = parseSlice(raw, "teams", ParseTeam); err != nil {
		return GammaEvent{}, err
	}
	if ev.Sport, err = parseOptObject(raw, "sport", ParseSportsMetadata); err != nil {
		return GammaEvent{}, err
	}
	if ev.ExternalPartners, err = parseSlice(raw, "externalPartners", ParseEventExternalPartnerMapping); err != nil {
		return GammaEvent{}, err
	}

	return ev, nil
}

// UnmarshalJSON decodes wire JSON into GammaEvent.
func (e *GammaEvent) UnmarshalJSON(data []byte) error {
	parsed, err := ParseGammaEvent(data)
	if err != nil {
		return err
	}
	*e = parsed
	return nil
}

// NormalizeEvent transforms a raw GammaEvent into the structured Event model.
func NormalizeEvent(event GammaEvent) Event {
	bestLines := event.BestLines
	if bestLines == nil {
		bestLines = []BestLine{}
	}
	teams := event.Teams
	if teams == nil {
		teams = []Team{}
	}
	markets := event.Markets
	if markets == nil {
		markets = []Market{}
	}

	partners := make([]EventPartner, len(event.ExternalPartners))
	for i, p := range event.ExternalPartners {
		var summary *EventPartnerSummary
		if p.Partner != nil {
			summary = &EventPartnerSummary{
				Id:   p.Partner.Id,
				Slug: p.Partner.Slug,
				Name: p.Partner.Name,
			}
		}
		partners[i] = EventPartner{
			Id:         p.Id,
			ExternalId: p.ExternalId,
			Partner:    summary,
			CreatedAt:  p.CreatedAt,
			UpdatedAt:  p.UpdatedAt,
		}
	}

	series := make([]EventSeries, len(event.Series))
	for i, s := range event.Series {
		series[i] = EventSeries{
			Id:          s.Id,
			Slug:        s.Slug,
			Title:       s.Title,
			Subtitle:    s.Subtitle,
			Description: s.Description,
			Image:       s.Image,
			Icon:        s.Icon,
			Active:      s.Active,
			Closed:      s.Closed,
			Archived:    s.Archived,
			Volume:      s.Volume,
			Liquidity:   s.Liquidity,
			StartDate:   s.StartDate,
		}
	}

	tags := make([]EventTag, len(event.Tags))
	for i, tag := range event.Tags {
		tags[i] = EventTag{
			Id:    tag.Id,
			Slug:  tag.Slug,
			Label: tag.Label,
		}
	}

	creators := make([]EventCreator, len(event.EventCreators))
	for i, c := range event.EventCreators {
		url := c.CreatorUrl
		if url == nil {
			url = c.CreatorURL
		}
		creators[i] = EventCreator{
			Id:        c.Id,
			Name:      c.CreatorName,
			Handle:    c.CreatorHandle,
			Url:       url,
			Image:     c.CreatorImage,
			CreatedAt: c.CreatedAt,
			UpdatedAt: c.UpdatedAt,
		}
	}

	return Event{
		Id:            event.Id,
		Version:       event.Version,
		ParentEventId: event.ParentEventId,
		ModuleType:    event.ModuleType,
		Ticker:        event.Ticker,
		Slug:          event.Slug,
		Title:         event.Title,
		Subtitle:      event.Subtitle,
		Description:   event.Description,
		Category:      event.Category,
		Subcategory:   event.Subcategory,
		Image:         event.Image,
		Icon:          event.Icon,
		FeaturedImage: event.FeaturedImage,
		CreatedAt:     event.CreatedAt,
		UpdatedAt:     event.UpdatedAt,
		PublishedAt:   event.PublishedAt,
		State: EventState{
			Active:              event.Active,
			Closed:              event.Closed,
			Archived:            event.Archived,
			New:                 event.New,
			Featured:            event.Featured,
			Restricted:          event.Restricted,
			Cyom:                event.Cyom,
			Live:                event.Live,
			Ended:               event.Ended,
			AutomaticallyActive: event.AutomaticallyActive,
			CommentsEnabled:     event.CommentsEnabled,
		},
		Schedule: EventSchedule{
			StartDate:    event.StartDate,
			CreationDate: event.CreationDate,
			EndDate:      event.EndDate,
			ClosedTime:   event.ClosedTime,
			StartTime:    event.StartTime,
			EventDate:    event.EventDate,
			EventWeek:    event.EventWeek,
			FinishedAt:   event.FinishedTimestamp,
		},
		Metrics: EventMetrics{
			Liquidity:     event.Liquidity,
			LiquidityClob: event.LiquidityClob,
			Volume:        event.Volume,
			Volume24hr:    event.Volume24hr,
			Volume1wk:     event.Volume1wk,
			Volume1mo:     event.Volume1mo,
			Volume1yr:     event.Volume1yr,
			OpenInterest:  event.OpenInterest,
			Competitive:   event.Competitive,
			CommentCount:  event.CommentCount,
			TweetCount:    event.TweetCount,
		},
		Display: EventDisplay{
			SortBy:                 event.SortBy,
			ShowAllOutcomes:        event.ShowAllOutcomes,
			ShowMarketImages:       event.ShowMarketImages,
			GmpChartMode:           event.GmpChartMode,
			Color:                  event.Color,
			FeaturedOrder:          event.FeaturedOrder,
			CountryName:            event.CountryName,
			ElectionType:           event.ElectionType,
			ImageOptimized:         event.ImageOptimized,
			IconOptimized:          event.IconOptimized,
			FeaturedImageOptimized: event.FeaturedImageOptimized,
		},
		Trading: EventTrading{
			EnableOrderBook:   event.EnableOrderBook,
			NegRisk:           event.NegRisk,
			NegRiskMarketId:   event.NegRiskMarketID,
			NegRiskFeeBips:    event.NegRiskFeeBips,
			EnableNegRisk:     event.EnableNegRisk,
			NegRiskAugmented:  event.NegRiskAugmented,
			CumulativeMarkets: event.CumulativeMarkets,
		},
		Resolution: EventResolution{
			Source:                event.ResolutionSource,
			AutomaticallyResolved: event.AutomaticallyResolved,
		},
		Estimation: EventEstimation{
			EstimateValue:  event.EstimateValue,
			CantEstimate:   event.CantEstimate,
			EstimatedValue: event.EstimatedValue,
		},
		Sports: EventSportsMetadata{
			SeriesSlug:            event.SeriesSlug,
			Score:                 event.Score,
			Elapsed:               event.Elapsed,
			Period:                event.Period,
			GameStatus:            event.GameStatus,
			GameId:                event.GameId,
			RescheduledFromGameId: event.RescheduledFromGameId,
			SportsradarMatchId:    event.SportsradarMatchId,
			HomeTeamName:          event.HomeTeamName,
			AwayTeamName:          event.AwayTeamName,
			SpreadsMainLine:       event.SpreadsMainLine,
			TotalsMainLine:        event.TotalsMainLine,
			BestLines:             bestLines,
			Teams:                 teams,
			Sport:                 event.Sport,
			LastHighlight:         event.LastHighlight,
			LastHighlightType:     event.LastHighlightType,
			LastHighlightAt:       event.LastHighlightAt,
		},
		Partners: partners,
		Metadata: event.EventMetadata,
		Markets:  markets,
		Series:   series,
		Tags:     tags,
		Creators: creators,
	}
}

// ParseEvent decodes and normalizes a single Gamma Event.
func ParseEvent(data []byte) (Event, error) {
	ge, err := ParseGammaEvent(data)
	if err != nil {
		return Event{}, err
	}
	return NormalizeEvent(ge), nil
}

// UnmarshalJSON decodes wire JSON into Event via ParseEvent.
func (e *Event) UnmarshalJSON(data []byte) error {
	parsed, err := ParseEvent(data)
	if err != nil {
		return err
	}
	*e = parsed
	return nil
}

// ParseListEventsResponse decodes a JSON array of Gamma events.
func ParseListEventsResponse(data []byte) (ListEventsResponse, error) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil {
		return nil, fmt.Errorf("list events response: %w", err)
	}
	if rawItems == nil {
		return nil, errors.New("list events response: expected JSON array")
	}
	out := make(ListEventsResponse, len(rawItems))
	for i, item := range rawItems {
		ev, err := ParseEvent(item)
		if err != nil {
			return nil, fmt.Errorf("list events response[%d]: %w", i, err)
		}
		out[i] = ev
	}
	return out, nil
}

// ParseListEventsKeysetResponse decodes a keyset-paginated events response ({events, next_cursor?}).
func ParseListEventsKeysetResponse(data []byte) (ListEventsKeysetResponse, error) {
	raw, err := decodeObject(data, "list events keyset response")
	if err != nil {
		return ListEventsKeysetResponse{}, err
	}
	eventsRaw, ok := raw["events"]
	if !ok {
		return ListEventsKeysetResponse{}, errors.New("list events keyset response: missing required field events")
	}
	items, err := ParseListEventsResponse(eventsRaw)
	if err != nil {
		return ListEventsKeysetResponse{}, fmt.Errorf("list events keyset response: %w", err)
	}
	var nextCursor *bindings.PaginationCursor
	if cursorRaw, has := raw["next_cursor"]; has {
		var cursorStr string
		if err := json.Unmarshal(cursorRaw, &cursorStr); err != nil {
			return ListEventsKeysetResponse{}, fmt.Errorf("list events keyset response: next_cursor: %w", err)
		}
		c, err := bindings.ParsePaginationCursor(cursorStr)
		if err != nil {
			return ListEventsKeysetResponse{}, fmt.Errorf("list events keyset response: next_cursor: %w", err)
		}
		nextCursor = &c
	}
	return ListEventsKeysetResponse{
		Items:      items,
		NextCursor: nextCursor,
	}, nil
}

// ParseFetchEventTagsResponse decodes a JSON array of TagReference items.
func ParseFetchEventTagsResponse(data []byte) (FetchEventTagsResponse, error) {
	return ParseFetchMarketTagsResponse(data)
}

// ParseListTeamsResponse decodes a JSON array of Team items.
func ParseListTeamsResponse(data []byte) (ListTeamsResponse, error) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil {
		return nil, fmt.Errorf("list teams response: %w", err)
	}
	if rawItems == nil {
		return nil, errors.New("list teams response: expected JSON array")
	}
	out := make(ListTeamsResponse, len(rawItems))
	for i, item := range rawItems {
		team, err := ParseTeam(item)
		if err != nil {
			return nil, fmt.Errorf("list teams response[%d]: %w", i, err)
		}
		out[i] = team
	}
	return out, nil
}

// ParseListSportsMetadataResponse decodes a JSON array of SportsMetadata items.
func ParseListSportsMetadataResponse(data []byte) (ListSportsMetadataResponse, error) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil {
		return nil, fmt.Errorf("list sports metadata response: %w", err)
	}
	if rawItems == nil {
		return nil, errors.New("list sports metadata response: expected JSON array")
	}
	out := make(ListSportsMetadataResponse, len(rawItems))
	for i, item := range rawItems {
		sm, err := ParseSportsMetadata(item)
		if err != nil {
			return nil, fmt.Errorf("list sports metadata response[%d]: %w", i, err)
		}
		out[i] = sm
	}
	return out, nil
}

// ParseSportsMarketTypesResponse decodes {"marketTypes": [...]}.
func ParseSportsMarketTypesResponse(data []byte) (SportsMarketTypesResponse, error) {
	raw, err := decodeObject(data, "sports market types response")
	if err != nil {
		return SportsMarketTypesResponse{}, err
	}
	mt, err := optStringSlice(raw, "marketTypes")
	if err != nil {
		return SportsMarketTypesResponse{}, fmt.Errorf("sports market types response: %w", err)
	}
	return SportsMarketTypesResponse{MarketTypes: mt}, nil
}
