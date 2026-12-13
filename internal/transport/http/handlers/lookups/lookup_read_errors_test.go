package lookups

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/transport/http/handlers/testutil"
	"sekai-master-api/internal/usecase"
)

// A failed release condition or character name read must answer 500, not a
// 200 that silently drops the expanded field; the missing record keeps
// answering 200.
func TestLookupEndpointsFailWhenEnrichmentReadFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		path       string
		failEntity string
		wantStatus int
	}{
		{path: "/api/v1/cardEpisodes/jp/list", wantStatus: http.StatusOK},
		{path: "/api/v1/cardEpisodes/jp/list", failEntity: "releaseconditions", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/cardEpisodes/jp/list?sort_by=id", failEntity: "releaseconditions", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/character2ds/jp/batch?ids=5", wantStatus: http.StatusOK},
		{path: "/api/v1/character2ds/jp/batch?ids=5", failEntity: "gamecharacters", wantStatus: http.StatusInternalServerError},
	} {
		t.Run(test.path+" "+test.failEntity, func(t *testing.T) {
			fake := &fakeLookupCache{
				byID: map[string]map[string]map[string]map[string]any{"jp": {
					"character2ds":   {"5": {"id": 5, "characterId": 1, "characterType": "game_character"}},
					"gamecharacters": {"1": {"id": 1, "firstName": "Hoshino", "givenName": "Ichika"}},
				}},
				listByEntity: map[string]map[string][]map[string]any{"jp": {
					// Release condition 7 is missing: it expands to null.
					"cardepisodes": {{"id": 10, "cardId": 3, "releaseConditionId": 7}},
				}},
				hasRecords: map[string]map[string]bool{"jp": {"cardepisodes": true, "character2ds": true}},
			}
			statusStore := &fakeLookupStatusStore{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}}}
			cache := &testutil.FailingReadCache{MasterDataCache: fake, FailEntity: test.failEntity}
			handler := NewLookupHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1))
			router := gin.New()
			router.GET("/api/v1/cardEpisodes/:region/list", handler.CardEpisodesList)
			router.GET("/api/v1/character2ds/:region/batch", handler.Character2DsBatch)

			resp := serveLookupRequest(t, router, http.MethodGet, test.path)
			if resp.Code != test.wantStatus {
				t.Fatalf("expected %d, got %d: %s", test.wantStatus, resp.Code, resp.Body.String())
			}
		})
	}
}
