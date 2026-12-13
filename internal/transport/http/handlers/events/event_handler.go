package events

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/transport/http/cachehint"
	"sekai-master-api/internal/transport/http/handlers/shared"
	"sekai-master-api/internal/transport/http/response"
	"sekai-master-api/internal/usecase"
)

type EventHandler struct {
	masterDataSync *usecase.MasterDataSyncUsecase
}

const eventDetailRewardPreviewLimit = 4

var sortableEventFields = []string{
	"id",
	"startAt",
}

func NewEventHandler(masterDataSync *usecase.MasterDataSyncUsecase) *EventHandler {
	return &EventHandler{masterDataSync: masterDataSync}
}

// ByID godoc
// @Summary Get event basic info by id
// @Tags events
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Event ID"
// @Success 200 {object} shared.EventObjectResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /events/{region}/{id} [get]
func (handler *EventHandler) ByID(c *gin.Context) {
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
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "events") {
		return
	}

	record, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "events", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query event")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "EVENT_NOT_FOUND", "event not found")
		return
	}

	response.JSON(c, http.StatusOK, handler.buildEventDetail(c.Request.Context(), region, record, handler.loadEventUnitLookup(c.Request.Context(), region, []map[string]any{record})))
}

// DetailByID godoc
// @Summary Get bounded event detail aggregate by id
// @Description Returns event detail, compact availability/current metadata, enriched related cards/musics, bonuses, and a bounded ranking reward preview.
// @Tags events
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Event ID"
// @Success 200 {object} shared.EventDetailAggregateResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /events/{region}/{id}/detail [get]
func (handler *EventHandler) DetailByID(c *gin.Context) {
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
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "events") {
		return
	}

	record, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "events", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query event")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "EVENT_NOT_FOUND", "event not found")
		return
	}

	payload, err := handler.buildEventDetailAggregate(c.Request.Context(), region, id, record)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query event detail")
		return
	}

	response.JSON(c, http.StatusOK, payload)
}

// AvailableRegionsByID godoc
// @Summary Get available regions for an event id
// @Tags events
// @Produce json
// @Param id path string true "Event ID"
// @Success 200 {object} shared.RegionAvailabilityResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /events/regions/{id}/availability [get]
func (handler *EventHandler) AvailableRegionsByID(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "id is required")
		return
	}

	regions, err := shared.AvailableRegionsByID(c.Request.Context(), handler.masterDataSync, "events", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query event available regions")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"regions": regions})
}

// Current godoc
// @Summary Get current event by region
// @Tags events
// @Produce json
// @Param region path string true "Region"
// @Success 200 {object} shared.CurrentEventResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /events/{region}/current [get]
func (handler *EventHandler) Current(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.TrimSpace(c.Param("region"))
	if region == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region is required")
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "events") {
		return
	}

	// The answer, an event or none, changes when the current event closes or
	// the next one starts; report that moment to the caches.
	record, found, until, err := handler.masterDataSync.CurrentEventUntil(c.Request.Context(), region, time.Now().UTC())
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query current event")
		return
	}
	cachehint.ValidUntil(c.Request.Context(), until)
	if !found {
		response.Error(c, http.StatusNotFound, "EVENT_NOT_FOUND", "current event not found")
		return
	}

	response.JSON(c, http.StatusOK, buildCurrentEventBase(record))
}

// BreakTimesByID godoc
// @Summary Get event break times by event id
// @Tags events
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Event ID"
// @Success 200 {object} shared.GenericObjectResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /events/{region}/{id}/break-times [get]
func (handler *EventHandler) BreakTimesByID(c *gin.Context) {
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
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "events") {
		return
	}

	record, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "events", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query event")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "EVENT_NOT_FOUND", "event not found")
		return
	}

	breakTimeID := shared.NormalizeAnyID(record["eventBreakTimeId"])
	if breakTimeID == "" {
		response.Error(c, http.StatusNotFound, "EVENT_BREAK_TIME_NOT_FOUND", "event break time not found")
		return
	}

	breakTime, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "eventbreaktimes", breakTimeID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query event break times")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "EVENT_BREAK_TIME_NOT_FOUND", "event break time not found")
		return
	}

	response.JSON(c, http.StatusOK, breakTime)
}

// List godoc
// @Summary List events by page
// @Tags events
// @Produce json
// @Param region path string true "Region"
// @Param page query int false "Page number"
// @Param page_size query int false "Page size"
// @Param id query string false "Event ID"
// @Param name query string false "Event name"
// @Param unit query string false "Event unit filter (comma-separated values)"
// @Param event_type query string false "Event type filter (comma-separated values)"
// @Param spoiler query bool false "Include spoiler content"
// @Param sort_by query string false "Sort field (id|startAt)"
// @Param sort_order query string false "Sort order (asc|desc)"
// @Success 200 {object} shared.EventListResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /events/{region}/list [get]
func (handler *EventHandler) List(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.TrimSpace(c.Param("region"))
	if region == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region is required")
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "events") {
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

	filterOptions := parseEventFilterOptions(c)
	includeSpoilers, ok := shared.ParseSpoilerOption(c)
	if !ok {
		return
	}

	if !includeSpoilers || filterOptions.Enabled || sortOptions.Enabled {
		records, err := handler.masterDataSync.ListAll(c.Request.Context(), region, "events")
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to list events")
			return
		}
		// The unit filter needs every event's story; otherwise only the page's.
		var lookup eventUnitLookup
		if len(filterOptions.Units) > 0 {
			lookup = handler.loadEventUnitLookup(c.Request.Context(), region, records)
		}
		records = handler.filterEvents(records, filterOptions, lookup)
		if !includeSpoilers {
			records = shared.FilterSpoilerItemsContext(c.Request.Context(), records, time.Now().UTC())
		}
		if sortOptions.Enabled {
			if !shared.ValidateSortField(c, sortOptions.Field, records, sortableEventFields) {
				return
			}
			shared.SortResponseItems(records, sortOptions.Field, sortOptions.Descending)
		}
		pagedRecords, pagination := shared.PaginateItems(records, page, pageSize)
		if len(filterOptions.Units) == 0 {
			lookup = handler.loadEventUnitLookup(c.Request.Context(), region, pagedRecords)
		}
		response.JSON(c, http.StatusOK, gin.H{
			"items":      handler.buildEventList(c.Request.Context(), region, lookup, pagedRecords),
			"pagination": pagination,
		})
		return
	}

	records, total, err := handler.masterDataSync.ListByPage(c.Request.Context(), region, "events", page, pageSize)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to list events")
		return
	}

	lookup := handler.loadEventUnitLookup(c.Request.Context(), region, records)
	totalPages := 0
	if pageSize > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}

	response.JSON(c, http.StatusOK, gin.H{
		"items": handler.buildEventList(c.Request.Context(), region, lookup, records),
		"pagination": gin.H{
			"page":        page,
			"page_size":   pageSize,
			"total":       total,
			"total_pages": totalPages,
			"has_next":    page < totalPages,
		},
	})
}

