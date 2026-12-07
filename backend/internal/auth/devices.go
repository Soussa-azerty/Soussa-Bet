package auth

import (
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// Cookies (spec §8.1): HttpOnly, Secure, SameSite=Strict, Path=/; the __Host- prefix pins them to the host.
const (
	sessionCookie = "__Host-sb_sess"
	deviceCookie  = "__Host-sb_dev"
	deviceLife    = 400 * 24 * time.Hour // the longest browsers keep a cookie
)

// setCookie writes a cookie; maxAge 0 makes a browser-session cookie, < 0 deletes it.
func setCookie(w http.ResponseWriter, name, value string, maxAge time.Duration) {
	c := &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode}
	switch {
	case maxAge < 0:
		c.MaxAge = -1
	case maxAge > 0:
		c.MaxAge = int(maxAge.Seconds())
	}
	http.SetCookie(w, c)
}

func cookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

// deviceOf names a browser from its user agent the way the device-conflict screen shows it: "iPhone · Safari".
func deviceOf(ua string) (kind, label string) {
	kind, system := "desktop", "Device"
	for _, s := range []struct{ token, name, kind string }{
		{"iPhone", "iPhone", "phone"}, {"iPad", "iPad", "phone"}, {"Android", "Android", "phone"},
		{"Windows", "Windows", "desktop"}, {"Mac OS X", "macOS", "desktop"}, {"Linux", "Linux", "desktop"},
	} {
		if strings.Contains(ua, s.token) {
			kind, system = s.kind, s.name
			break
		}
	}
	browser := "Browser"
	for _, b := range []struct{ token, name string }{{"Edg/", "Edge"}, {"Firefox/", "Firefox"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"}} {
		if strings.Contains(ua, b.token) {
			browser = b.name
			break
		}
	}
	return kind, system + " · " + browser
}

// MaskIP keeps an IP recognisable without showing it whole: 196.203.•••.14 (IPv6: the first two groups).
func MaskIP(s string) string {
	ip, err := netip.ParseAddr(s)
	if err != nil {
		return "•••"
	}
	if ip.Is4() {
		b := ip.As4()
		return strconv.Itoa(int(b[0])) + "." + strconv.Itoa(int(b[1])) + ".•••." + strconv.Itoa(int(b[3]))
	}
	parts := strings.SplitN(ip.String(), ":", 3)
	return parts[0] + ":" + parts[1] + ":•••"
}
