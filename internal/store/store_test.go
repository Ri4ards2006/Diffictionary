package store

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// redisURL starts a throwaway server, or uses REDIS_URL. Without either the test is
// skipped, except in CI, where a silent skip would hide a broken setup.
func redisURL(t *testing.T) string {
	t.Helper()
	if url := os.Getenv("REDIS_URL"); url != "" {
		return url
	}
	bin, err := exec.LookPath("redis-server")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("no redis-server and no REDIS_URL")
		}
		t.Skip("redis-server is not installed")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	l.Close()
	cmd := exec.Command(bin, "--port", port, "--bind", "127.0.0.1", "--save", "", "--dir", t.TempDir())
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	for range 100 {
		if c, err := net.Dial("tcp", "127.0.0.1:"+port); err == nil {
			c.Close()
			return "redis://127.0.0.1:" + port + "/0"
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("redis-server did not start")
	return ""
}

func open(t *testing.T, addr string) Store {
	t.Helper()
	s, err := Open(context.Background(), addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestStores(t *testing.T) {
	for name, addr := range map[string]func(*testing.T) string{
		"memory": func(*testing.T) string { return "memory" },
		"file":   func(t *testing.T) string { return filepath.Join(t.TempDir(), "test.db") },
		"redis":  redisURL,
	} {
		t.Run(name, func(t *testing.T) {
			s := open(t, addr(t))
			t.Run("round trip", func(t *testing.T) { roundTrip(t, s) })
			t.Run("concurrent updates", func(t *testing.T) { concurrentUpdates(t, s) })
			t.Run("expiry", func(t *testing.T) { expiry(t, s) })
		})
	}
}

func set(data string, ttl time.Duration) func([]byte) ([]byte, time.Duration, error) {
	return func([]byte) ([]byte, time.Duration, error) { return []byte(data), ttl, nil }
}

func roundTrip(t *testing.T, s Store) {
	ctx := context.Background()
	if err := s.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get(ctx, "nobody"); got != nil || err != nil {
		t.Fatalf("missing record: %q, %v", got, err)
	}
	if err := s.Update(ctx, "a", set("one", time.Hour)); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	err := s.Update(ctx, "a", func(old []byte) ([]byte, time.Duration, error) {
		if string(old) != "one" {
			t.Errorf("old = %q", old)
		}
		return []byte("two"), time.Hour, boom
	})
	if err != boom {
		t.Errorf("the error of f must come back as it is, got %v", err)
	}
	if got, err := s.Get(ctx, "a"); string(got) != "one" || err != nil {
		t.Errorf("a failed update changed the record: %q, %v", got, err)
	}
	if got, _ := s.Get(ctx, "b"); got != nil {
		t.Errorf("records are mixed up: %q", got)
	}
}

func concurrentUpdates(t *testing.T, s Store) {
	const n = 40
	key := rand.Text() // REDIS_URL may point to a server that has seen this test before
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			err := s.Update(context.Background(), key, func(old []byte) ([]byte, time.Duration, error) {
				i, _ := strconv.Atoi(string(old))
				return []byte(strconv.Itoa(i + 1)), time.Hour, nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got, _ := s.Get(context.Background(), key); string(got) != strconv.Itoa(n) {
		t.Errorf("%d updates counted to %s", n, got)
	}
}

func expiry(t *testing.T, s Store) {
	ctx := context.Background()
	if err := s.Update(ctx, "short", set("x", time.Second)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	if got, _ := s.Get(ctx, "short"); got != nil {
		t.Errorf("expired record is still there: %q", got)
	}
	s.Update(ctx, "short", func(old []byte) ([]byte, time.Duration, error) {
		if old != nil {
			t.Errorf("update sees an expired record: %q", old)
		}
		return nil, 0, errors.New("unused")
	})
}

func TestSweepRemovesOnlyExpired(t *testing.T) {
	ctx, soon := context.Background(), time.Now().Add(time.Minute)
	m := open(t, "memory").(*Memory)
	f := open(t, filepath.Join(t.TempDir(), "test.db")).(*file)
	for _, s := range []Store{m, f} {
		s.Update(ctx, "old", set("x", time.Second))
		s.Update(ctx, "new", set("x", time.Hour))
	}
	m.sweep(soon)
	f.sweep(soon)
	for _, s := range []Store{m, f} {
		if got, _ := s.Get(ctx, "old"); got != nil {
			t.Errorf("%T kept the expired record", s)
		}
		if got, _ := s.Get(ctx, "new"); got == nil {
			t.Errorf("%T lost a live record", s)
		}
	}
}

func TestFileSurvivesRestart(t *testing.T) {
	path, ctx := filepath.Join(t.TempDir(), "test.db"), context.Background()
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	s.Update(ctx, "a", set("debt", time.Hour))
	if _, err := Open(ctx, path); err == nil || !strings.Contains(err.Error(), "redis://") {
		t.Errorf("a second instance on the same file: %v", err)
	}
	s.Close()
	if got, _ := open(t, path).Get(ctx, "a"); !bytes.Equal(got, []byte("debt")) {
		t.Errorf("after restart: %q", got)
	}
}

func TestOpenFails(t *testing.T) {
	for _, addr := range []string{"redis://127.0.0.1:1/0", "redis://host:port:x", filepath.Join(t.TempDir(), "missing", "x.db")} {
		if s, err := Open(context.Background(), addr); err == nil {
			s.Close()
			t.Errorf("Open(%q) succeeded", addr)
		}
	}
}
