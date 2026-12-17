package virtuallives

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/transport/http/handlers/testutil"
	"sekai-master-api/internal/usecase"
)

type fakeVirtualLiveHandlerCache struct {
	byID         map[string]map[string]map[string]map[string]any
	listByEntity map[string][]map[string]any
	listItems    []map[string]any
	listTotal    int
	listAllCalls []string
	hasRecords   map[string]map[string]bool
}

type fakeVirtualLiveHandlerStatusStore struct {
	statuses []masterdata.SyncStatus
}

func newReadyVirtualLiveHandler(cache *fakeVirtualLiveHandlerCache) *VirtualLiveHandler {
	statusStore := &fakeVirtualLiveHandlerStatusStore{
		statuses: []masterdata.SyncStatus{
			{Region: "jp", Status: "success"},
		},
	}

	syncUsecase := usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1)
	return NewVirtualLiveHandler(syncUsecase)
}

func (store *fakeVirtualLiveHandlerStatusStore) Save(_ context.Context, _ masterdata.SyncStatus) error {
	return nil
}

func (store *fakeVirtualLiveHandlerStatusStore) List(_ context.Context) ([]masterdata.SyncStatus, error) {
	return store.statuses, nil
}

func (cache *fakeVirtualLiveHandlerCache) StoreRegion(_ context.Context, _ string, _ map[string]any) error {
	return nil
}

func (cache *fakeVirtualLiveHandlerCache) GetByID(_ context.Context, region string, entity string, id string) (map[string]any, bool, error) {
	regionData, ok := cache.byID[region]
	if !ok {
		return nil, false, nil
	}
	entityData, ok := regionData[entity]
	if !ok {
		return nil, false, nil
	}
	record, ok := entityData[id]
	if !ok {
		return nil, false, nil
	}
	return record, true, nil
}

func (cache *fakeVirtualLiveHandlerCache) GetByIDs(ctx context.Context, region string, entity string, ids []string) ([]map[string]any, error) {
	records := make([]map[string]any, len(ids))
	for index, id := range ids {
		record, found, err := cache.GetByID(ctx, region, entity, id)
		if err != nil {
			return nil, err
		}
		if found {
			records[index] = record
		}
	}
	return records, nil
}

// GetByCompositeKeys reads the fake's records directly so it does not count as
// a full-entity ListAll.
func (cache *fakeVirtualLiveHandlerCache) GetByCompositeKeys(_ context.Context, _ string, entity string, keys []map[string]any) ([]map[string]any, error) {
	records := cache.listItems
	if entityItems, ok := cache.listByEntity[strings.ToLower(strings.TrimSpace(entity))]; ok {
		records = entityItems
	}
	return testutil.MatchCompositeKeys(records, keys), nil
}

func (cache *fakeVirtualLiveHandlerCache) ListAll(_ context.Context, _ string, entity string) ([]map[string]any, error) {
	cache.listAllCalls = append(cache.listAllCalls, entity)
	source := cache.listItems
	if cache.listByEntity != nil {
		if entityItems, ok := cache.listByEntity[strings.ToLower(strings.TrimSpace(entity))]; ok {
			source = entityItems
		}
	}

	items := make([]map[string]any, 0, len(source))
	for _, item := range source {
		copied := make(map[string]any, len(item))
		for key, value := range item {
			copied[key] = value
		}
		items = append(items, copied)
	}
	return items, nil
}

func (cache *fakeVirtualLiveHandlerCache) ListByPage(_ context.Context, _, _ string, _, _ int) ([]map[string]any, int, error) {
	return cache.listItems, cache.listTotal, nil
}

func (cache *fakeVirtualLiveHandlerCache) HasEntityRecords(_ context.Context, region string, entity string) (bool, error) {
	region = strings.ToLower(strings.TrimSpace(region))
	entity = strings.ToLower(strings.TrimSpace(entity))
	if cache.hasRecords == nil {
		if regionData, ok := cache.byID[region]; ok && len(regionData[entity]) > 0 {
			return true, nil
		}
		if len(cache.listByEntity[entity]) > 0 {
			return true, nil
		}
		return len(cache.listItems) > 0, nil
	}
	return cache.hasRecords[region][entity], nil
}

