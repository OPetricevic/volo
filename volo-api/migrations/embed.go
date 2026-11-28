// Package migrations embeds the SQL migration files so the API binary can apply
// them itself (see internal/migrate). Add new migrations as NNN_description.sql.
package migrations

import "embed"

// FS contains every *.sql file in this directory.
//
//go:embed *.sql
var FS embed.FS
