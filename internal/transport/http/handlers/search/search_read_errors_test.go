package search

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	cardhandlers "sekai-master-api/internal/transport/http/handlers/cards"
	eventhandlers "sekai-master-api/internal/transport/http/handlers/events"
	musichandlers "sekai-master-api/internal/transport/http/handlers/musics"
	"sekai-master-api/internal/transport/http/handlers/testutil"
	"sekai-master-api/internal/usecase"
)

// failingRecordReadCache fails the by-ID reads of entity, which search uses
// for the records of the matched IDs, and leaves the projection reads alone.
type failingRecordReadCache struct {
	*fakeSearchCache
	entity string
}

func (cache *failingRecordReadCache) GetByID(ctx context.Context, region, entity, id string) (map[string]any, bool, error) {
	if entity == cache.entity {
		return nil, false, testutil.ErrReadFailed
	}
	return cache.fakeSearchCache.GetByID(ctx, region, entity, id)
}

func newSearchReadErrorRouter(cache usecase.MasterDataCache) *gin.Engine {
	gin.SetMode(gin.TestMode)
	syncUsecase := usecase.NewMasterDataSyncUsecase(nil, nil, cache, &fakeSearchStatuses{statuses: listQueryTestStatuses()}, nil, 1)
	handler := NewSearchHandler(syncUsecase, musichandlers.NewMusicHandler(syncUsecase), cardhandlers.NewCardHandler(syncUsecase), eventhandlers.NewEventHandler(syncUsecase))
	router := gin.New()
	router.GET("/api/v1/search/:region", handler.Search)
	return router
}

// A record read that fails answers 500, with or without the list's filters,
// not a 200 missing what it could not read.
func TestSearchFailsWhenARecordReadFails(t *testing.T) {
	records := &fakeSearchCache{records: listQueryTestData()}
	for _, test := range []struct {
		name  string
		cache usecase.MasterDataCache
		query url.Values
	}{
		{name: "page records", cache: &failingRecordReadCache{fakeSearchCache: records, entity: "musics"}, query: url.Values{"q": {"x"}}},
		{name: "filtered records", cache: &failingRecordReadCache{fakeSearchCache: records, entity: "musics"}, query: url.Values{"q": {"x"}, "type": {"musics"}, "tag": {"idol"}}},
		{name: "filtered items", cache: &testutil.FailingReadCache{MasterDataCache: records, FailList: "cardrarities"}, query: url.Values{"q": {"x"}, "type": {"cards"}, "sort_by": {"id"}}},
	} {
		code, body := getJSON(t, newSearchReadErrorRouter(test.cache), searchPath("jp", test.query))
		if code != http.StatusInternalServerError || !strings.Contains(string(body), `"code":"SEARCH_QUERY_ERROR"`) {
			t.Errorf("%s: got %d %s, want a 500 SEARCH_QUERY_ERROR", test.name, code, body)
		}
	}

	// With every read working the same searches answer 200.
	for _, query := range []url.Values{{"q": {"x"}}, {"q": {"x"}, "type": {"musics"}, "tag": {"idol"}}, {"q": {"x"}, "type": {"cards"}, "sort_by": {"id"}}} {
		if code, body := getJSON(t, newSearchReadErrorRouter(records), searchPath("jp", query)); code != http.StatusOK {
			t.Errorf("%v: got %d %s, want 200", query, code, body)
		}
	}
}
