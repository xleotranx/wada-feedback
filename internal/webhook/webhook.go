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
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"syscall"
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

// NewHTTP builds the sender. Private, loopback, and link-local destinations are
// blocked at dial time unless allowPrivate is true, so an admin-configured URL
// cannot reach the host network or cloud metadata. Set WEBHOOK_ALLOW_PRIVATE for
// self-hosted n8n/Mattermost on localhost.
func NewHTTP(allowPrivate ...bool) *HTTP {
	allow := len(allowPrivate) > 0 && allowPrivate[0]
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	if !allow {
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil || blockedIP(ip) {
				return errors.New("webhook destination is not allowed")
			}
			return nil
		}
	}
	return &HTTP{client: &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           dialer.DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          10,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: time.Second,
		},
		// A redirect would turn the signed POST into a bodyless GET on many
		// servers (and could be used to reach an internal host). Fail instead.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func blockedIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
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

// redactURLError removes userinfo from the URL embedded in transport errors so
// credentials in a webhook URL never reach the logs.
func redactURLError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		if u, perr := url.Parse(ue.URL); perr == nil && u.User != nil {
			u.User = nil
			ue.URL = u.String()
		}
	}
	return err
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
		return fmt.Errorf("webhook request failed: %w", redactURLError(err))
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "wada-feedback-webhook/1.0")
	req.Header.Set("X-Webhook-Event", ev.Type)
	if secret != "" {
		// Bind the signature to a timestamp so captured payloads cannot be
		// replayed indefinitely. Receivers should reject old timestamps.
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		req.Header.Set("X-Webhook-Timestamp", ts)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(ts + "."))
		mac.Write(body)
		req.Header.Set("X-Webhook-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	res, err := h.client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook request failed: %w", redactURLError(err))
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", res.StatusCode)
	}
	return nil
}

// Delivery is the outcome of one webhook event, kept in memory for the admin console.
type Delivery struct {
	At       time.Time `json:"at"`
	Event    string    `json:"event"`
	Host     string    `json:"host"`
	OK       bool      `json:"ok"`
	Error    string    `json:"error,omitempty"`
	Attempts int       `json:"attempts"`
}

const recentKeep = 50

type job struct {
	targetURL string
	secret    string
	ev        Event
}

// Async dispatches webhook deliveries on a background worker goroutine.
type Async struct {
	next   Sender
	log    *slog.Logger
	ch     chan job
	wg     sync.WaitGroup
	done   chan struct{}
	mu     sync.Mutex
	closed bool

	recentMu sync.Mutex
	recent   []Delivery // newest last
}

func NewAsync(next Sender, log *slog.Logger) *Async {
	a := &Async{next: next, log: log, ch: make(chan job, 512), done: make(chan struct{})}
	a.wg.Add(1)
	go a.run()
	return a
}

func (a *Async) run() {
	defer a.wg.Done()
	defer close(a.done)
	for j := range a.ch {
		a.deliver(j)
	}
}

// deliver keeps a panicking sender from taking down the whole process.
func (a *Async) deliver(j job) {
	defer func() {
		if r := recover(); r != nil {
			a.log.Error("webhook sender panic", "event", j.ev.Type, "panic", r)
		}
	}()
	for attempt := 0; attempt < 3; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := a.next.Send(ctx, j.targetURL, j.secret, j.ev)
		cancel()
		if err == nil {
			a.record(j, attempt+1, nil)
			return
		}
		if attempt == 2 {
			a.record(j, attempt+1, err)
			a.log.Warn("webhook delivery failed", "event", j.ev.Type, "err", err)
			return
		}
		time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
	}
}

func (a *Async) record(j job, attempts int, err error) {
	d := Delivery{At: time.Now(), Event: j.ev.Type, Attempts: attempts, OK: err == nil}
	if u, perr := url.Parse(j.targetURL); perr == nil {
		d.Host = u.Host // never the path: Slack-style URLs carry the secret there
	}
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // drop the URL itself; the host is shown separately
		}
		d.Error = err.Error()
	}
	a.recentMu.Lock()
	a.recent = append(a.recent, d)
	if len(a.recent) > recentKeep {
		a.recent = append([]Delivery(nil), a.recent[len(a.recent)-recentKeep:]...)
	}
	a.recentMu.Unlock()
}

// Note records a delivery made outside the queue, such as the admin's test
// button, so it shows up next to the queued ones.
func (a *Async) Note(targetURL string, ev Event, err error) {
	a.record(job{targetURL: targetURL, ev: ev}, 1, err)
}

// Recent returns the latest webhook outcomes since this process started, newest first.
func (a *Async) Recent() []Delivery {
	a.recentMu.Lock()
	defer a.recentMu.Unlock()
	out := make([]Delivery, len(a.recent))
	for i, d := range a.recent {
		out[len(a.recent)-1-i] = d
	}
	return out
}

func (a *Async) Send(_ context.Context, targetURL, secret string, ev Event) error {
	if targetURL == "" {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return errors.New("webhook queue closed")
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
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	a.closed = true
	close(a.ch)
	a.mu.Unlock()
	select {
	case <-a.done:
	case <-time.After(5 * time.Second):
		a.log.Warn("webhook worker did not stop in time")
	}
}
