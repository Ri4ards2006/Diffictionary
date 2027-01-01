package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	prefix     = "diffictionary:"
	maxRetries = 50
)

type redisStore struct{ client *redis.Client }

func openRedis(ctx context.Context, addr string) (*redisStore, error) {
	opts, err := redis.ParseURL(addr)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	s := &redisStore{redis.NewClient(opts)}
	if err := s.Ping(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("store: redis: %w", err), s.Close())
	}
	return s, nil
}

func (s *redisStore) Get(ctx context.Context, key string) ([]byte, error) {
	return get(ctx, s.client, prefix+key)
}

func get(ctx context.Context, c redis.Cmdable, key string) ([]byte, error) {
	data, err := c.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	return data, err
}

// Update is optimistic: WATCH makes the write fail if another instance changed the
// record in the meantime, and then f runs again on the new one. Nobody waits for a
// lock, and a crashed instance cannot leave one behind.
func (s *redisStore) Update(ctx context.Context, key string, f UpdateFunc) error {
	key = prefix + key
	var err error
	for range maxRetries {
		err = s.client.Watch(ctx, func(tx *redis.Tx) error {
			old, err := get(ctx, tx, key)
			if err != nil {
				return err
			}
			data, ttl, err := f(old)
			if err != nil {
				return err
			}
			_, err = tx.TxPipelined(ctx, func(p redis.Pipeliner) error {
				p.Set(ctx, key, data, ttl)
				return nil
			})
			return err
		}, key)
		if !errors.Is(err, redis.TxFailedErr) {
			return err
		}
		time.Sleep(time.Millisecond) // somebody else won, so there was progress
	}
	return err
}

func (s *redisStore) Ping(ctx context.Context) error { return s.client.Ping(ctx).Err() }
func (s *redisStore) Close() error                   { return s.client.Close() }
