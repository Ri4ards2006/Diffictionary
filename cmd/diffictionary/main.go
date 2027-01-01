// Command diffictionary serves the translator that makes you do maths first.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Ri4ards2006/diffictionary/internal/game"
	"github.com/Ri4ards2006/diffictionary/internal/httpapi"
	"github.com/Ri4ards2006/diffictionary/internal/lexicon"
	"github.com/Ri4ards2006/diffictionary/internal/store"
	"github.com/Ri4ards2006/diffictionary/internal/translate"
	"github.com/Ri4ards2006/diffictionary/web"
)

func main() {
	addr := flag.String("addr", ":"+cmp.Or(os.Getenv("PORT"), "8080"), "listen address")
	storeAddr := flag.String("store", cmp.Or(os.Getenv("DIFFICTIONARY_STORE"), "diffictionary.db"),
		"where rounds and debts live: a file, redis://host:6379/0 for several instances, or memory")
	flag.Parse()
	if err := run(*addr, *storeAddr, os.Getenv("DEEPL_API_KEY")); err != nil {
		log.Fatal(err)
	}
}

func run(addr, storeAddr, deeplKey string) error {
	lex, err := lexicon.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	rounds, err := store.Open(ctx, storeAddr)
	if err != nil {
		return err
	}
	defer rounds.Close()
	var online game.Translator // stays a nil interface without a key
	if deeplKey != "" {
		online = translate.NewDeepL(deeplKey)
	}
	handler, err := httpapi.New(game.New(lex, online, rounds), web.Static)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr: addr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
	}

	done := make(chan error, 1)
	go func() {
		<-ctx.Done()
		grace, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		done <- srv.Shutdown(grace)
	}()

	log.Printf("Diffictionary läuft auf %s (ganze Sätze: %v)", addr, online != nil)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-done
}
