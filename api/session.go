package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Gate protects the API with Cloudflare Turnstile. A visitor solves the
// challenge in the UI; POST /api/session sends the token to Cloudflare's
// siteverify (only the token and the visitor IP, no chain data) and, on
// success, sets an HttpOnly session cookie signed with Key. Every machine
// behind the load balancer uses the same Key, so the cookie works on all.
type Gate struct {
	SiteKey   string
	Secret    string
	Key       []byte
	TTL       time.Duration
	VerifyURL string // default: Cloudflare siteverify
	client    *http.Client
}

const sessionCookie = "pqx_session"

const DefaultVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

func (g *Gate) enabled() bool { return g != nil && g.Secret != "" }

func (g *Gate) sign(exp int64) string {
	b := binary.BigEndian.AppendUint64(nil, uint64(exp))
	m := hmac.New(sha256.New, g.Key)
	m.Write(b)
	return base64.RawURLEncoding.EncodeToString(append(b, m.Sum(nil)...))
}

func (g *Gate) valid(v string, now time.Time) bool {
	raw, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil || len(raw) != 8+sha256.Size {
		return false
	}
	m := hmac.New(sha256.New, g.Key)
	m.Write(raw[:8])
	if !hmac.Equal(m.Sum(nil), raw[8:]) {
		return false
	}
	return now.Unix() < int64(binary.BigEndian.Uint64(raw[:8]))
}

// open reports whether a request may reach the API without a session.
func open(path string) bool {
	return path == "/api/health" || path == "/api/config" || path == "/api/session"
}

func (g *Gate) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if g.enabled() && strings.HasPrefix(r.URL.Path, "/api/") && !open(r.URL.Path) {
			c, err := r.Cookie(sessionCookie)
			if err != nil || !g.valid(c.Value, time.Now()) {
				writeJSON(w, http.StatusUnauthorized, cacheNone, map[string]interface{}{"error": "challenge required", "challenge": true})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	if ip := r.Header.Get("CF-Connecting-IP"); ip != "" {
		return ip
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return host
}

func (g *Gate) verify(ctx context.Context, token, ip string) (bool, error) {
	u := g.VerifyURL
	if u == "" {
		u = DefaultVerifyURL
	}
	if g.client == nil {
		g.client = &http.Client{Timeout: 10 * time.Second}
	}
	form := url.Values{"secret": {g.Secret}, "response": {token}, "remoteip": {ip}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	var out struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return false, err
	}
	return out.Success, nil
}

func (s *Server) config(w http.ResponseWriter, r *http.Request) {
	out := map[string]interface{}{"turnstile": false}
	if s.Gate.enabled() {
		out["turnstile"], out["siteKey"] = true, s.Gate.SiteKey
	}
	writeJSON(w, http.StatusOK, cacheNone, out)
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	if !s.Gate.enabled() {
		writeJSON(w, http.StatusOK, cacheNone, map[string]bool{"ok": true})
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || body.Token == "" {
		s.fail(w, http.StatusBadRequest, "missing token")
		return
	}
	ok, err := s.Gate.verify(r.Context(), body.Token, clientIP(r))
	if err != nil {
		s.log.Warn("turnstile verify failed", "err", err)
		s.fail(w, http.StatusBadGateway, "verification unavailable")
		return
	}
	if !ok {
		s.fail(w, http.StatusForbidden, "challenge failed")
		return
	}
	ttl := s.Gate.TTL
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	exp := time.Now().Add(ttl)
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: s.Gate.sign(exp.Unix()), Path: "/", Expires: exp,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" || r.Header.Get("CF-Visitor") != ""})
	writeJSON(w, http.StatusOK, cacheNone, map[string]interface{}{"ok": true, "expires": exp.Unix()})
}
