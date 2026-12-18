package musics

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/usecase"
)

// regionLimitedMusicCache holds, per region, the musics each region stores:
// 1 and 2 everywhere, 3 only in EN/TW/KR (region-limited), 4 only in JP
// (release lag, not limited) and 5 only in EN (region-limited). ListAll
// returns the EN list in source order.
func regionLimitedMusicCache() *fakeMusicHandlerCache {
	musics := func(ids ...int) map[string]map[string]map[string]any {
		records := map[string]map[string]any{}
		for _, id := range ids {
			records[strconv.Itoa(id)] = map[string]any{"id": id}
		}
		return map[string]map[string]map[string]any{"musics": records}
	}
	return &fakeMusicHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": musics(1, 2, 4),
			"en": musics(1, 2, 3, 5),
			"tw": musics(1, 2, 3),
			"kr": musics(1, 2, 3),
		},
		listItems: []map[string]any{
			{"id": 1, "title": "alpha"},
			{"id": 3, "title": "charlie"},
			{"id": 2, "title": "bravo"},
			{"id": 5, "title": "echo"},
		},
		listTotal: 4,
	}
}

func newRegionLimitedRouter(cache *fakeMusicHandlerCache, statuses ...masterdata.SyncStatus) *gin.Engine {
	return newRegionLimitedRouterWithStatusStore(cache, &fakeMusicHandlerStatusStore{statuses: statuses})
}

func newRegionLimitedRouterWithStatusStore(cache *fakeMusicHandlerCache, statusStore *fakeMusicHandlerStatusStore) *gin.Engine {
	gin.SetMode(gin.TestMode)
	handler := NewMusicHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1))
	router := gin.New()
	router.GET("/api/v1/musics/regions/:id/availability", handler.AvailableRegionsByID)
	router.GET("/api/v1/musics/:region/list", handler.List)
	return router
}

func allRegionsSynced() []masterdata.SyncStatus {
	return []masterdata.SyncStatus{
		{Region: "jp", Status: "success"},
		{Region: "en", Status: "success"},
		{Region: "tw", Status: "success"},
		{Region: "kr", Status: "success"},
	}
}

func jpRunningOthersSynced() []masterdata.SyncStatus {
	return jpStatusOthersSynced("running")
}

func jpStatusOthersSynced(jpStatus string) []masterdata.SyncStatus {
	return []masterdata.SyncStatus{
		{Region: "jp", Status: jpStatus},
		{Region: "en", Status: "success"},
		{Region: "tw", Status: "success"},
		{Region: "kr", Status: "success"},
	}
}

// withoutJPMusics drops JP's musics, as a JP store without the entity (or
// with record_count = 0) reads.
func withoutJPMusics(cache *fakeMusicHandlerCache) *fakeMusicHandlerCache {
	delete(cache.byID["jp"], "musics")
	cache.byID["jp"]["musicartists"] = map[string]map[string]any{"1": {"id": 1}}
	return cache
}

func assertRegionLimitedNull(t *testing.T, raw map[string]any) {
	t.Helper()
	value, present := raw["regionLimited"]
	if !present || value != nil {
		t.Fatalf("expected regionLimited null, got present=%v value=%v", present, value)
	}
}

func assertNotReady(t *testing.T, router *gin.Engine, path string) {
	t.Helper()
	resp := doMusicGet(router, path)
	if resp.Code != http.StatusServiceUnavailable {
		t.Fatalf("%s: expected status 503, got %d: %s", path, resp.Code, resp.Body.String())
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body.Error.Code != "REGION_DATA_NOT_READY" {
		t.Fatalf("%s: expected REGION_DATA_NOT_READY, got %s", path, resp.Body.String())
	}
}

type musicAvailabilityBody struct {
	Regions       []string `json:"regions"`
	RegionLimited *bool    `json:"regionLimited"`
}

func decodeMusicAvailability(t *testing.T, router *gin.Engine, id string) (musicAvailabilityBody, map[string]any) {
	t.Helper()
	resp := doMusicGet(router, "/api/v1/musics/regions/"+id+"/availability")
	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}
	var body musicAvailabilityBody
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	return body, raw
}

func boolPointer(value bool) *bool {
	return &value
}

