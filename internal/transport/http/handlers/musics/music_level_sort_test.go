package musics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/transport/http/handlers/testutil"
	"sekai-master-api/internal/usecase"
)

// projectionMusicHandlerCache serves list projections the way the store does
// and records which entities' projections were read.
type projectionMusicHandlerCache struct {
	*fakeMusicHandlerCache
	projectionEntities []string
}

func (cache *projectionMusicHandlerCache) LoadProjection(ctx context.Context, region string, entity string) (*masterdata.Projection, error) {
	cache.projectionEntities = append(cache.projectionEntities, entity)
	records, err := cache.fakeMusicHandlerCache.ListAll(ctx, region, entity)
	if err != nil {
		return nil, err
	}
	keys := make([]string, len(records))
	for position, record := range records {
		keys[position], _ = masterdata.CanonicalKeyPart(record["id"])
	}
	return masterdata.BuildProjection(entity, keys, records), nil
}

// newMusicLevelSortCache holds musics whose master and append levels tie and
// go missing in every way the level sorts order:
//
//	id  publishedAt  master  append
//	 1  1000         30      -
//	 2  3000         32      33
//	 3  2000         32      31
//	 5  4000         -       -
//	10  2000         32      31
//
// IDs 3 and 10 tie on both levels and publishedAt, so their order shows the
// ID tie-break is numeric.
func newMusicLevelSortCache() *projectionMusicHandlerCache {
	return &projectionMusicHandlerCache{fakeMusicHandlerCache: &fakeMusicHandlerCache{
		listItems: []map[string]any{
			{"id": 1, "title": "one", "publishedAt": 1000},
			{"id": 2, "title": "two", "publishedAt": 3000},
			{"id": 3, "title": "three", "publishedAt": 2000},
			{"id": 5, "title": "five", "publishedAt": 4000},
			{"id": 10, "title": "ten", "publishedAt": 2000},
		},
		listTotal: 5,
		listByEntity: map[string][]map[string]any{
			"musicdifficulties": {
				{"id": 101, "musicId": 1, "musicDifficulty": "expert", "playLevel": 26},
				{"id": 102, "musicId": 1, "musicDifficulty": "master", "playLevel": 30},
				{"id": 201, "musicId": 2, "musicDifficulty": "master", "playLevel": 32},
				{"id": 202, "musicId": 2, "musicDifficulty": "append", "playLevel": 33},
				{"id": 301, "musicId": 3, "musicDifficulty": "master", "playLevel": 32},
				{"id": 302, "musicId": 3, "musicDifficulty": "append", "playLevel": 31},
				{"id": 501, "musicId": 5, "musicDifficulty": "expert", "playLevel": 35},
				{"id": 1001, "musicId": 10, "musicDifficulty": "master", "playLevel": 32},
				{"id": 1002, "musicId": 10, "musicDifficulty": "append", "playLevel": 31},
			},
		},
	}}
}

func TestMusicListEndpointSortsByDifficultyLevel(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		query string
		want  []float64
	}{
		{query: "sort_by=masterLevel&sort_order=desc", want: []float64{2, 3, 10, 1, 5}},
		{query: "sort_by=masterLevel&sort_order=asc", want: []float64{1, 2, 3, 10, 5}},
		{query: "sort_by=masterLevel", want: []float64{1, 2, 3, 10, 5}},
		{query: "sort_by=appendLevel&sort_order=desc", want: []float64{2, 3, 10, 5, 1}},
		{query: "sort_by=appendLevel&sort_order=asc", want: []float64{3, 10, 2, 5, 1}},
	}

	for _, test := range tests {
		t.Run(test.query, func(t *testing.T) {
			cache := newMusicLevelSortCache()
			router := gin.New()
			router.GET("/api/v1/musics/:region/list", newReadyMusicHandler(cache).List)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/musics/jp/list?"+test.query, nil)
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)

			if resp.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
			}
			assertResponseItemOrder(t, resp.Body.Bytes(), test.want)
			if !slices.Equal(cache.projectionEntities, []string{"musicdifficulties"}) {
				t.Fatalf("expected one musicdifficulties projection read, got %v", cache.projectionEntities)
			}
		})
	}
}

func TestMusicListLevelSortPaginatesAfterSorting(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/api/v1/musics/:region/list", newReadyMusicHandler(newMusicLevelSortCache()).List)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/musics/jp/list?sort_by=masterLevel&sort_order=desc&page=2&page_size=2", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}
	assertResponseItemOrder(t, resp.Body.Bytes(), []float64{10, 1})
}

func TestMusicListLevelSortCombinesWithFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/api/v1/musics/:region/list", newReadyMusicHandler(newMusicLevelSortCache()).List)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/musics/jp/list?hasAppend=true&sort_by=appendLevel&sort_order=desc", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}
	assertResponseItemOrder(t, resp.Body.Bytes(), []float64{2, 3, 10})
}

func TestMusicListLevelSortReturnsErrorWhenLevelsFail(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &testutil.FailingReadCache{MasterDataCache: newMusicLevelSortCache(), FailList: "musicdifficulties"}
	statusStore := &fakeMusicHandlerStatusStore{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}}}
	handler := NewMusicHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1))
	router := gin.New()
	router.GET("/api/v1/musics/:region/list", handler.List)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/musics/jp/list?sort_by=masterLevel", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d: %s", resp.Code, resp.Body.String())
	}
	if !strings.Contains(resp.Body.String(), "MUSIC_QUERY_ERROR") {
		t.Fatalf("expected MUSIC_QUERY_ERROR, got %s", resp.Body.String())
	}
}

func TestMusicListInvalidSortByListsLevelFields(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/api/v1/musics/:region/list", newReadyMusicHandler(newMusicLevelSortCache()).List)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/musics/jp/list?sort_by=expertLevel", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", resp.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	const want = "sort_by must be one of: appendLevel, arranger, assetbundleName, composer, dancerCount, fillerSec, id, lyricist, masterLevel, pronunciation, publishedAt, selfDancerPosition, seq, title"
	if !strings.Contains(resp.Body.String(), want) {
		t.Fatalf("expected message %q, got %s", want, resp.Body.String())
	}
}
