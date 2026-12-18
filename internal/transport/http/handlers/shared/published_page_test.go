package shared

import (
	"context"
	"reflect"
	"testing"
	"time"

	"sekai-master-api/internal/usecase"
)

// publishedPageCache holds full event records, readable by ID and listed in
// stored order.
type publishedPageCache struct {
	records []map[string]any
}

func (cache *publishedPageCache) StoreRegion(_ context.Context, _ string, _ map[string]any) error {
	return nil
}

func (cache *publishedPageCache) GetByID(_ context.Context, _ string, _ string, id string) (map[string]any, bool, error) {
	for _, record := range cache.records {
		if NormalizeAnyID(record["id"]) == id {
			return record, true, nil
		}
	}
	return nil, false, nil
}

func (cache *publishedPageCache) ListAll(_ context.Context, _ string, _ string) ([]map[string]any, error) {
	return cache.records, nil
}

func (cache *publishedPageCache) ListByPage(_ context.Context, _ string, _ string, _ int, _ int) ([]map[string]any, int, error) {
	return cache.records, len(cache.records), nil
}

func TestPublishedRecordsPageMatchesPagingTheFilteredRecords(t *testing.T) {
	past := time.Now().Add(-time.Hour).UnixMilli()
	future := time.Now().Add(time.Hour).UnixMilli()
	cache := &publishedPageCache{records: []map[string]any{
		{"id": 1, "name": "one", "startAt": past, "rankingRewards": []any{"full"}},
		{"id": 2, "name": "two", "startAt": future},
		{"id": 3, "name": "three", "startAt": past},
		{"id": 4, "name": "four", "startAt": past},
	}}
	masterDataSync := usecase.NewMasterDataSyncUsecase(nil, nil, cache, nil, nil, 1)

	for _, page := range []int{1, 2, 3} {
		records, pagination, err := PublishedRecordsPage(context.Background(), masterDataSync, "jp", "events", page, 2)
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		wantRecords, wantPagination := PaginateItems(FilterSpoilerItems(cache.records, time.Now().UTC()), page, 2)
		if !reflect.DeepEqual(records, wantRecords) {
			t.Fatalf("page %d: expected records %v, got %v", page, wantRecords, records)
		}
		if !reflect.DeepEqual(pagination, wantPagination) {
			t.Fatalf("page %d: expected pagination %v, got %v", page, wantPagination, pagination)
		}
	}
}
