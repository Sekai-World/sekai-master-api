package cards

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/sync/errgroup"

	"sekai-master-api/internal/logging"
	"sekai-master-api/internal/transport/http/handlers/shared"
	"sekai-master-api/internal/transport/http/response"
	"sekai-master-api/internal/usecase"
)

type CardHandler struct {
	masterDataSync *usecase.MasterDataSyncUsecase
}

const maxBatchCardIDs = 100

var sortableCardFields = []string{
	"id",
	"seq",
	"attr",
	"supportUnit",
	"cardSkillName",
	"prefix",
	"assetbundleName",
	"gachaPhrase",
	"flavorText",
	"releaseAt",
	"archivePublishedAt",
	"initialSpecialTrainingStatus",
}

func NewCardHandler(masterDataSync *usecase.MasterDataSyncUsecase) *CardHandler {
	return &CardHandler{masterDataSync: masterDataSync}
}

// ByID godoc
// @Summary Get card basic info by id
// @Tags cards
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Card ID"
// @Success 200 {object} shared.CardObjectResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /cards/{region}/{id} [get]
func (handler *CardHandler) ByID(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.TrimSpace(c.Param("region"))
	id := strings.TrimSpace(c.Param("id"))
	if region == "" || id == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region and id are required")
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "cards") {
		return
	}

	record, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "cards", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "CARD_NOT_FOUND", "card not found")
		return
	}

	rarities, err := handler.loadCardRarities(c.Request.Context(), region)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to enrich card")
		return
	}
	item, err := handler.buildCardBase(c.Request.Context(), region, record, rarities, handler.masterDataSync.GetByID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to enrich card")
		return
	}
	response.JSON(c, http.StatusOK, item)
}

// Batch godoc
// @Summary Get card metadata by IDs
// @Tags cards
// @Produce json
// @Param region path string true "Region"
// @Param ids query string true "Comma-separated card IDs (up to 100)"
// @Success 200 {object} shared.CardBatchItemsResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /cards/{region}/batch [get]
func (handler *CardHandler) Batch(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.TrimSpace(c.Param("region"))
	if region == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region is required")
		return
	}

	ids, errMessage := parseBatchCardIDs(c)
	if errMessage != "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", errMessage)
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "cards") {
		return
	}

	items := make([]shared.CardBatchItemResponse, 0, len(ids))
	for _, id := range ids {
		record, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "cards", id)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card batch")
			return
		}
		if !found {
			continue
		}

		items = append(items, shared.CardBatchItemResponse{
			ID:              record["id"],
			Prefix:          record["prefix"],
			AssetbundleName: record["assetbundleName"],
			Attr:            record["attr"],
			RarityType:      record["cardRarityType"],
		})
	}

	response.JSON(c, http.StatusOK, shared.CardBatchItemsResponse{Items: items})
}

func parseBatchCardIDs(c *gin.Context) ([]string, string) {
	values := c.QueryArray("ids")
	if len(values) == 0 {
		return nil, "ids is required"
	}

	ids := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			rawID := strings.TrimSpace(part)
			if rawID == "" {
				return nil, "ids must contain positive integer IDs"
			}

			parsedID, err := strconv.ParseInt(rawID, 10, 64)
			if err != nil || parsedID <= 0 {
				return nil, "ids must contain positive integer IDs"
			}

			normalizedID := strconv.FormatInt(parsedID, 10)
			if _, exists := seen[normalizedID]; exists {
				continue
			}
			if len(ids) >= maxBatchCardIDs {
				return nil, "ids must contain no more than 100 IDs"
			}

			seen[normalizedID] = struct{}{}
			ids = append(ids, normalizedID)
		}
	}

	if len(ids) == 0 {
		return nil, "ids is required"
	}

	return ids, ""
}

// AvailableRegionsByID godoc
// @Summary Get available regions for a card id
// @Tags cards
// @Produce json
// @Param id path string true "Card ID"
// @Success 200 {object} shared.RegionAvailabilityResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /cards/regions/{id}/availability [get]
func (handler *CardHandler) AvailableRegionsByID(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "id is required")
		return
	}

	regions, err := shared.AvailableRegionsByID(c.Request.Context(), handler.masterDataSync, "cards", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card available regions")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"regions": regions})
}

// ParamsByID godoc
// @Summary Get card params by id
// @Tags cards
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Card ID"
// @Success 200 {object} shared.CardParamsResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /cards/{region}/{id}/params [get]
func (handler *CardHandler) ParamsByID(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.TrimSpace(c.Param("region"))
	id := strings.TrimSpace(c.Param("id"))
	if region == "" || id == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region and id are required")
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "cards") {
		return
	}

	record, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "cards", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card params")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "CARD_NOT_FOUND", "card not found")
		return
	}

	params, err := handler.buildCardParams(c.Request.Context(), region, id, record)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card params")
		return
	}

	response.JSON(c, http.StatusOK, params)
}

// EpisodesByID godoc
// @Summary Get card episodes by card id
// @Tags cards
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Card ID"
// @Success 200 {object} shared.CardEpisodesResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /cards/{region}/{id}/episodes [get]
func (handler *CardHandler) EpisodesByID(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.TrimSpace(c.Param("region"))
	id := strings.TrimSpace(c.Param("id"))
	if region == "" || id == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region and id are required")
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "cards") {
		return
	}

	_, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "cards", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "CARD_NOT_FOUND", "card not found")
		return
	}

	items, err := handler.buildCardDetailEpisodes(c.Request.Context(), region, id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card episodes")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{
		"items": items,
	})
}

