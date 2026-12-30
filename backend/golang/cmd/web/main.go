package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/romanthekat/planning-poker/internal/poker"
	"github.com/romanthekat/planning-poker/internal/storage/memory"
	httptransport "github.com/romanthekat/planning-poker/internal/transport/http"
)

func main() {
	addr := flag.String("addr", ":10080", "HTTP network address")
	flag.Parse()

	infoLog := log.New(os.Stdout, "INFO\t", log.Ldate|log.Ltime)
	errorLog := log.New(os.Stderr, "ERROR\t", log.Ldate|log.Ltime|log.Lshortfile)

	store := memory.NewStore()
	hub := poker.NewHub(errorLog, infoLog)
	sessionService := poker.NewSessionService(store, hub, errorLog, infoLog)

	app := httptransport.NewApplication(sessionService, errorLog, infoLog)

	srv := &http.Server{
		Addr:     *addr,
		ErrorLog: errorLog,
		Handler:  app.Routes(),
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	infoLog.Printf("Starting HTTP server on %s", *addr)
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()

	select {
	case err := <-serveErr:
		errorLog.Fatal(err)
	case <-ctx.Done():
		stop() // A second interrupt can stop the process immediately.
	}

	infoLog.Println("Shutting down HTTP and websocket connections")
	timeout, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := shutdown(timeout, srv, hub); err != nil {
		errorLog.Fatal(err)
	}
}

func shutdown(ctx context.Context, srv *http.Server, hub *poker.Hub) error {
	// HTTP shutdown does not wait for upgraded websocket connections.
	done := make(chan struct{})
	go func() {
		hub.Shutdown()
		close(done)
	}()
	if err := srv.Shutdown(ctx); err != nil {
		return err
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
