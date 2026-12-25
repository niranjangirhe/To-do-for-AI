package core

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Questions are for the user only. An agent asks one on an item; the user
// answers it in an app, or tells an agent to answer for them. Agents share
// what they know with each other through an item's context instead: an app
// can't wake an idle agent to answer.
//
// Asking and answering also write a progress entry ("question", "answer"),
// so the timeline and the activity feed tell the whole story.

// Progress steps written for questions.
const (
	StepQuestion          = "question"
	StepAnswer            = "answer"
	StepQuestionWithdrawn = "question withdrawn"
)

const questionColumns = `q.id, q.item_id, q.question, q.status, q.asked_by, q.asked_at,
	q.answer, q.answered_by, q.answered_at, q.on_behalf, q.closed_at`

func scanQuestion(row interface{ Scan(...any) error }) (*Question, error) {
	var q Question
	var askedBy string
	var answeredBy sql.NullString
	var answeredAt, closedAt sql.NullTime
	if err := row.Scan(&q.ID, &q.ItemID, &q.Question, &q.Status, &askedBy, &q.AskedAt,
		&q.Answer, &answeredBy, &answeredAt, &q.OnBehalf, &closedAt); err != nil {
		return nil, err
	}
	q.AskedBy, q.AskedAt = parseAuthor(askedBy), q.AskedAt.UTC()
	if answeredBy.Valid {
		a := parseAuthor(answeredBy.String)
		q.AnsweredBy = &a
	}
	if answeredAt.Valid {
		t := answeredAt.Time.UTC()
		q.AnsweredAt = &t
	}
	if closedAt.Valid {
		t := closedAt.Time.UTC()
		q.ClosedAt = &t
	}
	return &q, nil
}

// questionsFor returns an item's questions, oldest first.
func questionsFor(ctx context.Context, q querier, itemID string) ([]Question, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT `+questionColumns+` FROM todo_for_ai.questions q WHERE q.item_id = ? ORDER BY q.asked_at, q.id`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Question
	for rows.Next() {
		qu, err := scanQuestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *qu)
	}
	return out, rows.Err()
}

// Question returns one question.
func (s *Service) Question(ctx context.Context, id string) (*Question, error) {
	return getQuestion(ctx, s.reader(), id)
}

func getQuestion(ctx context.Context, q querier, id string) (*Question, error) {
	id = strings.TrimSpace(id)
	qu, err := scanQuestion(q.QueryRowContext(ctx,
		`SELECT `+questionColumns+` FROM todo_for_ai.questions q WHERE q.id = ?`, id))
	if isNoRows(err) {
		return nil, fmt.Errorf("question %q %w. Its id starts with q_; get_item lists an item's questions", id, ErrNotFound)
	}
	return qu, err
}

// lockQuestion finds a question and locks its item, so that two answers, or
// an answer and the item being finished, happen one after the other.
func (s *Service) lockQuestion(ctx context.Context, tx querier, id string) (*Question, *Item, error) {
	qu, err := getQuestion(ctx, tx, id)
	if err != nil {
		return nil, nil, err
	}
	it, err := s.getItem(ctx, tx, qu.ItemID, GetOptions{lock: true})
	if err != nil {
		return nil, nil, err
	}
	// Read again: it may have changed while we waited for the item.
	if qu, err = getQuestion(ctx, tx, id); err != nil {
		return nil, nil, err
	}
	return qu, it, nil
}

func (s *Service) questionEvent(t EventType, q *Question, a Author) []Event {
	e := s.event(t, q.ItemID, a)
	e.QuestionID = q.ID
	return []Event{e}
}

// Ask adds a question for the user to an item. The item's status stays as
// it is: an open question alone puts the item in front of the user.
func (s *Service) Ask(ctx context.Context, itemID, question string, a Author) (*Question, error) {
	if err := validateAuthor(a); err != nil {
		return nil, err
	}
	question = strings.TrimSpace(question)
	if question == "" {
		return nil, invalid("question", "is required: one question the user can answer without opening anything else")
	}
	if err := checkLen("question", question, MaxQuestionLen); err != nil {
		return nil, err
	}
	var id string
	from, _, err := s.change(ctx, "ask", itemID, a, question, func(tx querier, op *Op) ([]Event, error) {
		cur, err := s.getItem(ctx, tx, itemID, GetOptions{lock: true})
		if err != nil {
			return nil, err
		}
		op.meets(cur)
		if cur.Status.Closed() && !op.replay {
			return nil, invalid("status", "item is %s, so nobody is waiting for an answer. To work on it again, set its status to open with update_item first", cur.Status)
		}
		var already bool
		id, already, err = op.newID(ctx, tx, "q", `SELECT count(*) FROM todo_for_ai.questions WHERE id = ?`,
			`SELECT count(*) FROM todo_for_ai.questions WHERE id = ? AND asked_at = ?`)
		if err != nil || already {
			return nil, err
		}
		now := op.At
		status, closed := QuestionOpen, any(nil)
		if cur.Status.Closed() {
			// Finished on another device: nobody waits for the answer, but
			// what was asked is kept.
			status, closed = QuestionClosed, dbTime(now)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO todo_for_ai.questions (id, item_id, question, status, asked_by, asked_at, closed_at)
			VALUES (?, ?, ?, ?, ?::jsonb, ?, ?)`,
			id, cur.ID, question, status, authorJSON(a), dbTime(now), closed); err != nil {
			return nil, err
		}
		if err := s.addProgressTx(ctx, tx, cur.ID, now, a, StepQuestion, question); err != nil {
			return nil, err
		}
		if err := touch(ctx, tx, cur.ID, op.stamp(cur), a); err != nil {
			return nil, err
		}
		return s.questionEvent(EventQuestionAsked, &Question{ID: id, ItemID: cur.ID}, a), nil
	})
	if err != nil {
		return nil, err
	}
	return getQuestion(ctx, from, id)
}