// EventsByID godoc
// @Summary Get card events by card id
// @Tags cards
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Card ID"
// @Success 200 {object} shared.CardEventsResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /cards/{region}/{id}/events [get]
func (handler *CardHandler) EventsByID(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.TrimSpace(c.Param("region"))
	id := strings.TrimSpace(c.Param("id"))
	if region == "" || id == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region and id are required")
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "cards") {
		return
	}

	cardRecord, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "cards", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "CARD_NOT_FOUND", "card not found")
		return
	}

	items, err := handler.buildCardDetailEvents(c.Request.Context(), region, id, cardRecord)
	if errors.Is(err, errCardEventBonusQuery) {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card event bonuses")
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card events")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{
		"items": items,
	})
}

// GachaByID godoc
// @Summary Get card gacha banners by card id
// @Description Returns gacha banners where the specified card appears as a pickup card
// @Tags cards
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Card ID"
// @Success 200 {object} shared.CardGachaResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /cards/{region}/{id}/gachas [get]
func (handler *CardHandler) GachaByID(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.TrimSpace(c.Param("region"))
	id := strings.TrimSpace(c.Param("id"))
	if region == "" || id == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region and id are required")
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "cards") {
		return
	}

	_, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "cards", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "CARD_NOT_FOUND", "card not found")
		return
	}

	gachas, err := handler.cardPickupGachas(c.Request.Context(), region, id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "GACHA_QUERY_ERROR", "failed to query gachas")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{
		"gachas": gachas,
	})
}

// cardEventBonusData carries the two collections the deck-bonus match
// needs, loaded once per request instead of once per event-card row (the
// previous per-row reads made every card-events listing re-read the full
// eventdeckbonuses and gamecharacterunits collections for each row).
type cardEventBonusData struct {
	deckBonuses        []map[string]any
	gameCharacterUnits []map[string]any
}

// loadCardEventBonusData reads the deck bonuses of the events the card's event
// rows belong to, through the eventId index.
func (handler *CardHandler) loadCardEventBonusData(ctx context.Context, region string, eventCards []map[string]any) (cardEventBonusData, error) {
	lookups := make([][]any, 0, len(eventCards))
	for _, eventCard := range eventCards {
		if eventID := shared.NormalizeAnyID(eventCard["eventId"]); eventID != "" {
			lookups = append(lookups, []any{eventID})
		}
	}
	matches, err := handler.masterDataSync.ListByIndex(ctx, region, "eventdeckbonuses", "eventId", lookups)
	if err != nil {
		return cardEventBonusData{}, err
	}
	deckBonuses := slices.Concat(matches...)
	gameCharacterUnits, err := handler.masterDataSync.ListAll(ctx, region, "gamecharacterunits")
	if err != nil {
		return cardEventBonusData{}, err
	}
	return cardEventBonusData{deckBonuses: deckBonuses, gameCharacterUnits: gameCharacterUnits}, nil
}

func (handler *CardHandler) buildCardEventBonusRange(eventID string, card map[string]any, eventCard map[string]any, bonusData cardEventBonusData) (float64, float64, bool, error) {
	eventIDNumber, ok := intFromAny(eventID)
	if !ok {
		return 0, 0, false, nil
	}

	characterID, ok := intFromAny(card["characterId"])
	if !ok {
		return 0, 0, false, nil
	}

	rarityType, ok := stringFromAny(card["cardRarityType"])
	if !ok {
		return 0, 0, false, nil
	}

	baseBonus := numberFromAnyOrZero(eventCard["bonusRate"])
	deckBonus, specialBonus := cardEventDeckBonus(bonusData, eventIDNumber, card, characterID)
	baseBonus += deckBonus + specialBonus

	rarityMin, rarityMax, ok := masterRankBonusRange(eventIDNumber, rarityType)
	if !ok {
		return 0, 0, false, nil
	}

	return baseBonus + rarityMin, baseBonus + rarityMax, true, nil
}

func cardEventDeckBonus(bonusData cardEventBonusData, eventID int, card map[string]any, characterID int) (float64, float64) {
	unitByID := buildGameCharacterUnitIndex(bonusData.gameCharacterUnits)
	cardAttr, _ := stringFromAny(card["attr"])
	cardSupportUnit, _ := stringFromAny(card["supportUnit"])
	deckBonus := matchEventDeckBonusRate(bonusData.deckBonuses, unitByID, eventID, cardAttr, cardSupportUnit, characterID)
	specialBonus := virtualSingerSpecialBonus(bonusData.deckBonuses, unitByID, eventID, cardSupportUnit, characterID)
	return deckBonus, specialBonus
}

func buildGameCharacterUnitIndex(gameCharacterUnits []map[string]any) map[int]map[string]any {
	unitByID := make(map[int]map[string]any, len(gameCharacterUnits))
	for _, unit := range gameCharacterUnits {
		if unitID, ok := intFromAny(unit["id"]); ok {
			unitByID[unitID] = unit
		}
	}
	return unitByID
}

func matchEventDeckBonusRate(deckBonuses []map[string]any, unitByID map[int]map[string]any, eventID int, cardAttr string, cardSupportUnit string, characterID int) float64 {
	for _, deckBonus := range deckBonuses {
		if rate, matched := matchDeckBonusRow(deckBonus, unitByID, eventID, cardAttr, cardSupportUnit, characterID); matched {
			return rate
		}
	}
	return 0
}

