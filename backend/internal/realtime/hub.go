// Package realtime fans live events out to the browsers' SSE streams (GET /api/stream, spec §8): each sports
// event's price and market changes for anyone, and a player's own wallet, bets and notifications. Each API
// instance has one Hub; what reaches it from elsewhere (the price bus) is published into it.
package realtime

import (
	"encoding/json"
	"strconv"
	"sync"
)

// Event is one SSE event: its name (price, market, wallet, bet, notification) and its data, sent as JSON.
type Event struct {
	Name string
	Data any
}

// EventTopic is a sports event's prices and markets (anyone may follow it).
func EventTopic(eventID int64) string { return "event:" + strconv.FormatInt(eventID, 10) }

// WalletTopic, BetsTopic and NotificationsTopic are one player's own: a stream subscribes to them only for its
// signed-in player.
func WalletTopic(accountID int64) string { return "wallet:" + strconv.FormatInt(accountID, 10) }

// BetsTopic: see WalletTopic.
func BetsTopic(accountID int64) string { return "bets:" + strconv.FormatInt(accountID, 10) }

// NotificationsTopic: see WalletTopic.
func NotificationsTopic(accountID int64) string {
	return "notifications:" + strconv.FormatInt(accountID, 10)
}

// behind is how many events a stream may fall behind before the hub drops it.
const behind = 64

// Sub is one stream's subscription. C closes when the hub drops the stream for falling behind.
type Sub struct {
	C      <-chan []byte
	ch     chan []byte
	topics []string
	gone   bool
}

// Hub's zero value is ready to use.
type Hub struct {
	mu   sync.Mutex
	subs map[string]map[*Sub]struct{}
}

// Subscribe starts a subscription to topics; end it with Unsubscribe.
func (h *Hub) Subscribe(topics []string) *Sub {
	ch := make(chan []byte, behind)
	s := &Sub{C: ch, ch: ch, topics: topics}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs == nil {
		h.subs = map[string]map[*Sub]struct{}{}
	}
	for _, t := range topics {
		if h.subs[t] == nil {
			h.subs[t] = map[*Sub]struct{}{}
		}
		h.subs[t][s] = struct{}{}
	}
	return s
}

// Unsubscribe ends s (a no-op once the hub has dropped it).
func (h *Hub) Unsubscribe(s *Sub) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.remove(s)
}

func (h *Hub) remove(s *Sub) {
	if s.gone {
		return
	}
	s.gone = true
	for _, t := range s.topics {
		delete(h.subs[t], s)
		if len(h.subs[t]) == 0 {
			delete(h.subs, t)
		}
	}
	close(s.ch)
}

// Publish sends e to every stream subscribed to topic. It never waits: a stream that has fallen behind is dropped,
// and its browser reconnects and reloads what it shows. The error is e.Data's encoding's.
func (h *Hub) Publish(topic string, e Event) error {
	data, err := json.Marshal(e.Data)
	if err != nil {
		return err
	}
	msg := []byte("event: " + e.Name + "\ndata: " + string(data) + "\n\n")
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs[topic] {
		select {
		case s.ch <- msg:
		default:
			h.remove(s)
		}
	}
	return nil
}
