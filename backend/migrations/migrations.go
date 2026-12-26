// Package migrations embute as migrações SQL versionadas do backend.
package migrations

import "embed"

// FS contém os arquivos .sql aplicados em ordem pelo comando migrate.
//
//go:embed *.sql
var FS embed.FS