func matchDeckBonusRow(deckBonus map[string]any, unitByID map[int]map[string]any, eventID int, cardAttr string, cardSupportUnit string, characterID int) (float64, bool) {
	if bonusEventID, ok := intFromAny(deckBonus["eventId"]); !ok || bonusEventID != eventID {
		return 0, false
	}

	deckAttr, hasDeckAttr := stringFromAny(deckBonus["cardAttr"])
	rate := numberFromAnyOrZero(deckBonus["bonusRate"])
	if _, hasGameCharacterUnitID := intFromAny(deckBonus["gameCharacterUnitId"]); !hasGameCharacterUnitID {
		if hasDeckAttr && deckAttr == cardAttr {
			return rate, true
		}
		return 0, false
	}

	unitCode, ok := deckBonusRowUnitForCharacter(deckBonus, unitByID, characterID)
	if !ok {
		return 0, false
	}
	if !deckBonusUnitMatchesCard(unitCode, cardAttr, hasDeckAttr, deckAttr, cardSupportUnit, characterID) {
		return 0, false
	}
	return rate, true
}

func deckBonusRowUnitForCharacter(deckBonus map[string]any, unitByID map[int]map[string]any, characterID int) (string, bool) {
	unitID, ok := intFromAny(deckBonus["gameCharacterUnitId"])
	if !ok {
		return "", false
	}
	unit, found := unitByID[unitID]
	if !found {
		return "", false
	}
	if unitCharacterID, ok := intFromAny(unit["gameCharacterId"]); !ok || unitCharacterID != characterID {
		return "", false
	}
	unitCode, _ := stringFromAny(unit["unit"])
	return unitCode, true
}

func deckBonusUnitMatchesCard(unitCode string, cardAttr string, hasDeckAttr bool, deckAttr string, cardSupportUnit string, characterID int) bool {
	if characterID >= 21 && unitCode != "piapro" && cardSupportUnit != unitCode {
		return false
	}
	return !hasDeckAttr || deckAttr == cardAttr
}

func virtualSingerSpecialBonus(deckBonuses []map[string]any, unitByID map[int]map[string]any, eventID int, cardSupportUnit string, characterID int) float64 {
	if characterID < 21 {
		return 0
	}
	for _, deckBonus := range deckBonuses {
		if bonusEventID, ok := intFromAny(deckBonus["eventId"]); !ok || bonusEventID != eventID {
			continue
		}
		unitCode, ok := deckBonusRowUnitForCharacter(deckBonus, unitByID, characterID)
		if !ok || (unitCode != "piapro" && cardSupportUnit != "none") {
			continue
		}
		if eventID >= 135 {
			return 25
		}
		return 15
	}
	return 0
}

func masterRankBonusRange(eventID int, rarityType string) (float64, float64, bool) {
	masterRankBonusVersions := []struct {
		maxEventID int
		bonuses    map[string][2]float64
	}{
		{
			maxEventID: 35,
			bonuses: map[string][2]float64{
				"rarity_1":        {0, 0},
				"rarity_2":        {0, 0},
				"rarity_3":        {0, 0},
				"rarity_4":        {0, 0},
				"rarity_birthday": {0, 0},
			},
		},
		{
			maxEventID: 53,
			bonuses: map[string][2]float64{
				"rarity_1":        {0, 0.5},
				"rarity_2":        {0, 1},
				"rarity_3":        {0, 5},
				"rarity_4":        {0, 10},
				"rarity_birthday": {0, 7.5},
			},
		},
		{
			maxEventID: 107,
			bonuses: map[string][2]float64{
				"rarity_1":        {0, 0.5},
				"rarity_2":        {0, 1},
				"rarity_3":        {0, 5},
				"rarity_4":        {0, 15},
				"rarity_birthday": {0, 10},
			},
		},
		{
			maxEventID: 999,
			bonuses: map[string][2]float64{
				"rarity_1":        {0, 0.5},
				"rarity_2":        {0, 1},
				"rarity_3":        {0, 5},
				"rarity_4":        {10, 25},
				"rarity_birthday": {5, 15},
			},
		},
	}

	for _, version := range masterRankBonusVersions {
		if eventID <= version.maxEventID {
			bonus, ok := version.bonuses[rarityType]
			return bonus[0], bonus[1], ok
		}
	}

	return 0, 0, false
}

func stringFromAny(value any) (string, bool) {
	text, ok := value.(string)
	if !ok {
		return "", false
	}
	text = strings.TrimSpace(text)
	return text, text != ""
}

func intFromAny(value any) (int, bool) {
	switch typed := value.(type) {
	case int:
		return typed, true
	case int64:
		return int(typed), true
	case float64:
		if math.Trunc(typed) == typed {
			return int(typed), true
		}
	case float32:
		floatValue := float64(typed)
		if math.Trunc(floatValue) == floatValue {
			return int(floatValue), true
		}
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err == nil {
			return parsed, true
		}
	}

	return 0, false
}

func numberFromAnyOrZero(value any) float64 {
	switch typed := value.(type) {
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case float64:
		return typed
	case float32:
		return float64(typed)
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err == nil {
			return parsed
		}
	}

	return 0
}

func normalizeBonusRateValue(value float64) any {
	if math.Trunc(value) == value {
		return int(value)
	}

	return value
}

