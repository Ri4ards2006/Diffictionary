// Package store keeps one small record per player. Everything that has to survive
// a request lives here, so any number of instances can share the work.
package store

import (
	"context"
	"io"
	"strings"
	"time"
)

// UpdateFunc turns the old record, nil if there is none, into the new one and says
// how long to keep it. It may run several times; only the last run counts.
type UpdateFunc = func(old []byte) (data []byte, ttl time.Duration, err error)

// Store is game.Store plus Close. Every kind has to pass the same tests.
type Store interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Update(ctx context.Context, key string, f UpdateFunc) error
	Ping(ctx context.Context) error
	io.Closer
}

// Open picks the store by its address:
//
//	memory                 gone after a restart, for trying things out
//	redis://host:6379/0    shared by several instances (rediss:// for TLS)
//	anything else          a local database file for a single instance
func Open(ctx context.Context, addr string) (Store, error) {
	switch {
	case addr == "memory":
		return NewMemory(), nil
	case strings.HasPrefix(addr, "redis://"), strings.HasPrefix(addr, "rediss://"):
		return openRedis(ctx, addr)
	}
	return openFile(addr)
}

const sweepEvery = time.Hour

// sweeper calls sweep now and then until the returned function is called.
func sweeper(sweep func(now time.Time)) (stop func()) {
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		tick := time.NewTicker(sweepEvery)
		defer tick.Stop()
		for {
			select {
			case now := <-tick.C:
				sweep(now)
			case <-done:
				return
			}
		}
	}()
	return func() { close(done); <-stopped }
}
