package usecase

import (
	"context"
	"reflect"
	"testing"
)

type recordKeyCheckingCache struct {
	fakeCurrentEventCache

	calls   int
	regions []string
}

func (cache *recordKeyCheckingCache) ExistingRecordKeys(_ context.Context, regions []string, _ string, _ []string) (map[string]map[string]struct{}, error) {
	cache.calls++
	cache.regions = append([]string(nil), regions...)
	// Answers an unrequested region, holds the entity in jp only, and omits
	// en, which holds no records of it.
	return map[string]map[string]struct{}{
		"jp":    {"1": {}},
		"other": {"1": {}},
	}, nil
}

func TestExistingRecordKeysUsesStoreChecker(t *testing.T) {
	cache := &recordKeyCheckingCache{}
	syncUsecase := NewMasterDataSyncUsecase(nil, nil, cache, nil, nil, 1)

	got, err := syncUsecase.ExistingRecordKeys(context.Background(), []string{" JP ", "en", "jp", ""}, "musics", []string{"1", "2"})
	if err != nil {
		t.Fatalf("ExistingRecordKeys: %v", err)
	}
	want := RecordKeyPresence{
		Keys:        map[string]map[string]struct{}{"jp": {"1": {}}, "en": {}},
		HoldsEntity: map[string]bool{"jp": true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExistingRecordKeys = %+v, want %+v", got, want)
	}
	if cache.calls != 1 || !reflect.DeepEqual(cache.regions, []string{"jp", "en"}) {
		t.Fatalf("expected one store call with normalized regions, got %d %v", cache.calls, cache.regions)
	}
}

func TestExistingRecordKeysFallsBackToRecordReads(t *testing.T) {
	cache := &fakeCurrentEventCache{events: []map[string]any{{"id": float64(1)}, {"id": float64(3)}}}
	syncUsecase := NewMasterDataSyncUsecase(nil, nil, cache, nil, nil, 1)

	got, err := syncUsecase.ExistingRecordKeys(context.Background(), []string{"jp", "EN"}, "events", []string{"1", "2", "3"})
	if err != nil {
		t.Fatalf("ExistingRecordKeys: %v", err)
	}
	// fakeCurrentEventCache cannot report entity records, so no region holds
	// the entity and no record is read.
	want := RecordKeyPresence{
		Keys:        map[string]map[string]struct{}{"jp": {}, "en": {}},
		HoldsEntity: map[string]bool{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExistingRecordKeys = %+v, want %+v", got, want)
	}
}

type entityInspectingEventCache struct {
	fakeCurrentEventCache

	holds map[string]bool
}

func (cache *entityInspectingEventCache) HasEntityRecords(_ context.Context, region string, _ string) (bool, error) {
	return cache.holds[region], nil
}

func TestExistingRecordKeysFallbackReadsRegionsHoldingTheEntity(t *testing.T) {
	cache := &entityInspectingEventCache{
		fakeCurrentEventCache: fakeCurrentEventCache{events: []map[string]any{{"id": float64(1)}, {"id": float64(3)}}},
		holds:                 map[string]bool{"jp": true},
	}
	syncUsecase := NewMasterDataSyncUsecase(nil, nil, cache, nil, nil, 1)

	got, err := syncUsecase.ExistingRecordKeys(context.Background(), []string{"jp", "en"}, "events", []string{"1", "2", "3"})
	if err != nil {
		t.Fatalf("ExistingRecordKeys: %v", err)
	}
	want := RecordKeyPresence{
		Keys:        map[string]map[string]struct{}{"jp": {"1": {}, "3": {}}, "en": {}},
		HoldsEntity: map[string]bool{"jp": true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExistingRecordKeys = %+v, want %+v", got, want)
	}
}