// List godoc
// @Summary List cards by page
// @Tags cards
// @Produce json
// @Param region path string true "Region"
// @Param page query int false "Page number"
// @Param page_size query int false "Page size"
// @Param spoiler query bool false "Include spoiler content"
// @Param unit query string false "Comma-separated character units"
// @Param character query string false "Comma-separated character IDs"
// @Param skill query string false "Comma-separated skill descriptionSpriteName values"
// @Param type query string false "Comma-separated card supply IDs or card supply types"
// @Param attr query string false "Comma-separated card attributes"
// @Param rarity query string false "Comma-separated card rarity types"
// @Param name query string false "Comma-separated name queries substring-matched against the card prefix"
// @Param supportUnit query string false "Comma-separated support units"
// @Param has3dmvCutIn query bool false "Include cards that have another3dmvCutIns entries"
// @Param sort_by query string false "Sort field"
// @Param sort_order query string false "Sort order (asc|desc)"
// @Success 200 {object} shared.CardListResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /cards/{region}/list [get]
func (handler *CardHandler) List(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.TrimSpace(c.Param("region"))
	if region == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region is required")
		return
	}
	page := 1
	if rawPage := strings.TrimSpace(c.Query("page")); rawPage != "" {
		parsedPage, err := strconv.Atoi(rawPage)
		if err != nil || parsedPage <= 0 {
			response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "page must be a positive integer")
			return
		}
		page = parsedPage
	}

	pageSize := 20
	if rawPageSize := strings.TrimSpace(c.Query("page_size")); rawPageSize != "" {
		parsedPageSize, err := strconv.Atoi(rawPageSize)
		if err != nil || parsedPageSize <= 0 {
			response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "page_size must be a positive integer")
			return
		}
		pageSize = parsedPageSize
	}

	sortOptions, ok := shared.ParseListSortOptions(c)
	if !ok {
		return
	}

	includeSpoilers, ok := shared.ParseSpoilerOption(c)
	if !ok {
		return
	}

	filterOptions, ok := parseCardListFilterOptions(c, "type")
	if !ok {
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "cards") {
		return
	}

	if !includeSpoilers || sortOptions.Enabled || filterOptions.Enabled() {
		records, err := handler.loadCardListRecords(c.Request.Context(), region)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to list cards")
			return
		}
		if !includeSpoilers {
			records = shared.FilterSpoilerItemsContext(c.Request.Context(), records, time.Now().UTC())
		}
		records, ok := handler.ApplyListQuery(c, &ListQuery{filters: filterOptions, sort: sortOptions}, region, records)
		if !ok {
			return
		}
		pagedRecords, pagination := shared.PaginateItems(records, page, pageSize)
		items, err := handler.BuildListItems(c.Request.Context(), region, pagedRecords)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to enrich cards")
			return
		}
		response.JSON(c, http.StatusOK, gin.H{
			"items":      items,
			"pagination": pagination,
		})
		return
	}

	records, total, err := handler.masterDataSync.ListByPage(c.Request.Context(), region, "cards", page, pageSize)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to list cards")
		return
	}

	items, err := handler.BuildListItems(c.Request.Context(), region, records)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to enrich cards")
		return
	}

	totalPages := 0
	if pageSize > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	hasNext := page < totalPages

	response.JSON(c, http.StatusOK, gin.H{
		"items": items,
		"pagination": gin.H{
			"page":        page,
			"page_size":   pageSize,
			"total":       total,
			"total_pages": totalPages,
			"has_next":    hasNext,
		},
	})
}

// ListQuery is a card list request's filters and sort, as ParseListQuery
// reads them.
type ListQuery struct {
	filters cardListFilterOptions
	sort    shared.ListSortOptions
}

// SearchSupplyTypeParam is the card list's type filter (card supply IDs or
// types) under the name search takes it, since search's own type picks the
// kind.
const SearchSupplyTypeParam = "cardType"

// ListQueryParams are the card list's filter and sort query parameters as
// search takes them: without name, and with type as SearchSupplyTypeParam.
var ListQueryParams = []string{"unit", "character", "skill", SearchSupplyTypeParam, "attr", "rarity", "supportUnit", "has3dmvCutIn", "sort_by", "sort_order"}

// ParseListQuery reads the card list's filters and sort from c, as the list
// does, with the supply type filter under supplyTypeParam, and answers 400 on
// an invalid value.
func ParseListQuery(c *gin.Context, supplyTypeParam string) (*ListQuery, bool) {
	sortOptions, ok := shared.ParseListSortOptions(c)
	if !ok {
		return nil, false
	}
	filterOptions, ok := parseCardListFilterOptions(c, supplyTypeParam)
	if !ok {
		return nil, false
	}
	return &ListQuery{filters: filterOptions, sort: sortOptions}, true
}

// Sorted reports whether query sets sort_by.
func (query *ListQuery) Sorted() bool {
	return query.sort.Enabled
}

// ApplyListQuery filters and sorts records, card records of region without
// spoilers unless the request includes them, as the card list does for
// query. It answers c with an error and returns false when it fails.
func (handler *CardHandler) ApplyListQuery(c *gin.Context, query *ListQuery, region string, records []map[string]any) ([]map[string]any, bool) {
	if query.filters.Enabled() {
		var err error
		records, err = handler.filterCards(c.Request.Context(), region, records, query.filters)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to filter cards")
			return nil, false
		}
	}
	if query.sort.Enabled {
		if !shared.ValidateSortField(c, query.sort.Field, records, sortableCardFields) {
			return nil, false
		}
		shared.SortResponseItems(records, query.sort.Field, query.sort.Descending)
	}
	return records, true
}

type cardListFilterOptions struct {
	Names        map[string]struct{}
	Units        map[string]struct{}
	Characters   map[string]struct{}
	Skills       map[string]struct{}
	Types        map[string]struct{}
	Attrs        map[string]struct{}
	Rarities     map[string]struct{}
	SupportUnits map[string]struct{}
	Has3dmvCutIn bool
}

