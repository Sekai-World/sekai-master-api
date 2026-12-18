package search

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	cardhandlers "sekai-master-api/internal/transport/http/handlers/cards"
	eventhandlers "sekai-master-api/internal/transport/http/handlers/events"
	musichandlers "sekai-master-api/internal/transport/http/handlers/musics"
	"sekai-master-api/internal/transport/http/handlers/shared"
	"sekai-master-api/internal/usecase"
)

// fakeSearchCache holds records per region and entity, in stored order.
type fakeSearchCache struct {
	records map[string]map[string][]map[string]any
}

func (cache *fakeSearchCache) StoreRegion(context.Context, string, map[string]any) error {
	return nil
}

func (cache *fakeSearchCache) GetByID(_ context.Context, region, entity, id string) (map[string]any, bool, error) {
	for _, record := range cache.records[region][entity] {
		if masterdata.FormatRecordID(record["id"]) == id {
			return record, true, nil
		}
	}
	return nil, false, nil
}

func (cache *fakeSearchCache) ListAll(_ context.Context, region, entity string) ([]map[string]any, error) {
	return cache.records[region][entity], nil
}

func (cache *fakeSearchCache) ListByPage(_ context.Context, region, entity string, page, pageSize int) ([]map[string]any, int, error) {
	records := cache.records[region][entity]
	start := min((page-1)*pageSize, len(records))
	return records[start:min(start+pageSize, len(records))], len(records), nil
}

func (cache *fakeSearchCache) HasEntityRecords(_ context.Context, region, entity string) (bool, error) {
	return len(cache.records[region][entity]) > 0, nil
}

type fakeSearchStatuses struct {
	statuses []masterdata.SyncStatus
}

func (store *fakeSearchStatuses) Save(context.Context, masterdata.SyncStatus) error { return nil }

func (store *fakeSearchStatuses) List(context.Context) ([]masterdata.SyncStatus, error) {
	return store.statuses, nil
}

const day = int64(24 * time.Hour / time.Millisecond)

// searchTestData: music 2 is "Happy Synthesizer" in EN only by name; JP
// lacks music 4 (EN only) and KR, which failed its sync, names music 1
// "kr only name". Music 3 and card 3 are not released yet.
func searchTestData() map[string]map[string][]map[string]any {
	now := time.Now().UnixMilli()
	return map[string]map[string][]map[string]any{
		"jp": {
			"musics": {
				{"id": 1, "title": "セカイ", "pronunciation": "せかい", "publishedAt": now - 3*day},
				{"id": 2, "title": "ハッピーシンセサイザ", "pronunciation": "はっぴーしんせさいざ", "publishedAt": now - 5*day},
				{"id": 3, "title": "未来のセカイ", "pronunciation": "みらいのせかい", "publishedAt": now + 5*day},
				{"id": 5, "title": "セカイはまだ", "pronunciation": "せかいはまだ", "publishedAt": now - 3*day},
			},
			"cards": {
				{"id": 1, "prefix": "セカイの歌", "releaseAt": now - 9*day, "characterId": 1, "cardRarityType": "rarity_4", "attr": "cool"},
				{"id": 2, "prefix": "ハッピーな日", "releaseAt": now - 2*day, "characterId": 2, "cardRarityType": "rarity_3", "attr": "cute"},
				{"id": 3, "prefix": "未来の日", "releaseAt": now + 2*day, "characterId": 1, "cardRarityType": "rarity_4", "attr": "pure"},
			},
			"events": {
				{"id": 1, "name": "セカイのイベント", "eventType": "marathon", "startAt": now - 20*day, "closedAt": now - 12*day},
				{"id": 2, "name": "ハッピーイベント", "eventType": "cheerful_carnival", "startAt": now - 10*day, "closedAt": now - 2*day},
			},
		},
		"en": {
			"musics": {
				{"id": 1, "title": "Sekai", "publishedAt": now - 3*day},
				{"id": 2, "title": "Happy Synthesizer", "publishedAt": now - 5*day},
				{"id": 4, "title": "Happy Only EN", "publishedAt": now - 5*day},
			},
			"cards": {
				{"id": 2, "prefix": "A Happy Day", "releaseAt": now - 2*day},
			},
			"events": {
				{"id": 2, "name": "Happy Event", "startAt": now - 10*day},
			},
		},
		"tw": {
			"musics": {
				{"id": 2, "title": "快樂合成器", "publishedAt": now - 4*day},
			},
			"cards":  {{"id": 1, "prefix": "世界之歌", "releaseAt": now - 9*day}},
			"events": {{"id": 1, "name": "世界活動", "startAt": now - 20*day}},
		},
		"kr": {
			"musics": {
				{"id": 1, "title": "kr only name", "publishedAt": now - 3*day},
			},
		},
	}
}

