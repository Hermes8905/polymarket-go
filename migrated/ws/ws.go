package ws

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Credentials holds the L2 CLOB API credentials used to authenticate
// the CLOB WebSocket /ws/user channel. Values are passed by callers so
// migrated/ws stays isolated from ts/.
type Credentials struct {
	APIKey     string `json:"apiKey"`
	Secret     string `json:"secret"`
	Passphrase string `json:"passphrase"`
}

// UserEventKind classifies messages emitted by UserStream.
type UserEventKind string

const (
	UserEventOrder       UserEventKind = "order"
	UserEventTrade       UserEventKind = "trade"
	UserEventReconnected UserEventKind = "reconnected"
)

// UserEvent is a normalized event from the Polymarket CLOB /ws/user channel.
type UserEvent struct {
	Kind UserEventKind

	Market        string
	AssetID       string
	OrderID       string
	OrderAction   string
	Status        string
	Price         string
	OriginalSize  string
	SizeMatched   string
	TraderSide    string
	MakerOrderIDs []string
}

type wireUserAuth struct {
	APIKey     string `json:"apiKey"`
	Secret     string `json:"secret"`
	Passphrase string `json:"passphrase"`
}

type wireUserSubscribeReq struct {
	Type        string       `json:"type"`
	Operation   string       `json:"operation"`
	Markets     []string     `json:"markets"`
	InitialDump *bool        `json:"initial_dump,omitempty"`
	Auth        wireUserAuth `json:"auth"`
}

type wireUserMakerOrder struct {
	OrderID string `json:"order_id"`
}

type wireUserEnvelope struct {
	EventType    string               `json:"event_type"`
	Type         string               `json:"type"`
	ID           string               `json:"id"`
	Market       string               `json:"market"`
	AssetID      json.RawMessage      `json:"asset_id"`
	Status       string               `json:"status"`
	Price        json.RawMessage      `json:"price"`
	OriginalSize json.RawMessage      `json:"original_size"`
	SizeMatched  json.RawMessage      `json:"size_matched"`
	TraderSide   string               `json:"trader_side"`
	MakerOrders  []wireUserMakerOrder `json:"maker_orders"`
}

// UserStream maintains an authenticated WebSocket connection to Polymarket's
// CLOB /ws/user channel with text PING/PONG heartbeats, dynamic market
// subscription updates, and exponential-backoff reconnection.
type UserStream struct {
	url               string
	creds             Credentials
	dialer            *websocket.Dialer
	heartbeatInterval time.Duration
	heartbeatTimeout  time.Duration
	writeTimeout      time.Duration
	initialBackoff    time.Duration
	maxBackoff        time.Duration
	waitBackoff       func(ctx context.Context, d time.Duration) bool

	ctx    context.Context
	cancel context.CancelFunc
	events chan UserEvent
	subCh  chan struct{}

	mu      sync.Mutex
	markets []string
}

// NewUserStream constructs a UserStream targeting baseURL (normalized to
// <baseURL>/ws/user) authenticated with creds. Call Run to start streaming
// and Stop to shut down cleanly.
func NewUserStream(baseURL string, creds Credentials) *UserStream {
	ctx, cancel := context.WithCancel(context.Background())
	return &UserStream{
		url:               normalizeUserWSURL(baseURL),
		creds:             creds,
		dialer:            websocket.DefaultDialer,
		heartbeatInterval: defaultWSHeartbeatInterval,
		heartbeatTimeout:  defaultWSHeartbeatTimeout,
		writeTimeout:      defaultWSWriteTimeout,
		initialBackoff:    defaultWSInitialBackoff,
		maxBackoff:        defaultWSMaxBackoff,
		waitBackoff:       contextSleep,
		ctx:               ctx,
		cancel:            cancel,
		events:            make(chan UserEvent, defaultWSEventBuffer),
		subCh:             make(chan struct{}, 1),
	}
}

// Events returns the channel delivering user channel events and reconnect notices.
func (s *UserStream) Events() <-chan UserEvent {
	return s.events
}

// SetMarkets replaces the desired set of subscribed market condition IDs.
// Added markets are subscribed and removed markets are unsubscribed on the live
// connection (and the full set is re-subscribed automatically after reconnect).
func (s *UserStream) SetMarkets(conditionIDs []string) {
	next := normalizeMarketIDs(conditionIDs)

	s.mu.Lock()
	if equalStringSlices(s.markets, next) {
		s.mu.Unlock()
		return
	}
	s.markets = next
	s.mu.Unlock()

	select {
	case s.subCh <- struct{}{}:
	default:
	}
}

// Stop signals the WebSocket loop to close its connection and exit.
func (s *UserStream) Stop() {
	s.cancel()
}

// Run connects to /ws/user and streams events until Stop is called.
// Connection failures and disconnects are retried with exponential backoff.
func (s *UserStream) Run() error {
	return runWSStream(s.ctx, wsStreamHooks{
		label:             "clob ws",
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
			subscribed := s.snapshotMarkets()
			if err := s.writeSubscribe(conn, "subscribe", subscribed, true); err != nil {
				return nil, err
			}
			return subscribed, nil
		},
		updateSubscribe: func(conn *websocket.Conn, subscribed []string) ([]string, error) {
			desired := s.snapshotMarkets()
			added, removed := diffMarketSets(subscribed, desired)
			if len(added) > 0 {
				if err := s.writeSubscribe(conn, "subscribe", added, true); err != nil {
					return nil, fmt.Errorf("subscribe update: %w", err)
				}
			}
			if len(removed) > 0 {
				if err := s.writeSubscribe(conn, "unsubscribe", removed, false); err != nil {
					return nil, fmt.Errorf("unsubscribe update: %w", err)
				}
			}
			return desired, nil
		},
		onReconnected: func() {
			s.emit(UserEvent{Kind: UserEventReconnected})
		},
		onMessage: func(payload []byte) {
			events, err := parseUserMessages(payload)
			if err != nil {
				log.Printf("clob ws parse error: %v", err)
				return
			}
			for _, ev := range events {
				s.emit(ev)
			}
		},
	})
}