func (options cardListFilterOptions) Enabled() bool {
	return len(options.Names) > 0 ||
		len(options.Units) > 0 ||
		len(options.Characters) > 0 ||
		len(options.Skills) > 0 ||
		len(options.Types) > 0 ||
		len(options.Attrs) > 0 ||
		len(options.Rarities) > 0 ||
		len(options.SupportUnits) > 0 ||
		options.Has3dmvCutIn
}

// parseCardListFilterOptions reads the card list's filters from c, the supply
// type filter from supplyTypeParam.
func parseCardListFilterOptions(c *gin.Context, supplyTypeParam string) (cardListFilterOptions, bool) {
	options := cardListFilterOptions{
		Names:        parseCardListQuerySet(c, "name"),
		Units:        parseCardListQuerySet(c, "unit"),
		Characters:   parseCardListQuerySet(c, "character"),
		Skills:       parseCardListQuerySet(c, "skill"),
		Types:        parseCardListQuerySet(c, supplyTypeParam),
		Attrs:        parseCardListQuerySet(c, "attr"),
		Rarities:     parseCardListQuerySet(c, "rarity"),
		SupportUnits: parseCardListQuerySet(c, "supportUnit"),
	}

	has3dmvCutIn, ok := parseCardListBool(c, "has3dmvCutIn")
	if !ok {
		return cardListFilterOptions{}, false
	}

	options.Has3dmvCutIn = has3dmvCutIn
	return options, true
}

func parseCardListQuerySet(c *gin.Context, key string) map[string]struct{} {
	values := c.QueryArray(key)
	if len(values) == 0 {
		return nil
	}

	result := map[string]struct{}{}
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			normalized := shared.NormalizeComparableText(part)
			if normalized == "" {
				continue
			}
			result[normalized] = struct{}{}
		}
	}
	if len(result) == 0 {
		return nil
	}

	return result
}

func parseCardListBool(c *gin.Context, key string) (bool, bool) {
	rawValue := strings.TrimSpace(c.Query(key))
	if rawValue == "" {
		return false, true
	}

	parsed, err := strconv.ParseBool(rawValue)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", key+" must be a boolean")
		return false, false
	}

	return parsed, true
}

// loadCardListRecords returns every card's list fields from the cards list
// projection (see masterdata.ProjectionFields): buildCardBase output and
// lookup IDs, filter and sort fields, and the spoiler timestamps. Cards carry
// their full parameter tables, which the list never decodes.
func (handler *CardHandler) loadCardListRecords(ctx context.Context, region string) ([]map[string]any, error) {
	projection, err := handler.masterDataSync.LoadProjection(ctx, region, "cards")
	if err != nil {
		return nil, err
	}
	return projection.Rows(), nil
}

// ListRecordsByID returns the rows of region's cards list projection, the
// records the card list filters and sorts, for ids, in the projection's
// order. IDs without a card are left out.
func (handler *CardHandler) ListRecordsByID(ctx context.Context, region string, ids []string) ([]map[string]any, error) {
	projection, err := handler.masterDataSync.LoadProjection(ctx, region, "cards")
	if err != nil {
		return nil, err
	}
	wanted := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		wanted[id] = struct{}{}
	}
	records := make([]map[string]any, 0, len(ids))
	for row, key := range projection.Keys {
		if _, ok := wanted[key]; ok {
			records = append(records, projection.Row(row))
		}
	}
	return records, nil
}

func (handler *CardHandler) filterCards(ctx context.Context, region string, records []map[string]any, options cardListFilterOptions) ([]map[string]any, error) {
	if len(records) == 0 || !options.Enabled() {
		return records, nil
	}

	var characterUnits map[string]string
	if len(options.Units) > 0 {
		var err error
		characterUnits, err = handler.loadCharacterUnits(ctx, region)
		if err != nil {
			return nil, err
		}
	}

	var skillTypes map[string]string
	if len(options.Skills) > 0 {
		var err error
		skillTypes, err = handler.loadSkillTypes(ctx, region)
		if err != nil {
			return nil, err
		}
	}

	var cardSupplyTypes map[string]string
	if len(options.Types) > 0 {
		var err error
		cardSupplyTypes, err = handler.loadCardSupplyTypes(ctx, region)
		if err != nil {
			return nil, err
		}
	}

	var cutInCardIDs map[string]struct{}
	if options.Has3dmvCutIn {
		var err error
		cutInCardIDs, err = handler.load3dmvCutInCardIDs(ctx, region)
		if err != nil {
			return nil, err
		}
	}

	filtered := make([]map[string]any, 0, len(records))
	for _, record := range records {
		if !cardMatchesFilterOptions(record, options, characterUnits, skillTypes, cardSupplyTypes, cutInCardIDs) {
			continue
		}
		filtered = append(filtered, record)
	}

	return filtered, nil
}

func (handler *CardHandler) loadCharacterUnits(ctx context.Context, region string) (map[string]string, error) {
	characters, err := handler.masterDataSync.ListAll(ctx, region, "gamecharacters")
	if err != nil {
		return nil, err
	}

	units := make(map[string]string, len(characters))
	for _, character := range characters {
		id := shared.NormalizeAnyID(character["id"])
		if id == "" {
			continue
		}
		units[id] = shared.NormalizeComparableText(character["unit"])
	}

	return units, nil
}

func (handler *CardHandler) loadSkillTypes(ctx context.Context, region string) (map[string]string, error) {
	skills, err := handler.masterDataSync.ListAll(ctx, region, "skills")
	if err != nil {
		return nil, err
	}

	types := make(map[string]string, len(skills))
	for _, skill := range skills {
		id := shared.NormalizeAnyID(skill["id"])
		if id == "" {
			continue
		}
		types[id] = shared.NormalizeComparableText(skill["descriptionSpriteName"])
	}

	return types, nil
}

