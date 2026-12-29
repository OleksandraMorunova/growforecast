package migrations

import (
	"embed"
	"strings"
)

// Files is the ordered application migration history. River owns its own history.
//
//go:embed *.sql
var Files embed.FS

// InitialSchema is retained for schema verification and historical fixtures only.
//
//go:embed 001_initial_schema.sql
var initial string

func BaselineSQL() string {
	return initial[len("-- +goose Up\n-- +goose StatementBegin\n"):strings.Index(initial, "\n-- +goose StatementEnd")]
}
