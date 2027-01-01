package store

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"time"

	"go.etcd.io/bbolt"
	bolterrors "go.etcd.io/bbolt/errors"
)

var bucket = []byte("players")

// file is a bbolt database. A record is its expiry in Unix seconds, then the data.
type file struct {
	db   *bbolt.DB
	stop func()
}

func openFile(path string) (*file, error) {
	db, err := bbolt.Open(path, 0o600, &bbolt.Options{Timeout: time.Second})
	if errors.Is(err, bolterrors.ErrTimeout) {
		return nil, fmt.Errorf("store %s is in use by another instance; several instances need redis://", path)
	}
	if err != nil {
		return nil, fmt.Errorf("store %s: %w", path, err)
	}
	err = db.Update(func(tx *bbolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(bucket)
		return err
	})
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	f := &file{db: db}
	f.stop = sweeper(f.sweep)
	return f, nil
}

// live returns a copy of the data, because bbolt's memory is only valid inside the transaction.
func live(raw []byte, now time.Time) []byte {
	if len(raw) < 8 || int64(binary.BigEndian.Uint64(raw)) <= now.Unix() {
		return nil
	}
	return append([]byte{}, raw[8:]...)
}

func (f *file) Get(_ context.Context, key string) (data []byte, err error) {
	err = f.db.View(func(tx *bbolt.Tx) error {
		data = live(tx.Bucket(bucket).Get([]byte(key)), time.Now())
		return nil
	})
	return data, err
}

// Update uses Batch, which lets concurrent players share one fsync.
func (f *file) Update(_ context.Context, key string, fn UpdateFunc) error {
	return f.db.Batch(func(tx *bbolt.Tx) error {
		b, now := tx.Bucket(bucket), time.Now()
		data, ttl, err := fn(live(b.Get([]byte(key)), now))
		if err != nil {
			return err
		}
		raw := binary.BigEndian.AppendUint64(nil, uint64(now.Add(ttl).Unix()))
		return b.Put([]byte(key), append(raw, data...))
	})
}

func (f *file) sweep(now time.Time) {
	err := f.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucket)
		var expired [][]byte // a bucket must not change while it is iterated
		err := b.ForEach(func(key, raw []byte) error {
			if live(raw, now) == nil {
				expired = append(expired, append([]byte{}, key...))
			}
			return nil
		})
		for _, key := range expired {
			err = errors.Join(err, b.Delete(key))
		}
		return err
	})
	if err != nil {
		log.Printf("store: sweep: %v", err)
	}
}

func (f *file) Ping(context.Context) error { return f.db.View(func(*bbolt.Tx) error { return nil }) }

func (f *file) Close() error {
	f.stop()
	return f.db.Close()
}
