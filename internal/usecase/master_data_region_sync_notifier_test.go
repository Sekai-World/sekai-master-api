package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"sekai-master-api/internal/domain/masterdata"
)

type recordingRegionNotifier struct {
	mu      sync.Mutex
	regions []string
	panics  bool
}

// RegionSynced records region, or "region(state)" when the run did not write
// data.
func (notifier *recordingRegionNotifier) RegionSynced(region string, wroteData bool) {
	if !wroteData {
		region += "(state)"
	}
	notifier.mu.Lock()
	notifier.regions = append(notifier.regions, region)
	notifier.mu.Unlock()
	if notifier.panics {
		panic("notifier boom")
	}
}

func (notifier *recordingRegionNotifier) notified() []string {
	notifier.mu.Lock()
	defer notifier.mu.Unlock()
	regions := slices.Clone(notifier.regions)
	slices.Sort(regions)
	return regions
}

// successSaveFailingStatusStore fails saving the success status of one region.
type successSaveFailingStatusStore struct {
	*fakeSyncStatusStore
	failRegion string
}

func (store *successSaveFailingStatusStore) Save(ctx context.Context, status masterdata.SyncStatus) error {
	if status.Region == store.failRegion && strings.EqualFold(status.Status, "success") {
		return errors.New("status store unavailable")
	}
	return store.fakeSyncStatusStore.Save(ctx, status)
}

// storeFailingSyncCache fails writing one region, after the run started.
type storeFailingSyncCache struct {
	*fakeSyncCache
	failRegion string
}

func (cache *storeFailingSyncCache) StoreRegion(ctx context.Context, region string, payload map[string]any) error {
	if region == cache.failRegion {
		return errors.New("store write failed")
	}
	return cache.fakeSyncCache.StoreRegion(ctx, region, payload)
}

// The notifier (the edge cache purger) hears about a region whenever its
// answers may have changed: after any run that passed the running status,
// whatever the outcome, and after a skip that follows a non-success latest
// status. Only a clean skip after success stays silent, and a failing
// notifier never fails the sync.
func TestRegionSyncNotifierCalledWhenAnswersMayHaveChanged(t *testing.T) {
	sources := []masterdata.Source{
		{Region: "jp", Owner: "owner", Repo: "repo", Ref: "main", Path: "data"},
		{Region: "en", Owner: "owner", Repo: "repo-en", Ref: "main", Path: "data"},
	}
	status := func(region, state, commit string) masterdata.SyncStatus {
		return masterdata.SyncStatus{Region: region, Status: state, FileCount: 1, SourceCommit: commit, LastSyncedAt: time.Now().UTC().Add(-time.Hour), UpdatedAt: time.Now().UTC().Add(-time.Hour)}
	}
	payload := map[string]map[string]any{
		"jp": {"cards.json": []any{map[string]any{"id": 1}}},
		"en": {"cards.json": []any{map[string]any{"id": 2}}},
	}
	changed := map[string]string{"jp": "new", "en": "new"}
	unchanged := map[string]string{"jp": "same", "en": "same"}

	for _, tc := range []struct {
		name          string
		latest        []masterdata.SyncStatus
		success       []masterdata.SyncStatus
		resolved      map[string]string
		loadErr       map[string]error
		storeFailIn   string
		hasRegionData bool
		failSuccessIn string
		panics        bool
		wantErr       bool
		wantLoads     int
		want          []string
	}{
		{name: "both regions changed", resolved: changed, wantLoads: 2, want: []string{"en", "jp"}},
		{name: "load failure before any store write", resolved: changed, loadErr: map[string]error{"en": errors.New("boom")}, wantErr: true, wantLoads: 2, want: []string{"en(state)", "jp"}},
		{
			name:          "rate-limit fallback writes no data",
			latest:        []masterdata.SyncStatus{status("jp", "success", "old"), status("en", "success", "old")},
			resolved:      changed,
			loadErr:       map[string]error{"jp": errors.New("api rate limit exceeded")},
			hasRegionData: true,
			wantLoads:     2,
			want:          []string{"en", "jp(state)"},
		},
		{name: "store write failure", resolved: changed, storeFailIn: "jp", wantErr: true, wantLoads: 2, want: []string{"en", "jp"}},
		{name: "success status not saved", resolved: changed, failSuccessIn: "jp", wantErr: true, wantLoads: 2, want: []string{"en", "jp"}},
		{
			name:          "clean skip after success",
			latest:        []masterdata.SyncStatus{status("jp", "success", "same"), status("en", "success", "same")},
			resolved:      unchanged,
			hasRegionData: true,
			want:          nil,
		},
		{
			name:          "skip after a failed latest status",
			latest:        []masterdata.SyncStatus{status("jp", "failed", "same"), status("en", "success", "same")},
			success:       []masterdata.SyncStatus{status("jp", "success", "same")},
			resolved:      unchanged,
			hasRegionData: true,
			want:          []string{"jp"},
		},
		{name: "panicking notifier does not fail the sync", resolved: changed, panics: true, wantLoads: 2, want: []string{"en", "jp"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loader := &fakeSyncLoader{resolvedByZone: tc.resolved, payloadByZone: payload, loadErrByZone: tc.loadErr}
			fakeStore := newFakeSyncStatusStore(tc.latest)
			for _, item := range tc.latest {
				if item.Status == "success" {
					fakeStore.successByZone[item.Region] = item
				}
			}
			for _, item := range tc.success {
				fakeStore.successByZone[item.Region] = item
			}
			var statusStore MasterDataSyncStatusStore = fakeStore
			if tc.failSuccessIn != "" {
				statusStore = &successSaveFailingStatusStore{fakeSyncStatusStore: fakeStore, failRegion: tc.failSuccessIn}
			}
			var cache MasterDataCache = &fakeSyncCache{hasRegionData: tc.hasRegionData}
			if tc.storeFailIn != "" {
				cache = &storeFailingSyncCache{fakeSyncCache: &fakeSyncCache{hasRegionData: tc.hasRegionData}, failRegion: tc.storeFailIn}
			}
			notifier := &recordingRegionNotifier{panics: tc.panics}
			syncUsecase := NewMasterDataSyncUsecase(sources, loader, cache, statusStore, nil, 2)
			syncUsecase.SetRegionSyncNotifier(notifier)

			err := syncUsecase.SyncAll(context.Background())
			if (err != nil) != tc.wantErr {
				t.Fatalf("SyncAll() error = %v, want error %v", err, tc.wantErr)
			}
			if loader.loadCalls != tc.wantLoads {
				t.Fatalf("loads = %d, want %d", loader.loadCalls, tc.wantLoads)
			}
			if got := notifier.notified(); !slices.Equal(got, tc.want) {
				t.Fatalf("notified regions = %v, want %v", got, tc.want)
			}
			if tc.panics {
				for _, region := range []string{"jp", "en"} {
					if latest, ok := fakeStore.latest(region); !ok || latest.Status != "success" {
						t.Fatalf("region %s status = %#v, want success despite the notifier", region, latest)
					}
				}
			}
		})
	}
}