// RewardsByID godoc
// @Summary Get event rewards by id
// @Tags events
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Event ID"
// @Success 200 {object} shared.EventRewardsResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /events/{region}/{id}/rewards [get]
func (handler *EventHandler) RewardsByID(c *gin.Context) {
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
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "events") {
		return
	}

	record, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "events", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query event rewards")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "EVENT_NOT_FOUND", "event not found")
		return
	}

	rewards := []any{}
	if value, ok := record["eventRankingRewardRanges"]; ok {
		switch typed := value.(type) {
		case []any:
			rewards = typed
		default:
			rewards = []any{typed}
		}
	}

	response.JSON(c, http.StatusOK, gin.H{"items": handler.enrichEventRewardRanges(c.Request.Context(), region, rewards, nil)})
}

// enrichEventRewardRanges resolves the reward boxes of ranges. lookups holds
// the boxes and detail records already read for them; nil reads them here.
func (handler *EventHandler) enrichEventRewardRanges(ctx context.Context, region string, ranges []any, lookups *eventRewardLookups) []any {
	if lookups == nil {
		lookups = handler.loadEventRewardLookups(ctx, region, ranges)
	}
	items := make([]any, 0, len(ranges))
	for _, item := range ranges {
		rangeRecord, ok := item.(map[string]any)
		if !ok {
			items = append(items, item)
			continue
		}

		result := copyRecord(rangeRecord)
		if rewards, ok := rangeRecord["eventRankingRewards"]; ok {
			result["eventRankingRewards"] = handler.enrichEventRankingRewards(ctx, region, rewards, lookups)
		}
		items = append(items, result)
	}

	return items
}

func (handler *EventHandler) enrichEventRankingRewards(ctx context.Context, region string, rewards any, lookups *eventRewardLookups) []any {
	items, ok := rewards.([]any)
	if !ok {
		items = []any{rewards}
	}
	if lookups == nil {
		lookups = handler.loadEventRewardLookups(ctx, region, []any{map[string]any{"eventRankingRewards": items}})
	}

	result := make([]any, 0, len(items))
	for _, item := range items {
		rewardRecord, ok := item.(map[string]any)
		if !ok {
			result = append(result, item)
			continue
		}

		reward := copyRecord(rewardRecord)
		if resourceBox := handler.resolveRewardResourceBox(ctx, region, rewardRecord, lookups); resourceBox != nil {
			reward["resourceBox"] = resourceBox
		}
		result = append(result, reward)
	}

	return result
}

// resolveRewardResourceBox resolves one reward's box. lookups holds the boxes
// and detail records already read for the request; nil reads them for reward.
func (handler *EventHandler) resolveRewardResourceBox(ctx context.Context, region string, reward map[string]any, lookups *eventRewardLookups) map[string]any {
	if lookups == nil {
		lookups = handler.loadEventRewardLookups(ctx, region, []any{map[string]any{"eventRankingRewards": []any{reward}}})
	}
	resolved := handler.resolveRewardResourceBoxWithRegion(ctx, region, reward, lookups)
	if resolved == nil {
		return nil
	}
	return resolved.record
}

type resolvedRewardResourceBox struct {
	record map[string]any
	region string
}

// resolveRewardResourceBoxWithRegion deliberately applies the regional fallback
// only to ranking reward resource boxes. Event and range master data remain
// strictly region-scoped.
func (handler *EventHandler) resolveRewardResourceBoxWithRegion(ctx context.Context, region string, reward map[string]any, lookups *eventRewardLookups) *resolvedRewardResourceBox {
	if handler == nil || handler.masterDataSync == nil || lookups == nil {
		return nil
	}

	source, ok := lookups.boxes[shared.NormalizeAnyID(reward["resourceBoxId"])]
	if !ok {
		return nil
	}
	result := pickFields(source.record, []string{"id", "resourceBoxPurpose", "resourceBoxType", "details"})
	details, _ := source.record["details"].([]any)
	result["details"] = handler.enrichRewardResourceBoxDetails(ctx, source.region, details, lookups.records[source.region])
	return &resolvedRewardResourceBox{record: result, region: source.region}
}

// eventRewardLookups holds, for one request, the ranking reward boxes its
// rewards reference and the records their details name. Each is read with one
// batched read per entity and region, instead of once per reward and detail.
type eventRewardLookups struct {
	// boxes maps a resource box ID to the usable box and the region it came
	// from: the request region, or JP as the fallback.
	boxes map[string]resolvedRewardResourceBox
	// records answers detail lookups (items, titles, title groups) per region.
	records map[string]*shared.PrefetchedRecords
}

