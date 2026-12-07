package service_test

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"wada-feedback/internal/service"
)

var codeRe = regexp.MustCompile(`code on the sign-in page: (\d{6})`)

func lastCode(t *testing.T, fm *fakeMail) string {
	t.Helper()
	fm.mu.Lock()
	defer fm.mu.Unlock()
	m := codeRe.FindStringSubmatch(fm.sent[len(fm.sent)-1].Body)
	if m == nil {
		t.Fatalf("no code in: %s", fm.sent[len(fm.sent)-1].Body)
	}
	return m[1]
}

func wrongCode(code string) string {
	if code == "000000" {
		return "111111"
	}
	return "000000"
}

func TestSignInWithCode(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	intent, err := svc.RequestLink(ctx, "Lan@Example.com", "/", "en")
	if err != nil {
		t.Fatal(err)
	}
	code := lastCode(t, fm)

	// Another browser (different intent) cannot use the code.
	if _, _, _, err := svc.VerifyCode(ctx, "lan@example.com", code, "other-intent"); !errors.Is(err, service.ErrInvalidCode) {
		t.Fatalf("foreign intent: %v", err)
	}
	if _, _, _, err := svc.VerifyCode(ctx, "lan@example.com", "12ab56", intent); !errors.Is(err, service.ErrInvalidCode) {
		t.Fatalf("non-digits: %v", err)
	}
	tok, u, isNew, err := svc.VerifyCode(ctx, "lan@example.com", code[:3]+" "+code[3:], intent)
	if err != nil || tok == "" || !isNew || u.Email != "lan@example.com" {
		t.Fatalf("verify: tok=%q u=%+v new=%v err=%v", tok, u, isNew, err)
	}
	// One use only, and it also consumes the link.
	if _, _, _, err := svc.VerifyCode(ctx, "lan@example.com", code, intent); !errors.Is(err, service.ErrInvalidCode) {
		t.Fatalf("reuse: %v", err)
	}
	if _, _, _, err := svc.VerifyLink(ctx, fm.lastToken(t), intent); err == nil {
		t.Fatal("link must be spent once the code is used")
	}
}

func TestSignInCodeGuessLimits(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	intent, _ := svc.RequestLink(ctx, "lan@example.com", "/", "en")
	code := lastCode(t, fm)
	for i := 0; i < 5; i++ {
		if _, _, _, err := svc.VerifyCode(ctx, "lan@example.com", wrongCode(code), intent); !errors.Is(err, service.ErrInvalidCode) {
			t.Fatalf("guess %d: %v", i, err)
		}
	}
	// Out of tries: even the right code no longer works...
	if _, _, _, err := svc.VerifyCode(ctx, "lan@example.com", code, intent); !errors.Is(err, service.ErrInvalidCode) {
		t.Fatalf("after 5 wrong: %v", err)
	}
	// ...but the link still does.
	if _, _, _, err := svc.VerifyLink(ctx, fm.lastToken(t), intent); err != nil {
		t.Fatalf("link after locked code: %v", err)
	}

	// Across fresh requests the email is capped at 20 wrong guesses a day.
	locked := false
	for round := 0; round < 6 && !locked; round++ {
		intent, _ := svc.RequestLink(ctx, "lan@example.com", "/", "en")
		code := lastCode(t, fm)
		for i := 0; i < 5; i++ {
			_, _, _, err := svc.VerifyCode(ctx, "lan@example.com", wrongCode(code), intent)
			if errors.Is(err, service.ErrCodeLocked) {
				locked = true
				break
			}
		}
	}
	if !locked {
		t.Fatal("expected the per-email cap to lock codes")
	}
	intent, _ = svc.RequestLink(ctx, "lan@example.com", "/", "en")
	if _, _, _, err := svc.VerifyCode(ctx, "lan@example.com", lastCode(t, fm), intent); !errors.Is(err, service.ErrCodeLocked) {
		t.Fatalf("locked email accepted a code: %v", err)
	}
	if _, _, _, err := svc.VerifyLink(ctx, fm.lastToken(t), intent); err != nil {
		t.Fatalf("link must still work when codes are locked: %v", err)
	}
}
