package usecase

import (
	"context"
	"reflect"
	"testing"
)

type recordKeyCheckingCache struct {
	fakeCurrentEventCache

	calls int
}

func (cache *recordKeyCheckingCache) ExistingRecordKeys(_ context.Context, regions []string, _ string, _ []string) (map[string]map[string]struct{}, error) {
	cache.calls++
	// Answers an unrequested region and omits a requested one.
	return map[string]map[string]struct{}{
		regions[0]: {"1": {}},
		"other":    {"1": {}},
	}, nil
}

func TestExistingRecordKeysUsesStoreChecker(t *testing.T) {
	cache := &recordKeyCheckingCache{}
	syncUsecase := NewMasterDataSyncUsecase(nil, nil, cache, nil, nil, 1)

	got, err := syncUsecase.ExistingRecordKeys(context.Background(), []string{"jp", "en"}, "musics", []string{"1", "2"})
	if err != nil {
		t.Fatalf("ExistingRecordKeys: %v", err)
	}
	want := map[string]map[string]struct{}{"jp": {"1": {}}, "en": {}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExistingRecordKeys = %v, want %v", got, want)
	}
	if cache.calls != 1 {
		t.Fatalf("expected one store call, got %d", cache.calls)
	}
}

func TestExistingRecordKeysFallsBackToRecordReads(t *testing.T) {
	cache := &fakeCurrentEventCache{events: []map[string]any{{"id": float64(1)}, {"id": float64(3)}}}
	syncUsecase := NewMasterDataSyncUsecase(nil, nil, cache, nil, nil, 1)

	got, err := syncUsecase.ExistingRecordKeys(context.Background(), []string{"jp", "en"}, "events", []string{"1", "2", "3"})
	if err != nil {
		t.Fatalf("ExistingRecordKeys: %v", err)
	}
	want := map[string]map[string]struct{}{
		"jp": {"1": {}, "3": {}},
		"en": {"1": {}, "3": {}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExistingRecordKeys = %v, want %v", got, want)
	}

	empty, err := syncUsecase.ExistingRecordKeys(context.Background(), []string{"jp"}, "events", nil)
	if err != nil || !reflect.DeepEqual(empty, map[string]map[string]struct{}{"jp": {}}) {
		t.Fatalf("ExistingRecordKeys without keys = %v %v", empty, err)
	}
}
