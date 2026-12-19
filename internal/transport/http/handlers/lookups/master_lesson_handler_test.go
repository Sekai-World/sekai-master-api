package lookups

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/transport/http/handlers/shared"
)

func newMasterLessonsRouter(cache *fakeLookupCache) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/api/v1/masterLessons/:region/list", newConfiguredLookupHandler(cache, "jp", "en").MasterLessonsList)
	return router
}

func masterLessonsCache() *fakeLookupCache {
	return &fakeLookupCache{
		listByEntity: map[string]map[string][]map[string]any{
			// JP rows as stored, out of order, with costs the list must not return.
			"jp": {masterLessonsEntity: {
				{
					"cardRarityType": "rarity_4", "masterRank": 2, "power1BonusFixed": 200,
					"power2BonusFixed": 200, "power3BonusFixed": 200, "characterRankExp": 600,
					"costs": []any{map[string]any{"resourceId": 15}},
				},
				{
					"cardRarityType": "rarity_birthday", "masterRank": 1.0, "power1BonusFixed": 125.0,
					"power2BonusFixed": 125.0, "power3BonusFixed": 125.0, "characterRankExp": 0.0,
				},
				{
					"cardRarityType": "rarity_4", "masterRank": 1, "power1BonusFixed": 200,
					"power2BonusFixed": 200, "power3BonusFixed": 200, "characterRankExp": 300,
				},
				{
					"cardRarityType": "rarity_1", "masterRank": 1, "power1BonusFixed": 50,
					"power2BonusFixed": 50, "power3BonusFixed": 50, "characterRankExp": 0,
				},
				{"cardRarityType": "rarity_2", "masterRank": 1, "power1BonusFixed": 75},
				{"masterRank": 1, "power1BonusFixed": 1, "power2BonusFixed": 1, "power3BonusFixed": 1},
				{"cardRarityType": "rarity_3", "masterRank": 0, "power1BonusFixed": 1, "power2BonusFixed": 1, "power3BonusFixed": 1},
			}},
			// TW, KR and CN rows have no characterRankExp.
			"en": {masterLessonsEntity: {
				{"cardRarityType": "rarity_1", "masterRank": 1, "power1BonusFixed": 50, "power2BonusFixed": 50, "power3BonusFixed": 50},
			}},
		},
	}
}

func listMasterLessons(t *testing.T, target string) ([]map[string]any, shared.PaginationResponse) {
	t.Helper()
	resp := serveLookupRequest(t, newMasterLessonsRouter(masterLessonsCache()), http.MethodGet, target)
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}
	var body struct {
		Items      []map[string]any          `json:"items"`
		Pagination shared.PaginationResponse `json:"pagination"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal list response: %v", err)
	}
	return body.Items, body.Pagination
}

func lessonKeys(items []map[string]any) []string {
	keys := make([]string, 0, len(items))
	for _, item := range items {
		rank, _ := item["masterRank"].(float64)
		keys = append(keys, item["cardRarityType"].(string)+"#"+string(rune('0'+int(rank))))
	}
	return keys
}

func TestMasterLessonsListOrdersByRarityThenRankAndDropsIncompleteRows(t *testing.T) {
	items, pagination := listMasterLessons(t, "/api/v1/masterLessons/jp/list")
	expected := []string{"rarity_1#1", "rarity_4#1", "rarity_4#2", "rarity_birthday#1"}
	got := lessonKeys(items)
	if len(got) != len(expected) {
		t.Fatalf("expected %v, got %v", expected, got)
	}
	for index := range expected {
		if got[index] != expected[index] {
			t.Fatalf("expected %v, got %v", expected, got)
		}
	}
	if pagination.Total != 4 {
		t.Fatalf("expected a total of 4, got %+v", pagination)
	}
}

func TestMasterLessonsListExposesOnlyTheBonusFields(t *testing.T) {
	items, _ := listMasterLessons(t, "/api/v1/masterLessons/jp/list")
	second := items[2]
	expected := map[string]any{
		"cardRarityType": "rarity_4", "masterRank": float64(2), "power1BonusFixed": float64(200),
		"power2BonusFixed": float64(200), "power3BonusFixed": float64(200), "characterRankExp": float64(600),
	}
	if len(second) != len(expected) {
		t.Fatalf("expected only the six lesson fields, got %#v", second)
	}
	for field, value := range expected {
		if second[field] != value {
			t.Fatalf("expected %s to be %v, got %#v", field, value, second)
		}
	}
}

func TestMasterLessonsListOmitsCharacterRankExpARegionDoesNotHave(t *testing.T) {
	items, _ := listMasterLessons(t, "/api/v1/masterLessons/en/list")
	if len(items) != 1 {
		t.Fatalf("expected one lesson, got %#v", items)
	}
	if _, exists := items[0]["characterRankExp"]; exists {
		t.Fatalf("expected no characterRankExp, got %#v", items[0])
	}
}

func TestMasterLessonsListPaginates(t *testing.T) {
	items, pagination := listMasterLessons(t, "/api/v1/masterLessons/jp/list?page_size=3&page=2")
	if got := lessonKeys(items); len(got) != 1 || got[0] != "rarity_birthday#1" {
		t.Fatalf("expected the birthday lesson on page 2, got %v", got)
	}
	if pagination.Total != 4 || pagination.TotalPages != 2 || pagination.HasNext {
		t.Fatalf("unexpected pagination: %+v", pagination)
	}
}

func TestMasterLessonsListRejectsInvalidRequests(t *testing.T) {
	router := newMasterLessonsRouter(masterLessonsCache())
	for _, target := range []string{
		"/api/v1/masterLessons/jp/list?page_size=101",
		"/api/v1/masterLessons/jp/list?page=0",
		"/api/v1/masterLessons/xx/list",
	} {
		if resp := serveLookupRequest(t, router, http.MethodGet, target); resp.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d: %s", target, resp.Code, resp.Body.String())
		}
	}
}

func TestMasterLessonsListReadsOneProjection(t *testing.T) {
	cache := masterLessonsCache()
	if resp := serveLookupRequest(t, newMasterLessonsRouter(cache), http.MethodGet, "/api/v1/masterLessons/jp/list"); resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}
	if len(cache.projections) != 1 || cache.projections[0] != "jp/"+masterLessonsEntity {
		t.Fatalf("expected one masterlessons projection read, got %v", cache.projections)
	}
}

func TestMasterLessonsListReportsUnavailableAndFailedReads(t *testing.T) {
	gin.SetMode(gin.TestMode)
	serve := func(handler *LookupHandler) int {
		router := gin.New()
		router.GET("/api/v1/masterLessons/:region/list", handler.MasterLessonsList)
		return serveLookupRequest(t, router, http.MethodGet, "/api/v1/masterLessons/jp/list").Code
	}
	if status := serve(NewLookupHandler(nil)); status != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 without master data, got %d", status)
	}
	cache := masterLessonsCache()
	cache.projectionErr = errors.New("store unavailable")
	if status := serve(newConfiguredLookupHandler(cache, "jp")); status != http.StatusInternalServerError {
		t.Fatalf("expected 500 on a projection failure, got %d", status)
	}
}
