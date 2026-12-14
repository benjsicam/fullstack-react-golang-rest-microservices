// Package entitycache is a read-through cache of records by id, in Redis, shared by every replica of a service.
//
// Reads fail open: while Redis is down or slow, they read the database. Writes that change or delete cached records
// fail closed: they first mark the records in Redis (WriteGuard) and do not happen when they cannot, so that a
// record is never cached older than its last write, whichever replica wrote it. While a record is marked, reads go to
// the database and do not cache it.
package entitycache

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/logging"
)

// DefaultTTL is how long a record stays cached, unless CACHE_TTL_SECONDS says otherwise.
const DefaultTTL = 5 * time.Minute

// WriteGuard is how long, after a write starts and again once it ends, the written records are not cached again:
// longer than a write or a read of the database can take (PgBouncer queues a query for 30 seconds at most), so that a
// read that started before the write cannot cache what it read once the write is done, even if the renewal after the
// write fails.
const WriteGuard = 60 * time.Second

// Timeout is how long a cache command may take before the cache counts as unavailable.
const Timeout = 500 * time.Millisecond

// retryAfter is how long the cache is left alone after it failed, so that every request does not wait for it.
const retryAfter = time.Second

// guardValue marks a record that is being written. Never a cached record, which is a JSON object.
const guardValue = ""

// keyVersion is part of every key: a change to what is cached changes it, so that replicas of two versions never
// read each other's records during a rollout.
const keyVersion = "v1"

// ErrUnavailable is a write that must uncache records and cannot, because the cache cannot be reached. The write
// did not happen, and can be retried.
var ErrUnavailable = errors.New("the cache is unavailable")

// Codec turns records into what the cache holds, and back.
type Codec[T any] struct {
	Marshal   func(T) ([]byte, error)
	Unmarshal func([]byte) (T, error)
	ID        func(T) string
}

// Cache is the cache of one kind of record (an entity, such as "user") of a service.
type Cache[T any] struct {
	client *redis.Client
	prefix string
	ttl    time.Duration
	codec  Codec[T]
	logger *slog.Logger

	mu        sync.Mutex
	downUntil time.Time
	down      bool
}

// New is the cache of an entity: its keys are "<service>:<entity>:v1:<id>".
func New[T any](client *redis.Client, service, entity string, ttl time.Duration, codec Codec[T], logger *slog.Logger) *Cache[T] {
	if ttl <= 0 {
		ttl = DefaultTTL
	}

	return &Cache[T]{client: client, prefix: service + ":" + entity + ":" + keyVersion + ":", ttl: ttl, codec: codec, logger: logger}
}

func (c *Cache[T]) key(id string) string { return c.prefix + id }

// available is whether the cache is worth trying: it failed more than retryAfter ago, or not at all.
func (c *Cache[T]) available() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return !c.down || time.Now().After(c.downUntil)
}

// failed records a failure of the cache, logged once until it is back.
func (c *Cache[T]) failed(ctx context.Context, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.down {
		c.logger.WarnContext(ctx, "Cache unavailable: reading from the database", logging.Err(err))
	}

	c.down = true
	c.downUntil = time.Now().Add(retryAfter)
}

// succeeded records that the cache answered.
func (c *Cache[T]) succeeded(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.down {
		c.logger.InfoContext(ctx, "Cache available again")
	}

	c.down = false
}

// Get is the record of id: cached, or else the one load reads, which is then cached unless it is missing or being
// written. ok is false when there is no such record.
func (c *Cache[T]) Get(ctx context.Context, id string, load func(context.Context, string) (T, bool, error)) (T, bool, error) {
	records, err := c.GetMany(ctx, []string{id}, func(ctx context.Context, ids []string) ([]T, error) {
		record, ok, err := load(ctx, ids[0])
		if err != nil || !ok {
			return nil, err
		}

		return []T{record}, nil
	})

	if err != nil || len(records) == 0 {
		var zero T

		return zero, false, err
	}

	return records[0], true, nil
}

// GetMany are the records of these ids: those the cache holds, and the others from one call to load, which are then
// cached unless they are being written. Records that do not exist are left out. In no particular order.
func (c *Cache[T]) GetMany(ctx context.Context, ids []string, load func(context.Context, []string) ([]T, error)) ([]T, error) {
	ids = unique(ids)
	if len(ids) == 0 {
		return nil, nil
	}

	values, ok := c.get(ctx, ids)
	if !ok {
		return load(ctx, ids)
	}

	records := make([]T, 0, len(ids))
	missing := make([]string, 0, len(ids))
	// Only after a miss: not while a record is being written (a guard)
	fillable := make(map[string]bool, len(ids))

	for i, value := range values {
		text, isString := value.(string)

		switch {
		case value == nil:
			missing = append(missing, ids[i])
			fillable[ids[i]] = true
		case !isString || text == guardValue:
			missing = append(missing, ids[i])
		default:
			record, err := c.codec.Unmarshal([]byte(text))
			if err != nil {
				missing = append(missing, ids[i])

				continue
			}

			records = append(records, record)
		}
	}

	if len(missing) == 0 {
		return records, nil
	}

	loaded, err := load(ctx, missing)
	if err != nil {
		return nil, err
	}

	fill := make([]T, 0, len(loaded))
	for _, record := range loaded {
		if fillable[c.codec.ID(record)] {
			fill = append(fill, record)
		}
	}

	c.set(ctx, fill)

	return append(records, loaded...), nil
}

// Write runs a write that changes or deletes the records of these ids, and uncaches them. The write does not run if
// they cannot be uncached: ErrUnavailable.
func (c *Cache[T]) Write(ctx context.Context, ids []string, write func(context.Context) error) error {
	if len(ids) == 0 {
		return write(ctx)
	}

	if err := c.guard(ctx, ids); err != nil {
		return err
	}

	err := write(ctx)

	// Again, in case the write took long: a read that started during the write must not cache what it read. Even if
	// the request was cancelled meanwhile.
	if guardErr := c.guard(context.WithoutCancel(ctx), ids); guardErr != nil {
		c.logger.WarnContext(ctx, "Cache write guard not renewed", logging.Err(guardErr))
	}

	return err
}

// get are the cached values of the ids (nil for a miss), and false when the cache cannot be read.
func (c *Cache[T]) get(ctx context.Context, ids []string) ([]any, bool) {
	if !c.available() {
		return nil, false
	}

	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = c.key(id)
	}

	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	values, err := c.client.MGet(ctx, keys...).Result()
	if err != nil {
		c.failed(ctx, err)

		return nil, false
	}

	c.succeeded(ctx)

	return values, true
}

func (c *Cache[T]) set(ctx context.Context, records []T) {
	if len(records) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	_, err := c.client.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		for _, record := range records {
			value, err := c.codec.Marshal(record)
			if err != nil {
				return err
			}

			// NX: a write that started since the miss has marked the key, and wins
			pipe.SetNX(ctx, c.key(c.codec.ID(record)), value, c.ttl)
		}

		return nil
	})

	if err != nil {
		c.logger.WarnContext(ctx, "Cache fill failed", logging.Err(err))
	}
}

func (c *Cache[T]) guard(ctx context.Context, ids []string) error {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	_, err := c.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		for _, id := range ids {
			pipe.Set(ctx, c.key(id), guardValue, WriteGuard)
		}

		return nil
	})

	if err != nil {
		c.failed(ctx, err)

		return errors.Join(ErrUnavailable, err)
	}

	c.succeeded(ctx)

	return nil
}

func unique(ids []string) []string {
	result := slices.Clone(ids)
	slices.Sort(result)

	return slices.Compact(result)
}