func (handler *CardHandler) loadCardSupplyTypes(ctx context.Context, region string) (map[string]string, error) {
	cardSupplies, err := handler.masterDataSync.ListAll(ctx, region, "cardsupplies")
	if err != nil {
		return nil, err
	}

	types := make(map[string]string, len(cardSupplies))
	for _, cardSupply := range cardSupplies {
		id := shared.NormalizeAnyID(cardSupply["id"])
		if id == "" {
			continue
		}
		types[id] = shared.NormalizeComparableText(cardSupply["cardSupplyType"])
	}

	return types, nil
}

func (handler *CardHandler) load3dmvCutInCardIDs(ctx context.Context, region string) (map[string]struct{}, error) {
	cutIns, err := handler.masterDataSync.ListAll(ctx, region, "another3dmvcutins")
	if err != nil {
		return nil, err
	}

	cardIDs := make(map[string]struct{}, len(cutIns))
	for _, cutIn := range cutIns {
		cardID := shared.NormalizeAnyID(cutIn["cardId"])
		if cardID == "" {
			continue
		}
		cardIDs[cardID] = struct{}{}
	}

	return cardIDs, nil
}

func cardMatchesFilterOptions(record map[string]any, options cardListFilterOptions, characterUnits map[string]string, skillTypes map[string]string, cardSupplyTypes map[string]string, cutInCardIDs map[string]struct{}) bool {
	if len(options.Names) > 0 && !cardPrefixMatches(shared.NormalizeComparableText(record["prefix"]), options.Names) {
		return false
	}

	characterID := shared.NormalizeComparableText(record["characterId"])
	if len(options.Characters) > 0 && !setContains(options.Characters, characterID) {
		return false
	}

	if len(options.Units) > 0 && !setContains(options.Units, characterUnits[shared.NormalizeAnyID(record["characterId"])]) {
		return false
	}

	if len(options.Attrs) > 0 && !setContains(options.Attrs, shared.NormalizeComparableText(record["attr"])) {
		return false
	}

	if len(options.Rarities) > 0 {
		rarityType := shared.NormalizeComparableText(record["cardRarityType"])
		rarityNumber := strings.TrimPrefix(rarityType, "rarity_")
		if !setContains(options.Rarities, rarityType) && !setContains(options.Rarities, rarityNumber) {
			return false
		}
	}

	if len(options.SupportUnits) > 0 && !setContains(options.SupportUnits, shared.NormalizeComparableText(record["supportUnit"])) {
		return false
	}

	if len(options.Skills) > 0 {
		skillID := shared.NormalizeAnyID(record["skillId"])
		if !setContains(options.Skills, skillTypes[skillID]) {
			return false
		}
	}

	if len(options.Types) > 0 {
		cardSupplyID := shared.NormalizeAnyID(record["cardSupplyId"])
		if !setContains(options.Types, shared.NormalizeComparableText(cardSupplyID)) && !setContains(options.Types, cardSupplyTypes[cardSupplyID]) {
			return false
		}
	}

	if options.Has3dmvCutIn {
		if _, ok := cutInCardIDs[shared.NormalizeAnyID(record["id"])]; !ok {
			return false
		}
	}

	return true
}

// cardPrefixMatches reports whether any name query occurs in the normalized
// card prefix, mirroring the case-insensitive substring match of the events
// list name filter.
func cardPrefixMatches(prefixText string, nameQueries map[string]struct{}) bool {
	for query := range nameQueries {
		if strings.Contains(prefixText, query) {
			return true
		}
	}
	return false
}

func setContains(set map[string]struct{}, value string) bool {
	if value == "" {
		return false
	}
	_, ok := set[value]
	return ok
}