func searchTestStatuses() []masterdata.SyncStatus {
	return []masterdata.SyncStatus{
		{Region: "jp", Status: "success"},
		{Region: "en", Status: "success"},
		{Region: "tw", Status: "success"},
		{Region: "kr", Status: "failed"},
	}
}

func newSearchTestRouter(records map[string]map[string][]map[string]any, statuses []masterdata.SyncStatus) *gin.Engine {
	gin.SetMode(gin.TestMode)
	syncUsecase := usecase.NewMasterDataSyncUsecase(nil, nil, &fakeSearchCache{records: records}, &fakeSearchStatuses{statuses: statuses}, nil, 1)
	musics := musichandlers.NewMusicHandler(syncUsecase)
	cards := cardhandlers.NewCardHandler(syncUsecase)
	events := eventhandlers.NewEventHandler(syncUsecase)
	router := gin.New()
	router.GET("/api/v1/search/:region", NewSearchHandler(syncUsecase, musics, cards, events).Search)
	router.GET("/api/v1/musics/:region/list", musics.List)
	router.GET("/api/v1/cards/:region/list", cards.List)
	router.GET("/api/v1/events/:region/list", events.List)
	return router
}

func getSearch(t *testing.T, router *gin.Engine, path string) (int, map[string]json.RawMessage) {
	t.Helper()
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	var body map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s: unmarshal %q: %v", path, recorder.Body.String(), err)
	}
	return recorder.Code, body
}

type searchKindBody struct {
	Items      []map[string]any `json:"items"`
	Pagination struct {
		Page       int  `json:"page"`
		PageSize   int  `json:"page_size"`
		Total      int  `json:"total"`
		TotalPages int  `json:"total_pages"`
		HasNext    bool `json:"has_next"`
	} `json:"pagination"`
}

func searchKindOf(t *testing.T, body map[string]json.RawMessage, kind string) searchKindBody {
	t.Helper()
	raw, ok := body[kind]
	if !ok {
		t.Fatalf("response has no %s: %v", kind, body)
	}
	var result searchKindBody
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("unmarshal %s: %v", kind, err)
	}
	return result
}

func itemIDs(items []map[string]any) []float64 {
	ids := make([]float64, 0, len(items))
	for _, item := range items {
		id, _ := item["id"].(float64)
		ids = append(ids, id)
	}
	return ids
}

func searchPath(region string, query url.Values) string {
	return "/api/v1/search/" + region + "?" + query.Encode()
}

