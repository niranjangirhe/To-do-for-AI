package core

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// CreateInput is everything needed to create an item.
type CreateInput struct {
	Kind      Kind // default todo
	Title     string
	Notes     string
	Summary   string // required when Author is an agent
	Context   string // optional Markdown; becomes version 1
	Priority  Priority
	Tags      []string
	For       string // intended recipient of a handoff, e.g. "codex"
	ProjectID string // or Repo
	Repo      string // git remote URL; finds or creates the project
	Links     []LinkInput
	Author    Author
}

// CreateResult is the new item plus open items that look like it.
type CreateResult struct {
	Item    *Item         `json:"item"`
	Similar []ItemSummary `json:"similar,omitempty"`
	// NotOnline: a handoff that is only on this computer so far.
	NotOnline bool `json:"not_online,omitempty"`
}

// Create adds a new item. The first progress entry ("created") is added
// automatically. Similar open items are returned but never block creation.
func (s *Service) Create(ctx context.Context, in CreateInput) (*CreateResult, error) {
	if in.Kind == "" {
		in.Kind = KindTodo
	}
	if in.Kind != KindTodo && in.Kind != KindHandoff {
		return nil, invalid("kind", "must be \"todo\" or \"handoff\"")
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Summary = strings.TrimSpace(in.Summary)
	if in.Priority == "" {
		in.Priority = PriorityNormal
	}
	if err := validateAuthor(in.Author); err != nil {
		return nil, err
	}
	if in.Title == "" {
		return nil, invalid("title", "is required")
	}
	if in.Author.Type == AuthorAgent && in.Summary == "" {
		return nil, invalid("summary", "is required for agent writes: 1–3 sentences (max %d characters) saying what this is and why, so it can be picked from a list without opening it", MaxSummaryLen)
	}
	for _, c := range []struct {
		f, v string
		max  int
	}{
		{"title", in.Title, MaxTitleLen},
		{"summary", in.Summary, MaxSummaryLen},
		{"notes", in.Notes, MaxNotesLen},
		{"context", in.Context, MaxContextLen},
		{"for", in.For, MaxTagLen},
	} {
		if err := checkLen(c.f, c.v, c.max); err != nil {
			return nil, err
		}
	}
	if err := validPriority(in.Priority); err != nil {
		return nil, err
	}
	tags, err := normalizeTags(in.Tags)
	if err != nil {
		return nil, err
	}

	var id, projectID string
	from, op, err := s.change(ctx, "create", "", in.Author, in, func(tx querier, op *Op) ([]Event, error) {
		var touched []string
		err := func() error {
			projectID, err = s.resolveProject(ctx, tx, in.ProjectID, in.Repo, op)
			if err != nil {
				return err
			}
			var already bool
			id, already, err = op.newID(ctx, tx, "td", `SELECT count(*) FROM todo_for_ai.items WHERE id = ?`,
				`SELECT count(*) FROM todo_for_ai.items WHERE id = ? AND created_at = ?`)
			if err != nil || already {
				return err
			}
			op.Item = id
			now := op.At
			ver := 0
			if strings.TrimSpace(in.Context) != "" {
				ver = 1
			}
			var proj any
			if projectID != "" {
				proj = projectID
			}
			aj := authorJSON(in.Author)
			if _, err := tx.ExecContext(ctx, `
			INSERT INTO todo_for_ai.items (id, kind, title, notes, summary, status, priority, project_id, for_agent,
			                   created_by, updated_by, created_at, updated_at, context_version)
			VALUES (?, ?, ?, ?, ?, 'open', ?, ?, ?, ?::jsonb, ?::jsonb, ?, ?, ?)`,
				id, in.Kind, in.Title, in.Notes, in.Summary, in.Priority, proj, strings.TrimSpace(in.For),
				aj, aj, dbTime(now), dbTime(now), ver); err != nil {
				return err
			}
			if ver == 1 {
				if _, err := tx.ExecContext(ctx,
					`INSERT INTO todo_for_ai.context_versions (item_id, version, body, author, created_at) VALUES (?, 1, ?, ?::jsonb, ?)`,
					id, in.Context, aj, dbTime(now)); err != nil {
					return err
				}
			}
			if err := setTags(ctx, tx, id, tags); err != nil {
				return err
			}
			if err := s.addProgressTx(ctx, tx, id, now, in.Author, "created", ""); err != nil {
				return err
			}
			if touched, err = s.changeLinks(ctx, tx, id, in.Links, nil, op); err != nil {
				return err
			}
			return syncSearch(ctx, tx, id)
		}()
		if err != nil {
			return nil, err
		}
		return s.linkEvents(s.event(EventItemCreated, id, in.Author), touched, in.Author), nil
	})
	if err != nil {
		return nil, err
	}

	item, err := s.getItem(ctx, from, id, GetOptions{})
	if err != nil {
		return nil, err
	}
	similar, err := s.findSimilar(ctx, from, in.Title+" "+in.Summary, projectID, id)
	if err != nil {
		return nil, err
	}
	res := &CreateResult{Item: item, Similar: similar}
	if in.Kind == KindHandoff && op.inCopy && in.Author.Type == AuthorAgent {
		// Somebody on another device may be about to pick it up.
		wait, cancel := context.WithTimeout(ctx, handoffWait)
		defer cancel()
		res.NotOnline = !s.copy.Sent(wait, op.ID)
	}
	return res, nil
}

// handoffWait is how long a new handoff waits to be in the online list.
const handoffWait = 3 * time.Second

// GetOptions chooses which heavy parts of an item to load.
type GetOptions struct {
	Context  bool
	Progress bool

	// lock keeps other writers (other servers on the same database too) from
	// changing the item until the transaction ends. Only inside Write.
	lock bool
}

const itemColumns = `
	i.id, i.kind, i.title, i.notes, i.summary, i.status, i.priority, i.for_agent,
	i.created_by, i.updated_by, i.created_at, i.updated_at, i.completed_at, i.context_version,
	p.id, p.name, p.git_remote, p.created_at`

// Get returns one item.
func (s *Service) Get(ctx context.Context, id string, opt GetOptions) (*Item, error) {
	return s.getItem(ctx, s.reader(), id, opt)
}

func (s *Service) getItem(ctx context.Context, q querier, id string, opt GetOptions) (*Item, error) {
	query := `SELECT ` + itemColumns + `
		FROM todo_for_ai.items i LEFT JOIN todo_for_ai.projects p ON p.id = i.project_id WHERE i.id = ?`
	if opt.lock {
		query += ` FOR UPDATE OF i`
	}
	row := q.QueryRowContext(ctx, query, strings.TrimSpace(id))
	var it Item
	var createdBy, updatedBy string
	var completedAt, pCreated sql.NullTime
	var pID, pName, pRemote sql.NullString
	err := row.Scan(&it.ID, &it.Kind, &it.Title, &it.Notes, &it.Summary, &it.Status, &it.Priority, &it.For,
		&createdBy, &updatedBy, &it.CreatedAt, &it.UpdatedAt, &completedAt, &it.ContextVersion,
		&pID, &pName, &pRemote, &pCreated)
	if isNoRows(err) {
		return nil, notFound("item", id)
	}
	if err != nil {
		return nil, err
	}
	it.CreatedBy, it.UpdatedBy = parseAuthor(createdBy), parseAuthor(updatedBy)
	it.CreatedAt, it.UpdatedAt = it.CreatedAt.UTC(), it.UpdatedAt.UTC()
	if completedAt.Valid {
		t := completedAt.Time.UTC()
		it.CompletedAt = &t
	}
	if pID.Valid {
		it.Project = &Project{ID: pID.String, Name: pName.String, GitRemote: pRemote.String, CreatedAt: pCreated.Time.UTC()}
	}

	rows, err := q.QueryContext(ctx, `SELECT tag FROM todo_for_ai.tags WHERE item_id = ? ORDER BY tag`, it.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return nil, err
		}
		it.Tags = append(it.Tags, t)
	}
	rows.Close()

	if opt.Context {
		body := ""
		if it.ContextVersion > 0 {
			if err := q.QueryRowContext(ctx,
				`SELECT body FROM todo_for_ai.context_versions WHERE item_id = ? AND version = ?`,
				it.ID, it.ContextVersion).Scan(&body); err != nil {
				return nil, err
			}
		}
		it.Context = &body
	}
	if opt.Progress {
		it.Progress, err = progressFor(ctx, q, it.ID)
		if err != nil {
			return nil, err
		}
	}
	// A write that locks the item reads it to check it, not to show it.
	if !opt.lock {
		if it.Questions, err = questionsFor(ctx, q, it.ID); err != nil {
			return nil, err
		}
		if it.Links, err = linksFor(ctx, q, it.ID); err != nil {
			return nil, err
		}
	}
	return &it, nil
}

