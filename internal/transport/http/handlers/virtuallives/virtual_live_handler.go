package virtuallives

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/transport/http/handlers/shared"
	"sekai-master-api/internal/transport/http/response"
	"sekai-master-api/internal/usecase"
)

type VirtualLiveHandler struct {
	masterDataSync *usecase.MasterDataSyncUsecase
}

var sortableVirtualLiveFields = []string{
	"id",
	"name",
	"assetbundleName",
	"startAt",
	"endAt",
	"virtualLiveType",
}

func NewVirtualLiveHandler(masterDataSync *usecase.MasterDataSyncUsecase) *VirtualLiveHandler {
	return &VirtualLiveHandler{masterDataSync: masterDataSync}
}

// ByID godoc
// @Summary Get virtual live by id
// @Tags virtualLives
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Virtual Live ID"
// @Success 200 {object} shared.VirtualLiveObjectResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /virtualLives/{region}/{id} [get]
func (handler *VirtualLiveHandler) ByID(c *gin.Context) {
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
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "virtuallives") {
		return
	}

	record, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "virtuallives", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "VIRTUAL_LIVE_QUERY_ERROR", "failed to query virtual live")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "VIRTUAL_LIVE_NOT_FOUND", "virtual live not found")
		return
	}

	result, err := handler.buildVirtualLiveObject(c.Request.Context(), region, record)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "VIRTUAL_LIVE_QUERY_ERROR", "failed to query virtual live")
		return
	}

	response.JSON(c, http.StatusOK, result)
}

// ItemsByID godoc
// @Summary Get virtual live items by id
// @Tags virtualLives
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Virtual Live ID"
// @Success 200 {object} shared.VirtualLiveItemsResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /virtualLives/{region}/{id}/items [get]
func (handler *VirtualLiveHandler) ItemsByID(c *gin.Context) {
	handler.respondVirtualLiveArrayField(c, "virtualItems", "virtual live items")
}

// SchedulesByID godoc
// @Summary Get virtual live schedules by id
// @Tags virtualLives
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Virtual Live ID"
// @Success 200 {object} shared.VirtualLiveSchedulesResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /virtualLives/{region}/{id}/schedules [get]
func (handler *VirtualLiveHandler) SchedulesByID(c *gin.Context) {
	handler.respondVirtualLiveArrayField(c, "virtualLiveSchedules", "virtual live schedules")
}

// SetlistsByID godoc
// @Summary Get virtual live setlists by id
// @Tags virtualLives
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Virtual Live ID"
// @Success 200 {object} shared.VirtualLiveSetlistsResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /virtualLives/{region}/{id}/setlists [get]
func (handler *VirtualLiveHandler) SetlistsByID(c *gin.Context) {
	handler.respondVirtualLiveArrayField(c, "virtualLiveSetlists", "virtual live setlists")
}

// AvailableRegionsByID godoc
// @Summary Get available regions for a virtual live id
// @Tags virtualLives
// @Produce json
// @Param id path string true "Virtual Live ID"
// @Success 200 {object} shared.RegionAvailabilityResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /virtualLives/regions/{id}/availability [get]
func (handler *VirtualLiveHandler) AvailableRegionsByID(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "id is required")
		return
	}

	regions, err := shared.AvailableRegionsByID(c.Request.Context(), handler.masterDataSync, "virtuallives", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "VIRTUAL_LIVE_QUERY_ERROR", "failed to query virtual live available regions")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"regions": regions})
}

