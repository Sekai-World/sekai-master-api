package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"sekai-master-api/internal/domain/masterdata"
)

// pollTestLoader adds per-region resolve failures to fakeSyncLoader.
type pollTestLoader struct {
	*fakeSyncLoader
	resolveErrByZone map[string]error
}

func (loader *pollTestLoader) ResolveRegionVersion(ctx context.Context, source masterdata.Source) (string, error) {
	if err := loader.resolveErrByZone[source.Region]; err != nil {
		loader.mu.Lock()
		loader.resolveCalls++
		loader.mu.Unlock()
		return "", err
	}
	return loader.fakeSyncLoader.ResolveRegionVersion(ctx, source)
}

type pollFixture struct {
	usecase   *MasterDataSyncUsecase
	loader    *pollTestLoader
	status    *fakeSyncStatusStore
	publisher *fakeSyncEventPublisher
}

func pollSources() []masterdata.Source {
	return []masterdata.Source{
		{Region: "jp", Owner: "owner", Repo: "repo-jp", Ref: "main", Path: "data"},
		{Region: "en", Owner: "owner", Repo: "repo-en", Ref: "main", Path: "data"},
	}
}

func pollStatus(region, status, commit string) masterdata.SyncStatus {
	return masterdata.SyncStatus{
		Region:       region,
		Status:       status,
		FileCount:    1,
		LastSyncedAt: time.Now().UTC().Add(-time.Hour),
		SourceCommit: commit,
		UpdatedAt:    time.Now().UTC().Add(-time.Hour),
	}
}

func newPollFixture(resolved map[string]string, seed []masterdata.SyncStatus) *pollFixture {
	loader := &pollTestLoader{
		fakeSyncLoader: &fakeSyncLoader{
			resolvedByZone: resolved,
			payloadByZone: map[string]map[string]any{
				"jp": {"cards.json": []any{map[string]any{"id": 1}}},
				"en": {"cards.json": []any{map[string]any{"id": 2}}},
			},
		},
		resolveErrByZone: map[string]error{},
	}
	status := newFakeSyncStatusStore(seed)
	publisher := &fakeSyncEventPublisher{}
	usecase := NewMasterDataSyncUsecase(pollSources(), loader, &fakeSyncCache{hasRegionData: true}, status, publisher, 1)
	return &pollFixture{usecase: usecase, loader: loader, status: status, publisher: publisher}
}

func TestPollUpstreamDoesNothingWhenCommitsUnchanged(t *testing.T) {
	fixture := newPollFixture(
		map[string]string{"jp": "jp-1", "en": "en-1"},
		[]masterdata.SyncStatus{pollStatus("jp", "success", "jp-1"), pollStatus("en", "SUCCESS", " en-1 ")},
	)

	fixture.usecase.PollUpstream(context.Background())

	if fixture.loader.loadCalls != 0 {
		t.Fatalf("loadCalls = %d, want 0", fixture.loader.loadCalls)
	}
	if fixture.loader.resolveCalls != 2 {
		t.Fatalf("resolveCalls = %d, want 2 (one lookup per region, no sync lookups)", fixture.loader.resolveCalls)
	}
	if fixture.status.saveCount() != 0 {
		t.Fatalf("saveCount = %d, want 0", fixture.status.saveCount())
	}
	if events := fixture.publisher.listEvents(); len(events) != 0 {
		t.Fatalf("published %d events, want 0: %+v", len(events), events)
	}
}

func TestPollUpstreamSyncsOnlyChangedRegion(t *testing.T) {
	fixture := newPollFixture(
		map[string]string{"jp": "jp-1", "en": "en-2"},
		[]masterdata.SyncStatus{pollStatus("jp", "success", "jp-1"), pollStatus("en", "success", "en-1")},
	)

	fixture.usecase.PollUpstream(context.Background())

	if fixture.loader.loadCalls != 1 {
		t.Fatalf("loadCalls = %d, want 1", fixture.loader.loadCalls)
	}
	if got := fixture.status.savedByRegion("jp"); len(got) != 0 {
		t.Fatalf("jp status written for an unchanged region: %+v", got)
	}
	latest, ok := fixture.status.latest("en")
	if !ok || latest.Status != "success" || latest.SourceCommit != "en-2" {
		t.Fatalf("en latest = %+v (found=%t), want success at en-2", latest, ok)
	}
}

