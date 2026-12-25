package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/replica"
)

// Sync is the exchange between the online list and its copy on this
// computer.
type Sync struct {
	Copy *replica.Copy // nil without one
	// Problem says why there is no copy although there should be: the online
	// list is used directly then.
	Problem string
	Detail  string
}

// syncBody is the answer of all sync routes. On is false for a list that is
// only on this computer, and for an online one used without a copy.
type syncBody struct {
	On bool `json:"on"`
	replica.View
}

func (a *api) writeSync(w http.ResponseWriter, r *http.Request) {
	out := syncBody{View: replica.View{State: replica.StateSynced, NeedsYou: []replica.NeedsYou{}}}
	switch s := a.opt.Sync; {
	case s.Copy != nil:
		v, err := s.Copy.View(r.Context())
		if err != nil {
			a.fail(w, err)
			return
		}
		out.On, out.View = true, v
	case s.Problem != "":
		out.On, out.State = true, replica.StateDirect
		out.Line, out.View.Problem, out.Detail = "Working without the copy on this computer.", s.Problem, s.Detail
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) syncState(w http.ResponseWriter, r *http.Request) { a.writeSync(w, r) }

// withCopy answers for a server that has none.
func (a *api) withCopy(w http.ResponseWriter) *replica.Copy {
	if a.opt.Sync.Copy == nil {
		writeErr(w, http.StatusConflict, "no_copy", "", "there is no copy of an online list on this computer")
	}
	return a.opt.Sync.Copy
}

// syncNow sends what waits and gets what is new. ?wait= says for how many
// seconds at most; how it went is in the answer.
func (a *api) syncNow(w http.ResponseWriter, r *http.Request) {
	c := a.withCopy(w)
	if c == nil {
		return
	}
	wait := 10
	if s := r.URL.Query().Get("wait"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 60 {
			writeErr(w, http.StatusBadRequest, "invalid", "wait", "must be 0 to 60 seconds")
			return
		}
		wait = n
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(wait)*time.Second)
	defer cancel()
	_ = c.Flush(ctx) // the state says it
	a.writeSync(w, r)
}

// syncDownload fetches the whole list again. It goes on after the answer if
// it takes long.
func (a *api) syncDownload(w http.ResponseWriter, r *http.Request) {
	c := a.withCopy(w)
	if c == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	if err := c.DownloadAgain(ctx); errors.Is(err, replica.ErrStillWaiting) {
		writeErr(w, http.StatusConflict, "still_waiting", "", err.Error())
		return
	}
	a.writeSync(w, r)
}

func (a *api) syncRestore(w http.ResponseWriter, r *http.Request) {
	c := a.withCopy(w)
	if c == nil {
		return
	}
	rows, done, err := c.ToRestore(r.Context(), r.PathValue("id"))
	if err != nil {
		a.fail(w, err)
		return
	}
	it, err := a.svc.Restore(r.Context(), rows, a.author(r), done)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (a *api) syncRetry(w http.ResponseWriter, r *http.Request) {
	a.resolve(w, r, (*replica.Copy).TryAgain)
}
func (a *api) syncDiscard(w http.ResponseWriter, r *http.Request) {
	a.resolve(w, r, (*replica.Copy).Discard)
}

func (a *api) resolve(w http.ResponseWriter, r *http.Request, do func(*replica.Copy, context.Context, string) error) {
	c := a.withCopy(w)
	if c == nil {
		return
	}
	if err := do(c, r.Context(), r.PathValue("id")); err != nil {
		a.fail(w, err)
		return
	}
	a.writeSync(w, r)
}
