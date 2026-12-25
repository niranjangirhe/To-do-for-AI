package store

import (
	"context"
	"database/sql"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// CloseIdle closes the connections that wait for their next query, as they
// close by themselves after a minute (see Open).
func (db *DB) CloseIdle() {
	db.pool.SetMaxIdleConns(-1)
	db.pool.SetMaxIdleConns(4)
}

// OpenAt makes a list as the version of the app that had this schema did.
func OpenAt(ctx context.Context, address string, schema int) (*DB, error) {
	cfg, err := ParseAddress(address)
	if err != nil {
		return nil, err
	}
	pool := stdlib.OpenDB(*cfg)
	pool.SetMaxOpenConns(8)
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	current, err := lockSchema(ctx, tx)
	if err == nil {
		err = upgrade(ctx, tx, current, schema)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &DB{pool: pool, address: address, use: use{wake: make(chan struct{}, 1)}}, nil
}

// Raw is a plain connection, with the settings of a list's.
func Raw(cfg *pgx.ConnConfig) *sql.DB { return stdlib.OpenDB(*cfg) }
