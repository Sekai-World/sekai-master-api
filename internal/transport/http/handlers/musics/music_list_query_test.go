package musics

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/transport/http/handlers/shared"
	"sekai-master-api/internal/transport/http/handlers/testutil"
	"sekai-master-api/internal/usecase"
)

// newMusicListQueryContext returns a request context for a GET with rawQuery
// and the recorder it answers into.
func newMusicListQueryContext(rawQuery string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/musics/jp/list?"+rawQuery, nil)
	return c, recorder
}

// musicListAnswer returns the music list's status, body, and items for
// rawQuery in region.
func musicListAnswer(t *testing.T, handler *MusicHandler, region string, rawQuery string) (int, string, []map[string]any) {
	t.Helper()
	router := gin.New()
	router.GET("/api/v1/musics/:region/list", handler.List)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/musics/"+region+"/list?page_size=100&"+rawQuery, nil))
	if recorder.Code != http.StatusOK {
		return recorder.Code, recorder.Body.String(), nil
	}
	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	return recorder.Code, recorder.Body.String(), body.Items
}

func musicIDs(records []map[string]any) []string {
	ids := make([]string, 0, len(records))
	for _, record := range records {
		ids = append(ids, shared.NormalizeAnyID(record["id"]))
	}
	return ids
}

// newMusicHandlerWithStatuses returns a handler over cache whose regions
// have statuses.
func newMusicHandlerWithStatuses(cache usecase.MasterDataCache, statuses ...masterdata.SyncStatus) *MusicHandler {
	return NewMusicHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, &fakeMusicHandlerStatusStore{statuses: statuses}, nil, 1))
}

func TestMusicParseListQueryReadsTheListParameters(t *testing.T) {
	c, recorder := newMusicListQueryContext("tag=idol&hasAppend=true&playLevel=>=30&sort_by=masterLevel&sort_order=desc")
	query, ok := ParseListQuery(c)
	if !ok || query == nil {
		t.Fatalf("expected the query to parse, got %d %s", recorder.Code, recorder.Body.String())
	}
	if !query.Sorted() || query.sort.Field != "masterLevel" || !query.sort.Descending {
		t.Fatalf("expected a descending masterLevel sort, got %+v", query.sort)
	}
	if _, ok := query.filters.Tags["idol"]; !ok || !query.filters.UseAppend || !query.filters.HasAppend || !query.filters.PlayLevel.Enabled() {
		t.Fatalf("expected the tag, append, and play level filters, got %+v", query.filters)
	}

	c, _ = newMusicListQueryContext("")
	query, ok = ParseListQuery(c)
	if !ok || query.Sorted() || query.filters.Enabled() {
		t.Fatalf("expected an empty query, got ok=%v %+v", ok, query)
	}
}

// An invalid value answers the list's own 400.
func TestMusicParseListQueryRejectsInvalidValuesAsTheList(t *testing.T) {
	handler := newReadyMusicHandler(newMusicLevelSortCache())
	for _, rawQuery := range []string{
		"hasAppend=maybe",
		"regionLimited=maybe",
		"playLevel=hard",
		"sort_order=desc",
		"sort_by=id&sort_order=up",
	} {
		c, recorder := newMusicListQueryContext(rawQuery)
		if query, ok := ParseListQuery(c); ok || query != nil {
			t.Fatalf("%s: expected a rejected query, got %+v", rawQuery, query)
		}
		listCode, listBody, _ := musicListAnswer(t, handler, "jp", rawQuery)
		if recorder.Code != http.StatusBadRequest || listCode != http.StatusBadRequest || recorder.Body.String() != listBody {
			t.Fatalf("%s: got %d %s, list %d %s", rawQuery, recorder.Code, recorder.Body.String(), listCode, listBody)
		}
	}
}

// ApplyListQuery keeps and orders the records the music list does,
// difficulty-level sorts included.
func TestMusicApplyListQueryFiltersAndSortsAsTheList(t *testing.T) {
	for _, test := range []struct {
		query string
		want  []string
	}{
		{query: "hasAppend=true&sort_by=id&sort_order=desc", want: []string{"10", "3", "2"}},
		{query: "playLevel=>=32&sort_by=id", want: []string{"2", "3", "5", "10"}},
		{query: "sort_by=masterLevel&sort_order=desc", want: []string{"2", "3", "10", "1", "5"}},
		{query: "hasAppend=false", want: []string{"1", "5"}},
	} {
		handler := newReadyMusicHandler(newMusicLevelSortCache())
		c, recorder := newMusicListQueryContext(test.query)
		query, ok := ParseListQuery(c)
		if !ok {
			t.Fatalf("%s: parse failed: %s", test.query, recorder.Body.String())
		}
		records, err := handler.masterDataSync.ListAll(c.Request.Context(), "jp", "musics")
		if err != nil {
			t.Fatalf("%s: list musics: %v", test.query, err)
		}
		records, ok = handler.ApplyListQuery(c, query, "jp", []string{"jp"}, records)
		if !ok {
			t.Fatalf("%s: apply failed: %d %s", test.query, recorder.Code, recorder.Body.String())
		}
		got := musicIDs(records)
		if !reflect.DeepEqual(got, test.want) {
			t.Fatalf("%s: got %v, want %v", test.query, got, test.want)
		}
		if _, _, listItems := musicListAnswer(t, handler, "jp", test.query); !reflect.DeepEqual(got, musicIDs(listItems)) {
			t.Fatalf("%s: got %v, list %v", test.query, got, musicIDs(listItems))
		}
	}
}

