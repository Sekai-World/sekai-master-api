package lookups

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/transport/http/handlers/shared"
	"sekai-master-api/internal/transport/http/response"
)

const masterLessonsEntity = "masterlessons"

// masterLessonRarityOrder puts the rarities in their in-game order; another
// rarity sorts after them by name.
var masterLessonRarityOrder = map[string]int{
	"rarity_1": 1, "rarity_2": 2, "rarity_3": 3, "rarity_4": 4, "rarity_birthday": 5,
}

// MasterLessonsList godoc
// @Summary List the stat bonus of each master rank by page
// @Description Lists what each master rank of a card rarity adds to a card's three stats (power1 performance, power2 technique, power3 stamina), in rarity then masterRank order. A card's bonus at master rank N is the sum of its rarity's rows from 1 to N. characterRankExp appears only where the region's record has it (JP); costs and rewards are not returned.
// @Tags masterLessons
// @Produce json
// @Param region path string true "Region"
// @Param page query int false "Page number" minimum(1)
// @Param page_size query int false "Page size" minimum(1) maximum(100)
// @Success 200 {object} shared.MasterLessonListResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /masterLessons/{region}/list [get]
func (handler *LookupHandler) MasterLessonsList(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region, ok := parseTypedLookupRegion(c, handler.masterDataSync)
	if !ok {
		return
	}
	page, pageSize, ok := parseLookupPagination(c)
	if !ok {
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, masterLessonsEntity) {
		return
	}

	projection, err := handler.masterDataSync.LoadProjection(c.Request.Context(), region, masterLessonsEntity)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MASTER_LESSON_QUERY_ERROR", "failed to list master lessons")
		return
	}

	lessons := make([]shared.MasterLessonResponse, 0, projection.Len())
	for row := range projection.Len() {
		lesson, ok := projectMasterLesson(projectionRowSource{projection: projection, row: row})
		if !ok {
			continue
		}
		lessons = append(lessons, lesson)
	}
	slices.SortStableFunc(lessons, func(left, right shared.MasterLessonResponse) int {
		if order := cmp.Compare(rarityRank(left.CardRarityType), rarityRank(right.CardRarityType)); order != 0 {
			return order
		}
		if order := cmp.Compare(left.CardRarityType, right.CardRarityType); order != 0 {
			return order
		}
		return cmp.Compare(left.MasterRank, right.MasterRank)
	})

	items := pageSlice(lessons, page, pageSize)
	if items == nil {
		items = []shared.MasterLessonResponse{}
	}
	response.JSON(c, http.StatusOK, shared.MasterLessonListResponse{
		Items:      items,
		Pagination: lookupPaginationResponse(page, pageSize, len(lessons)),
	})
}

func rarityRank(rarity string) int {
	if rank, ok := masterLessonRarityOrder[rarity]; ok {
		return rank
	}
	return len(masterLessonRarityOrder) + 1
}

// projectMasterLesson returns the lesson a record holds, if it names a rarity,
// a positive master rank and all three integer bonuses.
func projectMasterLesson(source fieldSource) (shared.MasterLessonResponse, bool) {
	rarity := sourceString(source, "cardRarityType")
	masterRank, ok := sourceInt64(source, "masterRank")
	if rarity == "" || !ok || masterRank < 1 {
		return shared.MasterLessonResponse{}, false
	}
	bonuses := [3]int64{}
	for index, field := range []string{"power1BonusFixed", "power2BonusFixed", "power3BonusFixed"} {
		bonus, ok := sourceInt64(source, field)
		if !ok {
			return shared.MasterLessonResponse{}, false
		}
		bonuses[index] = bonus
	}
	return shared.MasterLessonResponse{
		CardRarityType:   rarity,
		MasterRank:       masterRank,
		Power1BonusFixed: bonuses[0],
		Power2BonusFixed: bonuses[1],
		Power3BonusFixed: bonuses[2],
		CharacterRankExp: sourceOptionalInt64(source, "characterRankExp"),
	}, true
}
