package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go.uber.org/zap"
)

// ErrShutdownTimeout is returned when background workers (sync, webhook, hub)
// do not stop within the graceful-shutdown deadline.
var ErrShutdownTimeout = errors.New("graceful shutdown timed out")

// syncWorkerWaiter is implemented by the master-data sync usecase so shutdown can
// wait for in-flight lifecycle-managed sync workers.
type syncWorkerWaiter interface {
	Wait()
}

// webhookShutdown is implemented by the GitHub webhook handler so shutdown can
// close the admission gate and wait for in-flight webhook-triggered syncs.
type webhookShutdown interface {
	RejectNewSubmissions()
	WaitForInflight(ctx context.Context) error
}

// eventHubCloser is implemented by the master-data event hub.
type eventHubCloser interface {
	Close()
}

// edgePurgeCloser is implemented by the edge cache purger: Close flushes a
// pending purge within ctx and stops it.
type edgePurgeCloser interface {
	Close(ctx context.Context) error
}

// edgePurgeFlushGrace caps how long shutdown waits for the edge cache purge
// flush.
const edgePurgeFlushGrace = 10 * time.Second

// closeEdgePurger flushes pending edge cache purges with a fresh context that
// ends at the shutdown deadline, or after edgePurgeFlushGrace if that comes
// first. It is fresh so that cancelling the shared deadline context once the
// HTTP drain is done cannot cut the flush short. With no budget left (the
// deadline passed, or ctx has none and is already done) the purges are
// dropped at once; the purge at the next process start covers them. A failed
// flush is logged and never fails the exit.
func closeEdgePurger(ctx context.Context, purger edgePurgeCloser, logger *zap.SugaredLogger) {
	budget := edgePurgeFlushGrace
	if deadline, ok := ctx.Deadline(); ok {
		budget = min(budget, time.Until(deadline))
	} else if ctx.Err() != nil {
		budget = 0
	}
	flushCtx, cancel := context.WithTimeout(context.Background(), max(budget, 0))
	defer cancel()
	if err := purger.Close(flushCtx); err != nil {
		logger.Errorw("edge cache purge flush did not complete; pending purges dropped", "error", err)
	}
}

// newShutdownSignalChannel returns a buffered channel subscribed to SIGTERM and
// SIGINT. The buffer allows a second signal to be observed without being dropped.
func newShutdownSignalChannel() chan os.Signal {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	return sigCh
}