func TestVirtualLiveByIDEndpointReturnsVirtualLive(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"musicvocals": {
					"29": {
						"id":             29,
						"musicId":        27,
						"caption":        "VIRTUAL SINGER ver.",
						"musicVocalType": "original_song",
					},
				},
				"virtuallivegroups": {
					"77": {
						"id":   77,
						"name": "Group A",
					},
				},
				"virtuallives": {
					"501": {
						"id":                   501,
						"name":                 "after live",
						"assetbundleName":      "vl_501",
						"startAt":              1000,
						"endAt":                2000,
						"screenMvMusicVocalId": 29,
						"virtualLiveType":      "normal",
						"virtualLiveGroupId":   77,
						"virtualItems": []any{
							map[string]any{
								"id":                    1,
								"name":                  "Confetti",
								"assetbundleName":       "cracker_001",
								"effectAssetbundleName": "cracker_001",
								"effectExpressionType":  "throw_effect",
								"virtualItemCategory":   "normal",
								"virtualItemLabelType":  "normal",
								"priority":              10,
								"seq":                   10,
								"costJewel":             10,
								"costVirtualCoin":       30,
							},
						},
						"virtualLiveSchedules": []any{
							map[string]any{"id": 10, "startAt": 1000},
						},
						"virtualLiveSetlists": []any{
							map[string]any{"musicId": 1, "seq": 1},
						},
					},
				},
			},
		},
		listByEntity: map[string][]map[string]any{
			"virtuallivepamphlets": {
				{
					"id":              9001,
					"name":            "Pamphlet A",
					"assetbundleName": "pamphlet_501",
					"flavorText":      "hello",
					"virtualLiveId":   501,
				},
			},
			"virtuallivetickets": {
				{
					"id":                    9101,
					"name":                  "Ticket A",
					"assetbundleName":       "ticket_501",
					"flavorText":            "admit one",
					"virtualLiveTicketType": "normal",
					"virtualLiveId":         501,
				},
			},
		},
	}

	handler := newReadyVirtualLiveHandler(cache)

	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/:id", handler.ByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/501", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if body["id"] != float64(501) {
		t.Fatalf("expected id=501, got %v", body["id"])
	}
	if body["name"] != "after live" {
		t.Fatalf("expected name=after live, got %v", body["name"])
	}
	if _, exists := body["virtualItems"]; exists {
		t.Fatalf("expected virtualItems to be omitted from by-id response")
	}
	if _, exists := body["virtualLiveSchedules"]; exists {
		t.Fatalf("expected virtualLiveSchedules to be omitted from by-id response")
	}
	if _, exists := body["virtualLiveSetlists"]; exists {
		t.Fatalf("expected virtualLiveSetlists to be omitted from by-id response")
	}
	virtualLiveGroupRaw, ok := body["virtualLiveGroup"]
	if !ok {
		t.Fatalf("expected virtualLiveGroup in response")
	}
	virtualLiveGroup, ok := virtualLiveGroupRaw.(map[string]any)
	if !ok {
		t.Fatalf("expected virtualLiveGroup object, got %T", virtualLiveGroupRaw)
	}
	if virtualLiveGroup["id"] != float64(77) {
		t.Fatalf("expected virtualLiveGroup.id=77, got %v", virtualLiveGroup["id"])
	}
	if _, exists := body["virtualLiveGroupId"]; exists {
		t.Fatalf("expected virtualLiveGroupId to be omitted from response")
	}
	screenMvMusicVocalRaw, ok := body["screenMvMusicVocal"]
	if !ok {
		t.Fatalf("expected screenMvMusicVocal in response")
	}
	screenMvMusicVocal, ok := screenMvMusicVocalRaw.(map[string]any)
	if !ok {
		t.Fatalf("expected screenMvMusicVocal object, got %T", screenMvMusicVocalRaw)
	}
	if screenMvMusicVocal["id"] != float64(29) {
		t.Fatalf("expected screenMvMusicVocal.id=29, got %v", screenMvMusicVocal["id"])
	}
	if _, exists := body["screenMvMusicVocalId"]; exists {
		t.Fatalf("expected screenMvMusicVocalId to be omitted from response")
	}
	pamphletRaw, ok := body["pamphlet"]
	if !ok {
		t.Fatalf("expected pamphlet in response")
	}
	pamphlet, ok := pamphletRaw.(map[string]any)
	if !ok {
		t.Fatalf("expected pamphlet object, got %T", pamphletRaw)
	}
	if pamphlet["id"] != float64(9001) {
		t.Fatalf("expected pamphlet.id=9001, got %v", pamphlet["id"])
	}
	if _, exists := pamphlet["virtualLiveId"]; exists {
		t.Fatalf("expected pamphlet.virtualLiveId to be omitted")
	}
	ticketRaw, ok := body["ticket"]
	if !ok {
		t.Fatalf("expected ticket in response")
	}
	ticket, ok := ticketRaw.(map[string]any)
	if !ok {
		t.Fatalf("expected ticket object, got %T", ticketRaw)
	}
	if ticket["id"] != float64(9101) {
		t.Fatalf("expected ticket.id=9101, got %v", ticket["id"])
	}
	if _, exists := ticket["virtualLiveId"]; exists {
		t.Fatalf("expected ticket.virtualLiveId to be omitted")
	}
}

func TestVirtualLiveByIDExpandsVirtualLiveRewardResourceBox(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"virtuallives": {
					"501": {
						"id":              501,
						"name":            "after live",
						"virtualLiveType": "normal",
						"virtualLiveRewards": []any{
							map[string]any{
								"id":              1,
								"resourceBoxId":   7001,
								"virtualLiveId":   501,
								"virtualLiveType": "normal",
							},
						},
					},
				},
				"resourceboxes": {
					"7001": {
						"id":                 7001,
						"resourceBoxPurpose": "virtual_live_reward",
						"resourceBoxType":    "material",
						"details": []any{
							map[string]any{
								"resourceType":     "honor",
								"resourceId":       8801,
								"resourceLevel":    1,
								"resourceQuantity": 1,
								"seq":              1,
							},
						},
					},
				},
				"honors": {
					"8801": {
						"id":          8801,
						"groupId":     9901,
						"honorRarity": "rarity_normal",
						"honorType":   "type_normal",
						"name":        "Test Honor",
						"levels":      []any{},
					},
				},
				"honorgroups": {
					"9901": {
						"id":   9901,
						"name": "Test Honor Group",
					},
				},
			},
		},
		listByEntity: map[string][]map[string]any{
			"resourceboxes": {
				{
					"id":                 7001,
					"resourceBoxPurpose": "virtual_live_reward",
					"resourceBoxType":    "material",
					"details": []any{
						map[string]any{
							"resourceType":     "honor",
							"resourceId":       8801,
							"resourceLevel":    1,
							"resourceQuantity": 1,
							"seq":              1,
						},
					},
				},
			},
		},
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/:id", handler.ByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/501", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	rewardsRaw, ok := body["virtualLiveRewards"]
	if !ok {
		t.Fatalf("expected virtualLiveRewards in response")
	}
	rewards, ok := rewardsRaw.([]any)
	if !ok || len(rewards) != 1 {
		t.Fatalf("expected 1 reward, got %T len=%d", rewardsRaw, len(rewards))
	}
	reward, ok := rewards[0].(map[string]any)
	if !ok {
		t.Fatalf("expected reward object, got %T", rewards[0])
	}
	boxRaw, ok := reward["resourceBox"]
	if !ok || boxRaw == nil {
		t.Fatalf("expected resourceBox to be expanded for virtual_live_reward purpose")
	}
	box, ok := boxRaw.(map[string]any)
	if !ok {
		t.Fatalf("expected resourceBox object, got %T", boxRaw)
	}
	if box["resourceBoxPurpose"] != "virtual_live_reward" {
		t.Fatalf("expected resourceBoxPurpose=virtual_live_reward, got %v", box["resourceBoxPurpose"])
	}
	detailsRaw, ok := box["details"]
	if !ok {
		t.Fatalf("expected details in resourceBox")
	}
	details, ok := detailsRaw.([]any)
	if !ok || len(details) != 1 {
		t.Fatalf("expected 1 detail, got %T len=%d", detailsRaw, len(details))
	}
	detail, ok := details[0].(map[string]any)
	if !ok {
		t.Fatalf("expected detail object, got %T", details[0])
	}
	if detail["resourceType"] != "honor" {
		t.Fatalf("expected detail.resourceType=honor, got %v", detail["resourceType"])
	}
	if detail["resourceId"] != float64(8801) {
		t.Fatalf("expected detail.resourceId=8801, got %v", detail["resourceId"])
	}
	if detail["resourceLevel"] != float64(1) {
		t.Fatalf("expected detail.resourceLevel=1, got %v", detail["resourceLevel"])
	}
	if detail["resourceQuantity"] != float64(1) {
		t.Fatalf("expected detail.resourceQuantity=1, got %v", detail["resourceQuantity"])
	}
	if detail["seq"] != float64(1) {
		t.Fatalf("expected detail.seq=1, got %v", detail["seq"])
	}
	honorRaw, ok := detail["honor"]
	if !ok || honorRaw == nil {
		t.Fatalf("expected honor to be expanded for honor detail")
	}
	honor, ok := honorRaw.(map[string]any)
	if !ok {
		t.Fatalf("expected honor object, got %T", honorRaw)
	}
	if honor["id"] != float64(8801) {
		t.Fatalf("expected honor.id=8801, got %v", honor["id"])
	}
	if honor["name"] != "Test Honor" {
		t.Fatalf("expected honor.name=Test Honor, got %v", honor["name"])
	}
}

