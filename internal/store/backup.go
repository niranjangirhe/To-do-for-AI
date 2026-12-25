package store

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// A backup is a gzipped text file with one JSON object per line: a
// backupHead, a backupRow for every row of every table, and a backupEnd,
// without which the file isn't complete.
type backupHead struct {
	Format int       `json:"todo_for_ai_backup"` // backupFormat
	Schema int       `json:"schema"`
	At     time.Time `json:"at"`
}

type backupRow struct {
	Table string          `json:"table"`
	Row   json.RawMessage `json:"row"`
}

type backupEnd struct {
	Rows *int `json:"rows"`
}

const backupFormat = 1

// notInBackup are the tables a backup leaves out: the version is in its
// head, and the others number the changes of one list. A restored one is a
// list of its own (0004_changes.sql).
var notInBackup = []string{"schema_version", "list_state", "changes", "applied_ops"}

// ErrBadBackup means a file that isn't a backup, or not a complete one.
var ErrBadBackup = errors.New("this file is not a complete backup of a to-do list")

// ErrListNotEmpty means a backup would be restored over other to-dos.
var ErrListNotEmpty = errors.New("there are to-dos in this list already; a backup can only be restored to an empty one")

// BackupDir is the folder in the data folder that holds the backups.
func BackupDir(home string) string { return filepath.Join(home, "backups") }

var notInFileName = regexp.MustCompile(`[^A-Za-z0-9.-]+`)

// writeBackup saves the whole list, as it is at one moment, to a new file in
// dir and returns its path.
func writeBackup(ctx context.Context, pool *sql.DB, dir, host string, schema int) (path string, err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, ".unfinished-") // only its user may read it
	if err != nil {
		return "", err
	}
	defer func() {
		f.Close()
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	tx, err := pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	names, err := tables(ctx, tx)
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	z := gzip.NewWriter(f)
	out := bufio.NewWriterSize(z, 64<<10)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(backupHead{backupFormat, schema, now}); err != nil {
		return "", err
	}
	count := 0
	for _, name := range names {
		if slices.Contains(notInBackup, name) {
			continue
		}
		n, err := backupTable(ctx, tx, enc, name)
		if err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
		count += n
	}
	if err := errors.Join(enc.Encode(backupEnd{&count}), out.Flush(), z.Close(), f.Sync(), f.Close()); err != nil {
		return "", err
	}
	if isLoopback(host) {
		host = "this-computer"
	}
	path = filepath.Join(dir, fmt.Sprintf("list-%s-v%d-%s.jsonl.gz", notInFileName.ReplaceAllString(host, "-"), schema, now.Format("20060102-150405")))
	return path, os.Rename(f.Name(), path)
}

func backupTable(ctx context.Context, tx *sql.Tx, enc *json.Encoder, name string) (count int, err error) {
	rows, err := tx.QueryContext(ctx, `SELECT row_to_json(t)::text FROM `+tableName(name)+` t`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			return 0, err
		}
		if err := enc.Encode(backupRow{name, json.RawMessage(row)}); err != nil {
			return 0, err
		}
		count++
	}
	return count, rows.Err()
}

func tableName(name string) string { return pgx.Identifier{"todo_for_ai", name}.Sanitize() }

// tables lists our tables, those that others refer to first.
func tables(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT c.relname::text FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'todo_for_ai' AND c.relkind = 'r'
		ORDER BY CASE c.relname WHEN 'projects' THEN 1 WHEN 'items' THEN 2 ELSE 3 END, c.relname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Restore puts the list saved in the file at path into the database at
// address and upgrades it to the latest schema. It refuses if there are
// to-dos already. Everything happens in one transaction. It returns how many
// to-dos the list has.
func Restore(ctx context.Context, address, path string) (items int, err error) {
	cfg, err := ParseAddress(address)
	if err != nil {
		return 0, err
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	z, err := gzip.NewReader(bufio.NewReader(f))
	if err != nil {
		return 0, fmt.Errorf("%w (%v)", ErrBadBackup, err)
	}
	in := bufio.NewReaderSize(z, 64<<10)
	var head backupHead
	if err := readLine(in, &head); err != nil {
		return 0, err
	}
	if head.Format == 0 || head.Schema < 1 {
		return 0, ErrBadBackup
	}
	if head.Format > backupFormat || head.Schema > LatestVersion() {
		return 0, errors.New("this backup was made by a newer version of To-do for AI; update the app, then try again")
	}

	pool := stdlib.OpenDB(*cfg)
	defer pool.Close()
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	current, err := lockSchema(ctx, tx)
	if err != nil {
		return 0, err
	}
	if current > LatestVersion() {
		return 0, ErrNewerSchema
	}
	if current > 0 {
		var used bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM todo_for_ai.items) OR EXISTS (SELECT 1 FROM todo_for_ai.projects)`).Scan(&used); err != nil {
			return 0, err
		}
		if used {
			return 0, ErrListNotEmpty
		}
		// Its tables may be newer than the backup's.
		if _, err := tx.ExecContext(ctx, `DROP SCHEMA todo_for_ai CASCADE`); err != nil {
			return 0, err
		}
		if _, err := lockSchema(ctx, tx); err != nil {
			return 0, err
		}
	}
	if err := upgrade(ctx, tx, 0, head.Schema); err != nil {
		return 0, err
	}
	if err := restoreRows(ctx, tx, in); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `
		SELECT setval(pg_get_serial_sequence('todo_for_ai.progress', 'id'), (SELECT max(id) FROM todo_for_ai.progress))`); err != nil {
		return 0, err
	}
	if err := upgrade(ctx, tx, head.Schema, LatestVersion()); err != nil {
		return 0, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM todo_for_ai.items`).Scan(&items); err != nil {
		return 0, err
	}
	return items, tx.Commit()
}

func restoreRows(ctx context.Context, tx *sql.Tx, in *bufio.Reader) error {
	known, err := tables(ctx, tx)
	if err != nil {
		return err
	}
	var table string
	var batch []json.RawMessage
	size, count := 0, 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if !slices.Contains(known, table) || slices.Contains(notInBackup, table) {
			return fmt.Errorf("%w (it has a table %q)", ErrBadBackup, table)
		}
		rows, err := json.Marshal(batch)
		if err != nil {
			return err
		}
		name := tableName(table)
		if _, err := tx.ExecContext(ctx, `INSERT INTO `+name+` SELECT * FROM json_populate_recordset(NULL::`+name+`, $1::json)`, string(rows)); err != nil {
			return fmt.Errorf("restore %s: %w", table, err)
		}
		batch, size = nil, 0
		return nil
	}
	for {
		var line struct {
			backupRow
			backupEnd
		}
		if err := readLine(in, &line); err != nil {
			return err
		}
		if line.Rows != nil {
			if *line.Rows != count {
				return fmt.Errorf("%w (%d of %d rows)", ErrBadBackup, count, *line.Rows)
			}
			return flush()
		}
		if line.Table != table || size > 1<<20 {
			if err := flush(); err != nil {
				return err
			}
			table = line.Table
		}
		batch = append(batch, line.Row)
		size += len(line.Row)
		count++
	}
}

func readLine(in *bufio.Reader, into any) error {
	line, err := in.ReadBytes('\n')
	if err == nil {
		err = json.Unmarshal(bytes.TrimSpace(line), into)
	}
	if err != nil {
		if errors.Is(err, io.EOF) || strings.TrimSpace(string(line)) == "" {
			err = io.ErrUnexpectedEOF
		}
		return fmt.Errorf("%w (%v)", ErrBadBackup, err)
	}
	return nil
}
