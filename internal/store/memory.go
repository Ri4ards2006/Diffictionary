package store

import (
	"context"
	"sync"
	"time"
)

type record struct {
	data    []byte
	expires time.Time
}

type Memory struct {
	mu      sync.Mutex
	records map[string]record
	stop    func()
}

func NewMemory() *Memory {
	m := &Memory{records: map[string]record{}}
	m.stop = sweeper(m.sweep)
	return m
}

func (m *Memory) get(key string) []byte {
	if r, ok := m.records[key]; ok && time.Now().Before(r.expires) {
		return r.data
	}
	return nil
}

func (m *Memory) Get(_ context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.get(key), nil
}

func (m *Memory) Update(_ context.Context, key string, f UpdateFunc) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ttl, err := f(m.get(key))
	if err != nil {
		return err
	}
	m.records[key] = record{data, time.Now().Add(ttl)}
	return nil
}

func (m *Memory) sweep(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, r := range m.records {
		if now.After(r.expires) {
			delete(m.records, key)
		}
	}
}

func (m *Memory) Ping(context.Context) error { return nil }

func (m *Memory) Close() error {
	m.stop()
	return nil
}
