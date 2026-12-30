// Package httpapi exposes the game as JSON over HTTP and serves the web app.
package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"

	"calator/internal/casino"
	"calator/internal/game"
)

const (
	cookieName = "calator"
	maxBody    = 4 << 10
	csp        = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; " +
		"connect-src 'self'; manifest-src 'self'; worker-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
)

type server struct{ game *game.Game }

// New returns the complete handler: /api/… plus the static files.
func New(g *game.Game, static fs.FS) (http.Handler, error) {
	s := server{g}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/me", s.me)
	mux.HandleFunc("POST /api/rounds", s.start)
	mux.HandleFunc("POST /api/rounds/{id}/preview", s.preview)
	mux.HandleFunc("POST /api/rounds/{id}/answer", s.action(func(p, id string, in input) (game.Round, error) {
		return g.Answer(p, id, in.Answer)
	}))
	mux.HandleFunc("POST /api/rounds/{id}/give-up", s.action(func(p, id string, _ input) (game.Round, error) {
		return g.GiveUp(p, id)
	}))
	mux.HandleFunc("POST /api/rounds/{id}/pay", s.action(func(p, id string, _ input) (game.Round, error) {
		return g.Pay(p, id)
	}))
	mux.HandleFunc("POST /api/rounds/{id}/roulette", s.action(func(p, id string, in input) (game.Round, error) {
		return g.Roulette(p, id, in.Color)
	}))
	files, err := staticHandler(static)
	if err != nil {
		return nil, err
	}
	mux.Handle("GET /", files)
	return http.NewCrossOriginProtection().Handler(secure(mux)), nil
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// staticHandler revalidates every file against one hash of the whole app, because
// embedded files have no modification time.
func staticHandler(static fs.FS) (http.Handler, error) {
	hash := sha256.New()
	err := fs.WalkDir(static, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := fs.ReadFile(static, path)
		hash.Write([]byte(path))
		hash.Write(raw)
		return err
	})
	if err != nil {
		return nil, err
	}
	etag := `"` + hex.EncodeToString(hash.Sum(nil)[:12]) + `"`
	files := http.FileServerFS(static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", etag)
		files.ServeHTTP(w, r)
	}), nil
}

type input struct {
	Text   string       `json:"text"`
	From   string       `json:"from"`
	To     string       `json:"to"`
	Answer string       `json:"answer"`
	Color  casino.Color `json:"color"`
}

func read(w http.ResponseWriter, r *http.Request) (input, error) {
	var in input
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&in)
	if err != nil && !errors.Is(err, io.EOF) { // give-up and pay have no body
		return in, &game.UserError{Msg: "Diese Anfrage konnte ich nicht lesen."}
	}
	return in, nil
}

// player identifies the browser by a random cookie; there are no accounts.
func player(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(cookieName); err == nil && len(c.Value) == 26 {
		return c.Value
	}
	id := rand.Text()
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: id, Path: "/", MaxAge: 400 * 24 * 3600, HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
	return id
}

func (s server) me(w http.ResponseWriter, r *http.Request) {
	p := player(w, r)
	out := struct {
		Debt      int         `json:"debt"`
		Sentences bool        `json:"sentences"`
		Round     *game.Round `json:"round,omitempty"`
	}{Debt: s.game.Debt(p), Sentences: s.game.Sentences()}
	if round, ok := s.game.Current(p); ok {
		out.Round = &round
	}
	write(w, http.StatusOK, out)
}

func (s server) start(w http.ResponseWriter, r *http.Request) {
	in, err := read(w, r)
	if err != nil {
		fail(w, err)
		return
	}
	round, err := s.game.Start(r.Context(), player(w, r), in.Text, in.From, in.To)
	respond(w, round, err)
}

func (s server) preview(w http.ResponseWriter, r *http.Request) {
	in, err := read(w, r)
	if err != nil {
		fail(w, err)
		return
	}
	math, err := s.game.Preview(player(w, r), r.PathValue("id"), in.Answer)
	respond(w, map[string]string{"math": math}, err)
}

func (s server) action(f func(player, id string, in input) (game.Round, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		in, err := read(w, r)
		if err != nil {
			fail(w, err)
			return
		}
		round, err := f(player(w, r), r.PathValue("id"), in)
		respond(w, round, err)
	}
}

func respond(w http.ResponseWriter, v any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, v)
}

func fail(w http.ResponseWriter, err error) {
	var ue *game.UserError
	if errors.As(err, &ue) {
		write(w, http.StatusUnprocessableEntity, map[string]any{"error": ue.Msg, "suggestions": ue.Suggestions})
		return
	}
	log.Print(err)
	write(w, http.StatusInternalServerError, map[string]any{"error": "Da ist auf dem Server etwas schiefgegangen. Versuch es noch einmal."})
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Print(err)
	}
}