// loadEventRewardLookups reads the event_ranking_reward boxes of every reward
// in ranges, falling back to JP for boxes the region lacks or cannot use, then
// prefetches the records their details name.
func (handler *EventHandler) loadEventRewardLookups(ctx context.Context, region string, ranges []any) *eventRewardLookups {
	lookups := &eventRewardLookups{boxes: map[string]resolvedRewardResourceBox{}, records: map[string]*shared.PrefetchedRecords{}}
	if handler == nil || handler.masterDataSync == nil {
		return lookups
	}

	pending := make([]string, 0)
	seen := make(map[string]struct{})
	for _, reward := range eventRangeRewards(ranges) {
		id := shared.NormalizeAnyID(reward["resourceBoxId"])
		if _, duplicate := seen[id]; id != "" && !duplicate {
			seen[id] = struct{}{}
			pending = append(pending, id)
		}
	}

	regions := []string{region}
	if strings.ToLower(strings.TrimSpace(region)) != "jp" {
		regions = append(regions, "jp")
	}
	for _, sourceRegion := range regions {
		if len(pending) == 0 {
			break
		}
		keys := make([]map[string]any, len(pending))
		for index, id := range pending {
			keys[index] = map[string]any{"id": id, "resourceBoxPurpose": "event_ranking_reward"}
		}
		boxes, err := handler.masterDataSync.GetByCompositeKeys(ctx, sourceRegion, "resourceboxes", keys)
		if err != nil {
			continue
		}
		remaining := pending[:0:0]
		for index, id := range pending {
			if index < len(boxes) && boxes[index] != nil && isUsableEventRankingResourceBox(boxes[index]) {
				lookups.boxes[id] = resolvedRewardResourceBox{record: boxes[index], region: sourceRegion}
			} else {
				remaining = append(remaining, id)
			}
		}
		pending = remaining
	}

	detailsByRegion := make(map[string][]map[string]any)
	for _, box := range lookups.boxes {
		details, _ := box.record["details"].([]any)
		for _, item := range details {
			if detail, ok := item.(map[string]any); ok {
				detailsByRegion[box.region] = append(detailsByRegion[box.region], detail)
			}
		}
	}
	for sourceRegion, details := range detailsByRegion {
		lookups.records[sourceRegion] = handler.prefetchRewardDetailRecords(ctx, sourceRegion, details)
	}
	return lookups
}

// prefetchRewardDetailRecords reads the items and titles details name, then
// the titles' groups. A failed read leaves those lookups to GetByID.
func (handler *EventHandler) prefetchRewardDetailRecords(ctx context.Context, region string, details []map[string]any) *shared.PrefetchedRecords {
	records, err := shared.PrefetchRecords(ctx, handler.masterDataSync, region, shared.RewardItemIDsByEntity(details))
	if err != nil {
		records, _ = shared.PrefetchRecords(ctx, handler.masterDataSync, region, nil)
		return records
	}
	groupIDs := make([]string, 0)
	for _, detail := range details {
		if shared.NormalizeComparableText(detail["resourceType"]) != "honor" {
			continue
		}
		if honor, ok := records.Record("honors", shared.NormalizeAnyID(detail["resourceId"])); ok {
			groupIDs = append(groupIDs, shared.NormalizeAnyID(honor["groupId"]))
		}
	}
	_ = records.Add(ctx, map[string][]string{"honorgroups": groupIDs})
	return records
}

// eventRangeRewards returns the ranking rewards of ranges.
func eventRangeRewards(ranges []any) []map[string]any {
	rewards := make([]map[string]any, 0, len(ranges))
	for _, item := range ranges {
		rangeRecord, ok := item.(map[string]any)
		if !ok {
			continue
		}
		value, ok := rangeRecord["eventRankingRewards"]
		if !ok {
			continue
		}
		items, ok := value.([]any)
		if !ok {
			items = []any{value}
		}
		for _, entry := range items {
			if reward, ok := entry.(map[string]any); ok {
				rewards = append(rewards, reward)
			}
		}
	}
	return rewards
}

func isUsableEventRankingResourceBox(resourceBox map[string]any) bool {
	if shared.NormalizeComparableText(resourceBox["resourceBoxPurpose"]) != "event_ranking_reward" {
		return false
	}
	details, ok := resourceBox["details"].([]any)
	return ok && len(details) > 0
}

func (handler *EventHandler) enrichRewardResourceBoxDetails(ctx context.Context, region string, details []any, records *shared.PrefetchedRecords) []any {
	lookup := shared.RecordLookup(handler.masterDataSync.GetByID)
	if records != nil {
		lookup = records.Lookup
	}
	items := make([]any, 0, len(details))
	for _, item := range details {
		detailRecord, ok := item.(map[string]any)
		if !ok {
			items = append(items, item)
			continue
		}

		detail := copyRecord(detailRecord)
		if honor := resolveRewardHonor(ctx, lookup, region, detailRecord); honor != nil {
			detail["honor"] = honor
		}
		for key, value := range shared.RewardItemFields(ctx, shared.RewardItemRecordLookup(lookup), region, detailRecord) {
			detail[key] = value
		}
		items = append(items, detail)
	}

	return items
}

func resolveRewardHonor(ctx context.Context, lookup shared.RecordLookup, region string, detail map[string]any) map[string]any {
	if shared.NormalizeComparableText(detail["resourceType"]) != "honor" {
		return nil
	}

	honorID := shared.NormalizeAnyID(detail["resourceId"])
	if honorID == "" {
		return nil
	}

	honor, found, err := lookup(ctx, region, "honors", honorID)
	if err != nil || !found {
		return nil
	}

	result := pickFields(honor, []string{"id", "groupId", "honorRarity", "honorMissionType", "honorType", "assetbundleName", "name", "levels"})
	if groupID := shared.NormalizeAnyID(honor["groupId"]); groupID != "" {
		if honorGroup, found, err := lookup(ctx, region, "honorgroups", groupID); err == nil && found {
			result["group"] = pickFields(honorGroup, []string{"id", "name", "honorType", "backgroundAssetbundleName", "frameName"})
		}
	}

	return result
}

// MusicsByID godoc
// @Summary Get event musics by id
// @Tags events
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Event ID"
// @Success 200 {object} shared.EventMusicsResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /events/{region}/{id}/musics [get]
func (handler *EventHandler) MusicsByID(c *gin.Context) {
	items, ok := handler.loadEventBonusItems(c, "eventmusics", "event musics")
	if !ok {
		return
	}
	if err := handler.enrichEventMusics(c.Request.Context(), strings.TrimSpace(c.Param("region")), items); err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query event music details")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"items": items})
}

