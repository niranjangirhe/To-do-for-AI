package core

import (
	"context"
	"database/sql"
	"strings"
	"time"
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
	_, _, err := s.changeProject(ctx, projectArgs{name, remote}, func(tx querier, op *Op) error {
		if norm != "" && !op.replay {
			if existing, err := projectByRemote(ctx, tx, norm); err == nil {
				return invalid("repo", "already linked to project %q (%s)", existing.Name, existing.ID)
			} else if !isNoRows(err) {
				return err
			}
		}
		var err error
		p, err = s.insertProject(ctx, tx, name, norm, op)
		return err
	})
	return p, err
}

// ListProjects returns all projects by name.
func (s *Service) ListProjects(ctx context.Context) ([]Project, error) {
	rows, err := s.reader().QueryContext(ctx,
		`SELECT id, name, COALESCE(git_remote, ''), created_at FROM todo_for_ai.projects ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.GitRemote, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.CreatedAt = p.CreatedAt.UTC()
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
	p, err := projectByRemote(ctx, s.reader(), norm)
	if isNoRows(err) {
		return nil, notFound("project for repo", norm)
	}
	return p, err
}

func projectByRemote(ctx context.Context, q querier, norm string) (*Project, error) {
	return scanProject(q.QueryRowContext(ctx,
		`SELECT id, name, COALESCE(git_remote, ''), created_at FROM todo_for_ai.projects WHERE git_remote = ?`, norm))
}

func projectByID(ctx context.Context, q querier, id string) (*Project, error) {
	return scanProject(q.QueryRowContext(ctx,
		`SELECT id, name, COALESCE(git_remote, ''), created_at FROM todo_for_ai.projects WHERE id = ?`, id))
}

func scanProject(row *sql.Row) (*Project, error) {
	var p Project
	if err := row.Scan(&p.ID, &p.Name, &p.GitRemote, &p.CreatedAt); err != nil {
		return nil, err
	}
	p.CreatedAt = p.CreatedAt.UTC()
	return &p, nil
}

// insertProject makes a project and notes it in op. When op is made again,
// it may be there already: made by another device for the same repository.
func (s *Service) insertProject(ctx context.Context, tx querier, name, norm string, op *Op) (*Project, error) {
	if op.replay && op.Project != nil {
		return sameProject(ctx, tx, *op.Project)
	}
	p, err := s.newProject(ctx, tx, name, norm, op.At)
	op.Project = p
	return p, err
}

// sameProject finds the project that was p in the copy on another device,
// or makes it.
func sameProject(ctx context.Context, tx querier, p Project) (*Project, error) {
	there, err := projectByID(ctx, tx, p.ID)
	taken := err == nil
	if taken && there.GitRemote == p.GitRemote && there.Name == p.Name {
		return there, nil
	}
	if err != nil && !isNoRows(err) {
		return nil, err
	}
	if p.GitRemote != "" {
		if there, err = projectByRemote(ctx, tx, p.GitRemote); err == nil || !isNoRows(err) {
			return there, err
		}
	}
	if taken {
		// The id means something else there. Later changes find this one by
		// its name.
		there, err = scanProject(tx.QueryRowContext(ctx, `
			SELECT id, name, COALESCE(git_remote, ''), created_at FROM todo_for_ai.projects
			WHERE name = ? AND git_remote IS NULL AND created_at = ?`, p.Name, dbTime(p.CreatedAt)))
		if err == nil || !isNoRows(err) {
			return there, err
		}
		p.ID = newID("pr", 6)
	}
	var remote any
	if p.GitRemote != "" {
		remote = p.GitRemote
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO todo_for_ai.projects (id, name, git_remote, created_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT (git_remote) DO NOTHING`, p.ID, p.Name, remote, dbTime(p.CreatedAt))
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return projectByRemote(ctx, tx, p.GitRemote)
	}
	return &p, nil
}

func (s *Service) newProject(ctx context.Context, tx querier, name, norm string, now time.Time) (*Project, error) {
	var remote any
	if norm != "" {
		remote = norm
	}
	for range 5 {
		id := newID("pr", 6)
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM todo_for_ai.projects WHERE id = ?`, id).Scan(&exists); err != nil {
			return nil, err
		}
		if exists > 0 {
			continue
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO todo_for_ai.projects (id, name, git_remote, created_at) VALUES (?, ?, ?, ?)
			 ON CONFLICT (git_remote) DO NOTHING`,
			id, name, remote, dbTime(now))
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			// Someone else linked this remote a moment ago: use theirs.
			return projectByRemote(ctx, tx, norm)
		}
		return &Project{ID: id, Name: name, GitRemote: norm, CreatedAt: now}, nil
	}
	return nil, invalid("", "could not generate a unique project id; retry")
}

// resolveProject turns (projectID, repo) into a project id for an item.
// A repo with no project yet creates one, so agents never need a setup step.
// Returns "" when neither is given.
func (s *Service) resolveProject(ctx context.Context, tx querier, projectID, repo string, op *Op) (string, error) {
	if op.replay {
		if op.Project == nil {
			return "", nil
		}
		p, err := sameProject(ctx, tx, *op.Project)
		if err != nil {
			return "", err
		}
		return p.ID, nil
	}
	if projectID != "" {
		p, err := projectByID(ctx, tx, projectID)
		if err != nil {
			if isNoRows(err) {
				return "", invalid("project_id", "project %q doesn't exist; use list_projects, or pass repo instead", projectID)
			}
			return "", err
		}
		op.Project = p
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
		op.Project = p
		return p.ID, nil
	}
	if !isNoRows(err) {
		return "", err
	}
	p, err = s.insertProject(ctx, tx, repoName(norm), norm, op)
	if err != nil {
		return "", err
	}
	return p.ID, nil
}
