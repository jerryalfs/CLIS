package app

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/jery/cils/internal/config"
	"github.com/jery/cils/internal/delivery/worker"
	"github.com/jery/cils/internal/repository/eventlog"
	"github.com/jery/cils/internal/repository/hubspot"
)

// App is the wired service.
type App struct {
	config  config.Config
	logger  *slog.Logger
	Handler http.Handler
	Worker  *worker.Worker
	// HubSpot and Events are exposed for the demo and end-to-end tests.
	HubSpot *hubspot.FakeAPI
	Events  *eventlog.Publisher
	closers []func() error
}

// realClock is the production clock.
type realClock struct{}

// Now returns the wall-clock time.
func (realClock) Now() time.Time { return time.Now() }