// CardsByID godoc
// @Summary Get event cards by id
// @Tags events
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Event ID"
// @Success 200 {object} shared.EventCardsResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /events/{region}/{id}/cards [get]
func (handler *EventHandler) CardsByID(c *gin.Context) {
	items, ok := handler.loadEventBonusItems(c, "eventcards", "event cards")
	if !ok {
		return
	}
	if err := handler.enrichEventCards(c.Request.Context(), strings.TrimSpace(c.Param("region")), items); err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query event card details")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"items": items})
}

// BonusesByID godoc
// @Summary Get event bonuses by id
// @Tags events
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Event ID"
// @Success 200 {object} shared.EventBonusesResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /events/{region}/{id}/bonuses [get]
func (handler *EventHandler) BonusesByID(c *gin.Context) {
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
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "events") {
		return
	}
	if ok := handler.ensureEventExists(c, region, id); !ok {
		return
	}

	payload, err := handler.buildEventBonuses(c.Request.Context(), region, id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", err.Error())
		return
	}

	response.JSON(c, http.StatusOK, payload)
}

type bonusDataset struct {
	ResponseKey string
	Entity      string
	Label       string
	ScopedByID  bool
}

var eventBonusDatasets = []bonusDataset{
	{ResponseKey: "eventCardBonusLimits", Entity: "eventcardbonuslimits", Label: "event card bonus limits", ScopedByID: true},
	{ResponseKey: "eventDeckBonuses", Entity: "eventdeckbonuses", Label: "event deck bonuses", ScopedByID: true},
	{ResponseKey: "eventHonorBonuses", Entity: "eventhonorbonuses", Label: "event honor bonuses", ScopedByID: true},
	{ResponseKey: "eventMysekaiFixtureGameCharacterPerformanceBonusLimits", Entity: "eventmysekaifixturegamecharacterperformancebonuslimits", Label: "event mysekai fixture game character performance bonus limits", ScopedByID: true},
	{ResponseKey: "eventRarityBonusRates", Entity: "eventraritybonusrates", Label: "event rarity bonus rates", ScopedByID: false},
}

func (handler *EventHandler) buildEventBonuses(ctx context.Context, region string, eventID string) (gin.H, error) {
	payload := gin.H{}
	for _, dataset := range eventBonusDatasets {
		var (
			items []map[string]any
			err   error
		)
		if dataset.ScopedByID {
			items, err = handler.findEventBonusItems(ctx, region, eventID, dataset.Entity)
		} else {
			items, err = handler.masterDataSync.ListAll(ctx, region, dataset.Entity)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to query %s", dataset.Label)
		}
		if dataset.Entity == "eventdeckbonuses" {
			items = handler.enrichEventDeckBonuses(ctx, region, items)
		}
		payload[dataset.ResponseKey] = items
	}

	return payload, nil
}

func (handler *EventHandler) enrichEventDeckBonuses(ctx context.Context, region string, items []map[string]any) []map[string]any {
	if len(items) == 0 {
		return items
	}

	enrichedItems := make([]map[string]any, 0, len(items))
	for _, item := range items {
		enrichedItem := copyRecord(item)
		handler.enrichEventDeckBonus(ctx, region, enrichedItem)
		enrichedItems = append(enrichedItems, enrichedItem)
	}

	return enrichedItems
}

func (handler *EventHandler) enrichEventDeckBonus(ctx context.Context, region string, item map[string]any) {
	gameCharacterUnitID := shared.NormalizeAnyID(item["gameCharacterUnitId"])
	if gameCharacterUnitID == "" {
		return
	}

	gameCharacterUnit, found, err := handler.masterDataSync.GetByID(ctx, region, "gamecharacterunits", gameCharacterUnitID)
	if err != nil || !found {
		return
	}

	for key, value := range pickFields(gameCharacterUnit, []string{"gameCharacterId", "unit", "colorCode"}) {
		item[key] = value
	}

	gameCharacterID := shared.NormalizeAnyID(gameCharacterUnit["gameCharacterId"])
	if gameCharacterID == "" {
		return
	}

	gameCharacter, found, err := handler.masterDataSync.GetByID(ctx, region, "gamecharacters", gameCharacterID)
	if err != nil || !found {
		return
	}

	for key, value := range pickFields(gameCharacter, []string{"firstName", "givenName"}) {
		item[key] = value
	}
}

func (handler *EventHandler) buildEventDetailAggregate(ctx context.Context, region string, eventID string, record map[string]any) (gin.H, error) {
	bonuses, err := handler.buildEventBonuses(ctx, region, eventID)
	if err != nil {
		return nil, err
	}

	cards, err := handler.buildEnrichedEventCards(ctx, region, eventID)
	if err != nil {
		return nil, fmt.Errorf("failed to query event cards")
	}

	musics, err := handler.buildEnrichedEventMusics(ctx, region, eventID)
	if err != nil {
		return nil, fmt.Errorf("failed to query event musics")
	}

	availableRegions, err := shared.AvailableRegionsByID(ctx, handler.masterDataSync, "events", eventID)
	if err != nil {
		return nil, fmt.Errorf("failed to query event available regions")
	}

	rewardRanges := eventRewardRanges(record)
	previewRanges := handler.buildEventRewardPreview(ctx, region, rewardRanges)

	return gin.H{
		"event":            handler.buildEventDetail(ctx, region, record, handler.loadEventUnitLookup(ctx, region, []map[string]any{record})),
		"availableRegions": availableRegions,
		"isCurrentEvent":   handler.isCurrentEvent(ctx, region, eventID),
		"bonuses":          bonuses,
		"cards": gin.H{
			"items": cards,
			"count": len(cards),
		},
		"musics": gin.H{
			"items": musics,
			"count": len(musics),
		},
		"rewards": gin.H{
			"summary": gin.H{
				"totalRangeCount":   len(rewardRanges),
				"totalRewardCount":  countEventRankingRewards(rewardRanges),
				"previewRangeCount": len(previewRanges),
				"hasMore":           len(rewardRanges) > len(previewRanges),
				"fullEndpoint":      "/api/v1/events/" + region + "/" + eventID + "/rewards",
			},
			"previewRanges": previewRanges,
		},
	}, nil
}

