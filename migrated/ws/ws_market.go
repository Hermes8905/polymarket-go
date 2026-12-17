package ws

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// MarketEventKind classifies messages emitted by MarketStream.
type MarketEventKind string

const (
	MarketEventBestBidAsk     MarketEventKind = "best_bid_ask"
	MarketEventLastTrade      MarketEventKind = "last_trade_price"
	MarketEventTickSizeChange MarketEventKind = "tick_size_change"
	MarketEventResolved       MarketEventKind = "market_resolved"
	MarketEventReconnected    MarketEventKind = "reconnected"
)

// MarketEvent is a normalized event from the Polymarket CLOB /ws/market channel.
type MarketEvent struct {
	Kind        MarketEventKind
	Market      string
	AssetID     string
	BestBid     string
	BestAsk     string
	LastPrice   string
	TickSize    string
	TimestampMS int64
}

type wireMarketInitialSubReq struct {
	Type                 string   `json:"type"`
	AssetsIDs            []string `json:"assets_ids"`
	CustomFeatureEnabled bool     `json:"custom_feature_enabled"`
}

type wireMarketUpdateSubReq struct {
	Operation            string   `json:"operation"`
	AssetsIDs            []string `json:"assets_ids"`
	CustomFeatureEnabled *bool    `json:"custom_feature_enabled,omitempty"`
}

type wireMarketEnvelope struct {
	EventType      string            `json:"event_type"`
	Type           string            `json:"type"`
	ID             string            `json:"id"`
	Market         string            `json:"market"`
	AssetID        json.RawMessage   `json:"asset_id"`
	AssetsIDs      []json.RawMessage `json:"assets_ids"`
	WinningAssetID json.RawMessage   `json:"winning_asset_id"`
	BestBid        json.RawMessage   `json:"best_bid"`
	BestAsk        json.RawMessage   `json:"best_ask"`
	Price          json.RawMessage   `json:"price"`
	NewTickSize    json.RawMessage   `json:"new_tick_size"`
	TickSize       json.RawMessage   `json:"tick_size"`
	Timestamp      json.RawMessage   `json:"timestamp"`
}

// MarketStream maintains a public (unauthenticated) WebSocket connection to
// Polymarket's CLOB /ws/market channel with text PING/PONG heartbeats, dynamic
// asset-ID subscription diffs, and exponential-backoff reconnection.
type MarketStream struct {
	url               string
	dialer            *websocket.Dialer
	heartbeatInterval time.Duration
	heartbeatTimeout  time.Duration
	writeTimeout      time.Duration
	initialBackoff    time.Duration
	maxBackoff        time.Duration
	waitBackoff       func(ctx context.Context, d time.Duration) bool

	ctx    context.Context
	cancel context.CancelFunc
	events chan MarketEvent
	subCh  chan struct{}

	mu     sync.Mutex
	assets []string
}

// NewMarketStream constructs a MarketStream targeting baseURL (normalized to
// <baseURL>/ws/market). Call Run to start streaming and Stop to shut down
// cleanly.
func NewMarketStream(baseURL string) *MarketStream {
	ctx, cancel := context.WithCancel(context.Background())
	return &MarketStream{
		url:               normalizeMarketWSURL(baseURL),
		dialer:            websocket.DefaultDialer,
		heartbeatInterval: defaultWSHeartbeatInterval,
		heartbeatTimeout:  defaultWSHeartbeatTimeout,
		writeTimeout:      defaultWSWriteTimeout,
		initialBackoff:    defaultWSInitialBackoff,
		maxBackoff:        defaultWSMaxBackoff,
		waitBackoff:       contextSleep,
		ctx:               ctx,
		cancel:            cancel,
		events:            make(chan MarketEvent, defaultMarketWSEventBuffer),
		subCh:             make(chan struct{}, 1),
	}
}

// Events returns the channel delivering public market events and reconnect notices.
func (s *MarketStream) Events() <-chan MarketEvent {
	return s.events
}

// SetAssets replaces the desired set of subscribed asset (token) IDs.
// Added assets are subscribed and removed assets are unsubscribed on the live
// connection (and the full set is re-subscribed automatically after reconnect).
func (s *MarketStream) SetAssets(tokenIDs []string) {
	next := normalizeAssetIDs(tokenIDs)

	s.mu.Lock()
	if slices.Equal(s.assets, next) {
		s.mu.Unlock()
		return
	}
	s.assets = next
	s.mu.Unlock()

	select {
	case s.subCh <- struct{}{}:
	default:
	}
}

