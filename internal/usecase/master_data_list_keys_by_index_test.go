package usecase

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type keyReadingCache struct {
	fakeCurrentEventCache

	keys  [][]string
	index string
}

func (cache *keyReadingCache) ListKeysByIndex(_ context.Context, _, _, index string, _ [][]any) ([][]string, error) {
	cache.index = index
	return cache.keys, nil
}

type listFailingCache struct {
	fakeCurrentEventCache
}

func (cache *listFailingCache) ListAll(context.Context, string, string) ([]map[string]any, error) {
	return nil, errors.New("list failed")
}

func TestListKeysByIndexWithoutCacheReturnsNoKeys(t *testing.T) {
	syncUsecase := NewMasterDataSyncUsecase(nil, nil, nil, nil, nil, 1)

	got, err := syncUsecase.ListKeysByIndex(context.Background(), "jp", "events", "eventType", [][]any{{"marathon"}})
	if err != nil {
		t.Fatalf("ListKeysByIndex: %v", err)
	}
	if !reflect.DeepEqual(got, [][]string{nil}) {
		t.Fatalf("ListKeysByIndex = %#v, want one nil entry", got)
	}
}

func TestListKeysByIndexUsesStoreReader(t *testing.T) {
	cache := &keyReadingCache{keys: [][]string{{"7"}}}
	syncUsecase := NewMasterDataSyncUsecase(nil, nil, cache, nil, nil, 1)

	got, err := syncUsecase.ListKeysByIndex(context.Background(), "jp", "events", "eventType", [][]any{{"marathon"}})
	if err != nil {
		t.Fatalf("ListKeysByIndex: %v", err)
	}
	if !reflect.DeepEqual(got, [][]string{{"7"}}) || cache.index != "eventType" {
		t.Fatalf("ListKeysByIndex = %#v via index %q, want the store's keys", got, cache.index)
	}
}

func TestListKeysByIndexFallsBackToRecordReads(t *testing.T) {
	cache := &fakeCurrentEventCache{events: []map[string]any{
		{"id": float64(1), "eventType": "marathon"},
		{"id": float64(2), "eventType": "cheerful_carnival"},
		{"id": float64(3), "eventType": "marathon"},
	}}
	syncUsecase := NewMasterDataSyncUsecase(nil, nil, cache, nil, nil, 1)

	got, err := syncUsecase.ListKeysByIndex(context.Background(), "jp", "events", "eventType", [][]any{{"marathon"}, {"world_bloom"}, {nil}})
	if err != nil {
		t.Fatalf("ListKeysByIndex: %v", err)
	}
	want := [][]string{{"1", "3"}, {}, nil}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListKeysByIndex = %#v, want %#v", got, want)
	}
}

func TestListKeysByIndexReturnsRecordReadError(t *testing.T) {
	syncUsecase := NewMasterDataSyncUsecase(nil, nil, &listFailingCache{}, nil, nil, 1)

	if _, err := syncUsecase.ListKeysByIndex(context.Background(), "jp", "events", "eventType", [][]any{{"marathon"}}); err == nil {
		t.Fatal("expected the record read error")
	}
}
