package testutil

import (
	"context"
	"errors"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/usecase"
)

// ErrReadFailed is the error FailingReadCache returns for a failed read.
var ErrReadFailed = errors.New("store read failed")

// FailingReadCache wraps a fake master-data cache and fails every read of
// FailEntity, and the list reads (ListAll, ListByIndex, ListKeysByIndex,
// LoadProjection) of FailList. Other reads go to the wrapped cache. Batch,
// index, projection, key and entity reads the wrapped cache lacks are
// answered the way the usecase answers them for such a cache, so wrapping
// changes no read path.
type FailingReadCache struct {
	usecase.MasterDataCache
	FailEntity string
	FailList   string
}

func (cache *FailingReadCache) fails(entity string) bool {
	return entity != "" && entity == cache.FailEntity
}

func (cache *FailingReadCache) failsList(entity string) bool {
	return cache.fails(entity) || (entity != "" && entity == cache.FailList)
}

// inner reads the wrapped cache through a usecase, which falls back for the
// optional reads the cache does not implement.
func (cache *FailingReadCache) inner() *usecase.MasterDataSyncUsecase {
	return usecase.NewMasterDataSyncUsecase(nil, nil, cache.MasterDataCache, nil, nil, 1)
}

func (cache *FailingReadCache) GetByID(ctx context.Context, region string, entity string, id string) (map[string]any, bool, error) {
	if cache.fails(entity) {
		return nil, false, ErrReadFailed
	}
	return cache.MasterDataCache.GetByID(ctx, region, entity, id)
}

func (cache *FailingReadCache) ListAll(ctx context.Context, region string, entity string) ([]map[string]any, error) {
	if cache.failsList(entity) {
		return nil, ErrReadFailed
	}
	return cache.MasterDataCache.ListAll(ctx, region, entity)
}

func (cache *FailingReadCache) GetByIDs(ctx context.Context, region string, entity string, ids []string) ([]map[string]any, error) {
	if cache.fails(entity) {
		return nil, ErrReadFailed
	}
	return cache.inner().GetByIDs(ctx, region, entity, ids)
}

func (cache *FailingReadCache) GetByCompositeKeys(ctx context.Context, region string, entity string, keys []map[string]any) ([]map[string]any, error) {
	if cache.fails(entity) {
		return nil, ErrReadFailed
	}
	return cache.inner().GetByCompositeKeys(ctx, region, entity, keys)
}

func (cache *FailingReadCache) ListByIndex(ctx context.Context, region string, entity string, index string, lookups [][]any) ([][]map[string]any, error) {
	if cache.failsList(entity) {
		return nil, ErrReadFailed
	}
	return cache.inner().ListByIndex(ctx, region, entity, index, lookups)
}

func (cache *FailingReadCache) ListKeysByIndex(ctx context.Context, region, entity, index string, lookups [][]any) ([][]string, error) {
	if cache.failsList(entity) {
		return nil, ErrReadFailed
	}
	return cache.inner().ListKeysByIndex(ctx, region, entity, index, lookups)
}

func (cache *FailingReadCache) LoadProjection(ctx context.Context, region string, entity string) (*masterdata.Projection, error) {
	if cache.failsList(masterdata.ProjectionEntity(entity)) {
		return nil, ErrReadFailed
	}
	return cache.inner().LoadProjection(ctx, region, entity)
}

func (cache *FailingReadCache) HasEntityRecords(ctx context.Context, region string, entity string) (bool, error) {
	return cache.inner().HasEntityRecords(ctx, region, entity)
}

func (cache *FailingReadCache) ExistingRecordKeys(ctx context.Context, regions []string, entity string, keys []string) (map[string]map[string]struct{}, error) {
	if cache.fails(entity) {
		return nil, ErrReadFailed
	}
	presence, err := cache.inner().ExistingRecordKeys(ctx, regions, entity, keys)
	if err != nil {
		return nil, err
	}
	found := make(map[string]map[string]struct{}, len(presence.HoldsEntity))
	for region, holds := range presence.HoldsEntity {
		if holds {
			found[region] = presence.Keys[region]
		}
	}
	return found, nil
}
