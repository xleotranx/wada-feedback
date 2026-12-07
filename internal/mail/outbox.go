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

type Attempt struct {
	At      time.Time `json:"at"`
	To      string    `json:"to"`
	Subject string    `json:"subject"`
	OK      bool      `json:"ok"`
	Error   string    `json:"error,omitempty"`
	Attempt int       `json:"attempt"`
}

type Queued struct {
	ID            int64     `json:"id"`
	To            string    `json:"to"`
	Subject       string    `json:"subject"`
	Attempts      int       `json:"attempts"`
	LastError     string    `json:"lastError,omitempty"`
	NextAttemptAt time.Time `json:"nextAttemptAt"`
	CreatedAt     time.Time `json:"createdAt"`
}

type Outbox struct {
	db        *sql.DB
	next      Mailer
	log       *slog.Logger
	retryBase time.Duration
	wake      chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	mu        sync.Mutex
	recent    []Attempt
}

func NewOutbox(db *sql.DB, next Mailer, log *slog.Logger) *Outbox { return newOutbox(db, next, log, time.Minute) }

func newOutbox(db *sql.DB, next Mailer, log *slog.Logger, retryBase time.Duration) *Outbox {
	ctx, cancel := context.WithCancel(context.Background())
	o := &Outbox{db: db, next: next, log: log, retryBase: retryBase, wake: make(chan struct{}, 1), ctx: ctx, cancel: cancel, done: make(chan struct{})}
	go o.run()
	return o
}

func (o *Outbox) Send(ctx context.Context, m Message) error { return o.SendBatch(ctx, []Message{m}) }

func (o *Outbox) SendBatch(ctx context.Context, msgs []Message) error {
	if len(msgs) == 0 {
		return nil
	}
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO mail_outbox (to_addr, subject, body) VALUES (?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, m := range msgs {
		if _, err := stmt.ExecContext(ctx, m.To, m.Subject, m.Body); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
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

func (o *Outbox) nextDelay() time.Duration {
	var due sql.NullInt64
	if err := o.db.QueryRowContext(o.ctx, `SELECT MIN(next_attempt_at) FROM mail_outbox`).Scan(&due); err != nil || !due.Valid {
		return outboxPollEvery
	}
	return min(max(time.Until(time.Unix(due.Int64, 0)), 100*time.Millisecond), outboxPollEvery)
}

type queuedMail struct {
	id                 int64
	to, subject, body  string
	attempts           int
	createdAt          int64
}

func (o *Outbox) drain() {
	rows, err := o.db.QueryContext(o.ctx, `SELECT id, to_addr, subject, body, attempts, created_at FROM mail_outbox WHERE next_attempt_at <= unixepoch() ORDER BY id LIMIT ?`, outboxBatch)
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
		err := o.deliver(m)
		o.record(m, err)
		if err != nil {
			o.fail(m, err)
			continue
		}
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
	if attempts >= outboxMaxTries && time.Since(time.Unix(m.createdAt, 0)) > outboxGiveUpAfter {
		_, _ = o.db.ExecContext(o.ctx, `DELETE FROM mail_outbox WHERE id = ?`, m.id)
		o.log.Error("mail delivery failed for 30 days; dropping", "to", m.to, "subject", m.subject, "err", err)
		return
	}
	delay := min(o.retryBase<<min(attempts-1, 6), time.Hour)
	if _, dbErr := o.db.ExecContext(o.ctx, `UPDATE mail_outbox SET attempts = ?, next_attempt_at = ?, last_error = ? WHERE id = ?`,
		attempts, time.Now().Add(delay).Unix(), err.Error(), m.id); dbErr != nil {
		o.log.Error("reschedule mail", "id", m.id, "err", dbErr)
	}
	if attempts >= outboxMaxTries {
		o.log.Error("mail delivery keeps failing", "to", m.to, "subject", m.subject, "attempt", attempts, "err", err)
	} else {
		o.log.Warn("mail delivery failed; retrying", "to", m.to, "attempt", attempts, "err", err)
	}
}

func (o *Outbox) Failed(ctx context.Context) (int64, error) {
	var n int64
	return n, o.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM mail_outbox WHERE attempts >= ?`, outboxMaxTries).Scan(&n)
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

func (o *Outbox) Recent() []Attempt {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := make([]Attempt, len(o.recent))
	for i, a := range o.recent {
		out[len(o.recent)-1-i] = a
	}
	return out
}

func (o *Outbox) Queue(ctx context.Context, limit int) ([]Queued, error) {
	rows, err := o.db.QueryContext(ctx, `SELECT id, to_addr, subject, attempts, last_error, next_attempt_at, created_at FROM mail_outbox ORDER BY id LIMIT ?`, limit)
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

func (o *Outbox) Close() {
	o.cancel()
	select {
	case <-o.done:
	case <-time.After(outboxSendLimit + time.Second):
		o.log.Warn("mail outbox worker did not stop in time")
	}
}