func TestVirtualLiveRewardDetailsNameTheirItems(t *testing.T) {
	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"gachatickets": {
					"17": {"id": 17, "name": "Mission Gacha Ticket", "assetbundleName": "mission_gacha_ticket", "gachaDisplayType": "normal"},
				},
				"skillpracticetickets": {"2": {"id": 2, "name": "Skill Score (Intermediate)"}},
			},
		},
	}
	handler := newReadyVirtualLiveHandler(cache)

	rewardContext := virtualLiveRewardContext{lookup: handler.masterDataSync.GetByID, region: "jp"}
	details, err := rewardContext.enrichResourceBoxDetails(context.Background(), []any{
		map[string]any{"resourceType": "gacha_ticket", "resourceId": 17, "resourceQuantity": 1, "seq": 1},
		map[string]any{"resourceType": "skill_practice_ticket", "resourceId": 2, "resourceQuantity": 3, "seq": 2},
		map[string]any{"resourceType": "gacha_ticket", "resourceId": 99, "resourceQuantity": 1, "seq": 3},
		map[string]any{"resourceType": "jewel", "resourceId": 17, "resourceQuantity": 100, "seq": 4},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	ticket := details[0].(map[string]any)
	if ticket["resourceName"] != "Mission Gacha Ticket" || ticket["resourceAssetbundleName"] != "mission_gacha_ticket" {
		t.Fatalf("expected the gacha ticket name and asset bundle, got %v", ticket)
	}
	if details[1].(map[string]any)["resourceName"] != "Skill Score (Intermediate)" {
		t.Fatalf("expected the skill practice ticket name, got %v", details[1])
	}
	for _, index := range []int{2, 3} {
		if _, exists := details[index].(map[string]any)["resourceName"]; exists {
			t.Fatalf("expected detail %d without resourceName, got %v", index, details[index])
		}
	}
}

func TestVirtualLiveByIDSameIDWrongPurposeDoesNotExpandResourceBox(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"virtuallives": {
					"501": {
						"id":              501,
						"name":            "after live",
						"virtualLiveType": "normal",
						"virtualLiveRewards": []any{
							map[string]any{
								"id":              1,
								"resourceBoxId":   7001,
								"virtualLiveId":   501,
								"virtualLiveType": "normal",
							},
						},
					},
				},
				"resourceboxes": {
					"7001": {
						"id":                 7001,
						"resourceBoxPurpose": "event_ranking_reward",
						"resourceBoxType":    "material",
						"details": []any{
							map[string]any{
								"resourceType":     "honor",
								"resourceId":       8801,
								"resourceLevel":    1,
								"resourceQuantity": 1,
								"seq":              1,
							},
						},
					},
				},
			},
		},
		listByEntity: map[string][]map[string]any{
			"resourceboxes": {
				{
					"id":                 7001,
					"resourceBoxPurpose": "event_ranking_reward",
					"resourceBoxType":    "material",
					"details": []any{
						map[string]any{
							"resourceType":     "honor",
							"resourceId":       8801,
							"resourceLevel":    1,
							"resourceQuantity": 1,
							"seq":              1,
						},
					},
				},
			},
		},
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/:id", handler.ByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/501", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	rewards := body["virtualLiveRewards"].([]any)
	reward := rewards[0].(map[string]any)
	if _, ok := reward["resourceBox"]; ok {
		t.Fatalf("expected resourceBox to be absent for wrong-purpose box, got %v", reward["resourceBox"])
	}
}

func TestVirtualLiveByIDMissingResourceBoxStaysSparse(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"virtuallives": {
					"501": {
						"id":              501,
						"name":            "after live",
						"virtualLiveType": "normal",
						"virtualLiveRewards": []any{
							map[string]any{
								"id":              1,
								"resourceBoxId":   7001,
								"virtualLiveId":   501,
								"virtualLiveType": "normal",
							},
						},
					},
				},
			},
		},
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/:id", handler.ByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/501", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	rewards := body["virtualLiveRewards"].([]any)
	reward := rewards[0].(map[string]any)
	if _, ok := reward["resourceBox"]; ok {
		t.Fatalf("expected resourceBox to be absent when box missing, got %v", reward["resourceBox"])
	}
}

