// Package migrations holds the database migrations, embedded so the migrate
// command works from a single binary (e.g. as a pre-deploy step).
//
// Add a migration as the next numbered file, e.g. 00003_add_delivery_date.sql,
// with "-- +goose Up" and "-- +goose Down" sections. Files in legacy/ are the
// hand-run migrations from before the baseline and are not executed.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
