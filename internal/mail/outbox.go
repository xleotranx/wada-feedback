package mail

import (
	"context"
	"database/sql"
	"log/slog"
	"sync"
	"time"
)

const (
	outboxPollEvery   = 5 * time.Second
	outboxBatch       = 20
	outboxMaxTries    = 8
	outboxGiveUpAfter = 30 * 24 * time.Hour
	outboxSendLimit   = 10 * time.Second
	outboxRecentKeep  = 50
)

// Attempt is one delivery try, kept in memory so admins can see recent mail.
type Attempt struct {
	At      time.Time `json:"at"`
	To      string    `json:"to"`
	Subject string    `json:"subject"`
	OK      bool      `json:"ok"`
	Error   string    `json:"error,omitempty"`
	Attempt int       `json:"attempt"`
}

// Queued is a message still waiting in the outbox: new, or failing and retrying.
type Queued struct {
	ID            int64     `json:"id"`
	To            string    `json:"to"`
	Subject       string    `json:"subject"`
	Attempts      int       `json:"attempts"`
	LastError     string    `json:"lastError,omitempty"`
	NextAttemptAt time.Time `json:"nextAttemptAt"`
	CreatedAt     time.Time `json:"createdAt"`
}

// Outbox is a durable Mailer: Send writes the message to SQLite, and a worker
// delivers it with retries. A crash between the request and the SMTP handoff
// loses nothing; delivery is at-least-once, so a crash after SMTP accepts the
// message but before the row is deleted sends it again.
//
// shortcut: the row is inserted just after the domain transaction commits, not
// inside it, so a crash in that tiny window still loses the email. It also
// assumes one worker process per database; two servers could double-send a row.
type Outbox struct {
	db        *sql.DB
	next      Mailer
	log       *slog.Logger
	retryBase time.Duration
	wake      chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}

	mu     sync.Mutex
	recent []Attempt // newest last, at most outboxRecentKeep
}

func NewOutbox(db *sql.DB, next Mailer, log *slog.Logger) *Outbox {
	return newOutbox(db, next, log, time.Minute)
}

func newOutbox(db *sql.DB, next Mailer, log *slog.Logger, retryBase time.Duration) *Outbox {
	ctx, cancel := context.WithCancel(context.Background())
	o := &Outbox{
		db: db, next: next, log: log, retryBase: retryBase,
		wake: make(chan struct{}, 1), ctx: ctx, cancel: cancel, done: make(chan struct{}),
	}
	go o.run()
	return o
}

// Send durably queues the message; delivery happens in the background.
func (o *Outbox) Send(ctx context.Context, m Message) error {
	if _, err := o.db.ExecContext(ctx,
		`INSERT INTO mail_outbox (to_addr, subject, body) VALUES (?, ?, ?)`,
		m.To, m.Subject, m.Body); err != nil {
		return err
	}
	select {
	case o.wake <- struct{}{}:
	default:
	}
	return nil
}