func TestVirtualLiveByIDSameIDMultiplePurposesSelectsVirtualLiveReward(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// resourceboxes IDs are NOT unique across resourceBoxPurpose. The reward
	// references resourceBoxId=1, which exists for both event_ranking_reward and
	// virtual_live_reward. The resolver must select the virtual_live_reward one
	// (jewel x300), never the colliding event_ranking_reward record.
	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"virtuallives": {
					"501": {
						"id":              501,
						"name":            "after live",
						"virtualLiveType": "normal",
						"virtualLiveRewards": []any{
							map[string]any{
								"id":              1,
								"resourceBoxId":   1,
								"virtualLiveId":   501,
								"virtualLiveType": "normal",
							},
						},
					},
				},
			},
		},
		listByEntity: map[string][]map[string]any{
			"resourceboxes": {
				{
					"id":                 1,
					"resourceBoxPurpose": "event_ranking_reward",
					"resourceBoxType":    "material",
					"details": []any{
						map[string]any{
							"resourceType":     "jewel",
							"resourceId":       0,
							"resourceLevel":    0,
							"resourceQuantity": 999,
							"seq":              1,
						},
					},
				},
				{
					"id":                 1,
					"resourceBoxPurpose": "virtual_live_reward",
					"resourceBoxType":    "material",
					"details": []any{
						map[string]any{
							"resourceType":     "jewel",
							"resourceId":       0,
							"resourceLevel":    0,
							"resourceQuantity": 300,
							"seq":              1,
						},
					},
				},
			},
		},
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/:id", handler.ByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/501", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	rewards := body["virtualLiveRewards"].([]any)
	if len(rewards) != 1 {
		t.Fatalf("expected 1 reward, got %d", len(rewards))
	}
	reward := rewards[0].(map[string]any)
	boxRaw, ok := reward["resourceBox"]
	if !ok || boxRaw == nil {
		t.Fatalf("expected resourceBox to be expanded for virtual_live_reward purpose")
	}
	box := boxRaw.(map[string]any)
	if box["resourceBoxPurpose"] != "virtual_live_reward" {
		t.Fatalf("expected resourceBoxPurpose=virtual_live_reward, got %v", box["resourceBoxPurpose"])
	}
	details := box["details"].([]any)
	if len(details) != 1 {
		t.Fatalf("expected 1 detail, got %d", len(details))
	}
	detail := details[0].(map[string]any)
	if detail["resourceType"] != "jewel" {
		t.Fatalf("expected detail.resourceType=jewel, got %v", detail["resourceType"])
	}
	if int(detail["resourceQuantity"].(float64)) != 300 {
		t.Fatalf("expected detail.resourceQuantity=300 (virtual_live_reward box), got %v", detail["resourceQuantity"])
	}
}

func TestVirtualLiveItemsByIDEndpointReturnsItems(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"virtuallives": {
					"501": {
						"id":   501,
						"name": "after live",
						"virtualItems": []any{
							map[string]any{
								"id":                    1,
								"name":                  "Confetti",
								"assetbundleName":       "cracker_001",
								"effectAssetbundleName": "cracker_001",
								"effectExpressionType":  "throw_effect",
								"virtualItemCategory":   "normal",
								"virtualItemLabelType":  "normal",
								"priority":              10,
								"seq":                   10,
								"costJewel":             10,
								"costVirtualCoin":       30,
							},
							map[string]any{
								"id":                    2,
								"name":                  "Balloon",
								"assetbundleName":       "baloon_001",
								"effectAssetbundleName": "baloon_001",
								"effectExpressionType":  "throw_effect",
								"virtualItemCategory":   "normal",
								"virtualItemLabelType":  "normal",
								"priority":              20,
								"seq":                   20,
								"costJewel":             30,
								"costVirtualCoin":       90,
							},
						},
					},
				},
			},
		},
	}

	handler := newReadyVirtualLiveHandler(cache)

	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/:id/items", handler.ItemsByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/501/items", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	itemsRaw, ok := body["items"]
	if !ok {
		t.Fatalf("expected items in response")
	}

	items, ok := itemsRaw.([]any)
	if !ok {
		t.Fatalf("expected items array, got %T", itemsRaw)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
}

func TestVirtualLiveSchedulesByIDEndpointReturnsItems(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"virtuallives": {
					"501": {
						"id":   501,
						"name": "after live",
						"virtualLiveSchedules": []any{
							map[string]any{"id": 10, "startAt": 1000},
							map[string]any{"id": 11, "startAt": 2000},
						},
					},
				},
			},
		},
	}

	handler := newReadyVirtualLiveHandler(cache)

	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/:id/schedules", handler.SchedulesByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/501/schedules", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	itemsRaw, ok := body["items"]
	if !ok {
		t.Fatalf("expected items in response")
	}

	items, ok := itemsRaw.([]any)
	if !ok {
		t.Fatalf("expected items array, got %T", itemsRaw)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
}

func TestVirtualLiveSetlistsByIDEndpointReturnsItems(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"virtuallives": {
					"501": {
						"id":   501,
						"name": "after live",
						"virtualLiveSetlists": []any{
							map[string]any{"musicId": 1, "seq": 1},
							map[string]any{"musicId": 2, "seq": 2},
						},
					},
				},
			},
		},
	}

	handler := newReadyVirtualLiveHandler(cache)

	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/:id/setlists", handler.SetlistsByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/501/setlists", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	itemsRaw, ok := body["items"]
	if !ok {
		t.Fatalf("expected items in response")
	}

	items, ok := itemsRaw.([]any)
	if !ok {
		t.Fatalf("expected items array, got %T", itemsRaw)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
}

