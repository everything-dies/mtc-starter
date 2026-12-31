// Package createnote stores a note for the caller's tenant.
package createnote

import (
	"context"
	"strings"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/everything-dies/mtc-starter/store/tables"
)

type Input struct {
	Body string `json:"body"`
}

type Output struct {
	ID   string `json:"id"`
	Body string `json:"body"`
}

func Validate(input Input) error {
	if strings.TrimSpace(input.Body) == "" {
		return platform.FieldError{Field: "body", Message: "is required"}
	}
	return nil
}

func Authorize(platform.Identity, Input) error { return nil }

func Steps(ctx context.Context, env factory.Env, input Input) (Output, error) {
	id := env.NewID()
	if _, err := tables.Notes.Put(ctx, env.Tx, tables.Note{ID: id, Body: input.Body}, platform.Absent); err != nil {
		return Output{}, err
	}
	note, err := tables.Notes.Get(ctx, env.Tx, id)
	return Output{ID: note.ID, Body: note.Body}, err
}
