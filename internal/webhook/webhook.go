// Package webhook delivers outbound JSON webhook events asynchronously.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"
)

type PostPayload struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Response string `json:"response,omitempty"`
	Author   string `json:"author"`
	Votes    int64  `json:"votes"`
	Category string `json:"category,omitempty"`
}

type CommentPayload struct {
	ID     int64  `json:"id"`
	Body   string `json:"body"`
	Author string `json:"author"`
}

type Event struct {
	Type      string          `json:"event"`
	SiteName  string          `json:"siteName"`
	Timestamp string          `json:"timestamp"`
	URL       string          `json:"url"`
	Text      string          `json:"text"`
	Post      *PostPayload    `json:"post,omitempty"`
	Comment   *CommentPayload `json:"comment,omitempty"`
}

type Sender interface {
	Send(ctx context.Context, targetURL, secret string, ev Event) error
}

type HTTP struct {
	client *http.Client
}

func NewHTTP() *HTTP {
	return &HTTP{client: &http.Client{Timeout: 10 * time.Second}}
}

func ValidateURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("webhook URL must be an http:// or https:// URL")
	}
	return nil
}

func (h *HTTP) Send(ctx context.Context, targetURL, secret string, ev Event) error {
	if err := ValidateURL(targetURL); err != nil {
		return err
	}
	if targetURL == "" {
		return nil
	}
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "wada-feedback-webhook/1.0")
	req.Header.Set("X-Webhook-Event", ev.Type)
	if secret != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		req.Header.Set("X-Webhook-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	res, err := h.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", res.StatusCode)
	}
	return nil
}

type job struct {
	targetURL string
	secret    string
	ev        Event
}

// Async dispatches webhook deliveries on a background worker goroutine.
type Async struct {
	next Sender
	log  *slog.Logger
	ch   chan job
	wg   sync.WaitGroup
}

func NewAsync(next Sender, log *slog.Logger) *Async {
	a := &Async{next: next, log: log, ch: make(chan job, 128)}
	a.wg.Add(1)
	go a.run()
	return a
}

func (a *Async) run() {
	defer a.wg.Done()
	for j := range a.ch {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := a.next.Send(ctx, j.targetURL, j.secret, j.ev); err != nil {
			a.log.Warn("webhook delivery failed", "event", j.ev.Type, "err", err)
		}
		cancel()
	}
}

func (a *Async) Send(_ context.Context, targetURL, secret string, ev Event) error {
	if targetURL == "" {
		return nil
	}
	select {
	case a.ch <- job{targetURL: targetURL, secret: secret, ev: ev}:
		return nil
	default:
		a.log.Warn("webhook queue full, dropping", "event", ev.Type)
		return errors.New("webhook queue full")
	}
}

func (a *Async) Close() {
	close(a.ch)
	a.wg.Wait()
}