func (o *Outbox) run() {
	defer close(o.done)
	for {
		o.drain()
		timer := time.NewTimer(o.nextDelay())
		select {
		case <-o.ctx.Done():
			timer.Stop()
			return
		case <-o.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// nextDelay sleeps until the earliest retry, capped at the idle poll interval.
func (o *Outbox) nextDelay() time.Duration {
	var due sql.NullInt64
	if err := o.db.QueryRowContext(o.ctx, `SELECT MIN(next_attempt_at) FROM mail_outbox`).Scan(&due); err != nil || !due.Valid {
		return outboxPollEvery
	}
	d := time.Until(time.Unix(due.Int64, 0))
	if d < 100*time.Millisecond {
		return 100 * time.Millisecond
	}
	if d > outboxPollEvery {
		return outboxPollEvery
	}
	return d
}

type queuedMail struct {
	id        int64
	to        string
	subject   string
	body      string
	attempts  int
	createdAt int64
}

func (o *Outbox) drain() {
	rows, err := o.db.QueryContext(o.ctx,
		`SELECT id, to_addr, subject, body, attempts, created_at FROM mail_outbox
		 WHERE next_attempt_at <= unixepoch() ORDER BY id LIMIT ?`, outboxBatch)
	if err != nil {
		if o.ctx.Err() == nil {
			o.log.Error("read mail outbox", "err", err)
		}
		return
	}
	var pending []queuedMail
	for rows.Next() {
		var m queuedMail
		if err := rows.Scan(&m.id, &m.to, &m.subject, &m.body, &m.attempts, &m.createdAt); err != nil {
			o.log.Error("scan mail outbox", "err", err)
			break
		}
		pending = append(pending, m)
	}
	_ = rows.Close()

	for _, m := range pending {
		if o.ctx.Err() != nil {
			return
		}
		if err := o.deliver(m); err != nil {
			o.record(m, err)
			o.fail(m, err)
			continue
		}
		o.record(m, nil)
		if _, err := o.db.ExecContext(o.ctx, `DELETE FROM mail_outbox WHERE id = ?`, m.id); err != nil {
			o.log.Error("delete sent mail", "id", m.id, "err", err)
		}
	}
}

func (o *Outbox) deliver(m queuedMail) (err error) {
	defer func() {
		if r := recover(); r != nil {
			o.log.Error("mailer panic", "to", m.to, "subject", m.subject, "panic", r)
			err = sql.ErrConnDone
		}
	}()
	ctx, cancel := context.WithTimeout(o.ctx, outboxSendLimit)
	defer cancel()
	return o.next.Send(ctx, Message{To: m.to, Subject: m.subject, Body: m.body})
}

func (o *Outbox) fail(m queuedMail, err error) {
	attempts := m.attempts + 1
	// A bad address would otherwise retry forever; keep it visible for a month.
	if attempts >= outboxMaxTries && time.Since(time.Unix(m.createdAt, 0)) > outboxGiveUpAfter {
		_, _ = o.db.ExecContext(o.ctx, `DELETE FROM mail_outbox WHERE id = ?`, m.id)
		o.log.Error("mail delivery failed for 30 days; dropping", "to", m.to, "subject", m.subject, "err", err)
		return
	}
	// Keep the row and retry with a capped delay instead of deleting it: a mail
	// outage must not silently lose sign-in links, and admins can see the backlog.
	delay := o.retryBase << min(attempts-1, 6)
	if delay > time.Hour {
		delay = time.Hour
	}
	if _, dbErr := o.db.ExecContext(o.ctx,
		`UPDATE mail_outbox SET attempts = ?, next_attempt_at = ?, last_error = ? WHERE id = ?`,
		attempts, time.Now().Add(delay).Unix(), err.Error(), m.id); dbErr != nil {
		o.log.Error("reschedule mail", "id", m.id, "err", dbErr)
	}
	if attempts >= outboxMaxTries {
		o.log.Error("mail delivery keeps failing", "to", m.to, "subject", m.subject, "attempt", attempts, "err", err)
		return
	}
	o.log.Warn("mail delivery failed; retrying", "to", m.to, "attempt", attempts, "err", err)
}

// Failed counts messages that exhausted the normal retry budget. They keep
// retrying hourly so they go out once SMTP recovers.
func (o *Outbox) Failed(ctx context.Context) (int64, error) {
	var n int64
	err := o.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM mail_outbox WHERE attempts >= ?`, outboxMaxTries).Scan(&n)
	return n, err
}

func (o *Outbox) record(m queuedMail, err error) {
	a := Attempt{At: time.Now(), To: m.to, Subject: m.subject, OK: err == nil, Attempt: m.attempts + 1}
	if err != nil {
		a.Error = err.Error()
	}
	o.mu.Lock()
	o.recent = append(o.recent, a)
	if len(o.recent) > outboxRecentKeep {
		o.recent = append([]Attempt(nil), o.recent[len(o.recent)-outboxRecentKeep:]...)
	}
	o.mu.Unlock()
}

// Recent returns the latest delivery attempts since this process started, newest first.
func (o *Outbox) Recent() []Attempt {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := make([]Attempt, len(o.recent))
	for i, a := range o.recent {
		out[len(o.recent)-1-i] = a
	}
	return out
}

// Queue lists messages still waiting to go out, oldest first.
func (o *Outbox) Queue(ctx context.Context, limit int) ([]Queued, error) {
	rows, err := o.db.QueryContext(ctx,
		`SELECT id, to_addr, subject, attempts, last_error, next_attempt_at, created_at
		 FROM mail_outbox ORDER BY id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Queued
	for rows.Next() {
		var q Queued
		var next, created int64
		if err := rows.Scan(&q.ID, &q.To, &q.Subject, &q.Attempts, &q.LastError, &next, &created); err != nil {
			return nil, err
		}
		q.NextAttemptAt, q.CreatedAt = time.Unix(next, 0), time.Unix(created, 0)
		out = append(out, q)
	}
	return out, rows.Err()
}

// RetryNow makes every queued message due immediately and wakes the worker.
func (o *Outbox) RetryNow(ctx context.Context) (int64, error) {
	res, err := o.db.ExecContext(ctx, `UPDATE mail_outbox SET next_attempt_at = unixepoch() WHERE next_attempt_at > unixepoch()`)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	select {
	case o.wake <- struct{}{}:
	default:
	}
	return n, nil
}

// Close stops the worker. Queued rows stay in the database for the next start.
func (o *Outbox) Close() {
	o.cancel()
	select {
	case <-o.done:
	case <-time.After(outboxSendLimit + time.Second):
		o.log.Warn("mail outbox worker did not stop in time")
	}
}
