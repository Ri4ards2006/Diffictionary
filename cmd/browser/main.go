//go:build js && wasm

// Command browser is the whole game as WebAssembly, for hosting without a server.
// It answers the same API calls as cmd/diffictionary, but inside the page. The
// solution is therefore on the player's device, and whoever wants to can look it up.
package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"syscall/js"

	"github.com/Ri4ards2006/diffictionary/internal/game"
	"github.com/Ri4ards2006/diffictionary/internal/httpapi"
	"github.com/Ri4ards2006/diffictionary/internal/lexicon"
)

func main() {
	lex, err := lexicon.Load()
	if err != nil {
		log.Fatal(err)
	}
	api := httpapi.API(game.New(lex, nil, localStorage{js.Global().Get("localStorage")}))
	// web/pages/engine.js waits for this call.
	js.Global().Call("diffictionaryReady", js.FuncOf(func(_ js.Value, args []js.Value) any {
		req, err := http.NewRequest(args[0].String(), args[1].String(), bytes.NewReader([]byte(args[2].String())))
		if err != nil {
			return map[string]any{"status": http.StatusBadRequest, "body": "{}"}
		}
		res := response{header: http.Header{}, status: http.StatusOK}
		api.ServeHTTP(&res, req)
		return map[string]any{"status": res.status, "body": res.body.String()}
	}))
	select {}
}

type response struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *response) Header() http.Header         { return r.header }
func (r *response) WriteHeader(status int)      { r.status = status }
func (r *response) Write(p []byte) (int, error) { return r.body.Write(p) }

// localStorage has a single record, because a browser has a single player. Nothing
// runs in parallel here, which makes every update atomic.
type localStorage struct{ js.Value }

const storageKey = "diffictionary"

func (s localStorage) Get(context.Context, string) ([]byte, error) {
	if v := s.Call("getItem", storageKey); !v.IsNull() {
		return []byte(v.String()), nil
	}
	return nil, nil
}

func (s localStorage) Update(ctx context.Context, player string, f game.UpdateFunc) (err error) {
	old, err := s.Get(ctx, player)
	if err != nil {
		return err
	}
	data, _, err := f(old)
	if err != nil {
		return err
	}
	defer func() { // setItem throws when the storage is full or blocked
		if r := recover(); r != nil {
			err = fmt.Errorf("localStorage: %v", r)
		}
	}()
	s.Call("setItem", storageKey, string(data))
	return nil
}

func (localStorage) Ping(context.Context) error { return nil }