func (handler *EventHandler) buildEnrichedEventCards(ctx context.Context, region string, eventID string) ([]map[string]any, error) {
	items, err := handler.findEventBonusItems(ctx, region, eventID, "eventcards")
	if err != nil {
		return nil, err
	}
	if err := handler.enrichEventCards(ctx, region, items); err != nil {
		return nil, err
	}
	return items, nil
}

func (handler *EventHandler) buildEnrichedEventMusics(ctx context.Context, region string, eventID string) ([]map[string]any, error) {
	items, err := handler.findEventBonusItems(ctx, region, eventID, "eventmusics")
	if err != nil {
		return nil, err
	}
	if err := handler.enrichEventMusics(ctx, region, items); err != nil {
		return nil, err
	}
	return items, nil
}

// isCurrentEvent reports whether eventID is the current event, and tells the
// response cache when that can next change.
func (handler *EventHandler) isCurrentEvent(ctx context.Context, region string, eventID string) bool {
	currentEvent, found, until, err := handler.masterDataSync.CurrentEventUntil(ctx, region, time.Now().UTC())
	if err != nil {
		return false
	}
	cachehint.ValidUntil(ctx, until)
	if !found {
		return false
	}
	return shared.NormalizeAnyID(currentEvent["id"]) == shared.NormalizeAnyID(eventID)
}

func eventRewardRanges(record map[string]any) []any {
	value, ok := record["eventRankingRewardRanges"]
	if !ok {
		return []any{}
	}
	items, ok := value.([]any)
	if ok {
		return items
	}
	return []any{value}
}

func (handler *EventHandler) buildEventRewardPreview(ctx context.Context, region string, ranges []any) []any {
	previewSource := make([]any, 0, eventDetailRewardPreviewLimit)
	selected := make(map[int]bool)
	orderedIndices := eventRewardRangeIndicesByRank(ranges)
	for _, targetRank := range []float64{1, 100, 1000} {
		for _, index := range orderedIndices {
			item := ranges[index]
			if selected[index] || !eventRewardRangeContains(item, targetRank) {
				continue
			}
			selected[index] = true
			previewSource = append(previewSource, item)
			break
		}
	}

	// The final degree reward rank is chosen from all ranges, rather than from
	// rank borders: a degree can occur in any inclusive reward interval. Every
	// range's boxes are read at once, since the scan may look at all of them.
	lookups := handler.loadEventRewardLookups(ctx, region, ranges)
	for offset := len(orderedIndices) - 1; offset >= 0; offset-- {
		index := orderedIndices[offset]
		if selected[index] || !handler.eventRewardRangeHasDegree(ctx, region, ranges[index], lookups) {
			continue
		}
		selected[index] = true
		previewSource = append(previewSource, ranges[index])
		break
	}

	sort.SliceStable(previewSource, func(i, j int) bool {
		left, leftOK := eventRewardRangeFromRank(previewSource[i])
		right, rightOK := eventRewardRangeFromRank(previewSource[j])
		if !leftOK || !rightOK {
			return leftOK && !rightOK
		}
		return left < right
	})
	return handler.enrichEventRewardRanges(ctx, region, previewSource, lookups)
}

func eventRewardRangeContains(item any, rank float64) bool {
	rangeRecord, ok := item.(map[string]any)
	if !ok {
		return false
	}
	fromRank, fromOK := numericRank(rangeRecord["fromRank"])
	toRank, toOK := numericRank(rangeRecord["toRank"])
	return fromOK && toOK && fromRank <= rank && rank <= toRank
}

func eventRewardRangeFromRank(item any) (float64, bool) {
	rangeRecord, ok := item.(map[string]any)
	if !ok {
		return 0, false
	}
	return numericRank(rangeRecord["fromRank"])
}

func eventRewardRangeIndicesByRank(ranges []any) []int {
	indices := make([]int, 0, len(ranges))
	for index, item := range ranges {
		if _, ok := eventRewardRangeFromRank(item); ok {
			indices = append(indices, index)
		}
	}
	sort.SliceStable(indices, func(i, j int) bool {
		leftFrom, _ := eventRewardRangeFromRank(ranges[indices[i]])
		rightFrom, _ := eventRewardRangeFromRank(ranges[indices[j]])
		if leftFrom != rightFrom {
			return leftFrom < rightFrom
		}
		leftTo, _ := eventRewardRangeToRank(ranges[indices[i]])
		rightTo, _ := eventRewardRangeToRank(ranges[indices[j]])
		return leftTo < rightTo
	})
	return indices
}

func eventRewardRangeToRank(item any) (float64, bool) {
	rangeRecord, ok := item.(map[string]any)
	if !ok {
		return 0, false
	}
	return numericRank(rangeRecord["toRank"])
}

func (handler *EventHandler) eventRewardRangeHasDegree(ctx context.Context, region string, item any, lookups *eventRewardLookups) bool {
	rangeRecord, ok := item.(map[string]any)
	if !ok {
		return false
	}
	rewards, ok := rangeRecord["eventRankingRewards"]
	if !ok {
		return false
	}
	items, ok := rewards.([]any)
	if !ok {
		items = []any{rewards}
	}
	for _, item := range items {
		reward, ok := item.(map[string]any)
		if !ok {
			continue
		}
		resourceBox := handler.resolveRewardResourceBox(ctx, region, reward, lookups)
		if resourceBox == nil {
			continue
		}
		details, ok := resourceBox["details"].([]any)
		if !ok {
			continue
		}
		for _, detail := range details {
			detailRecord, ok := detail.(map[string]any)
			if ok && shared.NormalizeComparableText(detailRecord["resourceType"]) == "honor" {
				return true
			}
		}
	}
	return false
}

func numericRank(value any) (float64, bool) {
	switch typed := value.(type) {
	case int:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case float32:
		return float64(typed), true
	case float64:
		return typed, true
	default:
		return 0, false
	}
}