func TestMusicAvailabilityMarksOverseasOnlySongRegionLimited(t *testing.T) {
	cache := regionLimitedMusicCache()
	router := newRegionLimitedRouter(cache, allRegionsSynced()...)

	body, _ := decodeMusicAvailability(t, router, "3")
	if !reflect.DeepEqual(body.Regions, []string{"en", "kr", "tw"}) {
		t.Fatalf("expected regions [en kr tw], got %v", body.Regions)
	}
	if !reflect.DeepEqual(body.RegionLimited, boolPointer(true)) {
		t.Fatalf("expected regionLimited true, got %v", body.RegionLimited)
	}

	if len(cache.getByIDCalls) != 0 {
		t.Fatalf("expected no per-region GetByID calls, got %+v", cache.getByIDCalls)
	}
	if len(cache.existingRecordKeysCalls) != 1 {
		t.Fatalf("expected one batched existence lookup, got %+v", cache.existingRecordKeysCalls)
	}
}

func TestMusicAvailabilityJPOnlySongIsNotRegionLimited(t *testing.T) {
	router := newRegionLimitedRouter(regionLimitedMusicCache(), allRegionsSynced()...)

	body, _ := decodeMusicAvailability(t, router, "4")
	if !reflect.DeepEqual(body.Regions, []string{"jp"}) {
		t.Fatalf("expected regions [jp], got %v", body.Regions)
	}
	if !reflect.DeepEqual(body.RegionLimited, boolPointer(false)) {
		t.Fatalf("expected regionLimited false, got %v", body.RegionLimited)
	}
}

func TestMusicAvailabilityRegionLimitedIsNullWhileJPNotSynced(t *testing.T) {
	router := newRegionLimitedRouter(regionLimitedMusicCache(), jpRunningOthersSynced()...)

	body, raw := decodeMusicAvailability(t, router, "3")
	if !reflect.DeepEqual(body.Regions, []string{"en", "kr", "tw"}) {
		t.Fatalf("expected regions [en kr tw], got %v", body.Regions)
	}
	assertRegionLimitedNull(t, raw)
}

func TestMusicAvailabilityRegionLimitedIsNullWhileJPFailed(t *testing.T) {
	router := newRegionLimitedRouter(regionLimitedMusicCache(), jpStatusOthersSynced("failed")...)

	_, raw := decodeMusicAvailability(t, router, "3")
	assertRegionLimitedNull(t, raw)
}

func TestMusicAvailabilityRegionLimitedIsNullWhileJPHoldsNoMusics(t *testing.T) {
	router := newRegionLimitedRouter(withoutJPMusics(regionLimitedMusicCache()), allRegionsSynced()...)

	body, raw := decodeMusicAvailability(t, router, "1")
	if !reflect.DeepEqual(body.Regions, []string{"en", "kr", "tw"}) {
		t.Fatalf("expected regions [en kr tw], got %v", body.Regions)
	}
	assertRegionLimitedNull(t, raw)
}

func TestMusicAvailabilityUsesPreviousSuccessWhileJPResyncs(t *testing.T) {
	statusStore := &fakeMusicHandlerStatusStore{
		statuses: jpRunningOthersSynced(),
		stable:   []masterdata.SyncStatus{{Region: "jp", Status: "success"}},
	}
	router := newRegionLimitedRouterWithStatusStore(regionLimitedMusicCache(), statusStore)

	body, _ := decodeMusicAvailability(t, router, "3")
	if !reflect.DeepEqual(body.RegionLimited, boolPointer(true)) {
		t.Fatalf("expected regionLimited true from the previous JP success, got %v", body.RegionLimited)
	}
	body, _ = decodeMusicAvailability(t, router, "1")
	if !reflect.DeepEqual(body.Regions, []string{"en", "jp", "kr", "tw"}) || !reflect.DeepEqual(body.RegionLimited, boolPointer(false)) {
		t.Fatalf("expected [en jp kr tw] not limited, got %v %v", body.Regions, body.RegionLimited)
	}
}

func TestMusicAvailabilityUnknownIDIsNotRegionLimited(t *testing.T) {
	router := newRegionLimitedRouter(regionLimitedMusicCache(), allRegionsSynced()...)

	body, _ := decodeMusicAvailability(t, router, "999999")
	if body.Regions == nil || len(body.Regions) != 0 {
		t.Fatalf("expected empty regions, got %v", body.Regions)
	}
	if !reflect.DeepEqual(body.RegionLimited, boolPointer(false)) {
		t.Fatalf("expected regionLimited false, got %v", body.RegionLimited)
	}
}

