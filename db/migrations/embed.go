package migrations

import "embed"

// FS embeds all SQL migration files so they can be executed by cmd/migrate
// and integration tests without relying on working-directory relative paths.
//
//go:embed *.sql
var FS embed.FS