func countEventRankingRewards(ranges []any) int {
	total := 0
	for _, item := range ranges {
		rangeRecord, ok := item.(map[string]any)
		if !ok {
			continue
		}
		rewards, ok := rangeRecord["eventRankingRewards"].([]any)
		if ok {
			total += len(rewards)
		}
	}
	return total
}

func (handler *EventHandler) loadEventBonusItems(c *gin.Context, entity string, label string) ([]map[string]any, bool) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return nil, false
	}

	region := strings.TrimSpace(c.Param("region"))
	id := strings.TrimSpace(c.Param("id"))
	if region == "" || id == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region and id are required")
		return nil, false
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "events") {
		return nil, false
	}

	if ok := handler.ensureEventExists(c, region, id); !ok {
		return nil, false
	}

	items, err := handler.findEventBonusItems(c.Request.Context(), region, id, entity)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query "+label)
		return nil, false
	}

	return items, true
}

func (handler *EventHandler) ensureEventExists(c *gin.Context, region string, id string) bool {
	_, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "events", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query event")
		return false
	}
	if !found {
		response.Error(c, http.StatusNotFound, "EVENT_NOT_FOUND", "event not found")
		return false
	}

	return true
}

func (handler *EventHandler) findEventBonusItems(ctx context.Context, region string, eventID string, entity string) ([]map[string]any, error) {
	matches, err := handler.masterDataSync.ListByIndex(ctx, region, entity, "eventId", [][]any{{eventID}})
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(matches[0]))
	for _, record := range matches[0] {
		items = append(items, shared.BuildRecordWithReleaseCondition(ctx, handler.masterDataSync, region, record))
	}

	return items, nil
}

func (handler *EventHandler) enrichEventCards(ctx context.Context, region string, items []map[string]any) error {
	return handler.enrichEventRelationItems(ctx, region, items, "cardId", "cards", []string{
		"title",
		"name",
		"prefix",
		"assetbundleName",
		"attr",
		"cardRarityType",
		"initialSpecialTrainingStatus",
	})
}

func (handler *EventHandler) enrichEventMusics(ctx context.Context, region string, items []map[string]any) error {
	if err := handler.enrichEventRelationItems(ctx, region, items, "musicId", "musics", []string{
		"title",
		"name",
		"assetbundleName",
	}); err != nil {
		return err
	}
	return handler.addEventMusicAvailableRegions(ctx, items)
}

// addEventMusicAvailableRegions sets availableRegions on every item: the
// successfully synced regions whose musics hold its musicId, as on music list
// items. Every music is checked against every region in one batched store read.
func (handler *EventHandler) addEventMusicAvailableRegions(ctx context.Context, items []map[string]any) error {
	if len(items) == 0 {
		return nil
	}
	// Keys are spelled as stored (masterdata.FormatRecordID); an item without
	// a musicId gets no regions.
	itemMusicIDs := make([]string, len(items))
	musicIDs := make([]string, 0, len(items))
	for index, item := range items {
		if value := item["musicId"]; value != nil {
			itemMusicIDs[index] = masterdata.FormatRecordID(value)
		}
		if itemMusicIDs[index] != "" {
			musicIDs = append(musicIDs, itemMusicIDs[index])
		}
	}
	if len(musicIDs) == 0 {
		for _, item := range items {
			item["availableRegions"] = []string{}
		}
		return nil
	}
	syncedRegions, err := handler.masterDataSync.SuccessfulSyncRegions(ctx)
	if err != nil {
		return err
	}
	presence, err := handler.masterDataSync.ExistingRecordKeys(ctx, syncedRegions, "musics", musicIDs)
	if err != nil {
		return err
	}
	for index, item := range items {
		item["availableRegions"] = shared.RegionsHoldingKey(syncedRegions, presence, itemMusicIDs[index])
	}
	return nil
}

func (handler *EventHandler) enrichEventRelationItems(ctx context.Context, region string, items []map[string]any, idField string, entity string, fields []string) error {
	if len(items) == 0 {
		return nil
	}

	detailsByID := make(map[string]map[string]any)
	for _, item := range items {
		id := shared.NormalizeAnyID(item[idField])
		if id == "" {
			continue
		}

		detail, cached := detailsByID[id]
		if !cached {
			record, found, err := handler.masterDataSync.GetByID(ctx, region, entity, id)
			if err != nil {
				return err
			}
			if found {
				detail = record
			}
			detailsByID[id] = detail
		}

		if detail == nil {
			continue
		}
		for _, field := range fields {
			if value, ok := detail[field]; ok {
				item[field] = value
			}
		}
	}

	return nil
}

func buildEventBase(record map[string]any) map[string]any {
	if record == nil {
		return map[string]any{}
	}

	result := make(map[string]any, len(record))
	for key, value := range record {
		if key == "eventRankingRewardRanges" || key == "eventPointAssetbundleName" {
			continue
		}
		result[key] = value
	}

	if eventPointAssetbundleName := shared.NormalizeAnyID(record["eventPointAssetbundleName"]); eventPointAssetbundleName != "" {
		result["eventPointIcon"] = "thumbnail/common_event/" + eventPointAssetbundleName + "/icon_eventpoint"
	}

	return result
}

func buildCurrentEventBase(record map[string]any) map[string]any {
	return pickFields(record, []string{
		"id",
		"name",
		"startAt",
		"aggregateAt",
		"assetbundleName",
		"closedAt",
		"eventType",
		"unit",
	})
}

func (handler *EventHandler) buildEventList(ctx context.Context, region string, lookup eventUnitLookup, records []map[string]any) []map[string]any {
	items := make([]map[string]any, 0, len(records))
	for _, record := range records {
		items = append(items, handler.buildEventListItem(ctx, region, record, lookup))
	}

	return items
}

