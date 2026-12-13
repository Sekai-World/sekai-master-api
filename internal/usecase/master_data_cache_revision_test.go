package usecase

import (
	"context"
	"fmt"
	"testing"
	"time"

	"sekai-master-api/internal/domain/masterdata"
)

func TestCurrentEventUntilReportsTheNextChange(t *testing.T) {
	now := time.UnixMilli(1_772_438_533_000).UTC()
	nowMillis := now.UnixMilli()
	for _, tt := range []struct {
		name      string
		events    []map[string]any
		wantID    string
		wantUntil int64
	}{
		{
			name: "current event closes before the next starts",
			events: []map[string]any{
				{"id": 1, "startAt": nowMillis - 60_000, "closedAt": nowMillis + 60_000},
				{"id": 2, "startAt": nowMillis + 120_000, "closedAt": nowMillis + 300_000},
			},
			wantID: "1", wantUntil: nowMillis + 60_001,
		},
		{
			name: "next event starts first",
			events: []map[string]any{
				{"id": 1, "startAt": nowMillis - 60_000, "closedAt": nowMillis + 600_000},
				{"id": 2, "startAt": nowMillis + 120_000, "closedAt": nowMillis + 300_000},
			},
			wantID: "1", wantUntil: nowMillis + 120_000,
		},
		{
			name:   "between events",
			events: []map[string]any{{"id": 1, "startAt": nowMillis - 600_000, "closedAt": nowMillis - 60_000}, {"id": 2, "startAt": nowMillis + 90_000, "closedAt": nowMillis + 300_000}},
			wantID: "", wantUntil: nowMillis + 90_000,
		},
		{
			name:   "no future change",
			events: []map[string]any{{"id": 1, "startAt": nowMillis - 600_000, "closedAt": nowMillis - 60_000}},
			wantID: "", wantUntil: 0,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			usecase := NewMasterDataSyncUsecase(nil, nil, &fakeCurrentEventCache{events: tt.events}, nil, nil, 1)
			record, found, until, err := usecase.CurrentEventUntil(context.Background(), "jp", now)
			if err != nil {
				t.Fatal(err)
			}
			gotID := ""
			if found {
				gotID = fmt.Sprint(record["id"])
			}
			if gotID != tt.wantID {
				t.Fatalf("current event %q, want %q", gotID, tt.wantID)
			}
			gotUntil := int64(0)
			if !until.IsZero() {
				gotUntil = until.UnixMilli()
			}
			if gotUntil != tt.wantUntil {
				t.Fatalf("until %d, want %d", gotUntil, tt.wantUntil)
			}
		})
	}
}

func TestRegionCacheRevisionFollowsTheLatestStatus(t *testing.T) {
	updatedAt := time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)
	statusStore := newFakeSyncStatusStore([]masterdata.SyncStatus{
		{Region: "jp", Status: "success", SourceCommit: "c1", UpdatedAt: updatedAt},
		{Region: "en", Status: "running", SourceCommit: "c2", UpdatedAt: updatedAt},
	})
	usecase := NewMasterDataSyncUsecase(nil, nil, nil, statusStore, nil, 1)
	ctx := context.Background()

	revision, ok, err := usecase.RegionCacheRevision(ctx, " JP ")
	if err != nil || !ok || revision != "c1@2026-09-28T12:00:00Z" {
		t.Fatalf("jp revision %q %t %v", revision, ok, err)
	}
	if _, ok, _ := usecase.RegionCacheRevision(ctx, "en"); ok {
		t.Fatal("a running sync must bypass the cache")
	}
	if _, ok, _ := usecase.RegionCacheRevision(ctx, "tw"); ok {
		t.Fatal("a region without status must bypass the cache")
	}

	// A new sync of the same commit still moves the revision.
	statusStore.byZone["jp"] = masterdata.SyncStatus{Region: "jp", Status: "success", SourceCommit: "c1", UpdatedAt: updatedAt.Add(time.Minute)}
	next, ok, _ := usecase.RegionCacheRevision(ctx, "jp")
	if !ok || next == revision {
		t.Fatalf("revision after a re-sync = %q %t, want a new value", next, ok)
	}
}