// List godoc
// @Summary List virtual lives by page
// @Tags virtualLives
// @Produce json
// @Param region path string true "Region"
// @Param page query int false "Page number"
// @Param page_size query int false "Page size"
// @Param spoiler query bool false "Include spoiler content"
// @Param sort_by query string false "Sort field"
// @Param sort_order query string false "Sort order (asc|desc)"
// @Param name query string false "Case-insensitive (trimmed) substring match against the virtual live name"
// @Param id query int false "Exact virtual live id"
// @Param virtual_live_type query string false "Comma-separated virtual live types (OR within parameter, AND combined with other filters)"
// @Param character query string false "Comma-separated game character IDs; keeps virtual lives where any of them performs (virtualLiveCharacters, through gameCharacterUnits)"
// @Description Returns only id, name, virtualLiveType, assetbundleName, startAt, and endAt for each virtual live.
// @Success 200 {object} shared.VirtualLiveListResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /virtualLives/{region}/list [get]
func (handler *VirtualLiveHandler) List(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.TrimSpace(c.Param("region"))
	if region == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region is required")
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "virtuallives") {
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

	filters, filterOK := parseVirtualLiveListFilters(c)
	if !filterOK {
		return
	}

	hasNewFilter := filters.Name != "" || filters.HasID || len(filters.VirtualLiveTypes) > 0 || len(filters.CharacterIDs) > 0
	usesIndexPage := !hasNewFilter && includeSpoilers && !sortOptions.Enabled

	if usesIndexPage {
		records, total, err := handler.masterDataSync.ListByPage(c.Request.Context(), region, "virtuallives", page, pageSize)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "VIRTUAL_LIVE_QUERY_ERROR", "failed to list virtual lives")
			return
		}

		totalPages := 0
		if pageSize > 0 {
			totalPages = (total + pageSize - 1) / pageSize
		}

		items, err := handler.buildVirtualLiveList(c.Request.Context(), region, records)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "VIRTUAL_LIVE_QUERY_ERROR", "failed to list virtual live groups")
			return
		}
		response.JSON(c, http.StatusOK, gin.H{
			"items": items,
			"pagination": gin.H{
				"page":        page,
				"page_size":   pageSize,
				"total":       total,
				"total_pages": totalPages,
				"has_next":    page < totalPages,
			},
		})
		return
	}

	records, err := handler.loadVirtualLiveListRecords(c.Request.Context(), region, filters.CharacterIDs)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "VIRTUAL_LIVE_QUERY_ERROR", "failed to list virtual lives")
		return
	}

	if !includeSpoilers {
		records = shared.FilterSpoilerItemsContext(c.Request.Context(), records, time.Now().UTC())
	}

	records = applyVirtualLiveListFilters(records, filters)

	if sortOptions.Enabled {
		if !shared.ValidateSortField(c, sortOptions.Field, records, sortableVirtualLiveFields) {
			return
		}
		shared.SortResponseItems(records, sortOptions.Field, sortOptions.Descending)
	}

	pagedRecords, pagination := shared.PaginateItems(records, page, pageSize)
	items, err := handler.buildVirtualLiveList(c.Request.Context(), region, pagedRecords)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "VIRTUAL_LIVE_QUERY_ERROR", "failed to list virtual live groups")
		return
	}
	response.JSON(c, http.StatusOK, gin.H{
		"items":      items,
		"pagination": pagination,
	})
}

type virtualLiveListFilters struct {
	Name             string
	ID               int64
	HasID            bool
	VirtualLiveTypes []string
	CharacterIDs     []string
}

// loadVirtualLiveListRecords returns the list fields of every virtual live from
// the virtuallives list projection, or, when characterIDs is set, of those a
// unit version of any of the characters performs in, read through the
// gameCharacterId and virtualLiveCharacters indexes. Virtual lives carry their
// schedules, setlists and rewards, which the list never decodes.
func (handler *VirtualLiveHandler) loadVirtualLiveListRecords(ctx context.Context, region string, characterIDs []string) ([]map[string]any, error) {
	projection, err := handler.masterDataSync.LoadProjection(ctx, region, "virtuallives")
	if err != nil {
		return nil, err
	}
	if len(characterIDs) == 0 {
		return projection.Rows(), nil
	}

	characterLookups := make([][]any, 0, len(characterIDs))
	for _, characterID := range characterIDs {
		characterLookups = append(characterLookups, []any{characterID})
	}
	units, err := handler.masterDataSync.ListByIndex(ctx, region, "gamecharacterunits", "gameCharacterId", characterLookups)
	if err != nil {
		return nil, err
	}
	unitLookups := make([][]any, 0)
	for _, characterUnits := range units {
		for _, unit := range characterUnits {
			if unitID := shared.NormalizeAnyID(unit["id"]); unitID != "" {
				unitLookups = append(unitLookups, []any{unitID})
			}
		}
	}
	keyLists, err := handler.masterDataSync.ListKeysByIndex(ctx, region, "virtuallives", "virtualLiveCharacters.gameCharacterUnitId", unitLookups)
	if err != nil {
		return nil, err
	}
	performed := make(map[string]struct{})
	for _, keys := range keyLists {
		for _, key := range keys {
			performed[key] = struct{}{}
		}
	}

	records := make([]map[string]any, 0, len(performed))
	for row, key := range projection.Keys {
		if _, ok := performed[key]; ok {
			records = append(records, projection.Row(row))
		}
	}
	return records, nil
}

// normalizeIDValue parses a record id field into a normalized int64.
// Returns false if the value is not a numeric id (e.g. missing or malformed).
func normalizeIDValue(value any) (int64, bool) {
	switch typed := value.(type) {
	case int64:
		return typed, true
	case int:
		return int64(typed), true
	case int32:
		return int64(typed), true
	case float64:
		return int64(typed), true
	case float32:
		return int64(typed), true
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return 0, false
		}
		if parsed, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return parsed, true
		}
		return 0, false
	default:
		return 0, false
	}
}