// handleShutdownSignals blocks until the first SIGTERM/SIGINT. On receipt it
// starts the shutdown deadline timer (NOT at process start), publishes the
// deadline context (and its cancel func) over startedCh, then gracefully shuts
// down the HTTP server. If the deadline elapses it force-closes remaining
// connections and returns an error so the caller can surface a non-zero exit. A
// second signal (still buffered) forces an immediate close instead of being
// silently ignored; that operator-initiated force-close is not treated as a
// drain timeout error. The returned error is non-nil only when the graceful
// drain actually exceeds the first-signal deadline. The deadline context is
// owned by the caller after it is published, so the caller must cancel it once
// the worker drain is finished. drainDone is closed by the caller after the
// worker drain so the deferred cancel fallback never fires while the shared
// deadline is still required.
func handleShutdownSignals(sigCh <-chan os.Signal, server *http.Server, logger *zap.SugaredLogger, timeout time.Duration, startedCh chan<- context.Context, cancelCh chan<- context.CancelFunc, drainDone <-chan struct{}) error {
	sig, ok := <-sigCh
	if !ok {
		return nil
	}
	logger.Infow("received shutdown signal", "signal", sig.String())

	// The shutdown timer starts here, at signal receipt, so the grace period is
	// not consumed by normal runtime before a shutdown is requested. The deadline
	// context is passed separately (never stored in a struct, godre/S8242) and
	// ownership of its cancel func is transferred to the caller via cancelCh.
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), timeout)

	// Immediately defer the cancel as the safe fallback (godre/S8188): the
	// deadline timer is always released when the handler returns. The handler
	// only returns after server.Shutdown has completed and the caller has closed
	// drainDone, so this never cancels the shared deadline while the HTTP drain
	// is still active. Ownership of the cancel func is transferred to the caller
	// via cancelCh; context cancellation is idempotent, so the caller's
	// invocation and this deferred fallback together release the timer without a
	// double-cancel fault while preserving the deadlock-free order
	// (worker drain -> close drainDone -> collect results -> cancel deadline).
	defer shutdownCancel()

	// Inform the main goroutine which deadline bounds the worker drain. The
	// caller now owns shutdownCancel and must invoke it after the worker drain
	// completes.
	startedCh <- shutdownCtx
	cancelCh <- shutdownCancel

	// A second signal (still buffered) forces an immediate close instead of being
	// silently swallowed. The watcher exits when the first-signal shutdown
	// completes (watcherCancel runs as the handler returns) or when it acts on a
	// second signal, so it never lingers to consume unrelated future signals.
	watcherCtx, watcherCancel := context.WithCancel(context.Background())
	defer watcherCancel()
	go func() {
		select {
		case sig2, ok := <-sigCh:
			if ok {
				logger.Infow("received second shutdown signal; forcing immediate close", "signal", sig2.String())
				_ = server.Close()
			}
		case <-watcherCtx.Done():
		}
	}()

	if err := server.Shutdown(shutdownCtx); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			// The grace period elapsed before in-flight requests drained. Force-close
			// any remaining connections and report the drain timeout so the caller
			// can return a non-zero exit.
			logger.Errorw("http server graceful shutdown exceeded deadline; forcing close", "error", err)
			_ = server.Close()
			<-drainDone
			return fmt.Errorf("http graceful drain exceeded deadline: %w", err)
		}
		// Any other Shutdown error (e.g. forced close triggered by a second signal,
		// or an already-closed listener) is not a deadline timeout; treat it as an
		// expected force-close and do not fail the exit.
		logger.Warnw("http server forced close completed", "error", err)
		<-drainDone
		return nil
	}
	// The first-signal shutdown is complete, so the watcher no longer needs to
	// watch for a second signal. Release its context now (before blocking on the
	// caller's drain signal) so the watcher goroutine exits and the buffered
	// signal channel stays free for unrelated future signals.
	watcherCancel()
	// Block until the caller finishes the worker drain and releases the shared
	// deadline. The deferred cancelShutdown is a fallback that fires only if the
	// caller never invokes the handed-off cancel.
	<-drainDone
	return nil
}

// shutdownHTTPServer gracefully drains the HTTP server within ctx. It returns a
// non-nil error on timeout (and force-closes connections as a fallback).
func shutdownHTTPServer(ctx context.Context, server *http.Server, logger *zap.SugaredLogger) error {
	if err := server.Shutdown(ctx); err != nil {
		logger.Errorw("http server graceful shutdown failed", "error", err)
		_ = server.Close()
		return fmt.Errorf("http server shutdown: %w", err)
	}
	return nil
}

// waitForBackgroundWorkers stops accepting new webhook submissions, then waits
// for in-flight webhook-triggered syncs, the lifecycle-managed sync workers, and
// the event hub to stop, all bounded by ctx. It returns ErrShutdownTimeout if
// the deadline elapses so callers can surface a non-zero exit.
func waitForBackgroundWorkers(
	ctx context.Context,
	logger *zap.SugaredLogger,
	lifecycleWG *sync.WaitGroup,
	syncUsecase syncWorkerWaiter,
	webhook webhookShutdown,
	hub eventHubCloser,
) error {
	if webhook != nil {
		webhook.RejectNewSubmissions()
	}

	// 1) Startup lifecycle workers (migration/auto-sync/recovery).
	done := make(chan struct{})
	go func() {
		lifecycleWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		return fmt.Errorf("%w: startup workers did not finish: %v", ErrShutdownTimeout, ctx.Err())
	}

	// 2) In-flight webhook-triggered syncs (admission gate already closed).
	if webhook != nil {
		if err := webhook.WaitForInflight(ctx); err != nil {
			return fmt.Errorf("%w: %v", ErrShutdownTimeout, err)
		}
	}

	// 3) Lifecycle-managed sync workers (admin StartSync, webhook SyncRegion).
	if syncUsecase != nil {
		wgDone := make(chan struct{})
		go func() {
			syncUsecase.Wait()
			close(wgDone)
		}()
		select {
		case <-wgDone:
		case <-ctx.Done():
			return fmt.Errorf("%w: sync workers did not finish: %v", ErrShutdownTimeout, ctx.Err())
		}
	}

	// 4) Event hub is closed via the server shutdown callback; ensure it is
	//    closed (idempotent) so no SSE subscriber goroutines leak.
	if hub != nil {
		hub.Close()
	}

	return nil
}
