package main

import (
	"bytes"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lib/pq"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	internalURL := os.Getenv("VW_INTERNAL_URL")
	if internalURL == "" {
		internalURL = "http://localhost:8080/internal/notify"
	}

	log.Printf("vw-sidecar starting: forwarding vw_events to %s", internalURL)

	client := &http.Client{Timeout: 5 * time.Second}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		log.Println("shutting down")
		os.Exit(0)
	}()

	for {
		if err := listen(databaseURL, internalURL, client); err != nil {
			log.Printf("listener error, reconnecting in 1s: %v", err)
			time.Sleep(time.Second)
		}
	}
}

func listen(databaseURL, internalURL string, client *http.Client) error {
	listener := pq.NewListener(databaseURL, time.Second, 10*time.Second, func(ev pq.ListenerEventType, err error) {
		if err != nil {
			log.Printf("pg listener event [%d]: %v", ev, err)
		}
	})

	if err := listener.Listen("vw_events"); err != nil {
		listener.Close()
		return fmt.Errorf("LISTEN vw_events: %w", err)
	}
	defer listener.Close()

	log.Println("connected to PostgreSQL, listening on vw_events")

	for {
		select {
		case n := <-listener.Notify:
			if n == nil {
				return fmt.Errorf("listener channel closed, reconnecting")
			}
			log.Printf("notify: table=%s payload=%s", n.Channel, n.Extra)
			if err := forward(client, internalURL, n.Extra); err != nil {
				log.Printf("forward error: %v", err)
				// Don't fail on transient HTTP errors — the next notification will still work
			}

		case <-time.After(30 * time.Second):
			log.Println("ping")
			if err := listener.Ping(); err != nil {
				return fmt.Errorf("ping failed: %w", err)
			}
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