// A changed commit whose versions manifest is unchanged keeps the stored
// data: it notifies only when derived data was rebuilt.
func TestRegionSyncNotifierOnManifestSkip(t *testing.T) {
	manifest := map[string]any{"dataVersion": "20260802"}
	for _, tc := range []struct {
		name    string
		rebuild bool
		want    []string
	}{
		{"clean manifest skip", false, nil},
		{"derived data rebuilt", true, []string{"jp"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newManifestSyncTestFixture(t, manifestSyncTestOptions{
				previousCommit: "old-commit",
				resolvedCommit: "new-commit",
				remoteManifest: manifest,
				archivePayload: manifestPayload(manifest, "from-archive"),
				storedManifest: manifest,
				cacheReady:     true,
			})
			var cache MasterDataCache = fixture.cache
			if tc.rebuild {
				cache = &derivedDataVersionSyncCache{fakeVersionSyncCache: fixture.cache}
			}
			notifier := &recordingRegionNotifier{}
			syncUsecase := NewMasterDataSyncUsecase([]masterdata.Source{fixture.source}, fixture.loader, cache, fixture.statusStore, nil, 1)
			syncUsecase.SetRegionSyncNotifier(notifier)

			if err := syncUsecase.SyncAll(context.Background()); err != nil {
				t.Fatalf("SyncAll() error = %v", err)
			}
			if fixture.loader.loadCalls != 0 {
				t.Fatalf("loads = %d, want the manifest skip", fixture.loader.loadCalls)
			}
			if got := notifier.notified(); !slices.Equal(got, tc.want) {
				t.Fatalf("notified regions = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRegionSyncNotifierNilIsDisabled(t *testing.T) {
	source := masterdata.Source{Region: "jp", Owner: "owner", Repo: "repo", Ref: "main", Path: "data"}
	loader := &fakeSyncLoader{resolvedByZone: map[string]string{"jp": "new"}}
	syncUsecase := NewMasterDataSyncUsecase([]masterdata.Source{source}, loader, &fakeSyncCache{}, newFakeSyncStatusStore(nil), nil, 1)
	syncUsecase.SetRegionSyncNotifier(nil)
	if err := syncUsecase.SyncAll(context.Background()); err != nil {
		t.Fatalf("SyncAll() error = %v", err)
	}
}