// Stop signals the WebSocket loop to close its connection and exit.
func (s *MarketStream) Stop() {
	s.cancel()
}

// Run connects to /ws/market and streams events until Stop is called.
// Connection failures and disconnects are retried with exponential backoff.
func (s *MarketStream) Run() error {
	return runWSStream(s.ctx, wsStreamHooks{
		label:             "clob market ws",
		url:               s.url,
		dialer:            s.dialer,
		heartbeatInterval: s.heartbeatInterval,
		heartbeatTimeout:  s.heartbeatTimeout,
		writeTimeout:      s.writeTimeout,
		initialBackoff:    s.initialBackoff,
		maxBackoff:        s.maxBackoff,
		waitBackoff:       s.waitBackoff,
		subCh:             s.subCh,
		initialSubscribe: func(conn *websocket.Conn) ([]string, error) {
			subscribed := s.snapshotAssets()
			if err := s.writeInitialSubscribe(conn, subscribed); err != nil {
				return nil, err
			}
			return subscribed, nil
		},
		updateSubscribe: func(conn *websocket.Conn, subscribed []string) ([]string, error) {
			desired := s.snapshotAssets()
			added, removed := diffAssetSets(subscribed, desired)
			if len(added) > 0 {
				if err := s.writeAssetOperation(conn, "subscribe", added); err != nil {
					return nil, fmt.Errorf("subscribe update: %w", err)
				}
			}
			if len(removed) > 0 {
				if err := s.writeAssetOperation(conn, "unsubscribe", removed); err != nil {
					return nil, fmt.Errorf("unsubscribe update: %w", err)
				}
			}
			return desired, nil
		},
		onReconnected: func() {
			s.emit(MarketEvent{Kind: MarketEventReconnected})
		},
		onMessage: func(payload []byte) {
			events, err := parseMarketMessages(payload)
			if err != nil {
				log.Printf("clob market ws parse error: %v", err)
				return
			}
			for _, ev := range events {
				s.emit(ev)
			}
		},
	})
}

func (s *MarketStream) writeInitialSubscribe(conn *websocket.Conn, assets []string) error {
	if assets == nil {
		assets = []string{}
	}
	req := wireMarketInitialSubReq{
		Type:                 "market",
		AssetsIDs:            assets,
		CustomFeatureEnabled: true,
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return err
	}
	return writeWSText(conn, s.writeTimeout, payload)
}

func (s *MarketStream) writeAssetOperation(conn *websocket.Conn, op string, assets []string) error {
	if assets == nil {
		assets = []string{}
	}
	req := wireMarketUpdateSubReq{
		Operation: op,
		AssetsIDs: assets,
	}
	if op == "subscribe" {
		v := true
		req.CustomFeatureEnabled = &v
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return err
	}
	return writeWSText(conn, s.writeTimeout, payload)
}

func (s *MarketStream) snapshotAssets() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.assets) == 0 {
		return []string{}
	}
	cp := make([]string, len(s.assets))
	copy(cp, s.assets)
	return cp
}

func (s *MarketStream) emit(ev MarketEvent) {
	select {
	case s.events <- ev:
	default:
		log.Printf("clob market ws event buffer full, dropping event kind=%s market=%s asset=%s", ev.Kind, ev.Market, ev.AssetID)
	}
}

func parseMarketMessages(raw []byte) ([]MarketEvent, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, nil
	}
	switch trimmed[0] {
	case '{':
		ev, ok, err := parseSingleMarketMessage(trimmed)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, nil
		}
		return []MarketEvent{ev}, nil
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, err
		}
		out := make([]MarketEvent, 0, len(items))
		for _, item := range items {
			ev, ok, err := parseSingleMarketMessage(item)
			if err != nil || !ok {
				continue
			}
			out = append(out, ev)
		}
		return out, nil
	default:
		// JSON primitives (null, numbers, booleans, strings) carry no events.
		var ignored any
		if err := json.Unmarshal(trimmed, &ignored); err != nil {
			return nil, err
		}
		return nil, nil
	}
}