type musicListRegionBody struct {
	Items []struct {
		ID               float64  `json:"id"`
		AvailableRegions []string `json:"availableRegions"`
		RegionLimited    *bool    `json:"regionLimited"`
	} `json:"items"`
	Pagination struct {
		Page       int  `json:"page"`
		PageSize   int  `json:"page_size"`
		Total      int  `json:"total"`
		TotalPages int  `json:"total_pages"`
		HasNext    bool `json:"has_next"`
	} `json:"pagination"`
}

func decodeMusicListRegions(t *testing.T, router *gin.Engine, path string) musicListRegionBody {
	t.Helper()
	resp := doMusicGet(router, path)
	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}
	var body musicListRegionBody
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	return body
}

func TestMusicListItemsCarryAvailableRegionsAndRegionLimited(t *testing.T) {
	for _, path := range []string{
		// Paged straight from the store, and through the filter path.
		"/api/v1/musics/en/list?spoiler=true",
		"/api/v1/musics/en/list",
	} {
		t.Run(path, func(t *testing.T) {
			cache := regionLimitedMusicCache()
			body := decodeMusicListRegions(t, newRegionLimitedRouter(cache, allRegionsSynced()...), path)

			want := map[float64]struct {
				regions []string
				limited bool
			}{
				1: {[]string{"en", "jp", "kr", "tw"}, false},
				3: {[]string{"en", "kr", "tw"}, true},
				2: {[]string{"en", "jp", "kr", "tw"}, false},
				5: {[]string{"en"}, true},
			}
			if len(body.Items) != len(want) {
				t.Fatalf("expected %d items, got %d", len(want), len(body.Items))
			}
			for _, item := range body.Items {
				expected := want[item.ID]
				if !reflect.DeepEqual(item.AvailableRegions, expected.regions) {
					t.Fatalf("music %v: expected availableRegions %v, got %v", item.ID, expected.regions, item.AvailableRegions)
				}
				if !reflect.DeepEqual(item.RegionLimited, boolPointer(expected.limited)) {
					t.Fatalf("music %v: expected regionLimited %v, got %v", item.ID, expected.limited, item.RegionLimited)
				}
			}

			if len(cache.existingRecordKeysCalls) != 1 {
				t.Fatalf("expected one batched existence lookup per page, got %+v", cache.existingRecordKeysCalls)
			}
			call := cache.existingRecordKeysCalls[0]
			if call.entity != "musics" || !reflect.DeepEqual(call.regions, []string{"en", "jp", "kr", "tw"}) || !reflect.DeepEqual(call.keys, []string{"1", "3", "2", "5"}) {
				t.Fatalf("unexpected existence lookup %+v", call)
			}
			// Only the requested region's page musics are read; other regions'
			// availability comes from the one existence lookup.
			for _, getByID := range cache.getByIDCalls {
				if getByID.entity == "musics" && getByID.region != "en" {
					t.Fatalf("expected no per-music GetByID in other regions, got %+v", getByID)
				}
			}
		})
	}
}

func TestMusicListRegionLimitedIsNullWhileJPNotSynced(t *testing.T) {
	for _, path := range []string{"/api/v1/musics/en/list", "/api/v1/musics/en/list?spoiler=true"} {
		t.Run(path, func(t *testing.T) {
			assertMusicListRegionLimitedNull(t, newRegionLimitedRouter(regionLimitedMusicCache(), jpRunningOthersSynced()...), path)
		})
	}
}

func TestMusicListRegionLimitedIsNullWhileJPHoldsNoMusics(t *testing.T) {
	assertMusicListRegionLimitedNull(t, newRegionLimitedRouter(withoutJPMusics(regionLimitedMusicCache()), allRegionsSynced()...), "/api/v1/musics/en/list")
}