// BuildListItems builds the card list items of records, card records or rows
// of region's cards list projection, as the card list returns them. It reads
// the card rarities and, with one batched read per entity, the cards'
// supplies, skills, and characters, all at once.
func (handler *CardHandler) BuildListItems(ctx context.Context, region string, records []map[string]any) ([]map[string]any, error) {
	ids := map[string][]string{}
	for _, record := range records {
		ids["cardsupplies"] = append(ids["cardsupplies"], shared.NormalizeAnyID(record["cardSupplyId"]))
		ids["skills"] = append(ids["skills"], shared.NormalizeAnyID(record["skillId"]))
		ids["gamecharacters"] = append(ids["gamecharacters"], shared.NormalizeAnyID(record["characterId"]))
	}
	var rarities []map[string]any
	var related *shared.PrefetchedRecords
	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() (err error) {
		rarities, err = handler.loadCardRarities(groupCtx, region)
		return err
	})
	group.Go(func() (err error) {
		related, err = shared.PrefetchRecords(groupCtx, handler.masterDataSync, region, ids)
		return err
	})
	if err := group.Wait(); err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(records))
	for _, record := range records {
		item, err := handler.buildCardBase(ctx, region, record, rarities, related.Lookup)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// buildCardBase builds a card's base fields, reading its supply, skill, and
// character through lookup.
func (handler *CardHandler) buildCardBase(ctx context.Context, region string, record map[string]any, rarities []map[string]any, lookup shared.RecordLookup) (map[string]any, error) {
	if record == nil {
		return map[string]any{}, nil
	}

	keys := []string{
		"id",
		"seq",
		"attr",
		"supportUnit",
		"cardSkillName",
		"prefix",
		"assetbundleName",
		"gachaPhrase",
		"flavorText",
		"releaseAt",
		"archivePublishedAt",
		"initialSpecialTrainingStatus",
	}

	result := make(map[string]any, len(keys))
	for _, key := range keys {
		if value, ok := record[key]; ok {
			result[key] = value
		}
	}

	if handler == nil || handler.masterDataSync == nil {
		return result, nil
	}

	if cardSupplyID, ok := record["cardSupplyId"]; ok {
		lookupID := shared.NormalizeAnyID(cardSupplyID)
		if lookupID == "" {
			result["cardSupply"] = nil
		} else {
			cardSupply, found, err := lookup(ctx, region, "cardsupplies", lookupID)
			if err != nil {
				return nil, fmt.Errorf("get card supply %s: %w", lookupID, err)
			}
			if !found {
				result["cardSupply"] = nil
			} else {
				result["cardSupply"] = cardSupply
			}
		}
	}

	if skillID, ok := record["skillId"]; ok {
		skillLookupID := shared.NormalizeAnyID(skillID)
		if skillLookupID == "" {
			result["skill"] = nil
		} else {
			skill, found, err := lookup(ctx, region, "skills", skillLookupID)
			if err != nil {
				return nil, fmt.Errorf("get skill %s: %w", skillLookupID, err)
			}
			if !found {
				result["skill"] = nil
			} else {
				result["skill"] = skill
			}
		}
	}

	if characterID, ok := record["characterId"]; ok {
		characterLookupID := shared.NormalizeAnyID(characterID)
		if characterLookupID == "" {
			result["character"] = nil
		} else {
			character, found, err := lookup(ctx, region, "gamecharacters", characterLookupID)
			if err != nil {
				return nil, fmt.Errorf("get game character %s: %w", characterLookupID, err)
			}
			if !found {
				result["character"] = nil
			} else {
				result["character"] = sanitizeGameCharacter(character)
			}
		}
	}

	if cardRarityType, ok := record["cardRarityType"]; ok {
		cardID := shared.NormalizeAnyID(record["id"])
		rarityTypeLookup := shared.NormalizeComparableText(cardRarityType)
		logger := logging.FromContext(ctx)
		logger.Debugw(
			"card rarity lookup start",
			"component", "card-handler",
			"region", region,
			"card_id", cardID,
			"raw_type", cardRarityType,
			"normalized_type", rarityTypeLookup,
		)
		if rarityTypeLookup == "" {
			logger.Warnw("card rarity lookup empty type", "component", "card-handler", "region", region, "card_id", cardID)
			result["cardRarity"] = nil
		} else {
			logger.Debugw("card rarity lookup list done", "component", "card-handler", "region", region, "card_id", cardID, "type", rarityTypeLookup, "records", len(rarities))
			rarity := findExactCardRarityRecordByType(rarities, rarityTypeLookup)
			if rarity == nil {
				logger.Warnw("card rarity lookup not found", "component", "card-handler", "region", region, "card_id", cardID, "type", rarityTypeLookup)
				result["cardRarity"] = nil
			} else {
				logger.Debugw("card rarity lookup found", "component", "card-handler", "region", region, "card_id", cardID, "type", rarityTypeLookup, "rarity_id", rarity["id"])
				result["cardRarity"] = rarity
			}
		}
	} else {
		logging.FromContext(ctx).Warnw("card rarity lookup skipped", "component", "card-handler", "reason", "missing_card_rarity_type", "region", region, "card_id", shared.NormalizeAnyID(record["id"]))
	}

	return result, nil
}

func (handler *CardHandler) loadCardRarities(ctx context.Context, region string) ([]map[string]any, error) {
	if handler == nil || handler.masterDataSync == nil {
		return nil, nil
	}

	rarities, err := handler.masterDataSync.ListAll(ctx, region, "cardrarities")
	if err != nil {
		return nil, fmt.Errorf("list card rarities: %w", err)
	}
	return rarities, nil
}

func sanitizeGameCharacter(character map[string]any) map[string]any {
	if character == nil {
		return map[string]any{}
	}

	result := make(map[string]any, len(character))
	for key, value := range character {
		switch key {
		case "live2dHeightAdjustment", "figure", "breastSize", "modelName":
			continue
		default:
			result[key] = value
		}
	}

	return result
}

func findExactCardRarityRecordByType(records []map[string]any, rarityType string) map[string]any {
	if rarityType == "" || len(records) == 0 {
		return nil
	}

	for _, record := range records {
		candidateType := shared.NormalizeComparableText(record["cardRarityType"])
		if candidateType == rarityType {
			return record
		}
	}

	return nil
}

func (handler *CardHandler) buildCardParams(ctx context.Context, region string, id string, record map[string]any) (map[string]any, error) {
	if record == nil {
		return map[string]any{}, nil
	}

	result := map[string]any{}
	for _, key := range []string{
		"id",
		"specialTrainingPower1BonusFixed",
		"specialTrainingPower2BonusFixed",
		"specialTrainingPower3BonusFixed",
	} {
		if value, ok := record[key]; ok {
			result[key] = value
		}
	}

	if value, ok := record["cardParameters"]; ok {
		result["cardParameters"] = value
	}

	return result, nil
}

// DetailByID godoc
// @Summary Get card detail composite by id
// @Description Returns card base info, params, episodes, events, and gachas in a single response
// @Tags cards
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Card ID"
// @Success 200 {object} shared.CardDetailResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /cards/{region}/{id}/detail [get]
func (handler *CardHandler) DetailByID(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.TrimSpace(c.Param("region"))
	id := strings.TrimSpace(c.Param("id"))
	if region == "" || id == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region and id are required")
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "cards") {
		return
	}

	ctx := c.Request.Context()

	card, found, err := handler.masterDataSync.GetByID(ctx, region, "cards", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "CARD_NOT_FOUND", "card not found")
		return
	}

	rarities, err := handler.loadCardRarities(ctx, region)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to enrich card")
		return
	}
	cardBase, err := handler.buildCardBase(ctx, region, card, rarities, handler.masterDataSync.GetByID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to enrich card")
		return
	}

	cardParams, err := handler.buildCardParams(ctx, region, id, card)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card params")
		return
	}

	// Every part is required: a part that cannot be read fails the detail
	// instead of answering (and caching) it without that part.
	episodes, err := handler.buildCardDetailEpisodes(ctx, region, id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card episodes")
		return
	}
	events, err := handler.buildCardDetailEvents(ctx, region, id, card)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card events")
		return
	}
	gachas, err := handler.cardPickupGachas(ctx, region, id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CARD_QUERY_ERROR", "failed to query card gachas")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{
		"card":     cardBase,
		"params":   cardParams,
		"episodes": episodes,
		"events":   events,
		"gachas":   gachas,
	})
}