func TestVirtualLiveAvailableRegionsByIDEndpointReturnsAvailableRegionsWithData(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"virtuallives": {
					"501": {"id": 501},
				},
			},
			"en": {
				"virtuallives": {
					"501": {"id": 501},
				},
			},
			"tw": {
				"virtuallives": {
					"501": {"id": 501},
				},
			},
		},
	}

	statusStore := &fakeVirtualLiveHandlerStatusStore{
		statuses: []masterdata.SyncStatus{
			{Region: "tw", Status: "running"},
			{Region: "en", Status: "success"},
			{Region: "jp", Status: "success"},
		},
	}

	syncUsecase := usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1)
	handler := NewVirtualLiveHandler(syncUsecase)

	router := gin.New()
	router.GET("/api/v1/virtualLives/regions/:id/availability", handler.AvailableRegionsByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/regions/501/availability", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.Code)
	}

	var body struct {
		Regions []string `json:"regions"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	expected := []string{"en", "jp"}
	if !reflect.DeepEqual(body.Regions, expected) {
		t.Fatalf("expected regions %v, got %v", expected, body.Regions)
	}
}

func TestVirtualLiveAvailabilityEndpointUsesPersistedEntityRecords(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"virtuallives": {
					"501": {"id": 501, "name": "persisted-virtual-live"},
				},
			},
		},
		hasRecords: map[string]map[string]bool{
			"jp": {"virtuallives": true},
		},
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/regions/:id/availability", handler.AvailableRegionsByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/regions/501/availability", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	testutil.AssertRegionAvailabilityResponse(t, resp, []string{"jp"})
}

func TestVirtualLiveListEndpointReturnsItems(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("index branch", func(t *testing.T) {
		cache := &fakeVirtualLiveHandlerCache{
			listItems: []map[string]any{
				{
					"id":              501,
					"name":            "after live",
					"assetbundleName": "vl_501",
					"startAt":         1000,
					"endAt":           2000,
					"virtualLiveType": "normal",
					"virtualItems": []any{
						map[string]any{
							"id":                    1,
							"name":                  "Confetti",
							"assetbundleName":       "cracker_001",
							"effectAssetbundleName": "cracker_001",
							"effectExpressionType":  "throw_effect",
							"virtualItemCategory":   "normal",
							"virtualItemLabelType":  "normal",
							"priority":              10,
							"seq":                   10,
							"costJewel":             10,
							"costVirtualCoin":       30,
						},
					},
					"virtualLiveSchedules": []any{
						map[string]any{"id": 10, "startAt": 1000},
					},
					"virtualLiveSetlists": []any{
						map[string]any{"musicId": 1, "seq": 1},
					},
				},
			},
			listTotal: 1,
		}

		assertExactMinimalVirtualLiveListItem(t, requestVirtualLiveListItem(t, cache, "?page=1&page_size=20"))
	})

	t.Run("filtered branch", func(t *testing.T) {
		cache := &fakeVirtualLiveHandlerCache{
			listItems: []map[string]any{
				{
					"id":                   501,
					"name":                 "after live",
					"virtualLiveType":      "normal",
					"assetbundleName":      "vl_501",
					"startAt":              1000,
					"endAt":                2000,
					"virtualLiveGroupId":   77,
					"screenMvMusicVocalId": 29,
					"virtualLiveRewards": []any{
						map[string]any{"resourceBoxId": 7001},
					},
				},
			},
		}

		assertExactMinimalVirtualLiveListItem(t, requestVirtualLiveListItem(t, cache, "?name=after&page=1&page_size=20"))
		if !reflect.DeepEqual(cache.listAllCalls, []string{"virtuallives"}) {
			t.Fatalf("expected list branch to load only virtual lives, got %v", cache.listAllCalls)
		}
	})
}

func assertExactMinimalVirtualLiveListItem(t *testing.T, item map[string]any) {
	t.Helper()
	expected := map[string]any{
		"id":              float64(501),
		"name":            "after live",
		"virtualLiveType": "normal",
		"assetbundleName": "vl_501",
		"startAt":         float64(1000),
		"endAt":           float64(2000),
	}
	if !reflect.DeepEqual(item, expected) {
		t.Fatalf("expected exact minimal list item %v, got %v", expected, item)
	}
}

func requestVirtualLiveListItem(t *testing.T, cache *fakeVirtualLiveHandlerCache, query string) map[string]any {
	t.Helper()

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/list", handler.List)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/list"+query, nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	itemsRaw, ok := body["items"]
	if !ok {
		t.Fatalf("expected items in response")
	}
	items, ok := itemsRaw.([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("expected 1 item, got %T len=%d", itemsRaw, len(items))
	}
	item, ok := items[0].(map[string]any)
	if !ok {
		t.Fatalf("expected item object, got %T", items[0])
	}
	return item
}

func TestVirtualLivePersistedRecordsReturnDataWhenIndexMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"virtuallives": {
					"501": {
						"id":                   501,
						"name":                 "persisted-after-restart",
						"assetbundleName":      "vl_501",
						"startAt":              1000,
						"endAt":                2000,
						"virtualLiveType":      "normal",
						"virtualLiveGroupId":   77,
						"screenMvMusicVocalId": 29,
						"virtualItems": []any{
							map[string]any{
								"id":                    1,
								"name":                  "Confetti",
								"assetbundleName":       "cracker_001",
								"effectAssetbundleName": "cracker_001",
								"effectExpressionType":  "throw_effect",
								"virtualItemCategory":   "normal",
								"virtualItemLabelType":  "normal",
								"priority":              10,
								"seq":                   10,
								"costJewel":             10,
								"costVirtualCoin":       30,
							},
						},
						"virtualLiveSchedules": []any{
							map[string]any{"id": 10, "startAt": 1000},
						},
						"virtualLiveSetlists": []any{
							map[string]any{"musicId": 1, "seq": 1},
						},
					},
				},
			},
		},
		listItems: []map[string]any{
			{
				"id":              501,
				"name":            "persisted-after-restart",
				"assetbundleName": "vl_501",
				"virtualLiveType": "normal",
				"virtualItems": []any{
					map[string]any{
						"id":                    1,
						"name":                  "Confetti",
						"assetbundleName":       "cracker_001",
						"effectAssetbundleName": "cracker_001",
						"effectExpressionType":  "throw_effect",
						"virtualItemCategory":   "normal",
						"virtualItemLabelType":  "normal",
						"priority":              10,
						"seq":                   10,
						"costJewel":             10,
						"costVirtualCoin":       30,
					},
				},
				"virtualLiveSchedules": []any{
					map[string]any{"id": 10, "startAt": 1000},
				},
				"virtualLiveSetlists": []any{
					map[string]any{"musicId": 1, "seq": 1},
				},
			},
		},
		listTotal: 1,
		hasRecords: map[string]map[string]bool{
			"jp": {"virtuallives": true},
		},
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/:id", handler.ByID)
	router.GET("/api/v1/virtualLives/:region/:id/items", handler.ItemsByID)
	router.GET("/api/v1/virtualLives/:region/:id/schedules", handler.SchedulesByID)
	router.GET("/api/v1/virtualLives/:region/:id/setlists", handler.SetlistsByID)
	router.GET("/api/v1/virtualLives/:region/list", handler.List)

	testCases := []struct {
		name string
		path string
	}{
		{name: "by id", path: "/api/v1/virtualLives/jp/501"},
		{name: "items", path: "/api/v1/virtualLives/jp/501/items"},
		{name: "schedules", path: "/api/v1/virtualLives/jp/501/schedules"},
		{name: "setlists", path: "/api/v1/virtualLives/jp/501/setlists"},
		{name: "list", path: "/api/v1/virtualLives/jp/list?page=1&page_size=20"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, testCase.path, nil)
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)

			if resp.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
			}
		})
	}
}

func virtualLiveListFixture() []map[string]any {
	return []map[string]any{
		{
			"id":              501,
			"name":            "After Live Concert",
			"assetbundleName": "vl_501",
			"virtualLiveType": "normal",
		},
		{
			"id":              502,
			"name":            "Beginner Live Show",
			"assetbundleName": "vl_502",
			"virtualLiveType": "beginner",
		},
		{
			"id":              503,
			"name":            "Cheerful Carnival",
			"assetbundleName": "vl_503",
			"virtualLiveType": "cheerful_carnival",
		},
	}
}

func TestVirtualLiveListFilterByNameMatchesNormalizedSubstring(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		listItems: virtualLiveListFixture(),
		listTotal: 3,
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/list", handler.List)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/list?name=after%20live&page=1&page_size=20", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	items := body["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 item matching name filter, got %d", len(items))
	}
	item := items[0].(map[string]any)
	if item["id"] != float64(501) {
		t.Fatalf("expected matched id=501, got %v", item["id"])
	}
}

func TestVirtualLiveListFilterByExactID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		listItems: virtualLiveListFixture(),
		listTotal: 3,
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/list", handler.List)

	// id is parsed as a numeric value, so zero-padded (+501, 0501) and plain
	// (502) forms must match the underlying record id exactly.
	cases := []struct {
		name   string
		query  string
		wantID float64
	}{
		{"plain", "id=502", 502},
		{"zero-padded", "id=0501", 501},
		{"explicit-plus", "id=%2B501", 501},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/list?"+tc.query+"&page=1&page_size=20", nil)
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)

			if resp.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
			}

			var body map[string]any
			if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			items := body["items"].([]any)
			if len(items) != 1 || items[0].(map[string]any)["id"] != tc.wantID {
				t.Fatalf("expected exactly id=%v, got %v", tc.wantID, body["items"])
			}
		})
	}
}

func TestVirtualLiveListFilterByTypeUsesORWithinParameterAndANDWithOthers(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		listItems: virtualLiveListFixture(),
		listTotal: 3,
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/list", handler.List)

	// Comma-separated OR within the type parameter; trims and de-duplicates.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/list?virtual_live_type=normal,%20beginner%20,normal&page=1&page_size=20", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	items := body["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected 2 items from OR'd types, got %d", len(items))
	}
	for _, it := range items {
		typ := it.(map[string]any)["virtualLiveType"]
		if typ != "normal" && typ != "beginner" {
			t.Fatalf("unexpected type in OR result: %v", typ)
		}
	}
}

func TestVirtualLiveListFilterByUnknownTypeReturnsNoMatches(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		listItems: virtualLiveListFixture(),
		listTotal: 3,
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/list", handler.List)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/list?virtual_live_type=does_not_exist&page=1&page_size=20", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	items := body["items"].([]any)
	if len(items) != 0 {
		t.Fatalf("expected 0 items for unknown type, got %d", len(items))
	}
}

func TestVirtualLiveListFilterRejectsNonNumericID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		listItems: virtualLiveListFixture(),
		listTotal: 3,
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/list", handler.List)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/list?id=abc&page=1&page_size=20", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400 for non-numeric id, got %d: %s", resp.Code, resp.Body.String())
	}
}

func TestVirtualLiveListCombinesFiltersWithAND(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		listItems: virtualLiveListFixture(),
		listTotal: 3,
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/list", handler.List)

	// name "live" matches all three; type filter restricts to beginner only.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/list?name=live&virtual_live_type=beginner&page=1&page_size=20", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	items := body["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != float64(502) {
		t.Fatalf("expected exactly id=502 from combined filters, got %v", body["items"])
	}
}

func TestVirtualLiveListDefaultBranchPreservedWhenNoNewFilter(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		listItems: virtualLiveListFixture(),
		listTotal: 3,
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/list", handler.List)

	// No name/id/type filter; spoiler=true (default) and no sort => index-page branch.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/list?page=1&page_size=20", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	items := body["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("expected default branch to return all 3 items, got %d", len(items))
	}
	pagination := body["pagination"].(map[string]any)
	if int(pagination["total"].(float64)) != 3 {
		t.Fatalf("expected pagination.total=3, got %v", pagination["total"])
	}
}

func TestVirtualLiveItemsEndpointPassesThroughRawPayload(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// Item includes a sentinel field NOT modeled by VirtualLiveItem DTO plus a
	// zero value, proving the endpoint forwards raw payloads unchanged.
	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"virtuallives": {
					"501": {
						"id":   501,
						"name": "after live",
						"virtualItems": []any{
							map[string]any{
								"id":                    1,
								"name":                  "Confetti",
								"assetbundleName":       "cracker_001",
								"effectAssetbundleName": "cracker_001",
								"effectExpressionType":  "throw_effect",
								"virtualItemCategory":   "normal",
								"virtualItemLabelType":  "normal",
								"priority":              10,
								"seq":                   10,
								"costJewel":             10,
								"costVirtualCoin":       30,
								"cheerPoint":            5,
								"unit":                  "",
								"unmodeledSentinel":     "keep-me",
							},
						},
					},
				},
			},
		},
	}

	handler := newReadyVirtualLiveHandler(cache)
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/:id/items", handler.ItemsByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/501/items", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(body.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(body.Items))
	}
	item := body.Items[0]
	if item["name"] != "Confetti" {
		t.Fatalf("expected name=Confetti, got %v", item["name"])
	}
	if int(item["cheerPoint"].(float64)) != 5 {
		t.Fatalf("expected cheerPoint=5, got %v", item["cheerPoint"])
	}
	if item["unmodeledSentinel"] != "keep-me" {
		t.Fatalf("expected passthrough of unmodeled sentinel field, got %v", item["unmodeledSentinel"])
	}
	if item["unit"] != "" {
		t.Fatalf("expected zero-value unit to be preserved, got %v", item["unit"])
	}
}

func TestVirtualLiveByIDReadsRewardBoxesByCompositeKey(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {"virtuallives": {"501": {
				"id": 501,
				"virtualLiveRewards": []any{
					map[string]any{"id": 1, "resourceBoxId": 1},
					map[string]any{"id": 2, "resourceBoxId": 2},
				},
			}}},
		},
		listByEntity: map[string][]map[string]any{
			"resourceboxes": {
				{"id": 1, "resourceBoxPurpose": "event_ranking_reward", "details": []any{map[string]any{"resourceType": "jewel", "resourceQuantity": 999}}},
				{"id": 1, "resourceBoxPurpose": "virtual_live_reward", "details": []any{map[string]any{"resourceType": "jewel", "resourceQuantity": 300}}},
				{"id": 2, "resourceBoxPurpose": "virtual_live_reward", "details": []any{map[string]any{"resourceType": "jewel", "resourceQuantity": 50}}},
			},
		},
	}
	body := requestVirtualLiveByID(t, cache, "501")
	for index, wantQuantity := range []float64{300, 50} {
		reward := body["virtualLiveRewards"].([]any)[index].(map[string]any)
		box, _ := reward["resourceBox"].(map[string]any)
		details, _ := box["details"].([]any)
		if len(details) != 1 || details[0].(map[string]any)["resourceQuantity"] != wantQuantity {
			t.Fatalf("reward %d: expected the virtual_live_reward box, got %v", index, box)
		}
	}
	for _, entity := range cache.listAllCalls {
		if entity == "resourceboxes" {
			t.Fatalf("expected no full resourceboxes read, got %v", cache.listAllCalls)
		}
	}
}

func TestVirtualLiveByIDExpandsSoloLiveCheerCoinRewards(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"virtuallives": {"491": {
					"id":              491,
					"virtualLiveType": "solo_virtual_live",
					"virtualLiveTotalCheerPointRewards": []any{
						map[string]any{"id": 1, "virtualLiveId": 491, "threshold": 300, "resourceBoxId": 101001},
						map[string]any{"id": 4, "virtualLiveId": 491, "threshold": 3000, "resourceBoxId": 101004},
					},
					"virtualLiveTotalCheerPointSurplusReward": map[string]any{"id": 1, "virtualLiveId": 491, "basePoint": 10, "resourceBoxId": 1},
					"virtualLiveVirtualItemOverrideCost": map[string]any{
						"id": 1, "virtualLiveId": 491, "costResourceType": "material", "costResourceId": 282, "assetbundleName": "virtual_cheer_coin",
					},
				}},
				"materials": {
					"101": {"id": 101, "name": "一歌の想いのカケラ"},
					"282": {"id": 282, "name": "バーチャルエールコイン"},
				},
				"mysekaimaterials": {"35": {"id": 35, "name": "スカイブルーメモリア", "iconAssetbundleName": "item_memoria_1"}},
			},
		},
		listByEntity: map[string][]map[string]any{
			"resourceboxes": {
				{"id": 101001, "resourceBoxPurpose": "virtual_live_total_cheer_point_reward", "details": []any{
					map[string]any{"resourceType": "material", "resourceId": 101, "resourceQuantity": 100, "seq": 1},
				}},
				{"id": 101004, "resourceBoxPurpose": "virtual_live_total_cheer_point_reward", "details": []any{
					map[string]any{"resourceType": "mysekai_material", "resourceId": 35, "resourceQuantity": 5, "seq": 1},
				}},
				// Box 1 exists under several purposes; only the surplus one applies.
				{"id": 1, "resourceBoxPurpose": "virtual_live_cheer_point_reward", "details": []any{
					map[string]any{"resourceType": "jewel", "resourceQuantity": 999},
				}},
				{"id": 1, "resourceBoxPurpose": "virtual_live_total_cheer_point_surplus_reward", "details": []any{
					map[string]any{"resourceType": "material", "resourceId": 101, "resourceQuantity": 1, "seq": 1},
				}},
			},
		},
	}
	body := requestVirtualLiveByID(t, cache, "491")

	rewards, _ := body["virtualLiveTotalCheerPointRewards"].([]any)
	if len(rewards) != 2 {
		t.Fatalf("expected 2 total cheer point rewards, got %v", body["virtualLiveTotalCheerPointRewards"])
	}
	first := rewards[0].(map[string]any)
	assertVirtualLiveFields(t, "first threshold", first, map[string]any{"threshold": float64(300)})
	assertVirtualLiveFields(t, "threshold reward", onlyRewardDetail(t, first), map[string]any{
		"resourceName": "一歌の想いのカケラ", "resourceQuantity": float64(100),
	})
	assertVirtualLiveFields(t, "MySekai material reward", onlyRewardDetail(t, rewards[1].(map[string]any)), map[string]any{
		"resourceName": "スカイブルーメモリア", "resourceAssetbundleName": "item_memoria_1",
	})

	surplus, _ := body["virtualLiveTotalCheerPointSurplusReward"].(map[string]any)
	assertVirtualLiveFields(t, "surplus", surplus, map[string]any{"basePoint": float64(10)})
	assertVirtualLiveFields(t, "surplus purpose box", onlyRewardDetail(t, surplus), map[string]any{
		"resourceType": "material", "resourceQuantity": float64(1),
	})

	cost, _ := body["virtualLiveVirtualItemOverrideCost"].(map[string]any)
	assertVirtualLiveFields(t, "cheer item cost", cost, map[string]any{
		"costResourceName": "バーチャルエールコイン", "assetbundleName": "virtual_cheer_coin",
	})
	if slices.Contains(cache.listAllCalls, "resourceboxes") {
		t.Fatalf("expected no full resourceboxes read, got %v", cache.listAllCalls)
	}
}

// requestVirtualLiveByID serves GET /virtualLives/jp/{id} from cache and
// returns the decoded 200 response.
func requestVirtualLiveByID(t *testing.T, cache *fakeVirtualLiveHandlerCache, id string) map[string]any {
	t.Helper()
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/:id", newReadyVirtualLiveHandler(cache).ByID)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/"+id, nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	return body
}

// onlyRewardDetail returns the single detail of a reward's expanded box.
func onlyRewardDetail(t *testing.T, reward map[string]any) map[string]any {
	t.Helper()
	box, _ := reward["resourceBox"].(map[string]any)
	details, _ := box["details"].([]any)
	if len(details) != 1 {
		t.Fatalf("expected one reward detail, got %v", reward)
	}
	return details[0].(map[string]any)
}

// assertVirtualLiveFields checks that got holds each wanted field value.
func assertVirtualLiveFields(t *testing.T, label string, got map[string]any, want map[string]any) {
	t.Helper()
	for key, value := range want {
		if got[key] != value {
			t.Fatalf("%s: expected %s=%v, got %v", label, key, value, got)
		}
	}
}

func TestVirtualLiveListItemsCarryTheirGroup(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {"virtuallivegroups": {"2": {
				"id": 2, "name": "6th Anniversary スペシャルソロライブ", "assetbundleName": "6th_anniversary_soro_live",
				"virtualLiveGroupType": "solo_virtual_live", "startAt": 1000, "endAt": 2000,
			}}},
		},
		listItems: []map[string]any{{
			"id": 491, "name": "solo", "virtualLiveType": "solo_virtual_live", "assetbundleName": "vlentrance_00491",
			"startAt": 1000, "endAt": 2000, "virtualLiveGroupId": 2,
		}},
		listTotal: 1,
	}

	item := requestVirtualLiveListItem(t, cache, "?virtual_live_type=solo_virtual_live")
	want := map[string]any{
		"id": float64(2), "name": "6th Anniversary スペシャルソロライブ",
		"assetbundleName": "6th_anniversary_soro_live", "virtualLiveGroupType": "solo_virtual_live",
	}
	if !reflect.DeepEqual(item["virtualLiveGroup"], want) {
		t.Fatalf("expected the list item's group %v, got %v", want, item["virtualLiveGroup"])
	}
}

func TestVirtualLiveListFilterByCharacterMatchesAnyUnitVersion(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeVirtualLiveHandlerCache{
		listByEntity: map[string][]map[string]any{
			"gamecharacterunits": {
				{"id": 21, "gameCharacterId": 21, "unit": "piapro"},
				{"id": 27, "gameCharacterId": 21, "unit": "light_sound"},
				{"id": 1, "gameCharacterId": 1, "unit": "light_sound"},
				{"id": 5, "gameCharacterId": 5, "unit": "idol"},
			},
			"virtuallives": {
				{"id": 501, "name": "Miku solo", "virtualLiveType": "normal", "startAt": 1000,
					"virtualLiveCharacters": []any{map[string]any{"gameCharacterUnitId": 21}}},
				{"id": 502, "name": "Leo/need with Miku", "virtualLiveType": "normal", "startAt": 2000,
					"virtualLiveCharacters": []any{map[string]any{"gameCharacterUnitId": 1}, map[string]any{"gameCharacterUnitId": 27}}},
				{"id": 503, "name": "MMJ", "virtualLiveType": "normal", "startAt": 3000,
					"virtualLiveCharacters": []any{map[string]any{"gameCharacterUnitId": 5}}},
			},
		},
	}
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/list", newReadyVirtualLiveHandler(cache).List)

	ids := func(query string) []any {
		t.Helper()
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/list?"+query, nil))
		if resp.Code != http.StatusOK {
			t.Fatalf("%s: expected status 200, got %d: %s", query, resp.Code, resp.Body.String())
		}
		var body struct {
			Items      []map[string]any `json:"items"`
			Pagination map[string]any   `json:"pagination"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		result := make([]any, 0, len(body.Items))
		for _, item := range body.Items {
			if _, leaked := item["virtualLiveCharacters"]; leaked {
				t.Fatalf("list item leaks detail fields: %v", item)
			}
			result = append(result, item["id"])
		}
		if body.Pagination["total"] != float64(len(result)) {
			t.Fatalf("%s: total %v for %d items", query, body.Pagination["total"], len(result))
		}
		return result
	}

	for _, testCase := range []struct {
		query string
		want  []any
	}{
		{query: "character=21", want: []any{501.0, 502.0}},
		{query: "character=1,5", want: []any{502.0, 503.0}},
		{query: "character=21&name=solo", want: []any{501.0}},
		{query: "character=21&sort_by=startAt&sort_order=desc", want: []any{502.0, 501.0}},
		{query: "character=99", want: []any{}},
		{query: "character=21,,21", want: []any{501.0, 502.0}},
	} {
		if got := ids(testCase.query); !reflect.DeepEqual(got, testCase.want) {
			t.Fatalf("%s: got ids %v, want %v", testCase.query, got, testCase.want)
		}
	}
}

