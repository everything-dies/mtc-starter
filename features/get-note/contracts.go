// Package getnote reads a single note scoped to the caller's tenant via PostgreSQL 17 FORCE RLS.
package getnote

import (
	"context"
	"strings"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/everything-dies/mtc-starter/store/tables"
)

type Input struct {
	ID string `path:"id"`
}

type Output struct {
	ID      string `json:"id"`
	Body    string `json:"body"`
	Version int64  `json:"version"`
}

func Validate(input Input) error {
	if strings.TrimSpace(input.ID) == "" {
		return platform.FieldError{Field: "id", Message: "is required"}
	}
	return nil
}

func Authorize(platform.Identity, Input) error { return nil }

func Steps(ctx context.Context, env factory.Env, input Input) (Output, error) {
	note, err := tables.Notes.Get(ctx, env.Tx, input.ID)
	if err != nil {
		return Output{}, err
	}
	return Output{ID: note.ID, Body: note.Body, Version: note.Version}, nil
}
