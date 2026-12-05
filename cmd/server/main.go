package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"wada-feedback/internal/config"
	"wada-feedback/internal/httpapi"
	"wada-feedback/internal/mail"
	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
	"wada-feedback/internal/webhook"
	"wada-feedback/web"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	var handler slog.Handler = slog.NewJSONHandler(os.Stdout, nil)
	if cfg.IsDev() {
		handler = slog.NewTextHandler(os.Stdout, nil)
	}
	log := slog.New(handler)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer st.Close()

	var delivery mail.Mailer = mail.Console{Log: log}
	if cfg.SMTPURL != "" {
		smtp, err := mail.NewSMTP(cfg.SMTPURL)
		if err != nil {
			return err
		}
		delivery = smtp
	}
	mailer := mail.NewAsync(delivery, log)
	defer mailer.Close()

	wh := webhook.NewAsync(webhook.NewHTTP(), log)
	defer wh.Close()

	uploadsDir := cfg.UploadsDir
	if uploadsDir == "" && cfg.DatabasePath != ":memory:" {
		uploadsDir = filepath.Join(filepath.Dir(cfg.DatabasePath), "uploads")
	}

	svc := service.New(st, mailer, service.Options{
		BaseURL:       cfg.BaseURL,
		SiteName:      cfg.SiteName,
		AdminEmail:    cfg.AdminEmail,
		SessionSecret: cfg.SessionSecret,
		UploadsDir:    uploadsDir,
		Webhook:       wh,
		WebhookURL:    cfg.WebhookURL,
		WebhookSecret: cfg.WebhookSecret,
		Plan:          cfg.Plan,
		UpgradeURL:    cfg.UpgradeURL,
	}, log)

	if len(os.Args) > 1 && os.Args[1] == "seed" {
		return seed(ctx, st)
	}

	router := httpapi.NewRouter(httpapi.Options{
		Service:      svc,
		DB:           st.DB,
		Log:          log,
		SecureCookie: strings.HasPrefix(cfg.BaseURL, "https://"),
		Static:       web.Dist(),
		RateLimit:    true,
		TrustProxy:   cfg.TrustProxy,
	})

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// Housekeeping: drop expired sessions and login tokens every hour.
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			if err := svc.Cleanup(ctx); err != nil && ctx.Err() == nil {
				log.Error("cleanup", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Addr, "env", cfg.Env, "base_url", cfg.BaseURL)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
	}
	return nil
}
