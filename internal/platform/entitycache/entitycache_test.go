package entitycache_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/entitycache"
)

type record struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var codec = entitycache.Codec[record]{
	Marshal: func(r record) ([]byte, error) { return json.Marshal(r) },
	Unmarshal: func(raw []byte) (record, error) {
		var r record
		err := json.Unmarshal(raw, &r)

		return r, err
	},
	ID: func(r record) string { return r.ID },
}

type database struct {
	records map[string]record
	loads   [][]string
}

func (d *database) load(_ context.Context, ids []string) ([]record, error) {
	d.loads = append(d.loads, ids)

	var found []record

	for _, id := range ids {
		if r, ok := d.records[id]; ok {
			found = append(found, r)
		}
	}

	return found, nil
}

func setup(t *testing.T) (*miniredis.Miniredis, *entitycache.Cache[record], *database) {
	t.Helper()

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1, DialTimeout: 100 * time.Millisecond})
	t.Cleanup(func() { _ = client.Close() })

	db := &database{records: map[string]record{"a": {ID: "a", Name: "Ann"}, "b": {ID: "b", Name: "Bob"}}}

	return server, entitycache.New(client, "users-svc", "user", time.Minute, codec, slog.New(slog.DiscardHandler)), db
}

func byID(records []record) []record {
	slices.SortFunc(records, func(a, b record) int { return compare(a.ID, b.ID) })

	return records
}

func compare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func TestGetManyReadsThrough(t *testing.T) {
	server, cache, db := setup(t)
	ctx := context.Background()

	records, err := cache.GetMany(ctx, []string{"b", "a", "a", "missing"}, db.load)
	require.NoError(t, err)
	assert.Equal(t, []record{{"a", "Ann"}, {"b", "Bob"}}, byID(records))
	assert.Equal(t, [][]string{{"a", "b", "missing"}}, db.loads)

	cached, err := server.Get("users-svc:user:v1:a")
	require.NoError(t, err)
	assert.JSONEq(t, `{"id":"a","name":"Ann"}`, cached)
	assert.False(t, server.Exists("users-svc:user:v1:missing"), "misses are not cached")
	assert.Equal(t, time.Minute, server.TTL("users-svc:user:v1:a"))

	// From the cache now, but for the missing record
	records, err = cache.GetMany(ctx, []string{"a", "b", "missing"}, db.load)
	require.NoError(t, err)
	assert.Len(t, records, 2)
	assert.Equal(t, []string{"missing"}, db.loads[1])

	empty, err := cache.GetMany(ctx, nil, db.load)
	require.NoError(t, err)
	assert.Empty(t, empty)
}

func TestGet(t *testing.T) {
	_, cache, db := setup(t)
	ctx := context.Background()

	load := func(ctx context.Context, id string) (record, bool, error) {
		r, ok := db.records[id]

		return r, ok, nil
	}

	r, ok, err := cache.Get(ctx, "a", load)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "Ann", r.Name)

	_, ok, err = cache.Get(ctx, "missing", load)
	require.NoError(t, err)
	assert.False(t, ok)

	failure := errors.New("database down")
	_, _, err = cache.Get(ctx, "b", func(context.Context, string) (record, bool, error) { return record{}, false, failure })
	assert.ErrorIs(t, err, failure)
}

func TestWriteGuardsRecords(t *testing.T) {
	server, cache, db := setup(t)
	ctx := context.Background()

	_, err := cache.GetMany(ctx, []string{"a"}, db.load)
	require.NoError(t, err)

	err = cache.Write(ctx, []string{"a"}, func(context.Context) error {
		value, _ := server.Get("users-svc:user:v1:a")
		assert.Empty(t, value, "marked during the write")

		db.records["a"] = record{ID: "a", Name: "Anna"}

		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, entitycache.WriteGuard, server.TTL("users-svc:user:v1:a"))

	// A marked record is read from the database, and not cached
	records, err := cache.GetMany(ctx, []string{"a"}, db.load)
	require.NoError(t, err)
	assert.Equal(t, "Anna", records[0].Name)
	value, _ := server.Get("users-svc:user:v1:a")
	assert.Empty(t, value)

	failure := errors.New("constraint")
	assert.ErrorIs(t, cache.Write(ctx, []string{"b"}, func(context.Context) error { return failure }), failure)

	called := false
	require.NoError(t, cache.Write(ctx, nil, func(context.Context) error { called = true; return nil }))
	assert.True(t, called)
}

func TestFailsOpenForReadsAndClosedForWrites(t *testing.T) {
	server, cache, db := setup(t)
	ctx := context.Background()

	server.Close()

	records, err := cache.GetMany(ctx, []string{"a"}, db.load)
	require.NoError(t, err)
	assert.Len(t, records, 1)

	written := false
	err = cache.Write(ctx, []string{"a"}, func(context.Context) error { written = true; return nil })
	require.ErrorIs(t, err, entitycache.ErrUnavailable)
	assert.False(t, written)

	// Left alone for a while after it failed
	records, err = cache.GetMany(ctx, []string{"b"}, db.load)
	require.NoError(t, err)
	assert.Len(t, records, 1)

	require.NoError(t, server.Restart())
	time.Sleep(1100 * time.Millisecond)

	_, err = cache.GetMany(ctx, []string{"a"}, db.load)
	require.NoError(t, err)
	assert.True(t, server.Exists("users-svc:user:v1:a"))
}

func TestCorruptValuesAreReloaded(t *testing.T) {
	server, cache, db := setup(t)
	require.NoError(t, server.Set("users-svc:user:v1:a", "{not json"))

	records, err := cache.GetMany(context.Background(), []string{"a"}, db.load)
	require.NoError(t, err)
	assert.Equal(t, "Ann", records[0].Name)
}
