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
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/history"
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
	refiner, err := newRefiner(ctx, cfg, log)
	if err != nil {
		return err
	}
	wx := weather.NewOpenMeteo()
	advisors := []advisor.Advisor{
		inputcheck.New(st, refiner),
		pestwatch.New(st, refiner, wx, log),
		sellsmart.New(st, refiner),
	}
	hist, err := history.Open(cfg.HistoryFile)
	if err != nil {
		return err
	}
	handler, err := newHandler(cfg, st, advisors, refiner, log, hist, wx)
	if err != nil {
		return err
	}
	return serve(ctx, cfg.Port, handler, log)
}

// newRefiner connects Gemini when a key is configured; without one, advice is rule-based.
func newRefiner(ctx context.Context, cfg config.Config, log *slog.Logger) (advisor.Refiner, error) {
	r := advisor.Refiner{Timeout: aiTimeout, Log: log}
	if cfg.GeminiAPIKey == "" {
		log.Warn("GEMINI_API_KEY not set: using rule-based advice only")
		return r, nil
	}
	g, err := ai.NewGemini(ctx, cfg.GeminiAPIKey, cfg.GeminiModel)
	if err != nil {
		return r, err
	}
	r.Client = g
	return r, nil
}

// newHandler builds the web app and mounts the phone channel on it.
func newHandler(cfg config.Config, st *store.Store, advisors []advisor.Advisor, refiner advisor.Refiner, log *slog.Logger,
	hist history.Store, wx weather.Provider) (http.Handler, error) {
	if cfg.TwilioAuthToken == "" || cfg.PublicURL == "" {
		log.Warn("TWILIO_AUTH_TOKEN or PUBLIC_URL not set: phone calls will be rejected")
	}
	phone := voice.New(voice.Options{Advisors: advisors, Store: st, AI: refiner.Client, AuthToken: cfg.TwilioAuthToken,
		PublicURL: cfg.PublicURL, AgentPhone: cfg.AgentPhone, Log: log, KeyFallback: cfg.VoiceKeyFallback})
	opts := web.Options{Store: st, Advisors: advisors, Log: log, AgentPhone: cfg.AgentPhone, Routes: []web.Registrar{phone},
		History: hist, Weather: wx, AI: refiner.Client}
	if cfg.CallBackEnabled() {
		opts.CallBacker = voice.NewTwilioCaller(cfg.TwilioSID, cfg.TwilioAuthToken, cfg.TwilioNumber, phone.IncomingURL())
	}
	srv, err := web.NewServer(opts)
	if err != nil {
		return nil, err
	}
	return srv.Handler(), nil
}

// serve runs the HTTP server until ctx is cancelled, then shuts down gracefully.
func serve(ctx context.Context, port string, handler http.Handler, log *slog.Logger) error {
	httpSrv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "port", port)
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
