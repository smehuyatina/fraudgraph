package storage

import (
	"context"
	"encoding/json"
	"errors"

	"fraudgraph/internal/models"
	"github.com/jackc/pgx/v5"
)

// Postgres uses a dedicated session and writer lease. Callers serialize store operations.
type Postgres struct{ conn *pgx.Conn }

func Open(ctx context.Context, uri string) (*Postgres, error) {
	conn, err := pgx.Connect(ctx, uri)
	if err != nil {
		return nil, errors.New("could not connect to PostgreSQL")
	}
	var acquired bool
	err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(70439367534021)`).Scan(&acquired)
	if err != nil || !acquired {
		conn.Close(context.Background())
		return nil, errors.New("could not acquire PostgreSQL dataset writer lease")
	}
	if _, err = conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS fg_transactions (
		ordinal bigint GENERATED ALWAYS AS IDENTITY,
		id text PRIMARY KEY,
		event jsonb NOT NULL
	)`); err != nil {
		conn.Close(context.Background())
		return nil, errors.New("could not initialize PostgreSQL transaction table")
	}
	return &Postgres{conn}, nil
}

func (p *Postgres) Close(ctx context.Context) error { return p.conn.Close(ctx) }
func (p *Postgres) Load(ctx context.Context, limit int) ([]models.Transaction, error) {
	rows, err := p.conn.Query(ctx, `SELECT event FROM fg_transactions ORDER BY ordinal LIMIT $1`, limit+1)
	if err != nil {
		return nil, errors.New("PostgreSQL replay query failed")
	}
	defer rows.Close()
	var records []models.Transaction
	for rows.Next() {
		var t models.Transaction
		if rows.Scan(&t) != nil || t.Validate() != nil {
			return nil, errors.New("invalid persisted transaction")
		}
		records = append(records, t)
		if len(records) > limit {
			return nil, errors.New("persisted dataset exceeds in-memory capacity")
		}
	}
	if rows.Err() != nil {
		return nil, errors.New("PostgreSQL replay failed")
	}
	return records, nil
}

func (p *Postgres) Insert(ctx context.Context, t models.Transaction) error {
	body, err := json.Marshal(t)
	if err != nil {
		return err
	}
	tag, err := p.conn.Exec(ctx, `INSERT INTO fg_transactions(id,event) VALUES($1,$2::jsonb) ON CONFLICT (id) DO NOTHING`, t.ID, body)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var same bool
	if err = p.conn.QueryRow(ctx, `SELECT event=$2::jsonb FROM fg_transactions WHERE id=$1`, t.ID, body).Scan(&same); err != nil {
		return err
	}
	if !same {
		return errors.New("stored transaction does not match retry")
	}
	return nil
}

func (p *Postgres) Reset(ctx context.Context) error {
	_, err := p.conn.Exec(ctx, `TRUNCATE fg_transactions RESTART IDENTITY`)
	return err
}
