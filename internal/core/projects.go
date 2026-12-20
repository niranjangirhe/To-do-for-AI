package core

import (
	"context"
	"database/sql"
	"strings"
)

// CreateProject creates a project. remote is optional; if given, it is
// normalized and must not already belong to another project.
func (s *Service) CreateProject(ctx context.Context, name, remote string) (*Project, error) {
	name = strings.TrimSpace(name)
	norm := NormalizeRemote(remote)
	if remote != "" && norm == "" {
		return nil, invalid("repo", "%q doesn't look like a git remote URL", remote)
	}
	if name == "" && norm != "" {
		name = repoName(norm)
	}
	if name == "" {
		return nil, invalid("name", "is required")
	}
	if err := checkLen("name", name, MaxTitleLen); err != nil {
		return nil, err
	}
	var p *Project
	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		if norm != "" {
			if existing, err := projectByRemote(ctx, tx, norm); err == nil {
				return invalid("repo", "already linked to project %q (%s)", existing.Name, existing.ID)
			} else if !isNoRows(err) {
				return err
			}
		}
		var err error
		p, err = s.insertProject(ctx, tx, name, norm)
		return err
	})
	if err == nil {
		s.emit(EventProjectCreated, "", Author{})
	}
	return p, err
}

// ListProjects returns all projects by name.
func (s *Service) ListProjects(ctx context.Context) ([]Project, error) {
	rows, err := s.db.Reader().QueryContext(ctx,
		`SELECT id, name, COALESCE(git_remote, ''), created_at FROM projects ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var p Project
		var created string
		if err := rows.Scan(&p.ID, &p.Name, &p.GitRemote, &created); err != nil {
			return nil, err
		}
		p.CreatedAt = parseTime(created)
		out = append(out, p)
	}
	return out, rows.Err()
}

// ProjectByRemote finds the project linked to a git remote (any form).
func (s *Service) ProjectByRemote(ctx context.Context, remote string) (*Project, error) {
	norm := NormalizeRemote(remote)
	if norm == "" {
		return nil, invalid("repo", "%q doesn't look like a git remote URL", remote)
	}
	p, err := projectByRemote(ctx, s.db.Reader(), norm)
	if isNoRows(err) {
		return nil, notFound("project for repo", norm)
	}
	return p, err
}

func projectByRemote(ctx context.Context, q querier, norm string) (*Project, error) {
	return scanProject(q.QueryRowContext(ctx,
		`SELECT id, name, COALESCE(git_remote, ''), created_at FROM projects WHERE git_remote = ?`, norm))
}

func projectByID(ctx context.Context, q querier, id string) (*Project, error) {
	return scanProject(q.QueryRowContext(ctx,
		`SELECT id, name, COALESCE(git_remote, ''), created_at FROM projects WHERE id = ?`, id))
}

func scanProject(row *sql.Row) (*Project, error) {
	var p Project
	var created string
	if err := row.Scan(&p.ID, &p.Name, &p.GitRemote, &created); err != nil {
		return nil, err
	}
	p.CreatedAt = parseTime(created)
	return &p, nil
}

func (s *Service) insertProject(ctx context.Context, tx *sql.Tx, name, norm string) (*Project, error) {
	now := s.now()
	var remote any
	if norm != "" {
		remote = norm
	}
	for range 5 {
		id := newID("pr", 6)
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM projects WHERE id = ?`, id).Scan(&exists); err != nil {
			return nil, err
		}
		if exists > 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO projects (id, name, git_remote, created_at) VALUES (?, ?, ?, ?)`,
			id, name, remote, formatTime(now)); err != nil {
			return nil, err
		}
		return &Project{ID: id, Name: name, GitRemote: norm, CreatedAt: now}, nil
	}
	return nil, invalid("", "could not generate a unique project id; retry")
}

// resolveProject turns (projectID, repo) into a project id for an item.
// A repo with no project yet creates one, so agents never need a setup step.
// Returns "" when neither is given.
func (s *Service) resolveProject(ctx context.Context, tx *sql.Tx, projectID, repo string) (string, error) {
	if projectID != "" {
		if _, err := projectByID(ctx, tx, projectID); err != nil {
			if isNoRows(err) {
				return "", invalid("project_id", "project %q doesn't exist; use list_projects, or pass repo instead", projectID)
			}
			return "", err
		}
		return projectID, nil
	}
	if strings.TrimSpace(repo) == "" {
		return "", nil
	}
	norm := NormalizeRemote(repo)
	if norm == "" {
		return "", invalid("repo", "%q doesn't look like a git remote URL (run `git remote get-url origin`)", repo)
	}
	p, err := projectByRemote(ctx, tx, norm)
	if err == nil {
		return p.ID, nil
	}
	if !isNoRows(err) {
		return "", err
	}
	p, err = s.insertProject(ctx, tx, repoName(norm), norm)
	if err != nil {
		return "", err
	}
	return p.ID, nil
}
