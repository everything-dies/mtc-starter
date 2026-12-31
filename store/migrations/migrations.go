// Package migrations embeds SQL migrations for the mtc-starter service.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
