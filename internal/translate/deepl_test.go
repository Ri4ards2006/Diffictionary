package translate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTranslate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text       []string
			SourceLang string `json:"source_lang"`
			TargetLang string `json:"target_lang"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		if r.URL.Path != "/v2/translate" || r.Header.Get("Authorization") != "DeepL-Auth-Key k:fx" ||
			in.SourceLang != "EN" || in.TargetLang != "DE" || in.Text[0] != "the house is on fire" {
			t.Errorf("unexpected request %s %v %+v", r.URL, r.Header, in)
		}
		w.Write([]byte(`{"translations":[{"detected_source_language":"EN","text":"Das Haus brennt"}]}`))
	}))
	defer srv.Close()
	d := NewDeepL("k:fx")
	if d.BaseURL != "https://api-free.deepl.com" || NewDeepL("k").BaseURL != "https://api.deepl.com" {
		t.Error("wrong host for key type")
	}
	d.BaseURL = srv.URL
	got, err := d.Translate(context.Background(), "the house is on fire", "en", "de")
	if err != nil || got != "Das Haus brennt" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestTranslateErrors(t *testing.T) {
	for _, h := range []http.HandlerFunc{
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(456) }, // quota exceeded
		func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"translations":[]}`)) },
		func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`<html>`)) },
	} {
		srv := httptest.NewServer(h)
		d := NewDeepL("k")
		d.BaseURL = srv.URL
		if got, err := d.Translate(context.Background(), "x", "en", "de"); err == nil {
			t.Errorf("expected an error, got %q", got)
		}
		srv.Close()
	}
}