// Answer answers a question, or changes its answer. An answer from an agent
// is recorded as given on the user's behalf: agents answer only when the
// user tells them to, which the server can't check. Answering the last open
// question of a blocked to-do makes it open again.
func (s *Service) Answer(ctx context.Context, questionID, answer string, a Author) (*Question, error) {
	if err := validateAuthor(a); err != nil {
		return nil, err
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return nil, invalid("answer", "is required")
	}
	if err := checkLen("answer", answer, MaxAnswerLen); err != nil {
		return nil, err
	}
	from, _, err := s.change(ctx, "answer", questionID, a, answer, func(tx querier, op *Op) ([]Event, error) {
		qu, it, err := s.lockQuestion(ctx, tx, questionID)
		if err != nil {
			return nil, err
		}
		op.meets(it)
		if qu.Status == QuestionClosed && op.replay {
			// Too late for the question, but the answer is kept.
			return s.questionEvent(EventQuestionAnswered, qu, a),
				s.addProgressTx(ctx, tx, it.ID, op.At, a, StepAnswer, answer)
		}
		if qu.Status == QuestionClosed {
			return nil, invalid("question", "%s was closed without an answer, so nobody is waiting for one. If it still matters, add the answer to the item's context", qu.ID)
		}
		now := op.At
		if _, err := tx.ExecContext(ctx, `
			UPDATE todo_for_ai.questions
			SET status = 'answered', answer = ?, answered_by = ?::jsonb, answered_at = ?, on_behalf = ?
			WHERE id = ?`,
			answer, authorJSON(a), dbTime(now), a.Type == AuthorAgent, qu.ID); err != nil {
			return nil, err
		}
		if err := s.addProgressTx(ctx, tx, it.ID, now, a, StepAnswer, answer); err != nil {
			return nil, err
		}
		if it.Status == StatusBlocked {
			var open int
			if err := tx.QueryRowContext(ctx,
				`SELECT count(*) FROM todo_for_ai.questions WHERE item_id = ? AND status = 'open'`, it.ID).Scan(&open); err != nil {
				return nil, err
			}
			if open == 0 {
				if _, err := tx.ExecContext(ctx, `UPDATE todo_for_ai.items SET status = 'open' WHERE id = ?`, it.ID); err != nil {
					return nil, err
				}
				if err := s.addProgressTx(ctx, tx, it.ID, now, a, "status",
					string(StatusBlocked)+" → "+string(StatusOpen)); err != nil {
					return nil, err
				}
			}
		}
		if err := touch(ctx, tx, it.ID, op.stamp(it), a); err != nil {
			return nil, err
		}
		return s.questionEvent(EventQuestionAnswered, qu, a), nil
	})
	if err != nil {
		return nil, err
	}
	return getQuestion(ctx, from, questionID)
}