func TestMusicApplyListQueryRejectsAnUnsortableFieldAsTheList(t *testing.T) {
	handler := newReadyMusicHandler(newMusicLevelSortCache())
	c, recorder := newMusicListQueryContext("sort_by=nope")
	query, ok := ParseListQuery(c)
	if !ok {
		t.Fatalf("parse failed: %s", recorder.Body.String())
	}
	if records, ok := handler.ApplyListQuery(c, query, "jp", []string{"jp"}, []map[string]any{{"id": 1}}); ok || records != nil {
		t.Fatalf("expected the sort to be rejected, got %v", records)
	}
	listCode, listBody, _ := musicListAnswer(t, handler, "jp", "sort_by=nope")
	if recorder.Code != http.StatusBadRequest || listCode != http.StatusBadRequest || recorder.Body.String() != listBody {
		t.Fatalf("got %d %s, list %d %s", recorder.Code, recorder.Body.String(), listCode, listBody)
	}
}

// The region-limited filter needs JP, its reference region, synced.
func TestMusicApplyListQueryRegionLimitedNeedsJPSynced(t *testing.T) {
	handler := newMusicHandlerWithStatuses(regionLimitedMusicCache(), jpRunningOthersSynced()...)
	c, recorder := newMusicListQueryContext("regionLimited=true")
	query, ok := ParseListQuery(c)
	if !ok {
		t.Fatalf("parse failed: %s", recorder.Body.String())
	}
	if records, ok := handler.ApplyListQuery(c, query, "en", []string{"en", "tw", "kr"}, []map[string]any{{"id": 1}}); ok || records != nil {
		t.Fatalf("expected the filter to wait for JP, got %v", records)
	}
	if recorder.Code != http.StatusServiceUnavailable || !strings.Contains(recorder.Body.String(), `"code":"REGION_DATA_NOT_READY"`) {
		t.Fatalf("expected a 503 REGION_DATA_NOT_READY, got %d %s", recorder.Code, recorder.Body.String())
	}
}

// A filter read that fails answers 500.
func TestMusicApplyListQueryFailsWhenAFilterReadFails(t *testing.T) {
	for _, test := range []struct {
		name  string
		cache usecase.MasterDataCache
		query string
	}{
		{name: "append lookup", cache: &testutil.FailingReadCache{MasterDataCache: newMusicLevelSortCache(), FailList: "musicdifficulties"}, query: "hasAppend=true"},
		{name: "region availability", cache: &testutil.FailingReadCache{MasterDataCache: regionLimitedMusicCache(), FailEntity: "musics"}, query: "regionLimited=true"},
	} {
		handler := newMusicHandlerWithStatuses(test.cache, allRegionsSynced()...)
		c, recorder := newMusicListQueryContext(test.query)
		query, ok := ParseListQuery(c)
		if !ok {
			t.Fatalf("%s: parse failed: %s", test.name, recorder.Body.String())
		}
		if records, ok := handler.ApplyListQuery(c, query, "jp", []string{"jp", "en", "tw", "kr"}, []map[string]any{{"id": 1}, {"id": 3}}); ok || records != nil {
			t.Fatalf("%s: expected the filter to fail, got %v", test.name, records)
		}
		if recorder.Code != http.StatusInternalServerError || !strings.Contains(recorder.Body.String(), `"code":"MUSIC_QUERY_ERROR"`) || !strings.Contains(recorder.Body.String(), "failed to filter musics") {
			t.Fatalf("%s: expected a 500 MUSIC_QUERY_ERROR, got %d %s", test.name, recorder.Code, recorder.Body.String())
		}
	}
}

// BuildQueriedListItems builds the list's items for what ApplyListQuery kept,
// reusing the availability the region-limited filter read.
func TestMusicBuildQueriedListItemsBuildsTheListItems(t *testing.T) {
	cache := regionLimitedMusicCache()
	handler := newMusicHandlerWithStatuses(cache, allRegionsSynced()...)
	c, recorder := newMusicListQueryContext("regionLimited=false")
	query, ok := ParseListQuery(c)
	if !ok {
		t.Fatalf("parse failed: %s", recorder.Body.String())
	}
	synced, err := handler.masterDataSync.SuccessfulSyncRegions(c.Request.Context())
	if err != nil {
		t.Fatalf("synced regions: %v", err)
	}
	records, err := handler.masterDataSync.ListAll(c.Request.Context(), "en", "musics")
	if err != nil {
		t.Fatalf("list musics: %v", err)
	}
	records, ok = handler.ApplyListQuery(c, query, "en", synced, records)
	if !ok {
		t.Fatalf("apply failed: %d %s", recorder.Code, recorder.Body.String())
	}
	items, err := handler.BuildQueriedListItems(c.Request.Context(), query, "en", synced, records, false)
	if err != nil {
		t.Fatalf("build items: %v", err)
	}
	if len(cache.existingRecordKeysCalls) != 1 {
		t.Fatalf("expected the filter's one availability read reused, got %+v", cache.existingRecordKeysCalls)
	}
	if got := musicIDs(items); !reflect.DeepEqual(got, []string{"1", "2"}) {
		t.Fatalf("got items %v, want [1 2]", got)
	}
	for _, item := range items {
		if !reflect.DeepEqual(item["regionLimited"], boolPointer(false)) || !reflect.DeepEqual(item["availableRegions"], synced) {
			t.Fatalf("expected a music every region holds, got %v", item)
		}
	}

	encoded, err := json.Marshal(items)
	if err != nil {
		t.Fatalf("marshal items: %v", err)
	}
	var built []map[string]any
	if err := json.Unmarshal(encoded, &built); err != nil {
		t.Fatalf("unmarshal items: %v", err)
	}
	if _, _, listItems := musicListAnswer(t, handler, "en", "regionLimited=false"); !reflect.DeepEqual(built, listItems) {
		t.Fatalf("got items %v, list %v", built, listItems)
	}
}