func progressFor(ctx context.Context, q querier, id string) ([]ProgressEntry, error) {
	rows, err := q.QueryContext(ctx, `SELECT at, author, step, note FROM todo_for_ai.progress WHERE item_id = ? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProgressEntry{}
	for rows.Next() {
		var e ProgressEntry
		var author string
		if err := rows.Scan(&e.At, &author, &e.Step, &e.Note); err != nil {
			return nil, err
		}
		e.At, e.Author = e.At.UTC(), parseAuthor(author)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListFilter narrows a list. By default, finished (done/cancelled) items are left out.
type ListFilter struct {
	ProjectID     string // or NoProject
	Repo          string // git remote; resolves to a project (no match → empty list)
	Kind          Kind
	Statuses      []Status
	IncludeClosed bool
	Tag           string
	For           string
	Query         string // words, or an item's ID
	Match         Match  // which matches of Query; "" is all of them
	Phrase        bool   // Query's words must be next to each other, in that order
	Session       string // chat ID, or part of a chat name: items that chat created or touched
	Limit         int
	Cursor        string
}

// NoProject as ListFilter.ProjectID lists the items without a project.
const NoProject = "none"

// ListResult is one page of summaries.
type ListResult struct {
	Items      []ItemSummary `json:"items"`
	NextCursor string        `json:"next_cursor,omitempty"`
	Project    *Project      `json:"project,omitempty"` // set when filtered by project or repo
	Search     *SearchInfo   `json:"search,omitempty"`  // set when ListFilter.Match is
}

// List returns item summaries: newest change first, or with a query the best
// match first.
func (s *Service) List(ctx context.Context, f ListFilter) (*ListResult, error) {
	res := &ListResult{Items: []ItemSummary{}}
	r := s.reader()

	where := []string{"1=1"}
	args := []any{}

	if f.Match != "" && !slices.Contains(wordMatches, f.Match) && !slices.Contains(idMatches, f.Match) {
		return nil, invalid("match", "must be best, context, all, id, linked or mentions")
	}

	switch {
	case f.ProjectID == NoProject:
		where = append(where, "i.project_id IS NULL")
	case f.ProjectID != "":
		p, err := projectByID(ctx, r, f.ProjectID)
		if isNoRows(err) {
			return nil, invalid("project_id", "project %q doesn't exist; use list_projects", f.ProjectID)
		} else if err != nil {
			return nil, err
		}
		res.Project = p
	case strings.TrimSpace(f.Repo) != "":
		norm := NormalizeRemote(f.Repo)
		if norm == "" {
			return nil, invalid("repo", "%q doesn't look like a git remote URL", f.Repo)
		}
		p, err := projectByRemote(ctx, r, norm)
		if isNoRows(err) {
			return res, nil // no project yet means no items yet
		} else if err != nil {
			return nil, err
		}
		res.Project = p
	}
	if res.Project != nil {
		where = append(where, "i.project_id = ?")
		args = append(args, res.Project.ID)
	}
	if f.Kind != "" {
		where = append(where, "i.kind = ?")
		args = append(args, f.Kind)
	}
	if len(f.Statuses) > 0 {
		ph := make([]string, len(f.Statuses))
		for i, st := range f.Statuses {
			ph[i] = "?"
			args = append(args, st)
		}
		where = append(where, "i.status IN ("+strings.Join(ph, ",")+")")
	} else if !f.IncludeClosed {
		where = append(where, "i.status NOT IN ('done', 'cancelled')")
	}
	if f.Tag != "" {
		where = append(where, "EXISTS (SELECT 1 FROM todo_for_ai.tags t WHERE t.item_id = i.id AND t.tag = ?)")
		args = append(args, strings.ToLower(strings.TrimSpace(f.Tag)))
	}
	if f.For != "" {
		where = append(where, "i.for_agent = ?")
		args = append(args, f.For)
	}
	if v := strings.TrimSpace(f.Session); v != "" {
		where = append(where, "("+sessionMatch("i.updated_by")+" OR EXISTS (SELECT 1 FROM todo_for_ai.progress pr WHERE pr.item_id = i.id AND "+sessionMatch("pr.author")+
			") OR EXISTS (SELECT 1 FROM todo_for_ai.context_versions cv WHERE cv.item_id = i.id AND "+sessionMatch("cv.author")+"))")
		for range 3 {
			args = append(args, sessionArgs(v)...)
		}
	}
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultListLimit
	}
	if limit > MaxListLimit {
		limit = MaxListLimit
	}
	offset := 0
	if f.Cursor != "" {
		n, err := strconv.Atoi(f.Cursor)
		if err != nil || n < 0 {
			return nil, invalid("cursor", "is not valid; pass the next_cursor from the previous page")
		}
		offset = n
	}
	order := "ORDER BY i.updated_at DESC, i.id DESC LIMIT ? OFFSET ?"
	page := []any{limit + 1, offset}
	var hits []found
	if len(words(f.Query)) > 0 {
		all, info, err := search(ctx, r, f, where, args)
		if err != nil {
			return nil, err
		}
		res.Search = info
		hits = all[min(offset, len(all)):min(offset+limit+1, len(all))]
		if len(hits) == 0 {
			return res, nil
		}
		ids := make([]string, len(hits))
		for i, h := range hits {
			ids[i] = h.id
		}
		where, args = []string{"i.id = ANY(?::text[])"}, []any{ids}
		order, page = "ORDER BY array_position(?::text[], i.id)", []any{ids}
	}
	auto := strings.TrimSuffix(strings.Repeat("?,", len(AutomaticSteps)), ",")
	stepArgs := make([]any, 0, len(AutomaticSteps))
	for _, st := range AutomaticSteps {
		stepArgs = append(stepArgs, st)
	}
	args = append(append(stepArgs, args...), page...)

	rows, err := r.QueryContext(ctx, `
		SELECT i.id, i.kind, i.title, i.summary, COALESCE(p.name, ''), i.status, i.priority, i.updated_at,
			(SELECT count(*) FROM todo_for_ai.progress pr WHERE pr.item_id = i.id AND pr.step NOT IN (`+auto+`)),
			(SELECT count(*) FROM todo_for_ai.questions qu WHERE qu.item_id = i.id AND qu.status = 'open')
		FROM todo_for_ai.items i LEFT JOIN todo_for_ai.projects p ON p.id = i.project_id
		WHERE `+strings.Join(where, " AND ")+` `+order, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it ItemSummary
		if err := rows.Scan(&it.ID, &it.Kind, &it.Title, &it.Summary, &it.Project, &it.Status, &it.Priority, &it.UpdatedAt, &it.Steps, &it.OpenQuestions); err != nil {
			return nil, err
		}
		it.UpdatedAt = it.UpdatedAt.UTC()
		if i := slices.IndexFunc(hits, func(h found) bool { return h.id == it.ID }); i >= 0 {
			it.Match = hits[i].match
		}
		res.Items = append(res.Items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// An item that a search found may be deleted since.
	if max(len(res.Items), len(hits)) > limit {
		res.Items = res.Items[:min(limit, len(res.Items))]
		res.NextCursor = strconv.Itoa(offset + limit)
	}
	return res, nil
}

// UpdateInput changes item fields. Nil means "leave as is".
type UpdateInput struct {
	Title     *string
	Notes     *string
	Summary   *string
	Priority  *Priority
	Status    *Status
	Tags      *[]string
	For       *string
	ProjectID *string     // "" removes the project
	Repo      *string     // sets the project from a git remote
	Link      []LinkInput // links to add; see addLink
	Unlink    []string    // ids of items to unlink
	Author    Author
}

// Update changes fields. Status changes are logged in progress. Setting
// status to done is refused: use Complete, which requires a final note.
func (s *Service) Update(ctx context.Context, id string, in UpdateInput) (*Item, error) {
	if err := validateAuthor(in.Author); err != nil {
		return nil, err
	}
	from, _, err := s.change(ctx, "update", id, in.Author, in, func(tx querier, op *Op) ([]Event, error) {
		var touched []string
		err := func() error {
			cur, err := s.getItem(ctx, tx, id, GetOptions{lock: true})
			if err != nil {
				return err
			}
			op.meets(cur)
			now := op.At
			sets := []string{}
			args := []any{}
			set := func(col string, v any) {
				sets = append(sets, col+" = ?")
				args = append(args, v)
			}

			if in.Title != nil {
				t := strings.TrimSpace(*in.Title)
				if t == "" {
					return invalid("title", "can't be empty")
				}
				if err := checkLen("title", t, MaxTitleLen); err != nil {
					return err
				}
				set("title", t)
			}
			if in.Notes != nil {
				if err := checkLen("notes", *in.Notes, MaxNotesLen); err != nil {
					return err
				}
				set("notes", *in.Notes)
			}
			if in.Summary != nil {
				sm := strings.TrimSpace(*in.Summary)
				if sm == "" && in.Author.Type == AuthorAgent {
					return invalid("summary", "agents can't clear the summary; write a new 1–3 sentence summary instead")
				}
				if err := checkLen("summary", sm, MaxSummaryLen); err != nil {
					return err
				}
				set("summary", sm)
			}
			if in.Priority != nil {
				if err := validPriority(*in.Priority); err != nil {
					return err
				}
				set("priority", *in.Priority)
			}
			if in.For != nil {
				if err := checkLen("for", *in.For, MaxTagLen); err != nil {
					return err
				}
				set("for_agent", strings.TrimSpace(*in.For))
			}
			if in.ProjectID != nil || in.Repo != nil {
				pid, repo := "", ""
				if in.ProjectID != nil {
					pid = *in.ProjectID
				}
				if in.Repo != nil {
					repo = *in.Repo
				}
				resolved, err := s.resolveProject(ctx, tx, pid, repo, op)
				if err != nil {
					return err
				}
				if resolved == "" {
					set("project_id", nil)
				} else {
					set("project_id", resolved)
				}
			}
			st := cur.Status
			if in.Status != nil {
				st = *in.Status
			}
			if op.replay {
				st = fitStatus(cur.Kind, st)
				if cur.Status.Closed() && !st.Closed() && !op.Closed {
					// Finished on another device, and here nobody knew.
					if err := s.noteSynced(ctx, tx, cur.ID, op, fmt.Sprintf("Set to %s on another device while this was already %s. It stays %s.", st, cur.Status, cur.Status)); err != nil {
						return err
					}
					st = cur.Status
				}
			}
			if st != cur.Status {
				if err := validStatus(cur.Kind, st); err != nil {
					return err
				}
				if st == StatusDone {
					return invalid("status", "use complete_item to mark an item done; it needs a final note saying what was done and where")
				}
				set("status", st)
				if cur.Status.Closed() && !st.Closed() {
					set("completed_at", nil)
					if err := reopenQuestions(ctx, tx, cur.ID); err != nil {
						return err
					}
				}
				if st.Closed() {
					if err := closeQuestions(ctx, tx, cur.ID, now); err != nil {
						return err
					}
				}
				if err := s.addProgressTx(ctx, tx, cur.ID, now, in.Author, "status",
					string(cur.Status)+" → "+string(st)); err != nil {
					return err
				}
			}
			if in.Tags != nil {
				tags, err := normalizeTags(*in.Tags)
				if err != nil {
					return err
				}
				if err := setTags(ctx, tx, cur.ID, tags); err != nil {
					return err
				}
			}
			if touched, err = s.changeLinks(ctx, tx, cur.ID, in.Link, in.Unlink, op); err != nil {
				return err
			}

			set("updated_at", dbTime(op.stamp(cur)))
			sets = append(sets, "updated_by = ?::jsonb")
			args = append(args, authorJSON(in.Author))
			args = append(args, cur.ID)
			if _, err := tx.ExecContext(ctx, `UPDATE todo_for_ai.items SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...); err != nil {
				return err
			}
			return syncSearch(ctx, tx, cur.ID)
		}()
		if err != nil {
			return nil, err
		}
		return s.linkEvents(s.event(EventItemUpdated, id, in.Author), touched, in.Author), nil
	})
	if err != nil {
		return nil, err
	}
	return s.getItem(ctx, from, id, GetOptions{})
}

// Delete removes an item and its history.
func (s *Service) Delete(ctx context.Context, id string, a Author) error {
	if err := validateAuthor(a); err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	_, _, err := s.change(ctx, "delete", id, a, nil, func(tx querier, op *Op) ([]Event, error) {
		op.Item = id
		// Its links go with it, so the items they led to change too.
		touched, err := stringsOf(ctx, tx, `
			SELECT to_id FROM todo_for_ai.links WHERE from_id = ?
			UNION SELECT from_id FROM todo_for_ai.links WHERE to_id = ?`, id, id)
		if err != nil {
			return nil, err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM todo_for_ai.items WHERE id = ?`, id)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 && !op.replay {
			return nil, notFound("item", id)
		}
		return s.linkEvents(s.event(EventItemDeleted, id, a), touched, a), nil
	})
	return err
}