func parseVirtualLiveListFilters(c *gin.Context) (virtualLiveListFilters, bool) {
	filters := virtualLiveListFilters{}

	if rawName := strings.TrimSpace(c.Query("name")); rawName != "" {
		filters.Name = shared.NormalizeComparableText(rawName)
	}

	if rawID := strings.TrimSpace(c.Query("id")); rawID != "" {
		parsedID, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "id must be a numeric virtual live id")
			return filters, false
		}
		filters.ID = parsedID
		filters.HasID = true
	}

	if rawCharacters := strings.TrimSpace(c.Query("character")); rawCharacters != "" {
		seen := map[string]struct{}{}
		for _, part := range strings.Split(rawCharacters, ",") {
			trimmed := strings.TrimSpace(part)
			if trimmed == "" {
				continue
			}
			if _, err := strconv.ParseInt(trimmed, 10, 64); err != nil {
				response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "character must be comma-separated numeric game character ids")
				return filters, false
			}
			if _, ok := seen[trimmed]; ok {
				continue
			}
			seen[trimmed] = struct{}{}
			filters.CharacterIDs = append(filters.CharacterIDs, trimmed)
		}
	}

	if rawTypes := strings.TrimSpace(c.Query("virtual_live_type")); rawTypes != "" {
		seen := map[string]struct{}{}
		for _, part := range strings.Split(rawTypes, ",") {
			trimmed := strings.TrimSpace(part)
			if trimmed == "" {
				continue
			}
			if _, ok := seen[trimmed]; ok {
				continue
			}
			seen[trimmed] = struct{}{}
			filters.VirtualLiveTypes = append(filters.VirtualLiveTypes, trimmed)
		}
	}

	return filters, true
}