func TestSearchMatchesNamesOfOtherRegionsAndReturnsTheRegionsRecords(t *testing.T) {
	router := newSearchTestRouter(searchTestData(), searchTestStatuses())

	code, body := getSearch(t, router, searchPath("tw", url.Values{"q": {"  HAPPY synthesizer "}, "type": {"musics"}}))
	if code != http.StatusOK {
		t.Fatalf("status = %d, body %v", code, body)
	}
	musics := searchKindOf(t, body, "musics")
	if got := itemIDs(musics.Items); !reflect.DeepEqual(got, []float64{2}) {
		t.Fatalf("tw musics = %v, want [2]", got)
	}
	if musics.Items[0]["title"] != "快樂合成器" {
		t.Fatalf("tw music 2 title = %v, want the TW record's", musics.Items[0]["title"])
	}

	// "happy" matches EN music 4 too, which JP lacks, and KR's music 1,
	// whose sync failed: neither is returned.
	_, body = getSearch(t, router, searchPath("jp", url.Values{"q": {"happy"}}))
	if got := itemIDs(searchKindOf(t, body, "musics").Items); !reflect.DeepEqual(got, []float64{2}) {
		t.Fatalf("jp musics for happy = %v, want [2]", got)
	}
	if got := itemIDs(searchKindOf(t, body, "cards").Items); !reflect.DeepEqual(got, []float64{2}) {
		t.Fatalf("jp cards for happy = %v, want [2]", got)
	}
	if got := itemIDs(searchKindOf(t, body, "events").Items); !reflect.DeepEqual(got, []float64{2}) {
		t.Fatalf("jp events for happy = %v, want [2]", got)
	}

	_, body = getSearch(t, router, searchPath("jp", url.Values{"q": {"kr only"}, "type": {"musics"}}))
	if got := itemIDs(searchKindOf(t, body, "musics").Items); len(got) != 0 {
		t.Fatalf("jp musics for a failed region's name = %v, want none", got)
	}

	// Pronunciation matches, in the requested region too.
	_, body = getSearch(t, router, searchPath("jp", url.Values{"q": {"はっぴー"}, "type": {"musics"}}))
	if got := itemIDs(searchKindOf(t, body, "musics").Items); !reflect.DeepEqual(got, []float64{2}) {
		t.Fatalf("jp musics for a pronunciation = %v, want [2]", got)
	}
}

func TestSearchTypeKeepsOnlyThatKind(t *testing.T) {
	router := newSearchTestRouter(searchTestData(), searchTestStatuses())
	_, body := getSearch(t, router, searchPath("jp", url.Values{"q": {"セカイ"}, "type": {"cards"}}))
	if _, ok := body["cards"]; !ok || len(body) != 1 {
		t.Fatalf("keys = %v, want only cards", body)
	}
	_, body = getSearch(t, router, searchPath("jp", url.Values{"q": {"セカイ"}}))
	for _, kind := range []string{"musics", "cards", "events"} {
		if _, ok := body[kind]; !ok {
			t.Fatalf("keys = %v, want musics, cards, and events", body)
		}
	}
}

func TestSearchOrdersNewestFirstAndPages(t *testing.T) {
	router := newSearchTestRouter(searchTestData(), searchTestStatuses())

	// "セカイ" names musics 1 and 5, which share publishedAt (id descending),
	// and the unreleased 3.
	_, body := getSearch(t, router, searchPath("jp", url.Values{"q": {"セカイ"}, "type": {"musics"}}))
	musics := searchKindOf(t, body, "musics")
	if got := itemIDs(musics.Items); !reflect.DeepEqual(got, []float64{5, 1}) {
		t.Fatalf("musics = %v, want [5 1]", got)
	}

	_, body = getSearch(t, router, searchPath("jp", url.Values{"q": {"a"}, "type": {"musics"}, "page_size": {"1"}, "page": {"2"}}))
	musics = searchKindOf(t, body, "musics")
	// "a" matches EN titles of 1 (Sekai) and 2 (Happy Synthesizer).
	if got := itemIDs(musics.Items); !reflect.DeepEqual(got, []float64{2}) {
		t.Fatalf("page 2 = %v, want [2]", got)
	}
	pagination := musics.Pagination
	if pagination.Page != 2 || pagination.PageSize != 1 || pagination.Total != 2 || pagination.TotalPages != 2 || pagination.HasNext {
		t.Fatalf("pagination = %+v", pagination)
	}

	_, body = getSearch(t, router, searchPath("jp", url.Values{"q": {"セカイ"}, "type": {"events"}}))
	if pagination := searchKindOf(t, body, "events").Pagination; pagination.PageSize != 5 || pagination.Page != 1 {
		t.Fatalf("default pagination = %+v, want page 1 of size 5", pagination)
	}
}

func TestSearchHidesSpoilersUnlessAsked(t *testing.T) {
	router := newSearchTestRouter(searchTestData(), searchTestStatuses())
	_, body := getSearch(t, router, searchPath("jp", url.Values{"q": {"未来"}}))
	if musics, cards := searchKindOf(t, body, "musics"), searchKindOf(t, body, "cards"); len(musics.Items) != 0 || len(cards.Items) != 0 {
		t.Fatalf("spoilers returned: musics %v cards %v", itemIDs(musics.Items), itemIDs(cards.Items))
	}
	_, body = getSearch(t, router, searchPath("jp", url.Values{"q": {"未来"}, "spoiler": {"true"}}))
	if got := itemIDs(searchKindOf(t, body, "musics").Items); !reflect.DeepEqual(got, []float64{3}) {
		t.Fatalf("musics with spoilers = %v, want [3]", got)
	}
	if got := itemIDs(searchKindOf(t, body, "cards").Items); !reflect.DeepEqual(got, []float64{3}) {
		t.Fatalf("cards with spoilers = %v, want [3]", got)
	}
}