func (s *UserStream) writeSubscribe(conn *websocket.Conn, op string, markets []string, initialDump bool) error {
	if markets == nil {
		markets = []string{}
	}
	req := wireUserSubscribeReq{
		Type:      "user",
		Operation: op,
		Markets:   markets,
		Auth: wireUserAuth{
			APIKey:     s.creds.APIKey,
			Secret:     s.creds.Secret,
			Passphrase: s.creds.Passphrase,
		},
	}
	if initialDump {
		v := true
		req.InitialDump = &v
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return err
	}
	return writeWSText(conn, s.writeTimeout, payload)
}

func (s *UserStream) snapshotMarkets() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.markets) == 0 {
		return []string{}
	}
	cp := make([]string, len(s.markets))
	copy(cp, s.markets)
	return cp
}

func (s *UserStream) emit(ev UserEvent) {
	select {
	case s.events <- ev:
	default:
		log.Printf("clob ws event buffer full, dropping event kind=%s market=%s", ev.Kind, ev.Market)
	}
}

func parseUserMessages(raw []byte) ([]UserEvent, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, nil
	}
	switch trimmed[0] {
	case '{':
		ev, ok, err := parseSingleUserMessage(trimmed)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, nil
		}
		return []UserEvent{ev}, nil
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, err
		}
		out := make([]UserEvent, 0, len(items))
		for _, item := range items {
			ev, ok, err := parseSingleUserMessage(item)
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

func parseSingleUserMessage(raw []byte) (UserEvent, bool, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return UserEvent{}, false, nil
	}
	var env wireUserEnvelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return UserEvent{}, false, err
	}

	kind := classifyUserEvent(env.EventType, env.Type)
	if kind == "" {
		return UserEvent{}, false, nil
	}

	assetID, err := decodeFlexibleJSONString(env.AssetID)
	if err != nil {
		return UserEvent{}, false, fmt.Errorf("asset_id: %w", err)
	}
	price, err := decodeFlexibleJSONString(env.Price)
	if err != nil {
		return UserEvent{}, false, fmt.Errorf("price: %w", err)
	}

	ev := UserEvent{
		Kind:    kind,
		Market:  strings.TrimSpace(env.Market),
		AssetID: strings.TrimSpace(assetID),
		Status:  strings.TrimSpace(env.Status),
		Price:   strings.TrimSpace(price),
	}

	switch kind {
	case UserEventOrder:
		origSize, err := decodeFlexibleJSONString(env.OriginalSize)
		if err != nil {
			return UserEvent{}, false, fmt.Errorf("original_size: %w", err)
		}
		sizeMatched, err := decodeFlexibleJSONString(env.SizeMatched)
		if err != nil {
			return UserEvent{}, false, fmt.Errorf("size_matched: %w", err)
		}
		ev.OrderID = strings.TrimSpace(env.ID)
		ev.OrderAction = strings.TrimSpace(env.Type)
		ev.OriginalSize = strings.TrimSpace(origSize)
		ev.SizeMatched = strings.TrimSpace(sizeMatched)
	case UserEventTrade:
		ev.TraderSide = strings.TrimSpace(env.TraderSide)
		if len(env.MakerOrders) > 0 {
			ev.MakerOrderIDs = make([]string, 0, len(env.MakerOrders))
			for _, mo := range env.MakerOrders {
				if id := strings.TrimSpace(mo.OrderID); id != "" {
					ev.MakerOrderIDs = append(ev.MakerOrderIDs, id)
				}
			}
		}
	}

	return ev, true, nil
}

func classifyUserEvent(eventType, msgType string) UserEventKind {
	switch strings.ToLower(strings.TrimSpace(eventType)) {
	case "order":
		return UserEventOrder
	case "trade":
		return UserEventTrade
	case "":
		switch strings.ToLower(strings.TrimSpace(msgType)) {
		case "trade":
			return UserEventTrade
		case "placement", "update", "cancellation", "order":
			return UserEventOrder
		}
	}
	return ""
}

func normalizeUserWSURL(raw string) string {
	return normalizeWSBaseURL(raw) + "/ws/user"
}

func normalizeMarketIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]string, len(ids))
	for _, raw := range ids {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; !exists {
			seen[key] = trimmed
		}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for _, v := range seen {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}

func diffMarketSets(oldSet, newSet []string) (added, removed []string) {
	oldMap := make(map[string]string, len(oldSet))
	for _, id := range oldSet {
		oldMap[strings.ToLower(id)] = id
	}
	newMap := make(map[string]string, len(newSet))
	for _, id := range newSet {
		key := strings.ToLower(id)
		newMap[key] = id
		if _, ok := oldMap[key]; !ok {
			added = append(added, id)
		}
	}
	for key, id := range oldMap {
		if _, ok := newMap[key]; !ok {
			removed = append(removed, id)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}
