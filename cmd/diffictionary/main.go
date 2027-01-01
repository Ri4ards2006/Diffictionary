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

// Together with the 5 seconds for open requests this stays below the 10 seconds
// after which Docker kills a container.
const drainTime = 3 * time.Second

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
	rounds, err := store.Open(context.Background(), storeAddr)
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
	drainer := &httpapi.Drainer{Handler: handler}
	srv := &http.Server{
		Addr: addr, Handler: drainer,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	done := make(chan error, 1)
	go func() {
		if <-signals == syscall.SIGTERM { // from Docker or Kubernetes, not from a keyboard
			drainer.Leave()
			time.Sleep(drainTime)
		}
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
