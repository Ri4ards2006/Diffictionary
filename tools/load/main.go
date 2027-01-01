// Command load plays many rounds at once and checks every booking on the way:
//
//	go run ./tools/load -url http://localhost:8080 -players 200 -time 10s
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"slices"
	"sync"
	"time"

	"github.com/Ri4ards2006/diffictionary/internal/casino"
	"github.com/Ri4ards2006/diffictionary/internal/game"
)

var words = []string{"fire", "house", "screwdriver", "love", "ambiguity", "epistemology"}

type player struct {
	url    string
	client *http.Client
	took   []time.Duration
	rounds int
	debt   int // what the server should have booked
}

func (p *player) call(method, path string, body any) (game.Round, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return game.Round{}, err
	}
	req, err := http.NewRequest(method, p.url+"/api/"+path, bytes.NewReader(raw))
	if err != nil {
		return game.Round{}, err
	}
	start := time.Now()
	res, err := p.client.Do(req)
	if err != nil {
		return game.Round{}, err
	}
	defer res.Body.Close()
	raw, err = io.ReadAll(res.Body)
	p.took = append(p.took, time.Since(start))
	if err != nil || res.StatusCode != http.StatusOK {
		return game.Round{}, fmt.Errorf("%s: %s %s %v", path, res.Status, raw, err)
	}
	var r game.Round
	return r, json.Unmarshal(raw, &r)
}

// round is what somebody does who cannot solve the problem: try, fail, gamble.
func (p *player) round() error {
	r, err := p.call("POST", "rounds", map[string]string{"text": words[p.rounds%len(words)], "from": "en", "to": "de"})
	if err != nil {
		return err
	}
	path := "rounds/" + r.ID
	if _, err := p.call("POST", path+"/preview", map[string]string{"answer": "12345"}); err != nil {
		return err
	}
	if _, err := p.call("POST", path+"/answer", map[string]string{"answer": "12345"}); err != nil {
		return err
	}
	if r, err = p.call("POST", path+"/roulette", map[string]string{"color": "red"}); err != nil {
		return err
	}
	if !r.Spin.Won {
		p.debt += casino.Loss
	}
	if r.Debt != p.debt {
		return fmt.Errorf("the server booked %d €, expected %d €", r.Debt, p.debt)
	}
	p.rounds++
	return nil
}

func main() {
	url := flag.String("url", "http://localhost:8080", "address of the server")
	n := flag.Int("players", 200, "players at the same time")
	d := flag.Duration("time", 10*time.Second, "how long to play")
	flag.Parse()

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns, transport.MaxIdleConnsPerHost = 0, *n
	players := make([]player, *n)
	end := time.Now().Add(*d)
	var wg sync.WaitGroup
	for i := range players {
		jar, _ := cookiejar.New(nil) // never fails without options
		p := &players[i]
		*p = player{url: *url, client: &http.Client{Jar: jar, Transport: transport, Timeout: 30 * time.Second}}
		wg.Go(func() {
			if _, err := p.call("GET", "me", nil); err != nil {
				log.Fatal(err)
			}
			for time.Now().Before(end) {
				if err := p.round(); err != nil {
					log.Fatal(err)
				}
			}
		})
	}
	wg.Wait()

	var took []time.Duration
	rounds := 0
	for _, p := range players {
		took, rounds = append(took, p.took...), rounds+p.rounds
	}
	slices.Sort(took)
	at := func(q float64) time.Duration { return took[int(q*float64(len(took)-1))].Round(10 * time.Microsecond) }
	fmt.Printf("%d players, %.0f rounds/s, %.0f requests/s, p50 %v, p99 %v, every debt correct\n",
		*n, float64(rounds)/d.Seconds(), float64(len(took))/d.Seconds(), at(.5), at(.99))
}