// Search items are the items of each kind's list, built by the same code.
func TestSearchItemsEqualListItems(t *testing.T) {
	router := newSearchTestRouter(searchTestData(), searchTestStatuses())
	_, body := getSearch(t, router, searchPath("jp", url.Values{"q": {"ハッピー"}}))
	for _, kind := range []string{"musics", "cards", "events"} {
		search := searchKindOf(t, body, kind)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/"+kind+"/jp/list?name="+url.QueryEscape("ハッピー"), nil))
		var listed searchKindBody
		if err := json.Unmarshal(recorder.Body.Bytes(), &listed); err != nil || recorder.Code != http.StatusOK {
			t.Fatalf("%s list: status %d %q: %v", kind, recorder.Code, recorder.Body.String(), err)
		}
		if len(search.Items) != 1 || !reflect.DeepEqual(search.Items, listed.Items) {
			t.Fatalf("%s: search items %v, list items %v", kind, search.Items, listed.Items)
		}
	}
}

func TestSearchRejectsInvalidRequests(t *testing.T) {
	router := newSearchTestRouter(searchTestData(), searchTestStatuses())
	for _, query := range []url.Values{
		{},
		{"q": {"   "}},
		{"q": {strings.Repeat("あ", 101)}},
		{"q": {"miku"}, "type": {"nope"}},
		{"q": {"miku"}, "page": {"0"}},
		{"q": {"miku"}, "page_size": {"101"}},
		{"q": {"miku"}, "page_size": {"x"}},
		{"q": {"miku"}, "spoiler": {"maybe"}},
	} {
		code, body := getSearch(t, router, searchPath("jp", query))
		if code != http.StatusBadRequest || !strings.Contains(string(body["error"]), "INVALID_REQUEST") {
			t.Errorf("%v: status %d body %v, want 400 INVALID_REQUEST", query, code, body)
		}
	}
	if code, _ := getSearch(t, router, searchPath("jp", url.Values{"q": {strings.Repeat("あ", 100)}})); code != http.StatusOK {
		t.Errorf("100-character q: status %d, want 200", code)
	}
}

func TestSearchAnswers503WhenTheRegionIsNotReady(t *testing.T) {
	router := newSearchTestRouter(searchTestData(), searchTestStatuses())
	code, body := getSearch(t, router, searchPath("kr", url.Values{"q": {"miku"}}))
	if code != http.StatusServiceUnavailable || !strings.Contains(string(body["error"]), "REGION_DATA_NOT_READY") {
		t.Fatalf("status %d body %v, want 503 REGION_DATA_NOT_READY", code, body)
	}
}

func TestContainsLoweredMatchesNormalizedContains(t *testing.T) {
	values := []string{
		"", "Tell Your World", "  Happy Synthesizer  ", "ハッピーシンセサイザ", "セカイはまだ始まってすらいない",
		"ÉCLAIR", "İstanbul", "ΣΊΣΥΦΟΣ", "ǅungla", "a\xffb", "\xff", "MIKU miku Miku", "初音ミク", "ｍｉｋｕ", "ＭＩＫＵ",
	}
	queries := []string{"miku", "tell", "your world", "happy synth", "シンセ", "セカイ", "éclair", "i", "istanbul", "σίσυφος", "ǆ", "�", "b", "ｍｉｋｕ", "初音", "zz"}
	for _, value := range values {
		for _, rawQuery := range queries {
			query := shared.NormalizeComparableText(rawQuery)
			want := strings.Contains(shared.NormalizeComparableText(value), query)
			if got := containsLowered(value, []rune(query)); got != want {
				t.Errorf("containsLowered(%q, %q) = %v, want %v", value, query, got, want)
			}
		}
	}
}
