package app

import (
	"context"
	"errors"
	"net/http"
	"sync"
)

// Run serves HTTP and runs the worker until ctx is cancelled (SIGINT or SIGTERM in main), then
// shuts down gracefully: stop accepting requests, let in-flight requests finish within
// http.shutdown_timeout, stop the worker loops, close the database.
func (application *App) Run(ctx context.Context) error {
	server := &http.Server{Addr: application.config.HTTP.Addr, Handler: application.Handler,
		ReadHeaderTimeout: application.config.HTTP.ReadHeaderTimeout.Duration}
	var waitGroup sync.WaitGroup
	waitGroup.Add(1)
	go func() {
		defer waitGroup.Done()
		application.Worker.Run(ctx)
	}()
	serverErrors := make(chan error, 1)
	go func() {
		application.logger.InfoContext(ctx, "cils listening", "addr", server.Addr, "store", application.config.Store.Driver)
		serverErrors <- server.ListenAndServe()
	}()
	var runErr error
	select {
	case <-ctx.Done():
	case runErr = <-serverErrors:
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), application.config.HTTP.ShutdownTimeout.Duration)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil && runErr == nil {
		runErr = err
	}
	waitGroup.Wait()
	if errors.Is(runErr, http.ErrServerClosed) {
		runErr = nil
	}
	return errors.Join(runErr, application.Close())
}

// Close releases resources (the database connection pool).
func (application *App) Close() error {
	var closeErrors []error
	for _, closer := range application.closers {
		closeErrors = append(closeErrors, closer())
	}
	application.closers = nil
	return errors.Join(closeErrors...)
}
