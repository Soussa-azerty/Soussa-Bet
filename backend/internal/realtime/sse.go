package realtime

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
)

const (
	maxStreams = 3  // per signed-in session (plan Task 11.4)
	maxTopics  = 50 // per stream
	writeWait  = 10 * time.Second
)

// Stream serves GET /api/stream?topics=event:12,wallet,bets,notifications: one SSE stream per browser tab. Event
// topics are open to anyone; wallet, bets and notifications are always the signed-in player's own.
type Stream struct {
	Hub *Hub
	// Heartbeat is the comment line's interval: 20 s, well under Cloudflare's idle timeout (Task 11.4 Step 1 checks
	// that timeout on staging).
	Heartbeat time.Duration
	// MaxAge ends a stream, and the browser reconnects through the session check, so a session signed out or
	// replaced elsewhere stops getting its player's events within MaxAge.
	MaxAge time.Duration

	mu sync.Mutex
	// shortcut: open counts this API instance's streams only, so a session can hold 3 per instance; count them in
	// the database if the instances grow past a few.
	open map[int64]int
}

// Routes registers the stream on mux, the shared API mux (auth.Service.Handler wraps it).
func (s *Stream) Routes(mux *http.ServeMux) { mux.HandleFunc("GET /api/stream", s.serve) }

var own = map[string]func(int64) string{"wallet": WalletTopic, "bets": BetsTopic, "notifications": NotificationsTopic}

func (s *Stream) serve(w http.ResponseWriter, r *http.Request) {
	names := strings.Split(r.URL.Query().Get("topics"), ",")
	if len(names) > maxTopics {
		invalid(w)
		return
	}
	var topics, mine []string
	for _, n := range names {
		id, err := strconv.ParseInt(strings.TrimPrefix(n, "event:"), 10, 64)
		switch {
		case own[n] != nil:
			mine = append(mine, n)
		case strings.HasPrefix(n, "event:") && err == nil && id > 0:
			topics = append(topics, EventTopic(id))
		default:
			invalid(w)
			return
		}
	}
	if len(mine) == 0 {
		s.stream(w, r, topics)
		return
	}
	auth.RequireRole(accounts.Player)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, _ := auth.ActorFrom(r.Context())
		for _, n := range mine {
			topics = append(topics, own[n](a.AccountID))
		}
		s.stream(w, r, topics)
	})).ServeHTTP(w, r)
}

func invalid(w http.ResponseWriter) {
	httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "Check the highlighted fields.", map[string]any{"fields": map[string]string{"topics": "invalid"}})
}

func (s *Stream) stream(w http.ResponseWriter, r *http.Request, topics []string) {
	// Signed out there is no session to count: shortcut: a guest's streams aren't capped (many players share an
	// address behind mobile carriers' NAT, so a per-address cap would refuse them); Cloudflare's rate limit bounds
	// new connections.
	if a, ok := auth.ActorFrom(r.Context()); ok {
		if !s.take(a.SessionID) {
			httpx.WriteProblem(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many live streams are open. Close a tab and try again.", nil)
			return
		}
		defer s.give(a.SessionID)
	}
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{}) // the server's read timeout would otherwise end a long stream
	sub := s.Hub.Subscribe(topics)
	defer s.Hub.Unsubscribe(sub)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	write := func(b []byte) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(writeWait)) // lifts the server's write timeout one write at a time
		if _, err := w.Write(b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	if !write([]byte("retry: 3000\n\n")) {
		return
	}
	beat := time.NewTicker(s.Heartbeat)
	defer beat.Stop()
	end := time.NewTimer(s.MaxAge)
	defer end.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-end.C:
			return
		case <-beat.C:
			if !write([]byte(": heartbeat\n\n")) {
				return
			}
		case msg, ok := <-sub.C:
			if !ok || !write(msg) {
				return
			}
		}
	}
}

func (s *Stream) take(session int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open == nil {
		s.open = map[int64]int{}
	}
	if s.open[session] >= maxStreams {
		return false
	}
	s.open[session]++
	return true
}

func (s *Stream) give(session int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open[session]--
	if s.open[session] == 0 {
		delete(s.open, session)
	}
}
