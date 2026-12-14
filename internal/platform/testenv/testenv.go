// Package testenv starts what the integration tests run against: PostgreSQL and Redis in containers
// (testcontainers), or the servers that TEST_DATABASE_URL and TEST_REDIS_ADDR name, and gRPC servers in memory.
package testenv

import (
	"context"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/grpcserver"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/postgres"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/service"
)

// Images are the images the containers run, as in docker-compose.yaml.
const (
	PostgresImage = "postgres:18-alpine"
	RedisImage    = "redis:8-alpine"
)

// PostgresURL is the URL of a PostgreSQL server for the tests: TEST_DATABASE_URL, or a container that lives as
// long as the test.
func PostgresURL(t *testing.T) string {
	t.Helper()

	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}

	ctx := context.Background()

	container, err := tcpostgres.Run(ctx, PostgresImage, tcpostgres.WithDatabase("test"), tcpostgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)

	url, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	return url
}

// RedisClient is a client of a Redis server for the tests: TEST_REDIS_ADDR, or a container that lives as long as the
// test.
func RedisClient(t *testing.T) *redis.Client {
	t.Helper()

	addr := os.Getenv("TEST_REDIS_ADDR")

	if addr == "" {
		ctx := context.Background()

		container, err := tcredis.Run(ctx, RedisImage)
		testcontainers.CleanupContainer(t, container)
		require.NoError(t, err)

		endpoint, err := container.ConnectionString(ctx)
		require.NoError(t, err)

		addr = strings.TrimPrefix(endpoint, "redis://")
	}

	client := redis.NewClient(&redis.Options{Addr: addr, ReadTimeout: time.Second, WriteTimeout: time.Second})
	t.Cleanup(func() { _ = client.Close() })

	return client
}

// Database is a migrated schema of its own (so that tests do not see each other's records) and a Redis, for a
// service's server.
func Database(t *testing.T, migrations fs.FS) service.Database {
	t.Helper()

	ctx := context.Background()
	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	url := withSchema(PostgresURL(t), schema)

	require.NoError(t, postgres.Migrate(ctx, url, migrations, slog.New(slog.DiscardHandler)))

	pool, gotSchema, err := postgres.Connect(ctx, url)
	require.NoError(t, err)
	require.Equal(t, schema, gotSchema)

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
		pool.Close()
	})

	return service.Database{Pool: pool, Schema: schema, Redis: RedisClient(t), Cache: service.CacheConfig{TTL: 300}, Logger: slog.New(slog.DiscardHandler)}
}

func withSchema(url, schema string) string {
	separator := "?"
	if strings.Contains(url, "?") {
		separator = "&"
	}

	return url + separator + "schema=" + schema
}

// Serve serves a gRPC server in memory, with the services' interceptors, and returns a connection to it.
func Serve(t *testing.T, register func(*grpc.Server)) *grpc.ClientConn {
	t.Helper()

	listener := bufconn.Listen(1 << 20)
	server := grpcserver.New(grpcserver.Options{Logger: slog.New(slog.DiscardHandler)}, register)

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}
