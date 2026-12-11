// Package worker is the background delivery: it drives the inbox processor and the outbox
// dispatcher on a timer. Each unit of work gets its own context deadline (config
// worker.job_timeout), derived from the process context, so shutdown cancels everything.
package worker

import (
	"log/slog"
	"time"

	"github.com/jery/cils/internal/domain"
)

// Worker runs the two loops.
type Worker struct {
	inbound      domain.InboundUsecase
	outbound     domain.OutboundUsecase
	pollInterval time.Duration
	jobTimeout   time.Duration
	logger       *slog.Logger
}

// New builds the worker from config values.
func New(inbound domain.InboundUsecase, outbound domain.OutboundUsecase, pollInterval, jobTimeout time.Duration, logger *slog.Logger) *Worker {
	return &Worker{inbound: inbound, outbound: outbound, pollInterval: pollInterval, jobTimeout: jobTimeout, logger: logger}
}