func TestPollUpstreamSyncsWhenLatestStatusIsNotSuccess(t *testing.T) {
	for _, status := range []string{"failed", "pending", "running"} {
		t.Run(status, func(t *testing.T) {
			fixture := newPollFixture(
				map[string]string{"jp": "jp-1", "en": "en-1"},
				[]masterdata.SyncStatus{pollStatus("jp", status, "jp-1"), pollStatus("en", "success", "en-1")},
			)

			fixture.usecase.PollUpstream(context.Background())

			if fixture.loader.loadCalls != 1 {
				t.Fatalf("loadCalls = %d, want 1", fixture.loader.loadCalls)
			}
			latest, _ := fixture.status.latest("jp")
			if latest.Status != "success" {
				t.Fatalf("jp latest status = %q, want success", latest.Status)
			}
			if got := fixture.status.savedByRegion("en"); len(got) != 0 {
				t.Fatalf("en status written for an unchanged region: %+v", got)
			}
		})
	}
}

func TestPollUpstreamSyncsRegionWithoutStatus(t *testing.T) {
	fixture := newPollFixture(
		map[string]string{"jp": "jp-1", "en": "en-1"},
		[]masterdata.SyncStatus{pollStatus("jp", "success", "jp-1")},
	)

	fixture.usecase.PollUpstream(context.Background())

	if fixture.loader.loadCalls != 1 {
		t.Fatalf("loadCalls = %d, want 1", fixture.loader.loadCalls)
	}
	if _, ok := fixture.status.latest("en"); !ok {
		t.Fatalf("expected en status saved")
	}
}

func TestPollUpstreamSkipsRegionWhenCommitLookupFails(t *testing.T) {
	fixture := newPollFixture(
		map[string]string{"en": "en-2"},
		[]masterdata.SyncStatus{pollStatus("jp", "success", "jp-1"), pollStatus("en", "success", "en-1")},
	)
	fixture.loader.resolveErrByZone["jp"] = errors.New("github unavailable")

	fixture.usecase.PollUpstream(context.Background())

	if fixture.loader.loadCalls != 1 {
		t.Fatalf("loadCalls = %d, want 1 (only en)", fixture.loader.loadCalls)
	}
	if got := fixture.status.savedByRegion("jp"); len(got) != 0 {
		t.Fatalf("jp status written after a failed commit lookup: %+v", got)
	}
	if latest, _ := fixture.status.latest("en"); latest.SourceCommit != "en-2" {
		t.Fatalf("en commit = %q, want en-2", latest.SourceCommit)
	}
}

func TestPollUpstreamStopsWhenSyncAlreadyRunning(t *testing.T) {
	fixture := newPollFixture(
		map[string]string{"jp": "jp-2", "en": "en-2"},
		[]masterdata.SyncStatus{pollStatus("jp", "success", "jp-1"), pollStatus("en", "success", "en-1")},
	)
	fixture.usecase.syncRunning.Store(true)

	fixture.usecase.PollUpstream(context.Background())

	if fixture.loader.loadCalls != 0 || fixture.status.saveCount() != 0 {
		t.Fatalf("loadCalls=%d saveCount=%d, want 0 and 0", fixture.loader.loadCalls, fixture.status.saveCount())
	}
	if fixture.loader.resolveCalls != 1 {
		t.Fatalf("resolveCalls = %d, want 1 (pass stops at the first region)", fixture.loader.resolveCalls)
	}
}

func TestPollUpstreamStopsWhenLeaseHeldElsewhere(t *testing.T) {
	fixture := newPollFixture(
		map[string]string{"jp": "jp-2", "en": "en-2"},
		[]masterdata.SyncStatus{pollStatus("jp", "success", "jp-1"), pollStatus("en", "success", "en-1")},
	)
	fixture.usecase.SetLeaseCoordinator(&fakeLeaseCoordinator{acquireErr: masterdata.ErrSyncLeaseHeld}, time.Second)

	fixture.usecase.PollUpstream(context.Background())

	if fixture.loader.loadCalls != 0 || fixture.status.saveCount() != 0 {
		t.Fatalf("loadCalls=%d saveCount=%d, want 0 and 0", fixture.loader.loadCalls, fixture.status.saveCount())
	}
	if fixture.loader.resolveCalls != 1 {
		t.Fatalf("resolveCalls = %d, want 1 (pass stops at the first region)", fixture.loader.resolveCalls)
	}
}

func TestPollUpstreamStopsWhenAdmissionClosed(t *testing.T) {
	fixture := newPollFixture(
		map[string]string{"jp": "jp-2", "en": "en-2"},
		[]masterdata.SyncStatus{pollStatus("jp", "success", "jp-1"), pollStatus("en", "success", "en-1")},
	)
	fixture.usecase.CloseAdmission()

	fixture.usecase.PollUpstream(context.Background())

	if fixture.loader.resolveCalls != 1 || fixture.loader.loadCalls != 0 {
		t.Fatalf("resolveCalls=%d loadCalls=%d, want 1 and 0", fixture.loader.resolveCalls, fixture.loader.loadCalls)
	}
}

