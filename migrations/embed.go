// Package migrations embeds the versioned SQL migrations into the binary.
package migrations

import "embed"

// FS holds all *.sql migration files.
//
//go:embed *.sql
var FS embed.FS
