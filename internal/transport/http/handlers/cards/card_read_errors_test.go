package cards

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/transport/http/handlers/testutil"
	"sekai-master-api/internal/usecase"
)

// cardReadErrorFixture holds a card with two episodes (one release condition
// found, one missing), an event row whose event exists and one whose event is
// missing, and a pickup gacha.
func cardReadErrorFixture() *fakeCardHandlerCache {
	return &fakeCardHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"cards":             {"1001": {"id": 1001, "characterId": 3, "attr": "cool", "supportUnit": "none", "cardRarityType": "rarity_3"}},
				"events":            {"143": {"id": 143, "name": "Event 143"}},
				"releaseconditions": {"7": {"id": 7, "sentence": "Unlock"}},
			},
		},
		listByEntity: map[string][]map[string]any{
			"cardepisodes":       {{"id": 1, "cardId": 1001, "releaseConditionId": 7}, {"id": 2, "cardId": 1001, "releaseConditionId": 8}},
			"eventcards":         {{"eventId": 143, "cardId": 1001, "releaseConditionId": 7}, {"eventId": 999, "cardId": 1001}},
			"eventdeckbonuses":   {{"eventId": 143, "cardAttr": "cool", "bonusRate": 20}},
			"gamecharacterunits": {{"id": 3, "gameCharacterId": 3, "unit": "light_sound"}},
			"gachas":             {{"id": 10, "name": "Pickup", "gachaPickups": []any{map[string]any{"cardId": 1001}}}},
		},
	}
}

func newCardReadErrorRouter(cache usecase.MasterDataCache) *gin.Engine {
	gin.SetMode(gin.TestMode)
	statusStore := &fakeCardHandlerStatusStore{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}}}
	handler := NewCardHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1))
	router := gin.New()
	router.GET("/api/v1/cards/:region/:id/episodes", handler.EpisodesByID)
	router.GET("/api/v1/cards/:region/:id/events", handler.EventsByID)
	router.GET("/api/v1/cards/:region/:id/detail", handler.DetailByID)
	return router
}

// A read error must answer 500, not a 200 missing the part it could not read.
func TestCardEndpointsFailWhenEnrichmentReadFails(t *testing.T) {
	for _, test := range []struct {
		path        string
		failEntity  string
		wantMessage string
	}{
		{path: "/api/v1/cards/jp/1001/episodes", failEntity: "releaseconditions"},
		{path: "/api/v1/cards/jp/1001/events", failEntity: "releaseconditions"},
		{path: "/api/v1/cards/jp/1001/events", failEntity: "events", wantMessage: "failed to query card events"},
		{path: "/api/v1/cards/jp/1001/events", failEntity: "eventdeckbonuses", wantMessage: "failed to query card event bonuses"},
		{path: "/api/v1/cards/jp/1001/detail", failEntity: "cardepisodes"},
		{path: "/api/v1/cards/jp/1001/detail", failEntity: "releaseconditions"},
		{path: "/api/v1/cards/jp/1001/detail", failEntity: "eventcards"},
		{path: "/api/v1/cards/jp/1001/detail", failEntity: "events"},
		{path: "/api/v1/cards/jp/1001/detail", failEntity: "eventdeckbonuses"},
		{path: "/api/v1/cards/jp/1001/detail", failEntity: "gamecharacterunits"},
		{path: "/api/v1/cards/jp/1001/detail", failEntity: "gachas"},
		{path: "/api/v1/cards/jp/1001/events", failEntity: "eventstories"},
		{path: "/api/v1/cards/jp/1001/detail", failEntity: "eventstories"},
	} {
		t.Run(test.path+" "+test.failEntity, func(t *testing.T) {
			router := newCardReadErrorRouter(&testutil.FailingReadCache{MasterDataCache: cardReadErrorFixture(), FailEntity: test.failEntity})
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, test.path, nil))
			if resp.Code != http.StatusInternalServerError {
				t.Fatalf("expected 500, got %d: %s", resp.Code, resp.Body.String())
			}
			if test.wantMessage != "" && !strings.Contains(resp.Body.String(), `"`+test.wantMessage+`"`) {
				t.Fatalf("expected message %q, got %s", test.wantMessage, resp.Body.String())
			}
		})
	}
}

// Missing related records keep today's answer: a missing event leaves the
// row's event summary out and a missing release condition is null.
func TestCardDetailKeepsMissingRelatedRecordsOptional(t *testing.T) {
	router := newCardReadErrorRouter(cardReadErrorFixture())
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/cards/jp/1001/detail", nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body struct {
		Episodes []map[string]any `json:"episodes"`
		Events   []map[string]any `json:"events"`
		Gachas   []map[string]any `json:"gachas"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(body.Episodes) != 2 || body.Episodes[0]["releaseCondition"] == nil || body.Episodes[1]["releaseCondition"] != nil {
		t.Fatalf("expected the found and the missing release condition, got %v", body.Episodes)
	}
	if len(body.Events) != 2 || body.Events[0]["event"] == nil {
		t.Fatalf("expected the first row's event summary, got %v", body.Events)
	}
	if _, set := body.Events[1]["event"]; set {
		t.Fatalf("expected no event summary for the missing event, got %v", body.Events[1])
	}
	if len(body.Gachas) != 1 {
		t.Fatalf("expected the pickup gacha, got %v", body.Gachas)
	}
}