func applyVirtualLiveListFilters(records []map[string]any, filters virtualLiveListFilters) []map[string]any {
	if len(records) == 0 {
		return records
	}
	if filters.Name == "" && !filters.HasID && len(filters.VirtualLiveTypes) == 0 {
		return records
	}

	matched := make([]map[string]any, 0, len(records))
	for _, record := range records {
		if record == nil {
			continue
		}
		if filters.Name != "" {
			name := shared.NormalizeComparableText(record["name"])
			if !strings.Contains(name, filters.Name) {
				continue
			}
		}
		if filters.HasID {
			recordID, ok := normalizeIDValue(record["id"])
			if !ok || recordID != filters.ID {
				continue
			}
		}
		if len(filters.VirtualLiveTypes) > 0 {
			recordType := shared.NormalizeAnyID(record["virtualLiveType"])
			found := false
			for _, want := range filters.VirtualLiveTypes {
				if recordType == want {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		matched = append(matched, record)
	}

	return matched
}

// buildVirtualLiveList projects the page's lives to list items, with the
// group each grouped live belongs to. Grouped lives (virtual messages, solo
// lives) have no banner of their own; their banner is the group's.
func (handler *VirtualLiveHandler) buildVirtualLiveList(ctx context.Context, region string, records []map[string]any) ([]map[string]any, error) {
	groupIDs := make([]string, 0)
	for _, record := range records {
		if groupID := shared.NormalizeAnyID(record["virtualLiveGroupId"]); groupID != "" {
			groupIDs = append(groupIDs, groupID)
		}
	}
	groups, err := shared.PrefetchRecords(ctx, handler.masterDataSync, region, map[string][]string{"virtuallivegroups": groupIDs})
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(records))
	for _, record := range records {
		item := buildVirtualLiveListItem(record)
		if group, ok := groups.Record("virtuallivegroups", shared.NormalizeAnyID(record["virtualLiveGroupId"])); ok {
			item["virtualLiveGroup"] = shared.PickFields(group, []string{
				"id", "name", "assetbundleName", "virtualLiveGroupType",
			})
		}
		items = append(items, item)
	}

	return items, nil
}

func buildVirtualLiveListItem(record map[string]any) map[string]any {
	item := make(map[string]any, 6)
	for _, field := range []string{
		"id",
		"name",
		"virtualLiveType",
		"assetbundleName",
		"startAt",
		"endAt",
	} {
		if value, ok := record[field]; ok {
			item[field] = value
		}
	}
	return item
}

// buildVirtualLiveObject returns the virtual live with its rewards, group,
// screen MV vocal, pamphlet and ticket expanded. Missing related records are
// null; a read error is returned, so the response never drops a part it could
// not read.
func (handler *VirtualLiveHandler) buildVirtualLiveObject(ctx context.Context, region string, record map[string]any) (map[string]any, error) {
	if record == nil {
		return map[string]any{}, nil
	}

	result := make(map[string]any, len(record)+4)
	for key, value := range record {
		if key == "virtualItems" || key == "virtualLiveSchedules" || key == "virtualLiveSetlists" {
			continue
		}
		result[key] = value
	}

	if err := handler.addVirtualLiveRewards(ctx, region, record, result); err != nil {
		return nil, err
	}
	if err := handler.addVirtualLiveRelations(ctx, region, record, result); err != nil {
		return nil, err
	}
	return result, nil
}

// addVirtualLiveRewards sets the expanded reward fields the record has.
func (handler *VirtualLiveHandler) addVirtualLiveRewards(ctx context.Context, region string, record map[string]any, result map[string]any) error {
	resourceBoxes, err := handler.loadRewardResourceBoxes(ctx, region, virtualLiveRewardRecords(record))
	if err != nil {
		return err
	}
	rewardContext := virtualLiveRewardContext{region: region, resourceBoxes: resourceBoxes}
	if handler.masterDataSync != nil {
		rewardContext.lookup = handler.prefetchRewardDetailRecords(ctx, region, resourceBoxes)
	}

	if rawRewards, hasRewards := record["virtualLiveRewards"]; hasRewards {
		if result["virtualLiveRewards"], err = rewardContext.buildVirtualLiveRewards(ctx, rawRewards, virtualLiveRewardPurpose); err != nil {
			return err
		}
	}
	if rawRewards, ok := record["virtualLiveTotalCheerPointRewards"].([]any); ok {
		if result["virtualLiveTotalCheerPointRewards"], err = rewardContext.buildVirtualLiveRewards(ctx, rawRewards, virtualLiveTotalCheerPointRewardPurpose); err != nil {
			return err
		}
	}
	if surplus, ok := record["virtualLiveTotalCheerPointSurplusReward"].(map[string]any); ok {
		if result["virtualLiveTotalCheerPointSurplusReward"], err = rewardContext.buildVirtualLiveReward(ctx, surplus, virtualLiveTotalCheerPointSurplusRewardPurpose); err != nil {
			return err
		}
	}
	if cost, ok := record["virtualLiveVirtualItemOverrideCost"].(map[string]any); ok {
		if result["virtualLiveVirtualItemOverrideCost"], err = rewardContext.buildVirtualItemOverrideCost(ctx, cost); err != nil {
			return err
		}
	}
	return nil
}

// addVirtualLiveRelations replaces the group and screen MV vocal IDs with
// their records, and sets the pamphlet and ticket.
func (handler *VirtualLiveHandler) addVirtualLiveRelations(ctx context.Context, region string, record map[string]any, result map[string]any) error {
	for _, relation := range []struct{ idField, field, entity string }{
		{idField: "virtualLiveGroupId", field: "virtualLiveGroup", entity: "virtuallivegroups"},
		{idField: "screenMvMusicVocalId", field: "screenMvMusicVocal", entity: "musicvocals"},
	} {
		rawID, hasID := record[relation.idField]
		if !hasID {
			continue
		}
		delete(result, relation.idField)
		related, err := handler.loadRelatedRecord(ctx, region, relation.entity, shared.NormalizeAnyID(rawID))
		if err != nil {
			return err
		}
		result[relation.field] = related
	}

	virtualLiveID := shared.NormalizeAnyID(record["id"])
	var err error
	if result["pamphlet"], err = findVirtualLivePamphlet(ctx, handler.masterDataSync, region, virtualLiveID); err != nil {
		return err
	}
	if result["ticket"], err = findVirtualLiveTicket(ctx, handler.masterDataSync, region, virtualLiveID); err != nil {
		return err
	}
	return nil
}

// loadRelatedRecord returns the entity's record with id, or nil when the ID is
// empty or the record is missing.
func (handler *VirtualLiveHandler) loadRelatedRecord(ctx context.Context, region string, entity string, id string) (map[string]any, error) {
	if handler == nil || handler.masterDataSync == nil || id == "" {
		return nil, nil
	}

	related, found, err := handler.masterDataSync.GetByID(ctx, region, entity, id)
	if err != nil || !found {
		return nil, err
	}
	return related, nil
}

func (handler *VirtualLiveHandler) respondVirtualLiveArrayField(c *gin.Context, field string, description string) {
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
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "virtuallives") {
		return
	}

	record, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "virtuallives", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "VIRTUAL_LIVE_QUERY_ERROR", "failed to query "+description)
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "VIRTUAL_LIVE_NOT_FOUND", "virtual live not found")
		return
	}

	items := []any{}
	if value, ok := record[field]; ok {
		switch typed := value.(type) {
		case []any:
			items = typed
		default:
			items = []any{typed}
		}
	}

	response.JSON(c, http.StatusOK, gin.H{"items": items})
}
