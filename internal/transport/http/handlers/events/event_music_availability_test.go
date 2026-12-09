package events

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/usecase"
)

// eventMusicAvailabilityCache holds event 101 in EN with musics 1, 3 and 4.
// Music 1 is in JP, EN and KR, music 3 only in EN, music 4 in no region. TW
// holds no musics; KR holds music 1 but is not successfully synced.
func eventMusicAvailabilityCache() *fakeEventHandlerCache {
	return &fakeEventHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"musics": {"1": {"id": 1}, "2": {"id": 2}},
			},
			"en": {
				"events": {"101": {"id": 101, "name": "en-event"}},
				"musics": {
					"1": {"id": 1, "title": "first", "assetbundleName": "jacket_1"},
					"3": {"id": 3, "title": "en only", "assetbundleName": "jacket_3"},
				},
			},
			"tw": {
				"events": {"101": {"id": 101}},
			},
			"kr": {
				"musics": {"1": {"id": 1}},
			},
		},
		listByEntity: map[string]map[string][]map[string]any{
			"en": {
				"eventmusics": {
					{"eventId": 101, "musicId": 1, "seq": 1},
					{"eventId": 101, "musicId": 3, "seq": 2},
					{"eventId": 101, "musicId": 4, "seq": 3},
					{"eventId": 102, "musicId": 2, "seq": 1},
				},
			},
		},
	}
}

func newEventMusicAvailabilityRouter(cache *fakeEventHandlerCache) *gin.Engine {
	gin.SetMode(gin.TestMode)
	statusStore := &fakeEventHandlerStatusStore{statuses: []masterdata.SyncStatus{
		{Region: "jp", Status: "success"},
		{Region: "en", Status: "success"},
		{Region: "tw", Status: "success"},
		{Region: "kr", Status: "failed"},
	}}
	handler := NewEventHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1))
	router := gin.New()
	router.GET("/api/v1/events/:region/:id/musics", handler.MusicsByID)
	router.GET("/api/v1/events/:region/:id/detail", handler.DetailByID)
	return router
}

func eventMusicAvailableRegions(t *testing.T, items []any) map[float64][]any {
	t.Helper()
	regionsByMusic := make(map[float64][]any, len(items))
	for _, raw := range items {
		item := raw.(map[string]any)
		regions, ok := item["availableRegions"].([]any)
		if !ok {
			t.Fatalf("expected availableRegions array on %v", item)
		}
		regionsByMusic[item["musicId"].(float64)] = regions
	}
	return regionsByMusic
}

func assertEventMusicAvailableRegions(t *testing.T, cache *fakeEventHandlerCache, items []any) {
	t.Helper()
	want := map[float64][]any{
		1: {"en", "jp"},
		3: {"en"},
		4: {},
	}
	if got := eventMusicAvailableRegions(t, items); !reflect.DeepEqual(got, want) {
		t.Fatalf("availableRegions = %v, want %v", got, want)
	}
	wantCall := fakeEventExistingRecordKeysCall{regions: []string{"en", "jp", "tw"}, entity: "musics", keys: []string{"1", "3", "4"}}
	if len(cache.existingRecordKeysCalls) != 1 || !reflect.DeepEqual(cache.existingRecordKeysCalls[0], wantCall) {
		t.Fatalf("expected one batched existence lookup %+v, got %+v", wantCall, cache.existingRecordKeysCalls)
	}
}

func TestEventMusicsByIDEndpointReturnsAvailableRegions(t *testing.T) {
	cache := eventMusicAvailabilityCache()
	router := newEventMusicAvailabilityRouter(cache)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/events/en/101/musics", nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}
	var body struct {
		Items []any `json:"items"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	assertEventMusicAvailableRegions(t, cache, body.Items)
}

func TestEventDetailByIDEndpointMusicsCarryAvailableRegions(t *testing.T) {
	cache := eventMusicAvailabilityCache()
	router := newEventMusicAvailabilityRouter(cache)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/events/en/101/detail", nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}
	var body struct {
		Musics struct {
			Items []any `json:"items"`
		} `json:"musics"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	assertEventMusicAvailableRegions(t, cache, body.Musics.Items)
}

func TestEventMusicsByIDEndpointSkipsAvailabilityLookupWithoutMusics(t *testing.T) {
	cache := eventMusicAvailabilityCache()
	cache.byID["en"]["events"]["102"] = map[string]any{"id": 102}
	cache.listByEntity["en"]["eventmusics"] = nil
	router := newEventMusicAvailabilityRouter(cache)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/events/en/102/musics", nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}
	if len(cache.existingRecordKeysCalls) != 0 {
		t.Fatalf("expected no existence lookup, got %+v", cache.existingRecordKeysCalls)
	}
}

func TestEventMusicsByIDEndpointFailsWhenAvailabilityReadFails(t *testing.T) {
	cache := eventMusicAvailabilityCache()
	cache.existingRecordKeysErr = errors.New("store down")
	router := newEventMusicAvailabilityRouter(cache)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/events/en/101/musics", nil))
	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", resp.Code, resp.Body.String())
	}
}

