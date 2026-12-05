// Command server runs Kisan Saathi: the web app and the phone (Twilio) channel.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor/inputcheck"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor/pestwatch"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor/sellsmart"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/ai"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/config"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/voice"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/weather"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/web"
)

// aiTimeout leaves room inside Twilio's ~15 s webhook limit.
const aiTimeout = 6 * time.Second

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Load()
	if err != nil {
		return err
	}
	refiner := advisor.Refiner{Timeout: aiTimeout, Log: log}
	if cfg.GeminiAPIKey != "" {
		g, err := ai.NewGemini(ctx, cfg.GeminiAPIKey, cfg.GeminiModel)
		if err != nil {
			return err
		}
		refiner.Client = g
	} else {
		log.Warn("GEMINI_API_KEY not set: using rule-based advice only")
	}

	advisors := []advisor.Advisor{
		inputcheck.New(st, refiner),
		pestwatch.New(st, refiner, weather.NewOpenMeteo(), log),
		sellsmart.New(st, refiner),
	}
	if cfg.TwilioAuthToken == "" || cfg.PublicURL == "" {
		log.Warn("TWILIO_AUTH_TOKEN or PUBLIC_URL not set: phone calls will be rejected")
	}
	phone := voice.New(voice.Options{Advisors: advisors, Store: st, AI: refiner.Client, AuthToken: cfg.TwilioAuthToken,
		PublicURL: cfg.PublicURL, AgentPhone: cfg.AgentPhone, Log: log})
	opts := web.Options{Store: st, Advisors: advisors, Log: log, AgentPhone: cfg.AgentPhone, Routes: []web.Registrar{phone}}
	if cfg.CallBackEnabled() {
		opts.CallBacker = voice.NewTwilioCaller(cfg.TwilioSID, cfg.TwilioAuthToken, cfg.TwilioNumber, phone.IncomingURL())
	}
	srv, err := web.NewServer(opts)
	if err != nil {
		return err
	}

	httpSrv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "port", cfg.Port, "model", cfg.GeminiModel)
		errCh <- httpSrv.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpSrv.Shutdown(shutdownCtx)
	}
	return nil
}