func TestVirtualLiveListRejectsNonNumericCharacter(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/list", newReadyVirtualLiveHandler(&fakeVirtualLiveHandlerCache{listItems: virtualLiveListFixture()}).List)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/list?character=miku", nil))
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", resp.Code, resp.Body.String())
	}
}

// projectionVirtualLiveCache answers projection and index-key reads the way
// the PostgreSQL store does, so a test can tell them apart from full reads.
type projectionVirtualLiveCache struct {
	*fakeVirtualLiveHandlerCache
}

func (cache *projectionVirtualLiveCache) LoadProjection(_ context.Context, _ string, entity string) (*masterdata.Projection, error) {
	records := cache.listByEntity[entity]
	keys := make([]string, len(records))
	for position, record := range records {
		keys[position], _ = masterdata.CanonicalKeyPart(record["id"])
	}
	return masterdata.BuildProjection(entity, keys, records), nil
}

func (cache *projectionVirtualLiveCache) ListKeysByIndex(_ context.Context, _ string, entity string, index string, lookups [][]any) ([][]string, error) {
	results := make([][]string, len(lookups))
	for position, lookup := range lookups {
		key, _ := masterdata.IndexLookupKey(lookup...)
		results[position] = []string{}
		for _, record := range cache.listByEntity[entity] {
			if slices.Contains(masterdata.IndexKeys(record, index), key) {
				recordKey, _ := masterdata.CanonicalKeyPart(record["id"])
				results[position] = append(results[position], recordKey)
			}
		}
	}
	return results, nil
}

