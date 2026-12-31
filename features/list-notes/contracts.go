// Package listnotes lists notes visible to the caller's tenant via PostgreSQL 17 FORCE RLS.
package listnotes

import (
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/everything-dies/mechanization-takes-command/store"
	"github.com/everything-dies/mtc-starter/store/tables"
)

type Input struct{}
type Row = tables.Note

type Output struct {
	ID      string `json:"id"`
	Body    string `json:"body"`
	Version int64  `json:"version"`
}

func Validate(_ Input) error                       { return nil }
func Authorize(_ platform.Identity, _ Input) error { return nil }

func Filter(_ platform.Identity, _ Input) store.Filter[Row] {
	return store.All[Row]()
}

func Show(row Row) Output {
	return Output{
		ID:      row.ID,
		Body:    row.Body,
		Version: row.Version,
	}
}
