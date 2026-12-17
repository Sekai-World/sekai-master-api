package virtuallives

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/transport/http/handlers/testutil"
	"sekai-master-api/internal/usecase"
)

// A read error must answer 500, not a 200 without the part it could not read;
// with every read working the same request answers 200.
func TestVirtualLiveByIDFailsWhenEnrichmentReadFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, failEntity := range []string{"", "resourceboxes", "honors", "honorgroups", "gachatickets", "virtuallivegroups", "musicvocals", "virtuallivepamphlets", "virtuallivetickets"} {
		t.Run(failEntity, func(t *testing.T) {
			fake := &fakeVirtualLiveHandlerCache{
				byID: map[string]map[string]map[string]map[string]any{"jp": {
					"virtuallives": {"1": {
						"id": 1, "virtualLiveGroupId": 2, "screenMvMusicVocalId": 3,
						"virtualLiveRewards":                 []any{map[string]any{"resourceBoxId": 10}},
						"virtualLiveVirtualItemOverrideCost": map[string]any{"costResourceType": "gacha_ticket", "costResourceId": 17},
					}},
					"virtuallivegroups": {"2": {"id": 2}},
					"musicvocals":       {"3": {"id": 3}},
					"honors":            {"301": {"id": 301, "groupId": 401}},
					"honorgroups":       {"401": {"id": 401}},
					"gachatickets":      {"17": {"id": 17, "name": "Ticket"}},
				}},
				listByEntity: map[string][]map[string]any{
					"resourceboxes":        {{"id": 10, "resourceBoxPurpose": "virtual_live_reward", "details": []any{map[string]any{"resourceType": "honor", "resourceId": 301}}}},
					"virtuallivepamphlets": {{"id": 5, "virtualLiveId": 1}},
					"virtuallivetickets":   {{"id": 6, "virtualLiveId": 1}},
				},
			}
			statusStore := &fakeVirtualLiveHandlerStatusStore{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}}}
			cache := &testutil.FailingReadCache{MasterDataCache: fake, FailEntity: failEntity}
			handler := NewVirtualLiveHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1))
			router := gin.New()
			router.GET("/api/v1/virtualLives/:region/:id", handler.ByID)

			want := http.StatusInternalServerError
			if failEntity == "" {
				want = http.StatusOK
			}
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/1", nil))
			if resp.Code != want {
				t.Fatalf("expected %d, got %d: %s", want, resp.Code, resp.Body.String())
			}
		})
	}
}

// A failed read behind the list or its character filter answers 500.
func TestVirtualLiveListFailsWhenFilterReadFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		query    string
		failList string
	}{
		{query: "character=1", failList: "gamecharacterunits"},
		{query: "character=1", failList: "virtuallives"},
		{query: "virtual_live_type=normal", failList: "virtuallives"},
	} {
		t.Run(test.query+" "+test.failList, func(t *testing.T) {
			fake := &projectionVirtualLiveCache{fakeVirtualLiveHandlerCache: &fakeVirtualLiveHandlerCache{
				listByEntity: map[string][]map[string]any{
					"gamecharacterunits": {{"id": 1, "gameCharacterId": 1}},
					"virtuallives": {{"id": 501, "name": "A", "virtualLiveType": "normal",
						"virtualLiveCharacters": []any{map[string]any{"gameCharacterUnitId": 1}}}},
				},
			}}
			statusStore := &fakeVirtualLiveHandlerStatusStore{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}}}
			cache := &testutil.FailingReadCache{MasterDataCache: fake, FailList: test.failList}
			router := gin.New()
			router.GET("/api/v1/virtualLives/:region/list", NewVirtualLiveHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1)).List)

			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/list?"+test.query, nil))
			if resp.Code != http.StatusInternalServerError {
				t.Fatalf("expected 500, got %d: %s", resp.Code, resp.Body.String())
			}
		})
	}
}
