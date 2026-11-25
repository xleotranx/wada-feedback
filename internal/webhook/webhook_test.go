package webhook_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"wada-feedback/internal/webhook"
)

func TestHTTPWebhookSignsPayload(t *testing.T) {
	var (
		gotEvent string
		gotSig   string
		gotBody  []byte
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotEvent = r.Header.Get("X-Webhook-Event")
		gotSig = r.Header.Get("X-Webhook-Signature")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	secret := "super-secret-signing-key"
	sender := webhook.NewHTTP()
	err := sender.Send(context.Background(), srv.URL, secret, webhook.Event{
		Type:     "post.created",
		SiteName: "Acme",
		Text:     "New feedback",
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotEvent != "post.created" {
		t.Fatalf("event header = %q, want post.created", gotEvent)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(gotBody)
	wantSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if gotSig != wantSig {
		t.Fatalf("signature = %q, want %q", gotSig, wantSig)
	}
}
