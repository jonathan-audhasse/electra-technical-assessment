package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"loadmanagement/internal/bootstrap"
)

// Api holds the HTTP server.
type Api struct {
	server *http.Server
}

// NewApi creates the HTTP server.
func NewApi(app *bootstrap.App) *Api {
	return &Api{server: &http.Server{
		Addr:         fmt.Sprintf(":%d", app.Config.ApiPort),
		Handler:      NewRouter(app.Applications),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}}
}

// Serve serves the API until SIGINT/SIGTERM, then shuts down gracefully.
func (api *Api) Serve() error {
	errCh := make(chan error, 1)
	go func() {
		log.Printf("listening on %s", api.server.Addr)
		if err := api.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errCh:
		return err
	case sig := <-quit:
		log.Printf("received %s, shutting down", sig)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := api.server.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown failed: error=%s", err)
		return err
	}
	log.Println("server stopped")
	return nil
}