func TestEventDetailByIDEndpointFailsWhenAvailabilityReadFails(t *testing.T) {
	cache := eventMusicAvailabilityCache()
	cache.existingRecordKeysErr = errors.New("store down")
	router := newEventMusicAvailabilityRouter(cache)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/events/en/101/detail", nil))
	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", resp.Code, resp.Body.String())
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil || body.Error.Code != "EVENT_QUERY_ERROR" {
		t.Fatalf("expected EVENT_QUERY_ERROR, got %s", resp.Body.String())
	}
}

func TestEventMusicsByIDEndpointGivesItemsWithoutMusicIDNoRegions(t *testing.T) {
	cache := eventMusicAvailabilityCache()
	cache.listByEntity["en"]["eventmusics"] = []map[string]any{
		{"eventId": 101, "musicId": 1, "seq": 1},
		{"eventId": 101, "seq": 2},
	}
	router := newEventMusicAvailabilityRouter(cache)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/events/en/101/musics", nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}
	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Items) != 2 ||
		!reflect.DeepEqual(body.Items[0]["availableRegions"], []any{"en", "jp"}) ||
		!reflect.DeepEqual(body.Items[1]["availableRegions"], []any{}) {
		t.Fatalf("unexpected availableRegions: %v", body.Items)
	}
	if len(cache.existingRecordKeysCalls) != 1 || !reflect.DeepEqual(cache.existingRecordKeysCalls[0].keys, []string{"1"}) {
		t.Fatalf("expected one lookup for key 1 only, got %+v", cache.existingRecordKeysCalls)
	}
}

func TestEventMusicsByIDEndpointSkipsLookupWhenNoItemHasMusicID(t *testing.T) {
	cache := eventMusicAvailabilityCache()
	cache.listByEntity["en"]["eventmusics"] = []map[string]any{
		{"eventId": 101, "seq": 1},
		{"eventId": 101, "musicId": nil, "seq": 2},
	}
	router := newEventMusicAvailabilityRouter(cache)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/events/en/101/musics", nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}
	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Items) != 2 {
		t.Fatalf("expected 2 items, got %v", body.Items)
	}
	for _, item := range body.Items {
		if !reflect.DeepEqual(item["availableRegions"], []any{}) {
			t.Fatalf("expected availableRegions [], got %v", item)
		}
	}
	if len(cache.existingRecordKeysCalls) != 0 {
		t.Fatalf("expected no existence lookup, got %+v", cache.existingRecordKeysCalls)
	}
}

// failingListEventStatusStore fails every status read.
type failingListEventStatusStore struct{ fakeEventHandlerStatusStore }

func (store *failingListEventStatusStore) List(_ context.Context) ([]masterdata.SyncStatus, error) {
	return nil, errors.New("status store down")
}

// The endpoints check readiness through the same status read first, so a
// failing read is exercised on the enrichment step directly.
func TestAddEventMusicAvailableRegionsFailsWhenSyncStatusReadFails(t *testing.T) {
	cache := eventMusicAvailabilityCache()
	handler := NewEventHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, &failingListEventStatusStore{}, nil, 1))
	items := []map[string]any{{"eventId": 101, "musicId": 1}}

	if err := handler.addEventMusicAvailableRegions(context.Background(), items); err == nil {
		t.Fatal("expected the status read error")
	}
	if _, set := items[0]["availableRegions"]; set {
		t.Fatalf("expected no availableRegions on failure, got %v", items[0])
	}
	if len(cache.existingRecordKeysCalls) != 0 {
		t.Fatalf("expected no existence lookup, got %+v", cache.existingRecordKeysCalls)
	}
}

// failingMusicReadEventCache fails music record reads.
type failingMusicReadEventCache struct {
	*fakeEventHandlerCache
}

func (cache failingMusicReadEventCache) GetByID(ctx context.Context, region string, entity string, id string) (map[string]any, bool, error) {
	if entity == "musics" {
		return nil, false, errors.New("music read failed")
	}
	return cache.fakeEventHandlerCache.GetByID(ctx, region, entity, id)
}

func TestEventMusicsByIDEndpointSkipsAvailabilityWhenMusicReadFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cache := eventMusicAvailabilityCache()
	statusStore := &fakeEventHandlerStatusStore{statuses: []masterdata.SyncStatus{{Region: "en", Status: "success"}}}
	handler := NewEventHandler(usecase.NewMasterDataSyncUsecase(nil, nil, failingMusicReadEventCache{cache}, statusStore, nil, 1))
	router := gin.New()
	router.GET("/api/v1/events/:region/:id/musics", handler.MusicsByID)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/events/en/101/musics", nil))
	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", resp.Code, resp.Body.String())
	}
	if len(cache.existingRecordKeysCalls) != 0 {
		t.Fatalf("expected no existence lookup after a failed music read, got %+v", cache.existingRecordKeysCalls)
	}
}
