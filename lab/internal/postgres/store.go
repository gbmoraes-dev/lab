package postgres

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"worker/internal/equipment"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

//go:embed seed.sql
var seed string

const columns = "id, interval, enabled, status, reason, restarts, revision, reported_revision, reported_at"

const uniqueViolation = "23505"

type Store struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}

	for _, statement := range []string{schema, seed} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			pool.Close()
			return nil, fmt.Errorf("prepare database: %w", err)
		}
	}

	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

func (s *Store) List(ctx context.Context) ([]equipment.Equipment, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+columns+" FROM equipments ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}

	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[equipment.Equipment])
	if err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}

	return list, nil
}

func (s *Store) Get(ctx context.Context, id string) (equipment.Equipment, error) {
	return s.one(ctx, "SELECT "+columns+" FROM equipments WHERE id = $1", id)
}

func (s *Store) Create(ctx context.Context, e equipment.Equipment) (equipment.Equipment, error) {
	created, err := s.one(ctx, "INSERT INTO equipments (id, interval) VALUES ($1, $2) RETURNING "+columns, e.ID, e.Interval)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return equipment.Equipment{}, equipment.ErrExists
	}

	return created, err
}

func (s *Store) Delete(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, "DELETE FROM equipments WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("delete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return equipment.ErrNotFound
	}

	return nil
}

func (s *Store) SetEnabled(ctx context.Context, id string, enabled bool) (equipment.Equipment, error) {
	return s.one(ctx, `UPDATE equipments
		SET revision = revision + (enabled <> $2)::int, enabled = $2
		WHERE id = $1 RETURNING `+columns, id, enabled)
}

func (s *Store) SetAllEnabled(ctx context.Context, enabled bool) error {
	_, err := s.pool.Exec(ctx, "UPDATE equipments SET revision = revision + 1, enabled = $1 WHERE enabled <> $1", enabled)
	if err != nil {
		return fmt.Errorf("set all: %w", err)
	}

	return nil
}

func (s *Store) Update(ctx context.Context, id string, change equipment.Change) (equipment.Equipment, error) {
	updated, err := s.one(ctx, `UPDATE equipments
		SET id = COALESCE(NULLIF($2::text, ''), id),
			interval = COALESCE(NULLIF($3::text, ''), interval),
			revision = revision + (
				(NULLIF($2::text, '') IS NOT NULL AND $2::text <> id) OR
				(NULLIF($3::text, '') IS NOT NULL AND $3::text <> interval)
			)::int
		WHERE id = $1 RETURNING `+columns, id, change.ID, change.Interval)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return equipment.Equipment{}, equipment.ErrExists
	}

	return updated, err
}

func (s *Store) Report(ctx context.Context, reports []equipment.Report) error {
	batch := &pgx.Batch{}
	for _, r := range reports {
		batch.Queue(`UPDATE equipments
			SET status = $3, reason = $4, restarts = $5, reported_revision = $2, reported_at = now()
			WHERE id = $1 AND revision = $2`, r.ID, r.Revision, r.Status, r.Reason, r.Restarts)
	}

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return tx.SendBatch(ctx, batch).Close()
	})
	if err != nil {
		return fmt.Errorf("report: %w", err)
	}

	return nil
}

func (s *Store) one(ctx context.Context, query string, args ...any) (equipment.Equipment, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return equipment.Equipment{}, fmt.Errorf("query: %w", err)
	}

	e, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[equipment.Equipment])
	if errors.Is(err, pgx.ErrNoRows) {
		return equipment.Equipment{}, equipment.ErrNotFound
	}
	if err != nil {
		return equipment.Equipment{}, fmt.Errorf("query: %w", err)
	}

	return e, nil
}
