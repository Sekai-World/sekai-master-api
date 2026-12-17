package events

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/transport/http/handlers/testutil"
	"sekai-master-api/internal/usecase"
)

// eventReadErrorFixture holds a current event whose every enrichment finds
// its record: story unit and banner character, virtual live, a card with a
// release condition, a deck bonus character, and title and item rewards.
func eventReadErrorFixture() *fakeEventHandlerCache {
	now := time.Now().UTC()
	event := map[string]any{
		"id": 101, "name": "event", "startAt": now.Add(-time.Hour).UnixMilli(), "closedAt": now.Add(time.Hour).UnixMilli(),
		"virtualLiveId": 501,
		"eventRankingRewardRanges": []any{
			map[string]any{"fromRank": 1, "toRank": 1, "eventRankingRewards": []any{map[string]any{"resourceBoxId": 9001}}},
			map[string]any{"fromRank": 2, "toRank": 10, "eventRankingRewards": []any{map[string]any{"resourceBoxId": 9002}}},
		},
	}
	return &fakeEventHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"events":             {"101": event},
				"virtuallives":       {"501": {"id": 501, "name": "live"}},
				"gamecharacterunits": {"1": {"id": 1, "gameCharacterId": 6, "unit": "idol"}},
				"gamecharacters":     {"6": {"id": 6, "firstName": "Kiritani", "givenName": "Haruka"}},
				"releaseconditions":  {"7": {"id": 7, "sentence": "Unlock"}},
				"cards":              {"2001": {"id": 2001, "prefix": "card"}},
				"honors":             {"301": {"id": 301, "groupId": 401}},
				"honorgroups":        {"401": {"id": 401, "name": "group"}},
				"materials":          {"13": {"id": 13, "name": "Music Card"}},
				"resourceboxes": {
					"9001": {"id": 9001, "resourceBoxPurpose": "event_ranking_reward", "details": []any{map[string]any{"resourceType": "honor", "resourceId": 301}}},
					"9002": {"id": 9002, "resourceBoxPurpose": "event_ranking_reward", "details": []any{map[string]any{"resourceType": "material", "resourceId": 13}}},
				},
			},
		},
		listByEntity: map[string]map[string][]map[string]any{
			"jp": {
				"events":           {event},
				"eventcards":       {{"eventId": 101, "cardId": 2001, "releaseConditionId": 7}},
				"eventdeckbonuses": {{"eventId": 101, "gameCharacterUnitId": 1, "bonusRate": 50}},
				"eventstories":     {{"id": 11, "eventId": 101, "bannerGameCharacterUnitId": 1}},
				"eventstoryunits":  {{"eventStoryId": 11, "unit": "idol", "eventStoryUnitRelation": "main"}},
				"unitprofiles":     {{"unit": "idol", "unitName": "MORE MORE JUMP!"}},
			},
		},
	}
}

func newEventReadErrorRouter(cache usecase.MasterDataCache) *gin.Engine {
	gin.SetMode(gin.TestMode)
	statusStore := &fakeEventHandlerStatusStore{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}}}
	handler := NewEventHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1))
	router := gin.New()
	router.GET("/api/v1/events/:region/list", handler.List)
	router.GET("/api/v1/events/:region/:id", handler.ByID)
	router.GET("/api/v1/events/:region/:id/detail", handler.DetailByID)
	router.GET("/api/v1/events/:region/:id/bonuses", handler.BonusesByID)
	router.GET("/api/v1/events/:region/:id/cards", handler.CardsByID)
	router.GET("/api/v1/events/:region/:id/rewards", handler.RewardsByID)
	return router
}

// A read error must answer 500, not a 200 that silently lacks what it could
// not read; with every read working the same requests answer 200.
func TestEventEndpointsFailWhenEnrichmentReadFails(t *testing.T) {
	const detail = "/api/v1/events/jp/101/detail"
	for _, test := range []struct {
		path       string
		failEntity string
		failList   string
		wantStatus int
	}{
		{path: detail, wantStatus: http.StatusOK},
		{path: detail, failEntity: "releaseconditions", wantStatus: http.StatusInternalServerError},
		{path: detail, failEntity: "gamecharacterunits", wantStatus: http.StatusInternalServerError},
		{path: detail, failEntity: "gamecharacters", wantStatus: http.StatusInternalServerError},
		{path: detail, failEntity: "virtuallives", wantStatus: http.StatusInternalServerError},
		{path: detail, failEntity: "eventstories", wantStatus: http.StatusInternalServerError},
		{path: detail, failEntity: "eventstoryunits", wantStatus: http.StatusInternalServerError},
		{path: detail, failEntity: "unitprofiles", wantStatus: http.StatusInternalServerError},
		{path: detail, failEntity: "resourceboxes", wantStatus: http.StatusInternalServerError},
		{path: detail, failEntity: "honors", wantStatus: http.StatusInternalServerError},
		{path: detail, failEntity: "honorgroups", wantStatus: http.StatusInternalServerError},
		{path: detail, failList: "events", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/events/jp/101/bonuses", wantStatus: http.StatusOK},
		{path: "/api/v1/events/jp/101/bonuses", failEntity: "gamecharacterunits", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/events/jp/101/bonuses", failEntity: "gamecharacters", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/events/jp/101/cards", failEntity: "releaseconditions", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/events/jp/101/rewards", wantStatus: http.StatusOK},
		{path: "/api/v1/events/jp/101/rewards", failEntity: "resourceboxes", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/events/jp/101/rewards", failEntity: "materials", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/events/jp/101", failEntity: "eventstories", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/events/jp/101", failEntity: "gamecharacters", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/events/jp/list", wantStatus: http.StatusOK},
		{path: "/api/v1/events/jp/list", failEntity: "eventstoryunits", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/events/jp/list?unit=idol", failEntity: "unitprofiles", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/events/jp/list?unit=idol", failEntity: "gamecharacterunits", wantStatus: http.StatusInternalServerError},
		{path: "/api/v1/events/jp/list?attr=cool", wantStatus: http.StatusOK},
		{path: "/api/v1/events/jp/list?attr=cool", failList: "eventdeckbonuses", wantStatus: http.StatusInternalServerError},
	} {
		t.Run(test.path+" "+test.failEntity+test.failList, func(t *testing.T) {
			cache := &testutil.FailingReadCache{MasterDataCache: eventReadErrorFixture(), FailEntity: test.failEntity, FailList: test.failList}
			resp := httptest.NewRecorder()
			newEventReadErrorRouter(cache).ServeHTTP(resp, httptest.NewRequest(http.MethodGet, test.path, nil))
			if resp.Code != test.wantStatus {
				t.Fatalf("expected %d, got %d: %s", test.wantStatus, resp.Code, resp.Body.String())
			}
		})
	}
}
