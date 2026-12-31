-- name: NoteBody :one
SELECT body FROM public.notes WHERE id = $1;

-- name: ListNotes :many
SELECT id, body, version FROM public.notes ORDER BY id ASC LIMIT $1;
