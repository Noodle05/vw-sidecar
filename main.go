package main

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/lib/pq"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		slog.Error("DATABASE_URL is required")
		os.Exit(1)
	}
	if !strings.HasPrefix(databaseURL, "postgres://") && !strings.HasPrefix(databaseURL, "postgresql://") {
		slog.Error("DATABASE_URL must start with postgres:// or postgresql://")
		os.Exit(1)
	}

	internalURL := os.Getenv("VW_INTERNAL_URL")
	if internalURL == "" {
		internalURL = "http://localhost:8080/internal/notify"
	}

	slog.Info("vw-sidecar starting", "internal_url", internalURL)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	client := &http.Client{Timeout: 5 * time.Second}

	// Health check server for Kubernetes probes
	healthSrv := &http.Server{Addr: ":9090", Handler: http.HandlerFunc(healthHandler)}
	go func() {
		slog.Info("health check listening", "addr", healthSrv.Addr)
		if err := healthSrv.ListenAndServe(); err != http.ErrServerClosed {
			slog.Error("health server error", "err", err)
		}
	}()

	go func() {
		<-ctx.Done()
		slog.Info("shutting down")
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()
		healthSrv.Shutdown(shutdownCtx)
	}()

	for ctx.Err() == nil {
		if err := listen(ctx, databaseURL, internalURL, client); err != nil {
			slog.Error("listener error, reconnecting in 1s", "err", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}
}

var listenerHealthy atomic.Bool

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if !listenerHealthy.Load() {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte("not connected"))
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
}

func listen(ctx context.Context, databaseURL, internalURL string, client *http.Client) error {
	listenerHealthy.Store(false)

	// Track permanent errors to exit rather than retry
	permErr := make(chan error, 1)

	listener := pq.NewListener(databaseURL, time.Second, 10*time.Second, func(ev pq.ListenerEventType, err error) {
		if err != nil {
			slog.Error("pg listener event", "event", ev, "err", err)
			// Invalid credentials, bad config — no point retrying
			if ev == pq.ListenerEventConnectionAttemptFailed && isPermanentError(err) {
				select {
				case permErr <- err:
				default:
				}
			}
		}
	})

	if err := listener.Listen("vw_events"); err != nil {
		listener.Close()
		return fmt.Errorf("LISTEN vw_events: %w", err)
	}
	defer listener.Close()

	// Verify connectivity before logging "connected"
	if err := listener.Ping(); err != nil {
		return fmt.Errorf("startup ping failed: %w", err)
	}
	listenerHealthy.Store(true)
	slog.Info("connected to PostgreSQL, listening on vw_events")

	for {
		select {
		case err := <-permErr:
			listenerHealthy.Store(false)
			return fmt.Errorf("permanent error, not retrying: %w", err)

		case n := <-listener.Notify:
			if n == nil {
				listenerHealthy.Store(false)
				return fmt.Errorf("listener channel closed, reconnecting")
			}
			slog.Debug("notification received", "table", n.Channel)
			if err := forward(client, internalURL, n.Extra); err != nil {
				slog.Error("forward error", "err", err)
			}

		case <-time.After(30 * time.Second):
			if err := listener.Ping(); err != nil {
				listenerHealthy.Store(false)
				return fmt.Errorf("ping failed: %w", err)
			}
			slog.Debug("ping ok")

		case <-ctx.Done():
			listenerHealthy.Store(false)
			return ctx.Err()
		}
	}
}

func forward(client *http.Client, url, payload string) error {
	resp, err := client.Post(url, "application/json", bytes.NewBufferString(payload))
	if err != nil {
		return fmt.Errorf("POST %s: %w", url, err)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("POST %s returned %d", url, resp.StatusCode)
	}
	return nil
}

func isPermanentError(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "password authentication failed") ||
		strings.Contains(msg, "no pg_hba.conf entry") ||
		strings.Contains(msg, "database") && strings.Contains(msg, "does not exist") ||
		strings.Contains(msg, "role") && strings.Contains(msg, "does not exist")
}