func TestVirtualLiveFilteredListReadsNoFullVirtualLives(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &projectionVirtualLiveCache{fakeVirtualLiveHandlerCache: &fakeVirtualLiveHandlerCache{
		listByEntity: map[string][]map[string]any{
			"gamecharacterunits": {{"id": 1, "gameCharacterId": 1}},
			"virtuallives": {
				{"id": 501, "name": "A", "startAt": 1000, "virtualLiveCharacters": []any{map[string]any{"gameCharacterUnitId": 1}}},
				{"id": 502, "name": "B", "startAt": 2000, "virtualLiveCharacters": []any{map[string]any{"gameCharacterUnitId": 2}}},
			},
		},
	}}
	statusStore := &fakeVirtualLiveHandlerStatusStore{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}}}
	router := gin.New()
	router.GET("/api/v1/virtualLives/:region/list", NewVirtualLiveHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1)).List)

	for _, query := range []string{"character=1", "name=a", "spoiler=false"} {
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/v1/virtualLives/jp/list?"+query, nil))
		if resp.Code != http.StatusOK {
			t.Fatalf("%s: expected status 200, got %d: %s", query, resp.Code, resp.Body.String())
		}
	}
	if slices.Contains(cache.listAllCalls, "virtuallives") {
		t.Fatalf("expected no full virtuallives read, got ListAll calls %v", cache.listAllCalls)
	}
}
