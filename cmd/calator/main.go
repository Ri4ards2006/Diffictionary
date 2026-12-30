// Command calator serves the translator that makes you do maths first.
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

	"calator/internal/casino"
	"calator/internal/game"
	"calator/internal/httpapi"
	"calator/internal/lexicon"
	"calator/internal/translate"
	"calator/web"
)

func main() {
	addr := flag.String("addr", ":"+cmp.Or(os.Getenv("PORT"), "8080"), "listen address")
	ledgerPath := flag.String("ledger", cmp.Or(os.Getenv("CALATOR_LEDGER"), "calator-ledger.json"), "file for the debts, empty to keep them in memory")
	flag.Parse()
	if err := run(*addr, *ledgerPath, os.Getenv("DEEPL_API_KEY")); err != nil {
		log.Fatal(err)
	}
}

func run(addr, ledgerPath, deeplKey string) error {
	lex, err := lexicon.Load()
	if err != nil {
		return err
	}
	ledger, err := casino.OpenLedger(ledgerPath)
	if err != nil {
		return err
	}
	var online game.Translator // stays a nil interface without a key
	if deeplKey != "" {
		online = translate.NewDeepL(deeplKey)
	}
	handler, err := httpapi.New(game.New(lex, online, ledger), web.Static)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr: addr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() {
		<-ctx.Done()
		grace, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		done <- srv.Shutdown(grace)
	}()

	log.Printf("Calator läuft auf %s (ganze Sätze: %v)", addr, online != nil)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-done
}
