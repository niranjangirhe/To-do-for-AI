// Package api is the REST API at /api/v1, used by the web viewer, the CLI
// and the desktop apps. It enforces nothing itself: every rule is in core.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/auth"
	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// AuthorHeader lets token-authenticated clients say who they are:
// "human:<name>" or "agent:<name>".
const AuthorHeader = "X-Todo-Author"

// Options configure the API.
type Options struct {
	Auth     *auth.Manager
	UserName string // author for people (viewer sessions, CLI default)
	BaseURL  string // how browsers reach this server, for sign-in links
	Shutdown func() // stops the server (used to replace an outdated one)
	Logger   *slog.Logger
	Sync     Sync
	// Agents names the agents on this computer that are connected to the
	// list. Nil when the server can't know.
	Agents func() []string
}

type api struct {
	svc *core.Service
	opt Options
	log *slog.Logger
}

// Handler serves /api/v1/... and /auth.
func Handler(svc *core.Service, opt Options) http.Handler {
	a := &api{svc: svc, opt: opt, log: opt.Logger}
	if a.log == nil {
		a.log = slog.New(slog.DiscardHandler)
	}
	m := opt.Auth
	mux := http.NewServeMux()

	// Token or browser session.
	both := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, m.Require(true, h)) }
	// Token only (programs, not browsers).
	tokenOnly := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, m.Require(false, h)) }

	both("GET /api/v1/items", a.listItems)
	both("POST /api/v1/items", a.createItem)
	both("GET /api/v1/items/{id}", a.getItem)
	both("PATCH /api/v1/items/{id}", a.updateItem)
	both("DELETE /api/v1/items/{id}", a.deleteItem)
	both("PUT /api/v1/items/{id}/context", a.updateContext)
	both("GET /api/v1/items/{id}/context/versions", a.contextVersions)
	both("GET /api/v1/items/{id}/context/versions/{v}", a.contextVersion)
	both("POST /api/v1/items/{id}/progress", a.addProgress)
	both("POST /api/v1/items/{id}/pull", a.pull)
	both("POST /api/v1/items/{id}/complete", a.complete)
	both("POST /api/v1/items/{id}/convert", a.convert)
	both("POST /api/v1/items/{id}/questions", a.ask)
	both("GET /api/v1/questions/{qid}", a.getQuestion)
	both("POST /api/v1/questions/{qid}/answer", a.answer)
	both("POST /api/v1/questions/{qid}/withdraw", a.withdraw)
	both("GET /api/v1/projects", a.listProjects)
	both("POST /api/v1/projects", a.createProject)
	both("GET /api/v1/activity", a.activity)
	both("GET /api/v1/events", a.events)
	both("GET /api/v1/me", a.me)
	both("GET /api/v1/agents", a.agents)
	both("GET /api/v1/sync", a.syncState)
	both("POST /api/v1/sync", a.syncNow)
	both("POST /api/v1/sync/download", a.syncDownload)
	both("POST /api/v1/sync/changes/{id}/restore", a.syncRestore)
	both("POST /api/v1/sync/changes/{id}/retry", a.syncRetry)
	both("POST /api/v1/sync/changes/{id}/discard", a.syncDiscard)

	tokenOnly("POST /api/v1/auth/link", a.authLink)
	tokenOnly("POST /api/v1/admin/shutdown", a.shutdown)
	mux.HandleFunc("GET /auth", a.authRedeem)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "not_found", "", "no such API route: "+r.Method+" "+r.URL.Path)
	})
	return mux
}

// ---------- helpers ----------

