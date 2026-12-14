// Package postgres connects the services to PostgreSQL with pgx: through PgBouncer at runtime, and straight to
// PostgreSQL for migrations, which goose applies at startup.
package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/rpcerr"
)

// Config is the database connection, from DATABASE_URL and DIRECT_DATABASE_URL, or from the DB_* variables.
type Config struct {
	URL        string `env:"DATABASE_URL"`
	DirectURL  string `env:"DIRECT_DATABASE_URL"`
	Host       string `env:"DB_HOST" envDefault:"localhost"`
	Port       string `env:"DB_PORT" envDefault:"5432"`
	DirectHost string `env:"DB_DIRECT_HOST"`
	DirectPort string `env:"DB_DIRECT_PORT"`
	Username   string `env:"DB_USERNAME" envDefault:"postgres"`
	Password   string `env:"DB_PASSWORD"`
	Database   string `env:"DB_DATABASE" envDefault:"postgres"`
	Schema     string `env:"DB_SCHEMA" envDefault:"public"`
	// Migrate is whether the service applies its pending migrations when it starts.
	Migrate bool `env:"DB_MIGRATE" envDefault:"true"`
}

// PooledURL is the URL the service queries through: PgBouncer, when it is in front of PostgreSQL.
func (c Config) PooledURL() string {
	if c.URL != "" {
		return c.URL
	}

	return c.build(c.Host, c.Port)
}

// MigrationURL is the URL that migrations use: PostgreSQL itself, since goose's advisory lock needs one session for
// the whole run, which transaction pooling does not give. Without DB_DIRECT_HOST it is the pooled URL, which is right
// when there is no pooler.
func (c Config) MigrationURL() string {
	if c.DirectURL != "" {
		return c.DirectURL
	}

	if c.DirectHost == "" {
		return c.PooledURL()
	}

	port := c.DirectPort
	if port == "" {
		port = c.Port
	}

	return c.build(c.DirectHost, port)
}

func (c Config) build(host, port string) string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.Username, c.Password),
		Host:     host + ":" + port,
		Path:     "/" + c.Database,
		RawQuery: url.Values{"schema": {c.Schema}}.Encode(),
	}

	return u.String()
}

// parse reads a connection URL: its `schema` parameter, which is the schema of the service's tables (pgx does not
// know it), is taken out, and so is `pgbouncer`, a flag that some clients need and pgx does not.
func parse(connection string) (string, string, error) {
	u, err := url.Parse(connection)
	if err != nil {
		// Not the parser's error, which quotes the URL, password included
		return "", "", errors.New("invalid database URL")
	}

	query := u.Query()
	schema := query.Get("schema")

	if schema == "" {
		schema = "public"
	}

	query.Del("schema")
	query.Del("pgbouncer")
	u.RawQuery = query.Encode()

	return u.String(), schema, nil
}

// Table is the quoted name of a table of the service, in its schema. Queries name the schema rather than setting
// search_path, which PgBouncer's transaction pooling would not keep.
func Table(schema, table string) string {
	return pgx.Identifier{schema, table}.Sanitize()
}

// Connect opens the pool of connections of the service, traced with OpenTelemetry, and returns it with the schema
// of the service's tables.
func Connect(ctx context.Context, connection string) (*pgxpool.Pool, string, error) {
	cleaned, schema, err := parse(connection)
	if err != nil {
		return nil, "", err
	}

	config, err := pgxpool.ParseConfig(cleaned)
	if err != nil {
		return nil, "", fmt.Errorf("invalid database URL: %w", err)
	}

	// Spans are named after the statement's operation (SELECT, INSERT, ...) and carry the statement (with its
	// placeholders, never the values). Errors that are the caller's mistake (a taken email, invalid data), which the
	// service answers with a 4xx-like status, do not mark the span as failed.
	config.ConnConfig.Tracer = otelpgx.NewTracer(otelpgx.WithSpanErrorFilter(func(err error) bool {
		return !rpcerr.IsClientError(rpcerr.FromError(err).Code())
	}))

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, "", fmt.Errorf("connecting to the database: %w", err)
	}

	return pool, schema, nil
}

// Migrate applies the pending migrations of fsys (goose SQL files) to the schema of the URL, creating the schema if
// it does not exist. Replicas starting together take turns, through an advisory lock.
func Migrate(ctx context.Context, connection string, fsys fs.FS, logger *slog.Logger) error {
	cleaned, schema, err := parse(connection)
	if err != nil {
		return err
	}

	config, err := pgx.ParseConfig(cleaned)
	if err != nil {
		return fmt.Errorf("invalid database URL: %w", err)
	}

	config.RuntimeParams["search_path"] = schema

	db := stdlib.OpenDB(*config)
	defer db.Close()

	if _, err := db.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS "+pgx.Identifier{schema}.Sanitize()); err != nil {
		return fmt.Errorf("creating schema %q: %w", schema, err)
	}

	return migrate(ctx, db, fsys, logger)
}

func migrate(ctx context.Context, db *sql.DB, fsys fs.FS, logger *slog.Logger) error {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, db, fsys, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("reading migrations: %w", err)
	}

	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("applying migrations: %w", err)
	}

	for _, result := range results {
		logger.InfoContext(ctx, "Migration applied", slog.String("migration", result.Source.Path), slog.Duration("duration", result.Duration))
	}

	return nil
}

// Ping is whether the database answers, for the readiness checks.
func Ping(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, ";")

	return err
}
