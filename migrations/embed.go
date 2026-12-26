package migrations

import "embed"

// FS embeds all SQL migration files so they can be executed from the binary.
//
//go:embed *.sql
var FS embed.FS
