package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGate(t *testing.T) {
	// Fake siteverify: accepts only the token "good" and checks the secret.
	verify := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		ok := r.Form.Get("secret") == "s3cret" && r.Form.Get("response") == "good" && r.Form.Get("remoteip") == "203.0.113.9"
		_, _ = w.Write([]byte(map[bool]string{true: `{"success":true}`, false: `{"success":false}`}[ok]))
	}))
	defer verify.Close()
	g := &Gate{SiteKey: "site", Secret: "s3cret", Key: []byte("0123456789abcdef"), TTL: time.Minute, VerifyURL: verify.URL}
	s := &Server{Gate: g, log: New(nil, nil, nil, nil).log}

	now := time.Now()
	c := g.sign(now.Add(time.Minute).Unix())
	if !g.valid(c, now) || g.valid(c, now.Add(2*time.Minute)) {
		t.Fatal("expiry")
	}
	if g.valid(c[:len(c)-2]+"AA", now) || (&Gate{Key: []byte("another-key-xxxxx")}).valid(c, now) {
		t.Fatal("tampered or foreign cookie accepted")
	}

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(299) })
	h := g.middleware(inner)
	req := func(path string, cookie string) int {
		r := httptest.NewRequest("GET", path, nil)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if req("/api/blocks", "") != 401 || req("/api/health", "") != 299 || req("/", "") != 299 || req("/api/blocks", c) != 299 {
		t.Fatal("middleware routing")
	}

	post := func(token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/session", strings.NewReader(`{"token":"`+token+`"}`))
		r.Header.Set("CF-Connecting-IP", "203.0.113.9")
		w := httptest.NewRecorder()
		s.session(w, r)
		return w
	}
	if w := post("bad"); w.Code != 403 {
		t.Fatalf("bad token: %d", w.Code)
	}
	w := post("good")
	ck := w.Result().Cookies()
	if w.Code != 200 || len(ck) != 1 || !ck[0].HttpOnly || !g.valid(ck[0].Value, time.Now()) {
		t.Fatalf("good token: %d %+v", w.Code, ck)
	}
}
