// Package migrations holds the comments service's database migrations, applied by goose at startup.
package migrations

import "embed"

// FS are the migrations.
//
//go:embed *.sql
var FS embed.FS
