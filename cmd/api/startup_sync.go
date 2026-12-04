package main

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"
)

// startupSyncer is implemented by the master-data sync usecase; it lists the
// calls the startup sync sequence makes.
type startupSyncer interface {
	InterruptedRegions(ctx context.Context) ([]string, error)
	RecoverInterruptedSync(ctx context.Context) ([]string, error)
	SyncAll(ctx context.Context) error
	RunPollLoop(ctx context.Context, interval time.Duration)
}

// startupSyncOptions carries the configuration the startup sync sequence reads.
type startupSyncOptions struct {
	RecoverInterrupted  bool
	AutoSync            bool
	PollIntervalSeconds int
	RegionCount         int
}

// runStartupSync runs interrupted-sync recovery and the startup sync, then
// upstream polling. Polling follows only a startup sync attempt (successful or
// failed) and never follows cancellation of ctx.
func runStartupSync(ctx context.Context, opts startupSyncOptions, logger *zap.SugaredLogger, syncer startupSyncer) {
	if !startupSyncAttempted(ctx, opts, logger, syncer) || ctx.Err() != nil {
		return
	}

	pollInterval := time.Duration(opts.PollIntervalSeconds) * time.Second
	if pollInterval <= 0 {
		logger.Infow("master data upstream polling disabled", "poll_interval_seconds", opts.PollIntervalSeconds)
		return
	}
	logger.Infow("master data upstream polling started", "interval", pollInterval.String())
	syncer.RunPollLoop(ctx, pollInterval)
}

// startupSyncAttempted runs recovery and the startup sync. It reports whether
// upstream polling should follow.
func startupSyncAttempted(ctx context.Context, opts startupSyncOptions, logger *zap.SugaredLogger, syncer startupSyncer) bool {
	if opts.RecoverInterrupted {
		interruptedRegions, ierr := syncer.InterruptedRegions(ctx)
		if ierr != nil {
			if errors.Is(ierr, context.Canceled) {
				return false
			}
			logger.Warnw("failed to inspect interrupted master data sync status", "error", ierr)
		} else if len(interruptedRegions) > 0 {
			if opts.AutoSync {
				logger.Infow(
					"master data startup sync detected interrupted regions; full startup sync will recover them",
					"regions", interruptedRegions,
					"configured_regions", opts.RegionCount,
				)
			} else {
				logger.Infow("master data interrupted sync recovery running in background", "regions", interruptedRegions)
				if _, recoverErr := syncer.RecoverInterruptedSync(ctx); recoverErr != nil {
					if errors.Is(recoverErr, context.Canceled) {
						return false
					}
					logger.Errorw("master data interrupted sync recovery completed with errors", "error", recoverErr, "regions", interruptedRegions)
					return false
				}

				logger.Infow("master data interrupted sync recovery completed successfully", "regions", interruptedRegions)
				return false
			}
		}
	}

	if !opts.AutoSync {
		return false
	}

	logger.Infow("master data startup sync running in background", "regions", opts.RegionCount)
	if syncErr := syncer.SyncAll(ctx); syncErr != nil {
		// A lost sync lease also surfaces as context.Canceled while
		// the app keeps running; only a shutdown ends the lifecycle.
		if ctx.Err() != nil {
			return false
		}
		if !errors.Is(syncErr, context.Canceled) {
			logger.Errorw("master data startup sync completed with errors", "error", syncErr)
		} else {
			logger.Warnw("master data startup sync was interrupted", "error", syncErr)
		}
		return true
	}

	logger.Infow("master data startup sync completed successfully", "regions", opts.RegionCount)
	return true
}