func TestAllRegionsCacheRevisionFollowsEveryRegion(t *testing.T) {
	updatedAt := time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)
	jp := masterdata.SyncStatus{Region: "jp", Status: "success", SourceCommit: "c1", UpdatedAt: updatedAt}
	en := masterdata.SyncStatus{Region: "EN", Status: "success", SourceCommit: "e1", UpdatedAt: updatedAt}
	base := "en=success:e1@2026-09-28T12:00:00Z,jp=success:c1@2026-09-28T12:00:00Z"
	withEN := func(change func(*masterdata.SyncStatus)) []masterdata.SyncStatus {
		status := en
		change(&status)
		return []masterdata.SyncStatus{jp, status}
	}
	for _, tt := range []struct {
		name     string
		region   string
		statuses []masterdata.SyncStatus
		want     string
		wantOK   bool
	}{
		{"every region synced", " JP ", []masterdata.SyncStatus{en, jp}, base, true},
		{"another region re-synced", "jp", withEN(func(status *masterdata.SyncStatus) { status.UpdatedAt = updatedAt.Add(time.Minute) }), "en=success:e1@2026-09-28T12:01:00Z,jp=success:c1@2026-09-28T12:00:00Z", true},
		{"another region failed", "jp", withEN(func(status *masterdata.SyncStatus) { status.Status = "failed" }), "en=failed:e1@2026-09-28T12:00:00Z,jp=success:c1@2026-09-28T12:00:00Z", true},
		{"another region never synced", "jp", []masterdata.SyncStatus{jp}, "jp=success:c1@2026-09-28T12:00:00Z", true},
		{"another region running", "jp", withEN(func(status *masterdata.SyncStatus) { status.Status = "running" }), "", false},
		{"requested region failed", "en", withEN(func(status *masterdata.SyncStatus) { status.Status = "failed" }), "", false},
		{"requested region without status", "tw", []masterdata.SyncStatus{jp, en}, "", false},
		{"blank region", " ", []masterdata.SyncStatus{jp}, "", false},
		{"unconfigured region left running", "jp", []masterdata.SyncStatus{jp, {Region: "kr", Status: "running", SourceCommit: "k1", UpdatedAt: updatedAt}}, "jp=success:c1@2026-09-28T12:00:00Z,kr=running:k1@2026-09-28T12:00:00Z", true},
		{"newest row failed", "jp", []masterdata.SyncStatus{{Region: "jp", Status: "failed", UpdatedAt: updatedAt.Add(time.Minute)}, jp}, "", false},
		{"older row running", "jp", []masterdata.SyncStatus{jp, {Region: "en", Status: "success", SourceCommit: "e1", UpdatedAt: updatedAt}, {Region: "en", Status: "running"}}, base, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sources := []masterdata.Source{{Region: "jp"}, {Region: "en"}}
			usecase := NewMasterDataSyncUsecase(sources, nil, nil, orderedStatusStore(tt.statuses), nil, 1)
			got, ok, err := usecase.AllRegionsCacheRevision(context.Background(), tt.region)
			if err != nil || ok != tt.wantOK || got != tt.want {
				t.Fatalf("AllRegionsCacheRevision(%q) = %q %t %v, want %q %t", tt.region, got, ok, err, tt.want, tt.wantOK)
			}
		})
	}
}

// orderedStatusStore lists its statuses in the given order, newest first like
// the repository, including several rows of one region.
type orderedStatusStore []masterdata.SyncStatus

func (orderedStatusStore) Save(context.Context, masterdata.SyncStatus) error { return nil }

func (store orderedStatusStore) List(context.Context) ([]masterdata.SyncStatus, error) {
	return store, nil
}