func parseSingleMarketMessage(raw []byte) (MarketEvent, bool, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return MarketEvent{}, false, nil
	}
	var env wireMarketEnvelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return MarketEvent{}, false, err
	}

	kind := classifyMarketEvent(env.EventType, env.Type)
	if kind == "" {
		return MarketEvent{}, false, nil
	}

	rawAssetID, err := decodeFlexibleJSONString(env.AssetID)
	if err != nil {
		return MarketEvent{}, false, fmt.Errorf("asset_id: %w", err)
	}
	assetID := NormalizeTokenID(rawAssetID)

	market := strings.TrimSpace(env.Market)
	if kind == MarketEventResolved {
		if market == "" {
			market = strings.TrimSpace(env.ID)
		}
		if assetID == "" {
			if winAsset, err := decodeFlexibleJSONString(env.WinningAssetID); err == nil {
				assetID = NormalizeTokenID(winAsset)
			}
		}
		if assetID == "" {
			for _, rawItem := range env.AssetsIDs {
				if item, err := decodeFlexibleJSONString(rawItem); err == nil {
					if norm := NormalizeTokenID(item); norm != "" {
						assetID = norm
						break
					}
				}
			}
		}
	}

	ev := MarketEvent{
		Kind:    kind,
		Market:  market,
		AssetID: assetID,
	}

	if tsStr, err := decodeFlexibleJSONString(env.Timestamp); err == nil {
		if ts, parseErr := strconv.ParseInt(strings.TrimSpace(tsStr), 10, 64); parseErr == nil {
			ev.TimestampMS = ts
		}
	}

	switch kind {
	case MarketEventBestBidAsk:
		bid, err := decodeFlexibleJSONString(env.BestBid)
		if err != nil {
			return MarketEvent{}, false, fmt.Errorf("best_bid: %w", err)
		}
		ask, err := decodeFlexibleJSONString(env.BestAsk)
		if err != nil {
			return MarketEvent{}, false, fmt.Errorf("best_ask: %w", err)
		}
		ev.BestBid = strings.TrimSpace(bid)
		ev.BestAsk = strings.TrimSpace(ask)

	case MarketEventLastTrade:
		price, err := decodeFlexibleJSONString(env.Price)
		if err != nil {
			return MarketEvent{}, false, fmt.Errorf("price: %w", err)
		}
		ev.LastPrice = strings.TrimSpace(price)

	case MarketEventTickSizeChange:
		tickSize, err := decodeFlexibleJSONString(env.NewTickSize)
		if err != nil {
			return MarketEvent{}, false, fmt.Errorf("new_tick_size: %w", err)
		}
		if strings.TrimSpace(tickSize) == "" {
			tickSize, err = decodeFlexibleJSONString(env.TickSize)
			if err != nil {
				return MarketEvent{}, false, fmt.Errorf("tick_size: %w", err)
			}
		}
		ev.TickSize = strings.TrimSpace(tickSize)
	}

	return ev, true, nil
}

func classifyMarketEvent(eventType, msgType string) MarketEventKind {
	raw := strings.ToLower(strings.TrimSpace(eventType))
	if raw == "" {
		raw = strings.ToLower(strings.TrimSpace(msgType))
	}
	switch raw {
	case "best_bid_ask":
		return MarketEventBestBidAsk
	case "last_trade_price":
		return MarketEventLastTrade
	case "tick_size_change":
		return MarketEventTickSizeChange
	case "market_resolved":
		return MarketEventResolved
	default:
		return ""
	}
}

func normalizeMarketWSURL(raw string) string {
	return normalizeWSBaseURL(raw) + "/ws/market"
}

func normalizeAssetIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := NormalizeTokenID(raw)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return out
}

func diffAssetSets(oldSet, newSet []string) (added, removed []string) {
	oldMap := make(map[string]struct{}, len(oldSet))
	for _, id := range oldSet {
		oldMap[id] = struct{}{}
	}
	newMap := make(map[string]struct{}, len(newSet))
	for _, id := range newSet {
		newMap[id] = struct{}{}
		if _, ok := oldMap[id]; !ok {
			added = append(added, id)
		}
	}
	for id := range oldMap {
		if _, ok := newMap[id]; !ok {
			removed = append(removed, id)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}
