// Package loop implements Ankent's autonomous execution loop.
//
// Each iteration observes pending tasks, executes them through the runtime,
// and records the outcome. The loop can run a single tick (useful for tests)
// or repeat on an interval until cancelled.
package loop

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/satoshiinu/ankent/internal/runtime"
)

// Loop repeatedly observes pending tasks and executes them through the
// runtime.
type Loop struct {
	rt       *runtime.Runtime
	log      *slog.Logger
	interval time.Duration
	mu       sync.Mutex
	running  bool
	stop     chan struct{}
}

// NewLoop creates a loop bound to the runtime. A zero or negative interval
// means Run will not auto-tick; use Tick directly instead.
func NewLoop(rt *runtime.Runtime, interval time.Duration) *Loop {
	return &Loop{
		rt:       rt,
		log:      slog.Default(),
		interval: interval,
		stop:     make(chan struct{}),
	}
}

// Tick performs a single iteration: list pending tasks and execute each one
// through the runtime. Returns the number of tasks executed.
func (l *Loop) Tick(ctx context.Context) (int, error) {
	pending, err := l.rt.ListPending()
	if err != nil {
		return 0, fmt.Errorf("list pending: %w", err)
	}

	executed := 0
	for _, task := range pending {
		if ctx.Err() != nil {
			return executed, ctx.Err()
		}
		_, err := l.rt.RunTask(ctx, task)
		if err != nil {
			l.log.Error("task execution failed", "id", task.ID, "error", err)
		} else {
			l.log.Info("task executed", "id", task.ID, "type", task.Type)
			executed++
		}
	}
	return executed, nil
}

// Run starts the loop, ticking every interval until ctx is cancelled. It
// blocks until ctx is done or Stop is called.
func (l *Loop) Run(ctx context.Context) error {
	l.mu.Lock()
	if l.running {
		l.mu.Unlock()
		return fmt.Errorf("loop already running")
	}
	l.running = true
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.running = false
		l.mu.Unlock()
	}()

	if l.interval <= 0 {
		// No auto-tick: run a single iteration and return.
		_, err := l.Tick(ctx)
		return err
	}

	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()

	// Run an immediate first tick.
	if _, err := l.Tick(ctx); err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.stop:
			return nil
		case <-ticker.C:
			if _, err := l.Tick(ctx); err != nil {
				l.log.Error("tick failed", "error", err)
			}
		}
	}
}

// Stop requests the loop to stop after the current tick finishes.
func (l *Loop) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	select {
	case <-l.stop:
	default:
		close(l.stop)
	}
}