// buildCardDetailEpisodes returns the card's episodes with their release
// conditions expanded.
func (handler *CardHandler) buildCardDetailEpisodes(ctx context.Context, region string, id string) ([]map[string]any, error) {
	records, err := handler.listRecordsByField(ctx, region, "cardepisodes", "cardId", id)
	if err != nil {
		return nil, err
	}
	return shared.BuildRecordsWithReleaseCondition(ctx, handler.masterDataSync, region, records)
}

// errCardEventBonusQuery marks a card event list failure in its bonus reads.
var errCardEventBonusQuery = errors.New("query card event bonuses")

// buildCardDetailEvents returns the card's event rows, each with its event's
// summary and the card's bonus range in that event. A missing event leaves
// the summary out; a read error fails the whole list.
func (handler *CardHandler) buildCardDetailEvents(ctx context.Context, region string, id string, card map[string]any) ([]map[string]any, error) {
	records, err := handler.listRecordsByField(ctx, region, "eventcards", "cardId", id)
	if err != nil {
		return nil, err
	}

	bonusData, err := handler.loadCardEventBonusData(ctx, region, records)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errCardEventBonusQuery, err)
	}
	storyUnits, err := shared.LoadEventStoryUnits(ctx, handler.masterDataSync, region, cardEventIDs(records))
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(records))
	for _, record := range records {
		item, err := handler.buildCardEventItem(ctx, region, card, record, bonusData, storyUnits)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// cardEventIDs returns the event IDs of a card's event rows.
func cardEventIDs(records []map[string]any) []string {
	eventIDs := make([]string, 0, len(records))
	for _, record := range records {
		if eventID := shared.NormalizeAnyID(record["eventId"]); eventID != "" {
			eventIDs = append(eventIDs, eventID)
		}
	}
	return eventIDs
}

func (handler *CardHandler) buildCardEventItem(ctx context.Context, region string, card, record map[string]any, bonusData cardEventBonusData, storyUnits map[string]string) (map[string]any, error) {
	item, err := shared.BuildRecordWithReleaseConditionResult(ctx, handler.masterDataSync, region, record)
	if err != nil {
		return nil, err
	}

	eventID := shared.NormalizeAnyID(record["eventId"])
	if eventID == "" {
		return item, nil
	}

	eventRecord, found, err := handler.masterDataSync.GetByID(ctx, region, "events", eventID)
	if err != nil {
		return nil, err
	}
	if found {
		eventSummary := make(map[string]any, 9)
		for _, key := range []string{"id", "name", "eventType", "assetbundleName", "startAt", "aggregateAt", "closedAt", "virtualLiveId"} {
			if value, ok := eventRecord[key]; ok {
				eventSummary[key] = value
			}
		}
		if unit := shared.EventUnitCode(eventRecord, storyUnits[eventID]); unit != "" {
			eventSummary["unit"] = unit
		}
		item["event"] = eventSummary
	}

	bonusMin, bonusMax, ok, err := handler.buildCardEventBonusRange(eventID, card, record, bonusData)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errCardEventBonusQuery, err)
	}
	if ok {
		item["finalBonusRateMin"] = normalizeBonusRateValue(bonusMin)
		item["finalBonusRateMax"] = normalizeBonusRateValue(bonusMax)
	}
	return item, nil
}

// listRecordsByField returns entity's records whose field equals value, read
// through the relation index named after field.
func (handler *CardHandler) listRecordsByField(ctx context.Context, region string, entity string, field string, value string) ([]map[string]any, error) {
	matches, err := handler.masterDataSync.ListByIndex(ctx, region, entity, field, [][]any{{value}})
	if err != nil {
		return nil, err
	}
	return matches[0], nil
}

// cardPickupGachas returns summaries of the gachas that pick up the card, in
// gacha order, read through the gachas pickup-card index.
func (handler *CardHandler) cardPickupGachas(ctx context.Context, region string, id string) ([]map[string]any, error) {
	matches, err := handler.masterDataSync.ListByIndex(ctx, region, "gachas", "gachaPickups.cardId", [][]any{{id}})
	if err != nil {
		return nil, err
	}

	gachas := make([]map[string]any, 0, len(matches[0]))
	for _, gacha := range matches[0] {
		summary := make(map[string]any, 5)
		for _, key := range []string{"id", "name", "assetbundleName", "startAt", "endAt"} {
			if value, ok := gacha[key]; ok {
				summary[key] = value
			}
		}
		gachas = append(gachas, summary)
	}
	return gachas, nil
}
