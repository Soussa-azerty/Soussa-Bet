package httpx

import (
	"net"
	"net/http"
	"strings"

	"soussabet/backend/internal/config"
)

func under(path, prefix string) bool { return path == prefix || strings.HasPrefix(path, prefix+"/") }

// hostRouter sends each request to the handler for its hostname. Staff routes exist only on the office
// host and provider callbacks only on the hooks host, so a route on the wrong host answers 404.
func hostRouter(cfg config.Config, player, office, hooks http.Handler) http.Handler {
	playerHost, officeHost, hooksHost := strings.ToLower(cfg.Hosts.Player), strings.ToLower(cfg.Hosts.Office), strings.ToLower(cfg.Hosts.Hooks)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		path := r.URL.Path
		var next http.Handler
		switch host {
		case playerHost:
			if !under(path, "/api/office") && !under(path, "/hooks") {
				next = player
			}
		case officeHost:
			if !under(path, "/hooks") {
				next = office
			}
		case hooksHost:
			if under(path, "/hooks") {
				next = hooks
			}
		default:
			WriteProblem(w, http.StatusMisdirectedRequest, "MISDIRECTED_REQUEST", "Unknown host.", nil)
			return
		}
		if next == nil {
			WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}