func assertMusicListRegionLimitedNull(t *testing.T, router *gin.Engine, path string) {
	t.Helper()
	body := decodeMusicListRegions(t, router, path)
	if len(body.Items) != 4 {
		t.Fatalf("expected 4 items, got %d", len(body.Items))
	}
	for _, item := range body.Items {
		if item.RegionLimited != nil {
			t.Fatalf("music %v: expected regionLimited null, got %v", item.ID, *item.RegionLimited)
		}
		for _, region := range item.AvailableRegions {
			if region == "jp" {
				t.Fatalf("music %v: expected jp excluded while not synced, got %v", item.ID, item.AvailableRegions)
			}
		}
	}
}

func TestMusicListRegionLimitedFilterPaginatesFilteredItems(t *testing.T) {
	router := newRegionLimitedRouter(regionLimitedMusicCache(), allRegionsSynced()...)

	first := decodeMusicListRegions(t, router, "/api/v1/musics/en/list?regionLimited=true&page=1&page_size=1")
	if len(first.Items) != 1 || first.Items[0].ID != 3 {
		t.Fatalf("expected page 1 [3], got %+v", first.Items)
	}
	if first.Pagination.Total != 2 || first.Pagination.TotalPages != 2 || !first.Pagination.HasNext {
		t.Fatalf("expected total 2 over 2 pages, got %+v", first.Pagination)
	}

	second := decodeMusicListRegions(t, router, "/api/v1/musics/en/list?regionLimited=true&page=2&page_size=1")
	if len(second.Items) != 1 || second.Items[0].ID != 5 || second.Pagination.HasNext {
		t.Fatalf("expected last page [5], got %+v %+v", second.Items, second.Pagination)
	}

	notLimited := doMusicGet(router, "/api/v1/musics/en/list?regionLimited=false")
	assertResponseItemOrder(t, notLimited.Body.Bytes(), []float64{1, 2})
}

func TestMusicListRegionLimitedFilterReusesOneAvailabilityRead(t *testing.T) {
	cache := regionLimitedMusicCache()
	router := newRegionLimitedRouter(cache, allRegionsSynced()...)

	body := decodeMusicListRegions(t, router, "/api/v1/musics/en/list?regionLimited=true")
	for _, item := range body.Items {
		if !reflect.DeepEqual(item.RegionLimited, boolPointer(true)) {
			t.Fatalf("music %v on a regionLimited=true page has regionLimited %v", item.ID, item.RegionLimited)
		}
	}
	if len(cache.existingRecordKeysCalls) != 1 {
		t.Fatalf("expected one existence read for filter and items, got %+v", cache.existingRecordKeysCalls)
	}
}

func TestMusicListRegionLimitedFilterCombinesWithFiltersAndSorting(t *testing.T) {
	router := newRegionLimitedRouter(regionLimitedMusicCache(), allRegionsSynced()...)

	sorted := doMusicGet(router, "/api/v1/musics/en/list?regionLimited=true&sort_by=title&sort_order=desc")
	assertResponseItemOrder(t, sorted.Body.Bytes(), []float64{5, 3})

	named := decodeMusicListRegions(t, router, "/api/v1/musics/en/list?regionLimited=true&name=echo")
	if len(named.Items) != 1 || named.Items[0].ID != 5 || named.Pagination.Total != 1 {
		t.Fatalf("expected [5] with total 1, got %+v %+v", named.Items, named.Pagination)
	}
}

func TestMusicListRegionLimitedFilterNotReadyWhileJPNotSynced(t *testing.T) {
	router := newRegionLimitedRouter(regionLimitedMusicCache(), jpRunningOthersSynced()...)

	assertNotReady(t, router, "/api/v1/musics/en/list?regionLimited=true")
	assertNotReady(t, router, "/api/v1/musics/en/list?regionLimited=false")
}

func TestMusicListRegionLimitedFilterNotReadyWhileJPHoldsNoMusics(t *testing.T) {
	router := newRegionLimitedRouter(withoutJPMusics(regionLimitedMusicCache()), allRegionsSynced()...)

	assertNotReady(t, router, "/api/v1/musics/en/list?regionLimited=true")
	assertNotReady(t, router, "/api/v1/musics/en/list?regionLimited=false")
}

func TestMusicListInvalidRegionLimitedReturnsBadRequest(t *testing.T) {
	router := newRegionLimitedRouter(regionLimitedMusicCache(), allRegionsSynced()...)

	resp := doMusicGet(router, "/api/v1/musics/en/list?regionLimited=maybe")
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", resp.Code, resp.Body.String())
	}
}