func (handler *EventHandler) buildEventListItem(ctx context.Context, region string, record map[string]any, lookup eventUnitLookup) map[string]any {
	result := pickFields(record, []string{
		"id",
		"name",
		"eventType",
		"assetbundleName",
		"startAt",
		"aggregateAt",
		"closedAt",
		"isCountLeaderCharacterPlay",
	})
	if record == nil || handler == nil || handler.masterDataSync == nil {
		return result
	}

	eventStory := lookup.findEventStory(shared.NormalizeAnyID(record["id"]))
	if unit := handler.resolveEventUnitCode(record, eventStory, lookup); unit != "" {
		result["unit"] = unit
	}
	if bannerGameCharacterID := handler.resolveBannerGameCharacterID(ctx, region, eventStory); bannerGameCharacterID != nil {
		result["bannerGameCharacterId"] = bannerGameCharacterID
	}

	return result
}

func (handler *EventHandler) buildEventDetail(ctx context.Context, region string, record map[string]any, lookup eventUnitLookup) map[string]any {
	result := buildEventBase(record)
	if record == nil || handler == nil || handler.masterDataSync == nil {
		return result
	}

	eventStory := lookup.findEventStory(shared.NormalizeAnyID(record["id"]))

	if unit := handler.resolveEventUnit(record, eventStory, lookup); unit != nil {
		result["unit"] = unit
	}

	if bannerGameCharacter := handler.resolveBannerGameCharacter(ctx, region, eventStory); bannerGameCharacter != nil {
		result["bannerGameCharacter"] = bannerGameCharacter
	}

	if rawVirtualLiveID, hasVirtualLiveID := record["virtualLiveId"]; hasVirtualLiveID {
		delete(result, "virtualLiveId")

		virtualLiveLookupID := shared.NormalizeAnyID(rawVirtualLiveID)
		if virtualLiveLookupID == "" {
			result["virtualLive"] = nil
		} else {
			virtualLive, found, err := handler.masterDataSync.GetByID(ctx, region, "virtuallives", virtualLiveLookupID)
			if err != nil || !found {
				result["virtualLive"] = nil
			} else {
				result["virtualLive"] = pickFields(virtualLive, []string{"assetbundleName", "endAt", "id", "name", "startAt", "virtualLiveType"})
			}
		}
	}

	return result
}

// eventUnitLookup resolves an event's primary unit from the related
// collections loaded once per request. The previous per-event resolution
// re-read the full eventstories/eventstoryunits collections for every
// event, which made unit-filtered list requests perform O(events) full
// collection reads (~435 per filtered page on JP).
type eventUnitLookup struct {
	storyByEventID map[string]map[string]any
	unitsByStoryID map[string][]map[string]any
	profileByUnit  map[string]map[string]any
}

// loadEventUnitLookup reads the three collections the unit resolution
// needs. Read failures leave the affected map empty, matching the
// previous helpers that swallowed read errors and fell back to the
// event row's own unit field.
// loadEventUnitLookup reads the stories and story units of events through the
// eventId and eventStoryId indexes, plus the small unit profile table.
func (handler *EventHandler) loadEventUnitLookup(ctx context.Context, region string, events []map[string]any) eventUnitLookup {
	lookup := eventUnitLookup{}
	if handler == nil || handler.masterDataSync == nil {
		return lookup
	}

	eventLookups := make([][]any, 0, len(events))
	for _, event := range events {
		if eventID := shared.NormalizeAnyID(event["id"]); eventID != "" {
			eventLookups = append(eventLookups, []any{eventID})
		}
	}
	if stories, err := handler.masterDataSync.ListByIndex(ctx, region, "eventstories", "eventId", eventLookups); err == nil {
		lookup.storyByEventID = make(map[string]map[string]any, len(eventLookups))
		storyLookups := make([][]any, 0, len(eventLookups))
		for _, story := range slices.Concat(stories...) {
			eventID := shared.NormalizeAnyID(story["eventId"])
			if eventID != "" {
				lookup.storyByEventID[eventID] = story
			}
			if storyID := shared.NormalizeAnyID(story["id"]); storyID != "" {
				storyLookups = append(storyLookups, []any{storyID})
			}
		}

		if units, err := handler.masterDataSync.ListByIndex(ctx, region, "eventstoryunits", "eventStoryId", storyLookups); err == nil {
			lookup.unitsByStoryID = make(map[string][]map[string]any, len(storyLookups))
			for _, unit := range slices.Concat(units...) {
				storyID := shared.NormalizeAnyID(unit["eventStoryId"])
				if storyID != "" {
					lookup.unitsByStoryID[storyID] = append(lookup.unitsByStoryID[storyID], unit)
				}
			}
		}
	}

	if profiles, err := handler.masterDataSync.ListAll(ctx, region, "unitprofiles"); err == nil {
		lookup.profileByUnit = make(map[string]map[string]any, len(profiles))
		for _, profile := range profiles {
			unit := shared.NormalizeComparableText(profile["unit"])
			if unit != "" {
				lookup.profileByUnit[unit] = profile
			}
		}
	}

	return lookup
}

func (lookup eventUnitLookup) findEventStory(eventID string) map[string]any {
	if lookup.storyByEventID == nil || eventID == "" {
		return nil
	}
	return lookup.storyByEventID[eventID]
}

// primaryEventStoryUnit picks the main unit of the event story, or "" when
// the story is unknown or has no unit rows.
func (lookup eventUnitLookup) primaryEventStoryUnit(eventStory map[string]any) string {
	if eventStory == nil {
		return ""
	}
	storyID := shared.NormalizeAnyID(eventStory["id"])
	if storyID == "" {
		return ""
	}
	return pickPrimaryEventStoryUnit(lookup.unitsByStoryID[storyID])
}

func (handler *EventHandler) resolveEventUnit(record map[string]any, eventStory map[string]any, lookup eventUnitLookup) map[string]any {
	unitLookup := lookup.primaryEventStoryUnit(eventStory)

	if unitLookup == "" {
		unitLookup = shared.NormalizeComparableText(record["unit"])
	}
	if unitLookup == "" {
		return nil
	}

	profile := lookup.profileByUnit[unitLookup]
	if profile == nil {
		return nil
	}

	return pickFields(profile, []string{"unit", "unitName", "colorCode"})
}

func (handler *EventHandler) resolveEventUnitCode(record map[string]any, eventStory map[string]any, lookup eventUnitLookup) string {
	if unit := lookup.primaryEventStoryUnit(eventStory); unit != "" {
		return unit
	}

	return shared.NormalizeComparableText(record["unit"])
}

