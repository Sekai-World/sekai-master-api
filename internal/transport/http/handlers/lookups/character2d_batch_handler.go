package lookups

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/transport/http/handlers/shared"
	"sekai-master-api/internal/transport/http/response"
)

const character2DBatchLimit = 100

func optionalBool(record map[string]any, key string) *bool {
	value, ok := record[key].(bool)
	if !ok {
		return nil
	}
	return &value
}

// resolveCharacter2DDisplayName returns the character's display name, or ""
// when the character type has none or the character is missing.
func (handler *LookupHandler) resolveCharacter2DDisplayName(ctx context.Context, region string, characterType string, characterID int64) (string, error) {
	entity := ""
	switch characterType {
	case "", "game_character":
		entity = "gamecharacters"
	case "mob":
		entity = "mobcharacters"
	case "sub_game_character":
		entity = "subgamecharacters"
	default:
		return "", nil
	}

	character, found, err := handler.masterDataSync.GetByID(ctx, region, entity, strconv.FormatInt(characterID, 10))
	if err != nil || !found {
		return "", err
	}

	if entity != "gamecharacters" {
		return strings.TrimSpace(shared.NormalizeAnyID(character["name"])), nil
	}

	nameParts := make([]string, 0, 2)
	for _, key := range []string{"firstName", "givenName"} {
		if name := strings.TrimSpace(shared.NormalizeAnyID(character[key])); name != "" {
			nameParts = append(nameParts, name)
		}
	}
	return strings.Join(nameParts, " "), nil
}

func (handler *LookupHandler) loadCharacter2DBatchItems(ctx context.Context, region string, ids []int64) ([]shared.Character2DBatchItem, []int64, error) {
	return loadCharacterBatchItems(handler, ctx, region, "character2ds", ids, func(id int64, record map[string]any) (shared.Character2DBatchItem, bool, error) {
		return handler.buildCharacter2DBatchItem(ctx, region, id, record)
	})
}

func (handler *LookupHandler) buildCharacter2DBatchItem(ctx context.Context, region string, id int64, record map[string]any) (shared.Character2DBatchItem, bool, error) {
	gameCharacterID, ok := normalizePositiveInt64(record["characterId"])
	if !ok {
		return shared.Character2DBatchItem{}, false, nil
	}

	characterType := strings.TrimSpace(shared.NormalizeAnyID(record["characterType"]))
	item := shared.Character2DBatchItem{
		ID:                   id,
		GameCharacterID:      gameCharacterID,
		CharacterType:        characterType,
		Unit:                 strings.TrimSpace(shared.NormalizeAnyID(record["unit"])),
		AssetName:            strings.TrimSpace(shared.NormalizeAnyID(record["assetName"])),
		IsNextGrade:          optionalBool(record, "isNextGrade"),
		IsEnabledFlipDisplay: optionalBool(record, "isEnabledFlipDisplay"),
	}
	displayName, err := handler.resolveCharacter2DDisplayName(ctx, region, characterType, gameCharacterID)
	if err != nil {
		return shared.Character2DBatchItem{}, false, err
	}
	if displayName != "" {
		item.DisplayName = displayName
	}

	return item, true, nil
}

// Character2DsBatch godoc
// @Summary Get Character2D mappings by IDs
// @Tags character2ds
// @Produce json
// @Param region path string true "Region"
// @Param ids query string true "Comma-separated Character2D IDs (up to 100)"
// @Success 200 {object} shared.Character2DBatchResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Router /character2ds/{region}/batch [get]
func (handler *LookupHandler) Character2DsBatch(c *gin.Context) {
	region, ids, ok := handler.prepareCharacterBatch(c, "character2ds", character2DBatchLimit, "region and 1 to 100 character2d ids are required")
	if !ok {
		return
	}

	items, missingIDs, err := handler.loadCharacter2DBatchItems(c.Request.Context(), region, ids)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CHARACTER_2D_QUERY_ERROR", "failed to query character2d records")
		return
	}

	response.JSON(c, http.StatusOK, shared.Character2DBatchResponse{Items: items, MissingIDs: missingIDs})
}
