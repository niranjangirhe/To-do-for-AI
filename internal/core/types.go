// Package core holds the data model and every rule from docs/DESIGN.md.
// The MCP server, REST API and CLI all go through it, so the rules are
// enforced in one place.
package core

import "time"

// Kind is what an item is: a to-do or a handoff.
type Kind string

const (
	KindTodo    Kind = "todo"
	KindHandoff Kind = "handoff"
)

// Status is an item's state. Valid values depend on Kind.
type Status string

const (
	StatusOpen       Status = "open"
	StatusInProgress Status = "in_progress" // to-do only
	StatusBlocked    Status = "blocked"     // to-do only
	StatusPickedUp   Status = "picked_up"   // handoff only
	StatusDone       Status = "done"
	StatusCancelled  Status = "cancelled"
)

var statusesByKind = map[Kind][]Status{
	KindTodo:    {StatusOpen, StatusInProgress, StatusBlocked, StatusDone, StatusCancelled},
	KindHandoff: {StatusOpen, StatusPickedUp, StatusDone, StatusCancelled},
}

// Closed reports whether the status means the item is finished.
func (s Status) Closed() bool { return s == StatusDone || s == StatusCancelled }

// Priority orders work. Default is normal.
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityNormal Priority = "normal"
	PriorityHigh   Priority = "high"
)

// AuthorType says whether a write came from a person or an agent.
type AuthorType string

const (
	AuthorHuman AuthorType = "human"
	AuthorAgent AuthorType = "agent"
)

// Author is who made a write. Self-reported, used only for audit.
//
// For agents, SessionID and SessionName say which chat it was (e.g. the
// Claude Code session ID and the chat's title as it was at write time), so
// many chats of the same agent can be told apart.
type Author struct {
	Type        AuthorType `json:"type"`
	Name        string     `json:"name"`
	Model       string     `json:"model,omitempty"`
	SessionID   string     `json:"session_id,omitempty"`
	SessionName string     `json:"session_name,omitempty"`
	Machine     string     `json:"machine,omitempty"`
}

// Limits for the chat fields of an author.
const (
	MaxSessionIDLen   = 120
	MaxSessionNameLen = 120
)

// Project groups items, optionally tied to a git remote.
type Project struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	GitRemote string    `json:"git_remote,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// ProgressEntry is one step in an item's append-only timeline.
type ProgressEntry struct {
	At     time.Time `json:"at"`
	Author Author    `json:"author"`
	Step   string    `json:"step"`
	Note   string    `json:"note,omitempty"`
}

// ItemSummary is what lists return: enough to pick an item, nothing more.
type ItemSummary struct {
	ID        string    `json:"id"`
	Kind      Kind      `json:"kind"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary,omitempty"`
	Project   string    `json:"project,omitempty"`
	Status    Status    `json:"status"`
	Priority  Priority  `json:"priority"`
	UpdatedAt time.Time `json:"updated_at"`
	// Steps counts progress entries written about the work itself, leaving
	// out the automatic ones (see AutomaticSteps). Set by List only; the
	// viewer uses it to tell "just started" from "in progress".
	Steps int `json:"steps,omitempty"`
	// OpenQuestions counts questions waiting for the user. An item with one
	// needs the user, whatever its status. Set by List only.
	OpenQuestions int `json:"open_questions,omitempty"`
	// Match is how a search found it: best, context, id, linked or mentions.
	// Set by List only.
	Match Match `json:"match,omitempty"`
}

// AutomaticSteps are progress steps the service writes on its own when an
// item is created or changes state. They say nothing about the work done.
var AutomaticSteps = []string{"created", "pulled", "picked up", "status", "converted", "done", stepSynced}

// Item is the full record.
type Item struct {
	ID             string          `json:"id"`
	Kind           Kind            `json:"kind"`
	Title          string          `json:"title"`
	Notes          string          `json:"notes,omitempty"`
	Summary        string          `json:"summary,omitempty"`
	Status         Status          `json:"status"`
	Priority       Priority        `json:"priority"`
	Project        *Project        `json:"project,omitempty"`
	Tags           []string        `json:"tags,omitempty"`
	For            string          `json:"for,omitempty"`
	CreatedBy      Author          `json:"created_by"`
	UpdatedBy      Author          `json:"updated_by"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
	CompletedAt    *time.Time      `json:"completed_at,omitempty"`
	ContextVersion int             `json:"context_version"`
	Context        *string         `json:"context,omitempty"`  // nil when not requested
	Progress       []ProgressEntry `json:"progress,omitempty"` // empty when not requested
	// Links are the items this one is linked to, and its siblings.
	Links []Link `json:"links,omitempty"`
	// Questions are all the questions asked on this item, oldest first.
	Questions []Question `json:"questions,omitempty"`
	// NewAnswers are answers the writing chat hasn't been told about yet.
	// Set only on the result of AddProgress and UpdateContext.
	NewAnswers []Question `json:"new_answers,omitempty"`
}

// QuestionStatus is the state of a question for the user.
type QuestionStatus string

const (
	QuestionOpen     QuestionStatus = "open"
	QuestionAnswered QuestionStatus = "answered"
	// QuestionClosed: no answer is expected any more. An agent withdrew the
	// question, or its item was finished or cancelled first.
	QuestionClosed QuestionStatus = "closed"
)

// Question is something an agent asks the user about one item. An item can
// have several, each answered on its own.
type Question struct {
	ID         string         `json:"id"`
	ItemID     string         `json:"item_id"`
	Question   string         `json:"question"`
	Status     QuestionStatus `json:"status"`
	AskedBy    Author         `json:"asked_by"`
	AskedAt    time.Time      `json:"asked_at"`
	Answer     string         `json:"answer,omitempty"`
	AnsweredBy *Author        `json:"answered_by,omitempty"`
	AnsweredAt *time.Time     `json:"answered_at,omitempty"`
	// OnBehalf: an agent gave the answer because the user told it to.
	OnBehalf bool       `json:"on_behalf,omitempty"`
	ClosedAt *time.Time `json:"closed_at,omitempty"`
}

// Limits. Kept small so agents stay token-efficient.
const (
	MaxTitleLen   = 200
	MaxSummaryLen = 400
	MaxNotesLen   = 4000
	MaxContextLen = 64 * 1024
	MaxStepLen    = 80
	MaxNoteLen    = 4000
	// A question and its answer are also written to progress as notes.
	MaxQuestionLen = 2000
	MaxAnswerLen   = MaxNoteLen
	MaxTags        = 20
	MaxTagLen      = 40

	DefaultListLimit = 20
	MaxListLimit     = 100
)