func pickPrimaryEventStoryUnit(records []map[string]any) string {
	var fallback string
	for _, record := range records {
		unit := shared.NormalizeComparableText(record["unit"])
		if unit == "" {
			continue
		}
		if fallback == "" {
			fallback = unit
		}
		if shared.NormalizeComparableText(record["eventStoryUnitRelation"]) == "main" {
			return unit
		}
	}

	return fallback
}

func (handler *EventHandler) resolveBannerGameCharacter(ctx context.Context, region string, eventStory map[string]any) map[string]any {
	if eventStory == nil {
		return nil
	}

	bannerGameCharacterUnitID := shared.NormalizeAnyID(eventStory["bannerGameCharacterUnitId"])
	if bannerGameCharacterUnitID == "" {
		return nil
	}

	gameCharacterUnit, found, err := handler.masterDataSync.GetByID(ctx, region, "gamecharacterunits", bannerGameCharacterUnitID)
	if err != nil || !found {
		return nil
	}

	result := pickFields(gameCharacterUnit, []string{"gameCharacterId", "unit", "colorCode"})
	result["gameCharacterUnitId"] = gameCharacterUnit["id"]

	gameCharacterID := shared.NormalizeAnyID(gameCharacterUnit["gameCharacterId"])
	if gameCharacterID == "" {
		return result
	}

	gameCharacter, found, err := handler.masterDataSync.GetByID(ctx, region, "gamecharacters", gameCharacterID)
	if err != nil || !found {
		return result
	}

	for key, value := range pickFields(gameCharacter, []string{"firstName", "givenName"}) {
		result[key] = value
	}

	return result
}

func (handler *EventHandler) resolveBannerGameCharacterID(ctx context.Context, region string, eventStory map[string]any) any {
	bannerGameCharacter := handler.resolveBannerGameCharacter(ctx, region, eventStory)
	if bannerGameCharacter == nil {
		return nil
	}

	return bannerGameCharacter["gameCharacterId"]
}

func pickFields(record map[string]any, keys []string) map[string]any {
	if record == nil {
		return map[string]any{}
	}

	result := make(map[string]any, len(keys))
	for _, key := range keys {
		if value, ok := record[key]; ok {
			result[key] = value
		}
	}

	return result
}

func copyRecord(record map[string]any) map[string]any {
	if record == nil {
		return map[string]any{}
	}

	result := make(map[string]any, len(record))
	for key, value := range record {
		result[key] = value
	}
	return result
}

type eventFilterOptions struct {
	Enabled bool
	Fields  map[string][]string
	Units   []string
}

func parseEventFilterOptions(c *gin.Context) eventFilterOptions {
	fields := map[string][]string{}
	for _, queryField := range []string{"id", "name", "event_type"} {
		if values := parseQueryValues(c, queryField); len(values) > 0 {
			fields[eventQueryFieldToRecordField(queryField)] = values
		}
	}

	units := parseQueryValues(c, "unit")

	return eventFilterOptions{
		Enabled: len(fields) > 0 || len(units) > 0,
		Fields:  fields,
		Units:   units,
	}
}

func parseQueryValues(c *gin.Context, key string) []string {
	rawValues := c.QueryArray(key)
	values := make([]string, 0, len(rawValues))
	for _, rawValue := range rawValues {
		for _, value := range strings.Split(rawValue, ",") {
			trimmed := strings.TrimSpace(value)
			if trimmed != "" {
				values = append(values, trimmed)
			}
		}
	}
	return values
}

func eventQueryFieldToRecordField(field string) string {
	switch field {
	case "event_type":
		return "eventType"
	default:
		return field
	}
}

func (handler *EventHandler) filterEvents(records []map[string]any, options eventFilterOptions, lookup eventUnitLookup) []map[string]any {
	if !options.Enabled {
		return records
	}

	filtered := make([]map[string]any, 0, len(records))
	for _, record := range records {
		if eventMatchesFilters(record, options.Fields) &&
			handler.eventMatchesUnitFilter(record, options.Units, lookup) {
			filtered = append(filtered, record)
		}
	}

	return filtered
}

func (handler *EventHandler) eventMatchesUnitFilter(record map[string]any, unitQueries []string, lookup eventUnitLookup) bool {
	queryTexts := normalizeQueryValues(unitQueries)
	if len(queryTexts) == 0 {
		return true
	}

	eventID := shared.NormalizeAnyID(record["id"])
	if eventID == "" {
		return false
	}

	eventStory := lookup.findEventStory(eventID)
	unitText := handler.resolveEventUnitCode(record, eventStory, lookup)
	return anyQueryExactlyMatches(unitText, queryTexts)
}

func eventMatchesFilters(record map[string]any, fields map[string][]string) bool {
	for field, values := range fields {
		if !eventFieldMatches(record[field], values, eventFieldRequiresExactMatch(field)) {
			return false
		}
	}

	return true
}

func eventFieldRequiresExactMatch(field string) bool {
	return field == "id" || field == "eventType"
}

func eventFieldMatches(recordValue any, queries []string, exact bool) bool {
	recordText := shared.NormalizeComparableText(recordValue)
	queryTexts := normalizeQueryValues(queries)
	if len(queryTexts) == 0 {
		return true
	}
	if exact {
		return anyQueryExactlyMatches(recordText, queryTexts)
	}

	return anyQueryMatches(recordText, queryTexts)
}

func normalizeQueryValues(queries []string) []string {
	normalized := make([]string, 0, len(queries))
	for _, query := range queries {
		queryText := shared.NormalizeComparableText(query)
		if queryText != "" {
			normalized = append(normalized, queryText)
		}
	}
	return normalized
}

func anyQueryMatches(recordText string, queryTexts []string) bool {
	for _, queryText := range queryTexts {
		if strings.Contains(recordText, queryText) {
			return true
		}
	}
	return false
}

func anyQueryExactlyMatches(recordText string, queryTexts []string) bool {
	for _, queryText := range queryTexts {
		if recordText == queryText {
			return true
		}
	}
	return false
}
