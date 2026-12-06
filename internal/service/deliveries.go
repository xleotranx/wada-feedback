package service

import (
	"context"

	mailer "wada-feedback/internal/mail"
	"wada-feedback/internal/webhook"
)

const deliveriesQueueLimit = 50

// Deliveries is what the admin console shows about outgoing email and webhooks.
// Recent lists cover this server process only; the mail queue is durable.
type Deliveries struct {
	MailQueue  []mailer.Queued    `json:"mailQueue"`
	MailRecent []mailer.Attempt   `json:"mailRecent"`
	Webhooks   []webhook.Delivery `json:"webhooks"`
	// False when the mailer or webhook sender keeps no log (tests, custom wiring).
	MailTracked    bool `json:"mailTracked"`
	WebhookTracked bool `json:"webhookTracked"`
}

type mailLog interface {
	Recent() []mailer.Attempt
	Queue(ctx context.Context, limit int) ([]mailer.Queued, error)
	RetryNow(ctx context.Context) (int64, error)
}

type webhookLog interface {
	Recent() []webhook.Delivery
}

func (s *Service) Deliveries(ctx context.Context, admin *User) (*Deliveries, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	out := &Deliveries{MailQueue: []mailer.Queued{}, MailRecent: []mailer.Attempt{}, Webhooks: []webhook.Delivery{}}
	if ml, ok := s.mail.(mailLog); ok {
		q, err := ml.Queue(ctx, deliveriesQueueLimit)
		if err != nil {
			return nil, err
		}
		if q != nil {
			out.MailQueue = q
		}
		out.MailRecent = ml.Recent()
		out.MailTracked = true
	}
	if wl, ok := s.opts.Webhook.(webhookLog); ok {
		out.Webhooks = wl.Recent()
		out.WebhookTracked = true
	}
	return out, nil
}

// RetryMail makes every waiting email due now. It returns how many were waiting on a backoff.
func (s *Service) RetryMail(ctx context.Context, admin *User) (int64, error) {
	if !admin.Admin() {
		return 0, ErrForbidden
	}
	ml, ok := s.mail.(mailLog)
	if !ok {
		return 0, nil
	}
	return ml.RetryNow(ctx)
}
