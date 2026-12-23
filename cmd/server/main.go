// Command server runs the First Paycheck Planner web app.
//
// Configuration comes from the environment: PORT (default 8080), which is
// what Cloud Run sets. Logs are JSON on stdout with Cloud Logging field
// names; they never include query strings (which hold user numbers).
package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/nborkert/seaLevel/internal/web"
)

func main() {
	log := newLogger()
	if err := run(log); err != nil {
		log.Error("server stopped", slog.String("err", err.Error()))
		os.Exit(1)
	}
}

func newLogger() *slog.Logger { return slog.New(newHandler(os.Stdout)) }

// newHandler writes JSON logs with Cloud Logging field names.
func newHandler(w io.Writer) slog.Handler {
	return slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: slog.LevelInfo,
		// Cloud Logging understands "severity" and "message".
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 {
				switch a.Key {
				case slog.LevelKey:
					a.Key = "severity"
				case slog.MessageKey:
					a.Key = "message"
				}
			}
			return a
		},
	})
}

// port returns $PORT if it is a valid TCP port, otherwise 8080.
func port() string {
	p := os.Getenv("PORT")
	if n, err := strconv.Atoi(p); err == nil && n > 0 && n < 65536 {
		return p
	}
	return "8080"
}

func run(log *slog.Logger) error {
	app, err := web.New(web.Options{Logger: log})
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              net.JoinHostPort("", port()),
		Handler:           app.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", slog.String("addr", srv.Addr))
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}

	// Cloud Run sends SIGTERM and allows 10 seconds before SIGKILL.
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	log.Info("shutdown complete")
	return nil
}
