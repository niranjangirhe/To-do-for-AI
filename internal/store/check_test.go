package store

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
)

func TestTargetURL(t *testing.T) {
	saved := "postgresql://me:kept@ep-1.neon.tech/neondb?sslmode=require"
	cases := []struct {
		name, want, code string
		t                Target
	}{
		{name: "whole address", t: Target{Address: " postgresql://u:p%40ss@h.example.com/db "}, want: "postgresql://u:p%40ss@h.example.com/db"},
		{name: "psql command", t: Target{Address: "psql 'postgresql://u:pw@h.example.com/db?sslmode=require'"}, want: "postgresql://u:pw@h.example.com/db?sslmode=require"},
		{name: "unencoded password", t: Target{Address: "postgres://u:a#b/c@d@h.example.com/db"}, want: "postgres://u:a%23b%2Fc%40d@h.example.com/db"},
		{name: "separate password wins", t: Target{Address: "postgres://u:old@h.example.com/db", Password: "n#w"}, want: "postgres://u:n%23w@h.example.com/db"},
		{name: "supabase placeholder", t: Target{Address: "postgresql://u:[YOUR-PASSWORD]@h.example.com/db"}, code: "no_password"},
		{name: "parts", t: Target{Host: "h.example.com", User: "u", Password: "p:w"}, want: "postgresql://u:p%3Aw@h.example.com:5432/postgres"},
		{name: "saved password", t: Target{Address: "postgresql://me@ep-1.neon.tech/other"}, want: "postgresql://me:kept@ep-1.neon.tech/other"},
		{name: "not for another host", t: Target{Address: "postgresql://me@evil.example.com/neondb"}, code: "no_password"},
		{name: "not for another user", t: Target{Address: "postgresql://you@ep-1.neon.tech/neondb"}, code: "no_password"},
		{name: "a web page", t: Target{Address: "https://u:secret@neon.tech"}, code: "bad_address"},
		{name: "unencrypted", t: Target{Address: "postgres://u:secret@h.example.com/db?sslmode=disable"}, code: "bad_address"},
		{name: "nothing", code: "bad_address"},
	}
	for _, c := range cases {
		got, err := c.t.URL(saved)
		if c.code != "" {
			if p := AsProblem(err); p == nil || p.Code != c.code || strings.Contains(p.Message+p.Detail, "secret") {
				t.Errorf("%s: %q, %v; want %s", c.name, got, err, c.code)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

func TestWithoutPassword(t *testing.T) {
	for in, want := range map[string]string{
		"postgresql://me:secret@ep-1.neon.tech/db?sslmode=require": "postgresql://me@ep-1.neon.tech/db?sslmode=require",
		"postgresql://me@h.example.com/db?password=secret":         "postgresql://me@h.example.com/db",
		"secret": "",
	} {
		if got := WithoutPassword(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func with(t *testing.T, address string, change func(*url.URL)) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	change(u)
	return u.String()
}

func TestCheck(t *testing.T) {
	ctx := context.Background()
	address := pgtest.NewDatabase(t)
	r, err := Check(ctx, address)
	if err != nil || r.HasList || r.Items != 0 {
		t.Fatalf("empty database: %+v, %v", r, err)
	}
	// Looking must not create anything.
	if db, err := OpenSource(ctx, address); db != nil || err != nil {
		t.Fatalf("source without a list: %v, %v", db, err)
	}

	db := open(t, address)
	if _, err := db.pool.ExecContext(ctx, `
		INSERT INTO todo_for_ai.items (id, kind, title, status, created_by, updated_by, created_at, updated_at)
		VALUES ('td_1', 'todo', 't', 'open', '{}', '{}', now(), now())`); err != nil {
		t.Fatal(err)
	}
	if r, err = Check(ctx, address); err != nil || !r.HasList || r.Items != 1 || r.Upgrade {
		t.Fatalf("with a list: %+v, %v", r, err)
	}

	if _, err := db.pool.ExecContext(ctx, `
		DROP ROLE IF EXISTS reader; CREATE ROLE reader LOGIN PASSWORD 'readerpw';
		GRANT USAGE ON SCHEMA todo_for_ai TO reader;
		GRANT SELECT ON ALL TABLES IN SCHEMA todo_for_ai TO reader`); err != nil {
		t.Fatal(err)
	}
	fresh := pgtest.NewDatabase(t)
	asReader := func(u *url.URL) { u.User = url.UserPassword("reader", "readerpw") }
	for _, c := range []struct{ name, address, code string }{
		{"wrong password", with(t, address, func(u *url.URL) { u.User = url.UserPassword("todo", "hunter2secret") }), "wrong_password"},
		{"no such database", with(t, address, func(u *url.URL) { u.Path = "/nothing" }), "no_database"},
		{"nobody answers", with(t, address, func(u *url.URL) { u.Host = "127.0.0.1:1" }), "no_answer"},
		{"no such host", "postgres://u:hunter2secret@nothing.invalid/db", "host_not_found"},
		{"no encryption", with(t, address, func(u *url.URL) { u.RawQuery = "sslmode=require" }), "no_encryption"},
		{"may not write", with(t, address, asReader), "no_permission"},
		{"may not create", with(t, fresh, asReader), "no_permission"},
	} {
		_, err := Check(ctx, c.address)
		p := AsProblem(err)
		if p == nil || p.Code != c.code {
			t.Errorf("%s: %#v, want %s", c.name, err, c.code)
			continue
		}
		if b, _ := json.Marshal(p); strings.Contains(string(b), "hunter2secret") {
			t.Errorf("%s: shows the password: %s", c.name, b)
		}
	}

	if _, err := db.pool.ExecContext(ctx, "UPDATE todo_for_ai.schema_version SET version = version - 1"); err != nil {
		t.Fatal(err)
	}
	if r, err := Check(ctx, address); err != nil || !r.Upgrade {
		t.Errorf("older list: %+v, %v", r, err)
	}
	if _, err := db.pool.ExecContext(ctx, "UPDATE todo_for_ai.schema_version SET version = 9999"); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(ctx, address); AsProblem(err) == nil || AsProblem(err).Code != "newer_version" {
		t.Errorf("newer list: %v", err)
	}
}

func TestSupabaseDirectAddress(t *testing.T) {
	_, err := ParseAddress("postgres://u:p@db.abc.supabase.co/postgres")
	if err != nil {
		t.Fatal(err)
	}
	p := Explain(context.DeadlineExceeded, "postgres://u:p@db.abc.supabase.co/postgres")
	if p.Code != "no_answer" || !strings.Contains(p.Message, "Session pooler") {
		t.Errorf("%+v", p)
	}
}

func TestFull(t *testing.T) {
	full := fmt.Errorf("save: %w", &pgconn.PgError{Code: "53100", Message: "could not extend file because project size limit (512 MB) has been exceeded"})
	if !IsFull(full) || IsUnavailable(full) || IsFull(nil) {
		t.Error("not recognised")
	}
	if p := Explain(full, "postgres://u:p@ep-x.eu.aws.neon.tech/db"); p.Code != "full" || !strings.Contains(p.Message, "Your Neon database is full") {
		t.Errorf("%+v", p)
	}
	if p := Explain(full, "postgres://u:p@localhost/db"); p.Code != "full" || !strings.Contains(p.Message, "disk") {
		t.Errorf("%+v", p)
	}
}
