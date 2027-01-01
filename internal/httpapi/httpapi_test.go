package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ri4ards2006/diffictionary/internal/casino"
	"github.com/Ri4ards2006/diffictionary/internal/game"
	"github.com/Ri4ards2006/diffictionary/internal/lexicon"
	"github.com/Ri4ards2006/diffictionary/internal/store"
	"github.com/Ri4ards2006/diffictionary/web"
)

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T) client {
	t.Helper()
	lex, err := lexicon.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := store.NewMemory()
	t.Cleanup(func() { s.Close() })
	h, err := New(game.New(lex, nil, s), web.Static)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	return client{t, srv.URL, &http.Client{Jar: jar}}
}

func (c client) call(method, path string, body any) (int, string, game.Round) {
	c.t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, c.base+path, bytes.NewReader(raw))
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	var r game.Round
	json.Unmarshal(out, &r)
	return res.StatusCode, string(out), r
}

type m map[string]string

func TestTranslationNeverLeaksBeforeTheEnd(t *testing.T) {
	c := newClient(t)
	noLeak := func(body string) {
		t.Helper()
		if strings.Contains(body, "Feuer") || strings.Contains(body, "translations") {
			t.Fatalf("translation leaked: %s", body)
		}
	}
	_, body, r := c.call("POST", "/api/rounds", m{"text": "fire", "from": "en", "to": "de"})
	noLeak(body)
	if strings.Contains(body, "solution") {
		t.Fatalf("solution leaked: %s", body)
	}
	path := "/api/rounds/" + r.ID
	_, body, _ = c.call("POST", path+"/preview", m{"answer": "3e^(-4t)sin(2x)"})
	noLeak(body)
	if !strings.Contains(body, "math") {
		t.Fatalf("no preview: %s", body)
	}
	status, body, _ := c.call("POST", path+"/pay", nil)
	noLeak(body)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("paid before failing: %d", status)
	}
	_, body, r = c.call("POST", path+"/answer", m{"answer": "0"})
	noLeak(body)
	if r.State != game.Failed || r.Solution == "" {
		t.Fatalf("%s", body)
	}
	_, body, _ = c.call("GET", "/api/me", nil) // reload keeps the round
	noLeak(body)
	if !strings.Contains(body, r.ID) {
		t.Fatalf("round lost: %s", body)
	}
	_, body, r = c.call("POST", path+"/pay", nil)
	if r.State != game.Done || r.Debt != 20 || !strings.Contains(body, "Feuer") {
		t.Fatalf("%s", body)
	}
}

func TestRouletteOverHTTP(t *testing.T) {
	c := newClient(t)
	_, _, r := c.call("POST", "/api/rounds", m{"text": "Wasser", "from": "de", "to": "en"})
	c.call("POST", "/api/rounds/"+r.ID+"/give-up", nil)
	_, body, r := c.call("POST", "/api/rounds/"+r.ID+"/roulette", m{"color": "black"})
	want := casino.Loss
	if r.Spin == nil {
		t.Fatalf("%s", body)
	}
	if r.Spin.Won {
		want = 0
	}
	if r.Debt != want || r.Translations[0] != "water" {
		t.Fatalf("%s", body)
	}
}

func TestBadRequests(t *testing.T) {
	c := newClient(t)
	status, body, _ := c.call("POST", "/api/rounds", m{"text": "fier", "from": "en", "to": "de"})
	if status != http.StatusUnprocessableEntity || !strings.Contains(body, `"fire"`) {
		t.Errorf("typo: %d %s", status, body)
	}
	if status, _, _ := c.call("POST", "/api/rounds", m{"text": strings.Repeat("x", 5000)}); status != http.StatusUnprocessableEntity {
		t.Errorf("huge body: %d", status)
	}
	if status, _, _ := c.call("POST", "/api/rounds/nope/pay", nil); status != http.StatusUnprocessableEntity {
		t.Errorf("unknown round: %d", status)
	}
	req, _ := http.NewRequest("POST", c.base+"/api/rounds", strings.NewReader("{}"))
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := c.http.Do(req)
	if err != nil || res.StatusCode != http.StatusForbidden {
		t.Errorf("cross-origin: %v %v", res.StatusCode, err)
	}
}

func TestStaticFiles(t *testing.T) {
	c := newClient(t)
	for path, want := range map[string]string{
		"/": "text/html", "/app.js": "javascript", "/style.css": "text/css", "/sw.js": "javascript",
		"/manifest.webmanifest": "", "/icon-192.png": "image/png", "/fonts/stix-two-math.woff2": "font/woff2",
	} {
		res, err := c.http.Get(c.base + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Type"), want) {
			t.Errorf("%s: %d %s", path, res.StatusCode, res.Header.Get("Content-Type"))
		}
		req, _ := http.NewRequest("GET", c.base+path, nil)
		req.Header.Set("If-None-Match", res.Header.Get("ETag"))
		if again, err := c.http.Do(req); err != nil || again.StatusCode != http.StatusNotModified {
			t.Errorf("%s is not revalidated: %v", path, again.StatusCode)
		}
	}
}

func TestHealth(t *testing.T) {
	c := newClient(t)
	if status, body, _ := c.call("GET", "/healthz", nil); status != http.StatusOK || body != "ok\n" {
		t.Errorf("%d %q", status, body)
	}
}

func TestDrain(t *testing.T) {
	d := &Drainer{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") })}
	srv := httptest.NewServer(d)
	defer srv.Close()
	get := func(path string) *http.Response {
		t.Helper()
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		return res
	}
	if res := get("/healthz"); res.StatusCode != http.StatusOK || res.Close {
		t.Errorf("before: %d, close %v", res.StatusCode, res.Close)
	}
	d.Leave()
	if res := get("/healthz"); res.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("healthz while leaving: %d", res.StatusCode)
	}
	if res := get("/api/me"); res.StatusCode != http.StatusOK || !res.Close {
		t.Errorf("players must still be served, on connections that end: %d, close %v", res.StatusCode, res.Close)
	}
}