func TestPollUpstreamContinuesAfterRegionSyncFailure(t *testing.T) {
	fixture := newPollFixture(
		map[string]string{"jp": "jp-2", "en": "en-2"},
		[]masterdata.SyncStatus{pollStatus("jp", "success", "jp-1"), pollStatus("en", "success", "en-1")},
	)
	fixture.loader.loadErrByZone = map[string]error{"jp": errors.New("archive download failed")}

	fixture.usecase.PollUpstream(context.Background())

	if fixture.loader.loadCalls != 2 {
		t.Fatalf("loadCalls = %d, want 2 (failure of jp must not stop en)", fixture.loader.loadCalls)
	}
	if latest, _ := fixture.status.latest("en"); latest.SourceCommit != "en-2" || latest.Status != "success" {
		t.Fatalf("en latest = %+v, want success at en-2", latest)
	}
}

func TestPollUpstreamIsNoopWithoutResolverOrStatusStore(t *testing.T) {
	loader := &fakeSyncLoader{}
	usecase := NewMasterDataSyncUsecase(pollSources(), loader, &fakeSyncCache{}, nil, nil, 1)
	usecase.PollUpstream(context.Background())
	if loader.resolveCalls != 0 {
		t.Fatalf("resolveCalls = %d, want 0 without a status store", loader.resolveCalls)
	}

	noResolver := NewMasterDataSyncUsecase(pollSources(), timedLoaderWithoutResolver{}, &fakeSyncCache{}, newFakeSyncStatusStore(nil), nil, 1)
	if noResolver.canPollUpstream() {
		t.Fatalf("canPollUpstream = true for a loader without ResolveRegionVersion")
	}
	noResolver.PollUpstream(context.Background())
}

type timedLoaderWithoutResolver struct{}

func (timedLoaderWithoutResolver) LoadRegion(context.Context, masterdata.Source) (map[string]any, error) {
	return map[string]any{}, nil
}

func TestRunPollLoopWaitsIntervalPlusJitterBetweenPasses(t *testing.T) {
	fixture := newPollFixture(map[string]string{}, nil)
	var delays []time.Duration
	var limits []time.Duration
	passes := 0

	wait := func(_ context.Context, delay time.Duration) bool {
		delays = append(delays, delay)
		return len(delays) <= 3
	}
	jitter := func(limit time.Duration) time.Duration {
		limits = append(limits, limit)
		return 7 * time.Second
	}
	pass := func(context.Context) { passes++ }

	fixture.usecase.runPollLoop(context.Background(), 100*time.Second, wait, jitter, pass)

	if passes != 3 {
		t.Fatalf("passes = %d, want 3", passes)
	}
	if len(delays) != 4 {
		t.Fatalf("waits = %d, want 4", len(delays))
	}
	for _, delay := range delays {
		if delay != 107*time.Second {
			t.Fatalf("delay = %s, want 1m47s", delay)
		}
	}
	for _, limit := range limits {
		if limit != 10*time.Second {
			t.Fatalf("jitter limit = %s, want 10s", limit)
		}
	}
}

func TestRunPollLoopDoesNotRunWhenDisabledOrInactive(t *testing.T) {
	waited := false
	wait := func(context.Context, time.Duration) bool { waited = true; return false }
	jitter := func(time.Duration) time.Duration { return 0 }
	pass := func(context.Context) { t.Fatalf("pass ran") }

	fixture := newPollFixture(map[string]string{}, nil)
	fixture.usecase.runPollLoop(context.Background(), 0, wait, jitter, pass)

	inactive := NewMasterDataSyncUsecase(pollSources(), timedLoaderWithoutResolver{}, &fakeSyncCache{}, newFakeSyncStatusStore(nil), nil, 1)
	inactive.runPollLoop(context.Background(), time.Minute, wait, jitter, pass)

	if waited {
		t.Fatalf("loop waited although polling is disabled or inactive")
	}
}

func TestRunPollLoopReturnsWhenContextCancelled(t *testing.T) {
	fixture := newPollFixture(map[string]string{}, nil)

	// Cancelled while waiting for the first pass.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		fixture.usecase.RunPollLoop(ctx, time.Hour)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("RunPollLoop did not return after cancellation")
	}

	// Already cancelled before the call.
	cancelled, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		fixture.usecase.RunPollLoop(cancelled, time.Hour)
	}()
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatalf("RunPollLoop did not return for a cancelled context")
	}
}

func TestRandomPollJitterStaysBelowLimit(t *testing.T) {
	if got := randomPollJitter(0); got != 0 {
		t.Fatalf("jitter(0) = %s, want 0", got)
	}
	limit := 10 * time.Second
	for range 1000 {
		if got := randomPollJitter(limit); got < 0 || got >= limit {
			t.Fatalf("jitter = %s, want in [0, %s)", got, limit)
		}
	}
}