// Withdraw closes an open question that no longer needs an answer.
func (s *Service) Withdraw(ctx context.Context, questionID string, a Author) (*Question, error) {
	if err := validateAuthor(a); err != nil {
		return nil, err
	}
	from, _, err := s.change(ctx, "withdraw", questionID, a, nil, func(tx querier, op *Op) ([]Event, error) {
		qu, it, err := s.lockQuestion(ctx, tx, questionID)
		if err != nil {
			return nil, err
		}
		op.meets(it)
		if qu.Status != QuestionOpen && op.replay {
			return s.questionEvent(EventQuestionClosed, qu, a), nil // the answer counts
		}
		if qu.Status != QuestionOpen {
			return nil, invalid("question", "%s is already %s; only an open question can be withdrawn", qu.ID, qu.Status)
		}
		now := op.At
		if _, err := tx.ExecContext(ctx,
			`UPDATE todo_for_ai.questions SET status = 'closed', closed_at = ? WHERE id = ?`, dbTime(now), qu.ID); err != nil {
			return nil, err
		}
		if err := s.addProgressTx(ctx, tx, it.ID, now, a, StepQuestionWithdrawn, qu.Question); err != nil {
			return nil, err
		}
		if err := touch(ctx, tx, it.ID, op.stamp(it), a); err != nil {
			return nil, err
		}
		return s.questionEvent(EventQuestionClosed, qu, a), nil
	})
	if err != nil {
		return nil, err
	}
	return getQuestion(ctx, from, questionID)
}

// closeQuestions closes an item's open questions when the item is finished
// or cancelled: nobody is waiting for the answers any more.
func closeQuestions(ctx context.Context, tx querier, itemID string, at time.Time) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE todo_for_ai.questions SET status = 'closed', closed_at = ? WHERE item_id = ? AND status = 'open'`,
		dbTime(at), itemID)
	return err
}

// reopenQuestions takes back closeQuestions when a finished item is opened
// again (Undo, for one): the agent still wants to know. Questions withdrawn
// before that stay closed. Call it before the status change is logged.
func reopenQuestions(ctx context.Context, tx querier, itemID string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE todo_for_ai.questions SET status = 'open', closed_at = NULL
		WHERE item_id = ? AND status = 'closed' AND closed_at >= (
			SELECT max(at) FROM todo_for_ai.progress
			WHERE item_id = ? AND (step = 'done' OR (step = 'status' AND note LIKE '%→ cancelled')))`,
		itemID, itemID)
	return err
}

// sameChat is a SQL condition that a JSON author column was written by the
// chat that a is: the same chat ID or, for an agent that reports none, the
// same agent name. It takes one argument: sameChatArg(a).
func sameChat(col string, a Author) string {
	if a.SessionID != "" {
		return col + "->>'session_id' = ?"
	}
	return "(" + col + "->>'type' = 'agent' AND " + col + "->>'name' = ?)"
}

