package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestURLs(t *testing.T) {
	config := Config{Host: "pgbouncer", Port: "6432", Username: "app", Password: "p@ss/word", Database: "users", Schema: "blog"}

	assert.Equal(t, "postgres://app:p%40ss%2Fword@pgbouncer:6432/users?schema=blog", config.PooledURL())
	assert.Equal(t, config.PooledURL(), config.MigrationURL())

	config.DirectHost = "db"
	assert.Equal(t, "postgres://app:p%40ss%2Fword@db:6432/users?schema=blog", config.MigrationURL())

	config.DirectPort = "5432"
	assert.Equal(t, "postgres://app:p%40ss%2Fword@db:5432/users?schema=blog", config.MigrationURL())

	config.URL = "postgres://u@x/db"
	config.DirectURL = "postgres://u@y/db"
	assert.Equal(t, "postgres://u@x/db", config.PooledURL())
	assert.Equal(t, "postgres://u@y/db", config.MigrationURL())

	config.DirectURL = ""
	config.DirectHost = ""
	assert.Equal(t, "postgres://u@x/db", config.MigrationURL())
}

func TestParse(t *testing.T) {
	cleaned, schema, err := parse("postgres://u:p@h:5432/db?schema=blog&pgbouncer=true&sslmode=disable")
	require.NoError(t, err)
	assert.Equal(t, "postgres://u:p@h:5432/db?sslmode=disable", cleaned)
	assert.Equal(t, "blog", schema)

	_, schema, err = parse("postgres://u:p@h:5432/db")
	require.NoError(t, err)
	assert.Equal(t, "public", schema)

	_, _, err = parse("postgres://u:secret@h:bad port/db")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret")
}

func TestTable(t *testing.T) {
	assert.Equal(t, `"blog"."users"`, Table("blog", "users"))
}
