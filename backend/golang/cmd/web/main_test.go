package main

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/romanthekat/planning-poker/internal/poker"
)

func TestShutdownClosesUpgradedConnections(t *testing.T) {
	discard := log.New(io.Discard, "", 0)
	var errorLog strings.Builder
	hub := poker.NewHub(log.New(&errorLog, "", 0), discard)
	registered := make(chan struct{})
	readerDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept: %v", err)
			return
		}
		hub.AddConnection(1, 1, conn)
		go func() {
			hub.ReadLoop(conn)
			close(readerDone)
		}()
		close(registered)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	client, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseNow()
	select {
	case <-registered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	done := make(chan error, 1)
	go func() { done <- shutdown(ctx, srv.Config, hub) }()
	_, _, err = client.Read(ctx)
	if websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Errorf("client read = %v, want a going-away close frame", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	select {
	case <-readerDone:
		if errorLog.Len() != 0 {
			t.Errorf("unexpected error on shutdown: %s", errorLog.String())
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
