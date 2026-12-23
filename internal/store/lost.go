package store

import (
	"context"
	"sync"
	"time"
)

// recheckEvery is how often Lost asks a database that stopped answering.
const recheckEvery = 5 * time.Second

// lost remembers that the database stopped answering.
type lost struct {
	mu      sync.Mutex
	problem *Problem
	checked time.Time // when it was last found not to answer
}

// note keeps what a query says about the connection.
func (db *DB) note(ctx context.Context, err error) {
	if err != nil && (ctx.Err() != nil || !IsUnavailable(err)) {
		return // says nothing about the database
	}
	if err == nil {
		db.use.note()
	}
	db.lost.mu.Lock()
	defer db.lost.mu.Unlock()
	if err == nil {
		db.lost.problem = nil
		return
	}
	db.lost.problem, db.lost.checked = Explain(err, db.address), time.Now()
}

// Lost returns the problem if the last query couldn't reach the database,
// and nil while it works. Only a database that failed is asked again, in the
// background: asking a working one all the time would keep an online
// database that sleeps when unused (Neon) awake.
func (db *DB) Lost() *Problem {
	db.lost.mu.Lock()
	defer db.lost.mu.Unlock()
	if db.lost.problem != nil && time.Since(db.lost.checked) > recheckEvery {
		db.lost.checked = time.Now()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_, _ = db.Reader().ExecContext(ctx, "SELECT 1")
		}()
	}
	return db.lost.problem
}