type errBody struct {
	Error struct {
		Code    string `json:"code"`
		Field   string `json:"field,omitempty"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, field, msg string) {
	var b errBody
	b.Error.Code, b.Error.Field, b.Error.Message = code, field, msg
	writeJSON(w, status, b)
}

func (a *api) fail(w http.ResponseWriter, err error) {
	var ve *core.ValidationError
	switch {
	case errors.As(err, &ve):
		writeErr(w, http.StatusBadRequest, "invalid", ve.Field, ve.Message)
	case errors.Is(err, core.ErrNotFound):
		writeErr(w, http.StatusNotFound, "not_found", "", err.Error())
	case errors.Is(err, store.ErrNewerSchema):
		writeErr(w, http.StatusServiceUnavailable, "database_unavailable", "", store.Explain(err, "").Message)
	case store.IsUnavailable(err):
		a.log.Error("database", "err", err)
		writeErr(w, http.StatusServiceUnavailable, "database_unavailable", "", "the database can't be reached right now; try again in a moment")
	case store.IsFull(err):
		a.log.Error("no room left", "err", err)
		writeErr(w, http.StatusInsufficientStorage, "full", "", store.FullMessage)
	default:
		a.log.Error("api error", "err", err)
		writeErr(w, http.StatusInternalServerError, "internal", "", "internal error")
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_json", "", "request body is not valid JSON for this route: "+err.Error())
		return false
	}
	return true
}

// author works out who is making the request. Browser sessions are always
// the person; token clients may say who they are in X-Todo-Author.
func (a *api) author(r *http.Request) core.Author {
	human := core.Author{Type: core.AuthorHuman, Name: a.opt.UserName}
	if auth.ViaFrom(r.Context()) != auth.ViaToken {
		return human
	}
	h := strings.TrimSpace(r.Header.Get(AuthorHeader))
	if h == "" {
		return human
	}
	typ, name, ok := strings.Cut(h, ":")
	name = strings.ToLower(strings.TrimSpace(name))
	if !ok || name == "" {
		return human
	}
	if len(name) > 60 {
		name = name[:60]
	}
	switch core.AuthorType(strings.ToLower(typ)) {
	case core.AuthorAgent:
		id, chat := core.SessionFromHeader(r.Header)
		return core.Author{Type: core.AuthorAgent, Name: name, SessionID: id, SessionName: chat}
	default:
		return core.Author{Type: core.AuthorHuman, Name: name}
	}
}

// ---------- items ----------

func (a *api) listItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := core.ListFilter{
		Repo: q.Get("repo"), ProjectID: q.Get("project_id"), Kind: core.Kind(q.Get("kind")),
		Query: q.Get("q"), Tag: q.Get("tag"), For: q.Get("for"), Cursor: q.Get("cursor"),
		Session:       q.Get("session"),
		Match:         core.Match(q.Get("match")),
		Phrase:        q.Get("phrase") == "true" || q.Get("phrase") == "1",
		IncludeClosed: q.Get("include_done") == "true" || q.Get("include_done") == "1",
	}
	for _, s := range q["status"] {
		for _, part := range strings.Split(s, ",") {
			if part = strings.TrimSpace(part); part != "" {
				f.Statuses = append(f.Statuses, core.Status(part))
			}
		}
	}
	if l := q.Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid", "limit", "must be a number")
			return
		}
		f.Limit = n
	}
	res, err := a.svc.List(r.Context(), f)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type createReq struct {
	Kind      core.Kind        `json:"kind"`
	Title     string           `json:"title"`
	Notes     string           `json:"notes"`
	Summary   string           `json:"summary"`
	Context   string           `json:"context"`
	Priority  core.Priority    `json:"priority"`
	Tags      []string         `json:"tags"`
	For       string           `json:"for"`
	ProjectID string           `json:"project_id"`
	Repo      string           `json:"repo"`
	Links     []core.LinkInput `json:"links"`
}

func (a *api) createItem(w http.ResponseWriter, r *http.Request) {
	var in createReq
	if !decode(w, r, &in) {
		return
	}
	res, err := a.svc.Create(r.Context(), core.CreateInput{
		Kind: in.Kind, Title: in.Title, Notes: in.Notes, Summary: in.Summary, Context: in.Context,
		Priority: in.Priority, Tags: in.Tags, For: in.For, ProjectID: in.ProjectID, Repo: in.Repo,
		Links: in.Links, Author: a.author(r),
	})
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (a *api) getItem(w http.ResponseWriter, r *http.Request) {
	opt := core.GetOptions{Context: true, Progress: true}
	if inc, ok := r.URL.Query()["include"]; ok {
		opt = core.GetOptions{}
		for _, part := range strings.Split(strings.Join(inc, ","), ",") {
			switch strings.TrimSpace(part) {
			case "context":
				opt.Context = true
			case "progress":
				opt.Progress = true
			}
		}
	}
	it, err := a.svc.Get(r.Context(), r.PathValue("id"), opt)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

type updateReq struct {
	Title     *string          `json:"title"`
	Notes     *string          `json:"notes"`
	Summary   *string          `json:"summary"`
	Priority  *core.Priority   `json:"priority"`
	Status    *core.Status     `json:"status"`
	Tags      *[]string        `json:"tags"`
	For       *string          `json:"for"`
	ProjectID *string          `json:"project_id"`
	Repo      *string          `json:"repo"`
	Link      []core.LinkInput `json:"link"`   // links to add
	Unlink    []string         `json:"unlink"` // ids of items to unlink
}

func (a *api) updateItem(w http.ResponseWriter, r *http.Request) {
	var in updateReq
	if !decode(w, r, &in) {
		return
	}
	it, err := a.svc.Update(r.Context(), r.PathValue("id"), core.UpdateInput{
		Title: in.Title, Notes: in.Notes, Summary: in.Summary, Priority: in.Priority, Status: in.Status,
		Tags: in.Tags, For: in.For, ProjectID: in.ProjectID, Repo: in.Repo,
		Link: in.Link, Unlink: in.Unlink, Author: a.author(r),
	})
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (a *api) deleteItem(w http.ResponseWriter, r *http.Request) {
	if err := a.svc.Delete(r.Context(), r.PathValue("id"), a.author(r)); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type contextReq struct {
	Context string           `json:"context"`
	Mode    core.ContextMode `json:"mode"`
	Summary *string          `json:"summary"`
}

func (a *api) updateContext(w http.ResponseWriter, r *http.Request) {
	var in contextReq
	if !decode(w, r, &in) {
		return
	}
	it, err := a.svc.UpdateContext(r.Context(), r.PathValue("id"), in.Context, in.Mode, in.Summary, a.author(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (a *api) contextVersions(w http.ResponseWriter, r *http.Request) {
	vs, err := a.svc.ContextVersions(r.Context(), r.PathValue("id"))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": vs})
}

func (a *api) contextVersion(w http.ResponseWriter, r *http.Request) {
	v, err := strconv.Atoi(r.PathValue("v"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid", "version", "must be a number")
		return
	}
	body, err := a.svc.ContextAt(r.Context(), r.PathValue("id"), v)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": v, "context": body})
}

type progressReq struct {
	Step string `json:"step"`
	Note string `json:"note"`
}

func (a *api) addProgress(w http.ResponseWriter, r *http.Request) {
	var in progressReq
	if !decode(w, r, &in) {
		return
	}
	it, err := a.svc.AddProgress(r.Context(), r.PathValue("id"), in.Step, in.Note, a.author(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (a *api) pull(w http.ResponseWriter, r *http.Request) {
	res, err := a.svc.Pull(r.Context(), r.PathValue("id"), a.author(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type completeReq struct {
	Note string `json:"note"`
}

func (a *api) complete(w http.ResponseWriter, r *http.Request) {
	var in completeReq
	if !decode(w, r, &in) {
		return
	}
	it, err := a.svc.Complete(r.Context(), r.PathValue("id"), in.Note, a.author(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

type convertReq struct {
	Kind core.Kind `json:"kind"`
}

func (a *api) convert(w http.ResponseWriter, r *http.Request) {
	var in convertReq
	if !decode(w, r, &in) {
		return
	}
	it, err := a.svc.Convert(r.Context(), r.PathValue("id"), in.Kind, a.author(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

// ---------- questions for the user ----------

type askReq struct {
	Question string `json:"question"`
}

func (a *api) ask(w http.ResponseWriter, r *http.Request) {
	var in askReq
	if !decode(w, r, &in) {
		return
	}
	q, err := a.svc.Ask(r.Context(), r.PathValue("id"), in.Question, a.author(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, q)
}

func (a *api) getQuestion(w http.ResponseWriter, r *http.Request) {
	q, err := a.svc.Question(r.Context(), r.PathValue("qid"))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, q)
}

type answerReq struct {
	Answer string `json:"answer"`
}

func (a *api) answer(w http.ResponseWriter, r *http.Request) {
	var in answerReq
	if !decode(w, r, &in) {
		return
	}
	q, err := a.svc.Answer(r.Context(), r.PathValue("qid"), in.Answer, a.author(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (a *api) withdraw(w http.ResponseWriter, r *http.Request) {
	q, err := a.svc.Withdraw(r.Context(), r.PathValue("qid"), a.author(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, q)
}

// ---------- projects, activity, me ----------

func (a *api) listProjects(w http.ResponseWriter, r *http.Request) {
	ps, err := a.svc.ListProjects(r.Context())
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": ps})
}

type projectReq struct {
	Name string `json:"name"`
	Repo string `json:"repo"`
}

func (a *api) createProject(w http.ResponseWriter, r *http.Request) {
	var in projectReq
	if !decode(w, r, &in) {
		return
	}
	p, err := a.svc.CreateProject(r.Context(), in.Name, in.Repo)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (a *api) activity(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := core.ActivityFilter{ItemID: q.Get("item_id"), ProjectID: q.Get("project_id"), Session: q.Get("session")}
	if b := q.Get("before"); b != "" {
		t, err := time.Parse(time.RFC3339Nano, b)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid", "before", "must be an RFC 3339 time")
			return
		}
		f.Before = t
	}
	if l := q.Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid", "limit", "must be a number")
			return
		}
		f.Limit = n
	}
	acts, err := a.svc.Activity(r.Context(), f)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"activity": acts})
}

// agents says who can be given the prompt for a first to-do. "agents" is left
// out when the server can't know, which isn't the same as nobody.
func (a *api) agents(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{}
	if a.opt.Agents != nil {
		out["agents"] = append([]string{}, a.opt.Agents()...)
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"author": a.author(r)})
}

// ---------- sign-in, admin ----------

// authLink gives a program (the CLI, the app) a one-time link that signs a
// browser in. `next` is the page to land on.
func (a *api) authLink(w http.ResponseWriter, r *http.Request) {
	next := safeNext(r.URL.Query().Get("next"))
	code := a.opt.Auth.NewCode()
	url := strings.TrimRight(a.opt.BaseURL, "/") + "/auth?code=" + code + "&next=" + next
	writeJSON(w, http.StatusOK, map[string]any{"url": url, "expires_in": 60})
}

func (a *api) authRedeem(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if !a.opt.Auth.Redeem(q.Get("code")) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, signInExpiredPage)
		return
	}
	http.SetCookie(w, a.opt.Auth.SessionCookie())
	http.Redirect(w, r, safeNext(q.Get("next")), http.StatusSeeOther)
}

// safeNext only allows paths on this server (no open redirects).
func safeNext(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.Contains(next, "\\") {
		return "/"
	}
	return next
}

func (a *api) shutdown(w http.ResponseWriter, r *http.Request) {
	if a.opt.Shutdown == nil {
		writeErr(w, http.StatusNotImplemented, "not_supported", "", "this server can't be stopped remotely")
		return
	}
	a.log.Info("shutdown requested")
	w.WriteHeader(http.StatusAccepted)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	go a.opt.Shutdown()
}

const signInExpiredPage = `<!doctype html><meta charset="utf-8"><title>To-do for AI</title>
<body style="font:16px -apple-system,system-ui,sans-serif;max-width:32rem;margin:15vh auto;padding:0 1rem;color:#26231f;background:#fbf8f1">
<h1 style="font-size:1.4rem">This sign-in link has expired</h1>
<p>Links work once and only for a minute. Open To-do for AI again from the app, or run <code>todo open</code> in a terminal.</p>`