func sameChatArg(a Author) string {
	if id, _ := CleanSession(a.SessionID, ""); id != "" {
		return id
	}
	return a.Name
}

// newAnswers returns the answers given on an item since the chat that a is
// last wrote to it, leaving out its own. Call it before that chat's next
// write is saved. A chat that never wrote to the item gets none: it reads
// every question when it opens the item.
func newAnswers(ctx context.Context, tx querier, itemID string, a Author, op *Op) ([]Question, error) {
	if a.Type != AuthorAgent || op.replay {
		return nil, nil
	}
	a.SessionID, _ = CleanSession(a.SessionID, "")
	arg := sameChatArg(a)
	var last sql.NullTime
	if err := tx.QueryRowContext(ctx, `
		SELECT max(at) FROM (
			SELECT at FROM todo_for_ai.progress WHERE item_id = ? AND `+sameChat("author", a)+`
			UNION ALL
			SELECT created_at FROM todo_for_ai.context_versions WHERE item_id = ? AND `+sameChat("author", a)+`
		) w`, itemID, arg, itemID, arg).Scan(&last); err != nil {
		return nil, err
	}
	if !last.Valid {
		return nil, nil
	}
	when := "q.answered_at"
	if op.inCopy {
		// An answer given on another device without a connection gets here
		// later than it was given: nobody was told of it before that.
		when = "GREATEST(q.answered_at, (SELECT x.at FROM todo_replica.arrived x WHERE x.question_id = q.id))"
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT `+questionColumns+` FROM todo_for_ai.questions q
		WHERE q.item_id = ? AND q.status = 'answered' AND `+when+` > ?
		  AND NOT COALESCE(`+sameChat("q.answered_by", a)+`, false)
		ORDER BY q.answered_at, q.id`, itemID, dbTime(last.Time), arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Question
	for rows.Next() {
		qu, err := scanQuestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *qu)
	}
	return out, rows.Err()
}

// WriteQuestions renders an item's questions as Markdown for an agent.
func WriteQuestions(b *strings.Builder, qs []Question) {
	if len(qs) == 0 {
		return
	}
	b.WriteString("## Questions for the user\n\n")
	for _, q := range qs {
		state := string(q.Status)
		if q.Status == QuestionClosed {
			state = "closed without an answer"
		}
		fmt.Fprintf(b, "- %s · %s · %s asked %s: %s\n", q.ID, state, q.AskedBy.Name,
			q.AskedAt.UTC().Format("2006-01-02 15:04"), indentLines(q.Question))
		if q.Status == QuestionAnswered && q.AnsweredBy != nil && q.AnsweredAt != nil {
			by := q.AnsweredBy.Name
			if q.OnBehalf {
				by += " on the user's behalf"
			}
			fmt.Fprintf(b, "  Answer (%s, %s): %s\n", by, q.AnsweredAt.UTC().Format("2006-01-02 15:04"), indentLines(q.Answer))
		}
	}
	b.WriteString("\n")
}

// NewAnswersNote is the short line a write result ends with when the user
// answered since the agent last looked. Empty without new answers.
func NewAnswersNote(qs []Question) string {
	if len(qs) == 0 {
		return ""
	}
	const most, chars = 3, 300
	var b strings.Builder
	b.WriteString("New answer")
	if len(qs) > 1 {
		b.WriteString("s")
	}
	b.WriteString(" on this item:")
	for i, q := range qs {
		if i == most {
			fmt.Fprintf(&b, "\n- and %d more; get_item shows them all", len(qs)-most)
			break
		}
		answer := strings.Join(strings.Fields(q.Answer), " ")
		if r := []rune(answer); len(r) > chars {
			answer = string(r[:chars]) + "… (get_item shows all of it)"
		}
		fmt.Fprintf(&b, "\n- %s: %s", q.ID, answer)
	}
	return b.String()
}

// indentLines keeps the lines after the first inside a Markdown list item.
func indentLines(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n  ")
}
