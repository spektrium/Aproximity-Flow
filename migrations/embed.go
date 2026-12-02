// Package migrations is the embedded Goose source used by the server binary.
package migrations

import "embed"

// FS contains the SQL migrations shipped with this binary.
//
//go:embed *.sql
var FS embed.FS
