package usecase

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"time"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/logging"
)

// pollJitterFraction bounds the random delay added to every poll wait, as a
// fraction of the interval, so pods and regions do not poll in lockstep.
const pollJitterFraction = 0.1

// RunPollLoop polls the upstream sources every interval (plus up to 10%
// jitter, measured from the end of the previous pass) until ctx is cancelled.
// It does nothing when interval is not positive.
func (usecase *MasterDataSyncUsecase) RunPollLoop(ctx context.Context, interval time.Duration) {
	usecase.runPollLoop(ctx, interval, waitForPoll, randomPollJitter, usecase.PollUpstream)
}

func (usecase *MasterDataSyncUsecase) runPollLoop(
	ctx context.Context,
	interval time.Duration,
	wait func(ctx context.Context, delay time.Duration) bool,
	jitter func(limit time.Duration) time.Duration,
	pass func(ctx context.Context),
) {
	if interval <= 0 {
		return
	}
	if !usecase.canPollUpstream() {
		logging.FromContext(ctx).Infow("master data upstream polling inactive: loader cannot resolve source versions or no status store is configured")
		return
	}

	limit := time.Duration(float64(interval) * pollJitterFraction)
	for {
		if !wait(ctx, interval+jitter(limit)) {
			return
		}
		pass(ctx)
	}
}

// waitForPoll sleeps for delay and reports false when ctx ended first.
func waitForPoll(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}

func randomPollJitter(limit time.Duration) time.Duration {
	if limit <= 0 {
		return 0
	}
	return rand.N(limit)
}

func (usecase *MasterDataSyncUsecase) canPollUpstream() bool {
	if usecase.statusStore == nil {
		return false
	}
	_, ok := usecase.loader.(MasterDataSourceVersionResolver)
	return ok
}

// PollUpstream runs one poll pass. For every configured source it resolves the
// upstream commit and compares it with the region's latest persisted status;
// only a region whose commit differs, whose latest status is not success, or
// that has no status gets a non-force SyncRegion. A pass over unchanged
// regions writes no status and publishes no event. A failed commit lookup
// skips that region (never a full sync); an already-running sync, a sync lease
// held elsewhere, or a closed shutdown gate ends the pass.
func (usecase *MasterDataSyncUsecase) PollUpstream(ctx context.Context) {
	if !usecase.canPollUpstream() {
		return
	}
	resolver := usecase.loader.(MasterDataSourceVersionResolver)
	logger := logging.FromContext(ctx)

	// The statuses are re-read after every sync this pass starts: a sync can
	// take minutes, and another trigger may have updated a later region since.
	var latestByRegion map[string]masterdata.SyncStatus
	loadLatest := func() bool {
		if latestByRegion != nil {
			return true
		}
		// List returns the latest status row per region.
		statuses, err := usecase.statusStore.List(ctx)
		if err != nil {
			logger.Warnw("master data poll skipped: load sync status failed", "error", err)
			return false
		}
		latestByRegion = make(map[string]masterdata.SyncStatus, len(statuses))
		for _, status := range statuses {
			latestByRegion[strings.ToLower(strings.TrimSpace(status.Region))] = status
		}
		return true
	}

	for _, source := range usecase.sources {
		if ctx.Err() != nil {
			return
		}

		commit, resolveErr := resolver.ResolveRegionVersion(ctx, source)
		commit = strings.TrimSpace(commit)
		if resolveErr != nil || commit == "" {
			logger.Warnw("master data poll skipped region: upstream commit lookup failed", "region", source.Region, "error", resolveErr)
			continue
		}

		if !loadLatest() {
			return
		}
		latest, hasLatest := latestByRegion[strings.ToLower(strings.TrimSpace(source.Region))]
		if hasLatest && strings.EqualFold(strings.TrimSpace(latest.Status), "success") && strings.TrimSpace(latest.SourceCommit) == commit {
			continue
		}

		logger.Infow("master data poll syncing region", "region", source.Region, "upstream_commit", commit, "has_status", hasLatest, "status", latest.Status, "stored_commit", latest.SourceCommit)
		syncErr := usecase.SyncRegion(ctx, source.Region)
		latestByRegion = nil
		if syncErr != nil {
			switch {
			case errors.Is(syncErr, ErrSyncInProgress), errors.Is(syncErr, masterdata.ErrSyncLeaseHeld), errors.Is(syncErr, ErrShutdownAdmission):
				logger.Infow("master data poll pass stopped: sync unavailable", "region", source.Region, "reason", syncErr.Error())
				return
			case ctx.Err() != nil:
				return
			default:
				logger.Warnw("master data poll sync failed", "region", source.Region, "error", syncErr)
			}
		}
	}
}
