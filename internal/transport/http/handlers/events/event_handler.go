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
	"golang.org/x/sync/errgroup"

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

	detail, err := handler.buildEventDetailWithUnits(c.Request.Context(), region, record)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query event")
		return
	}

	response.JSON(c, http.StatusOK, detail)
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
// @Param attr query string false "Comma-separated card attributes (cute|cool|pure|happy|mysterious); keeps events whose deck bonus (eventDeckBonuses.cardAttr) is one of them. World Link events have no attribute bonus and never match."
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

	if !includeSpoilers && !filterOptions.Enabled && !sortOptions.Enabled {
		handler.listPublishedEvents(c, region, page, pageSize)
		return
	}
	if !includeSpoilers || filterOptions.Enabled || sortOptions.Enabled {
		handler.listAllEvents(c, region, page, pageSize, filterOptions, sortOptions, includeSpoilers)
		return
	}

	records, total, err := handler.masterDataSync.ListByPage(c.Request.Context(), region, "events", page, pageSize)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to list events")
		return
	}

	items, err := handler.buildEventPage(c.Request.Context(), region, records, nil)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to list events")
		return
	}
	totalPages := 0
	if pageSize > 0 {
		totalPages = (total + pageSize - 1) / pageSize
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
}

// listPublishedEvents answers an unfiltered, unsorted list request that hides
// spoilers, reading only the page's events.
func (handler *EventHandler) listPublishedEvents(c *gin.Context, region string, page int, pageSize int) {
	ctx := c.Request.Context()
	records, pagination, err := shared.PublishedRecordsPage(ctx, handler.masterDataSync, region, "events", page, pageSize)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to list events")
		return
	}
	items, err := handler.buildEventPage(ctx, region, records, nil)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to list events")
		return
	}
	response.JSON(c, http.StatusOK, gin.H{
		"items":      items,
		"pagination": pagination,
	})
}

// listAllEvents answers a list request that filters, sorts or hides spoilers,
// which needs every event in memory.
func (handler *EventHandler) listAllEvents(c *gin.Context, region string, page int, pageSize int, filterOptions eventFilterOptions, sortOptions shared.ListSortOptions, includeSpoilers bool) {
	ctx := c.Request.Context()
	records, err := handler.masterDataSync.ListAll(ctx, region, "events")
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to list events")
		return
	}
	if !includeSpoilers {
		records = shared.FilterSpoilerItemsContext(ctx, records, time.Now().UTC())
	}
	query := &ListQuery{filters: filterOptions, sort: sortOptions}
	records, ok := handler.ApplyListQuery(c, query, region, records)
	if !ok {
		return
	}
	pagedRecords, pagination := shared.PaginateItems(records, page, pageSize)
	items, err := handler.BuildQueriedListItems(ctx, query, region, pagedRecords)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to list events")
		return
	}
	response.JSON(c, http.StatusOK, gin.H{
		"items":      items,
		"pagination": pagination,
	})
}

// ListQuery is an event list request's filters and sort, as ParseListQuery
// reads them.
type ListQuery struct {
	filters eventFilterOptions
	sort    shared.ListSortOptions
	// unitLookup holds the units the unit filter read, for the events it
	// kept.
	unitLookup *eventUnitLookup
}

// ListQueryParams are the event list's filter and sort query parameters,
// without name.
var ListQueryParams = []string{"id", "unit", "event_type", "attr", "sort_by", "sort_order"}

// ParseListQuery reads the event list's filters and sort from c, as the list
// does, and answers 400 on an invalid value.
func ParseListQuery(c *gin.Context) (*ListQuery, bool) {
	sortOptions, ok := shared.ParseListSortOptions(c)
	if !ok {
		return nil, false
	}
	return &ListQuery{filters: parseEventFilterOptions(c), sort: sortOptions}, true
}

// Sorted reports whether query sets sort_by.
func (query *ListQuery) Sorted() bool {
	return query.sort.Enabled
}

// ApplyListQuery filters and sorts records, full event records of region
// without spoilers unless the request includes them, as the event list does
// for query. It answers c with an error and returns false when it fails.
func (handler *EventHandler) ApplyListQuery(c *gin.Context, query *ListQuery, region string, records []map[string]any) ([]map[string]any, bool) {
	ctx := c.Request.Context()
	var err error
	if len(query.filters.Attrs) > 0 {
		if records, err = handler.filterEventsByDeckBonusAttr(ctx, region, records, query.filters.Attrs); err != nil {
			response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to list events")
			return nil, false
		}
	}
	// The unit filter needs every event's story; otherwise only the page's.
	var unitLookup eventUnitLookup
	if len(query.filters.Units) > 0 {
		if unitLookup, err = handler.loadEventUnitLookup(ctx, region, records); err != nil {
			response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to list events")
			return nil, false
		}
		query.unitLookup = &unitLookup
	}
	records = handler.filterEvents(records, query.filters, unitLookup)
	if query.sort.Enabled {
		if !shared.ValidateSortField(c, query.sort.Field, records, sortableEventFields) {
			return nil, false
		}
		shared.SortResponseItems(records, query.sort.Field, query.sort.Descending)
	}
	return records, true
}

// BuildQueriedListItems builds the event list items of records, a page of
// what ApplyListQuery returned for query, as the event list does.
func (handler *EventHandler) BuildQueriedListItems(ctx context.Context, query *ListQuery, region string, records []map[string]any) ([]map[string]any, error) {
	return handler.buildEventPage(ctx, region, records, query.unitLookup)
}

// filterEventsByDeckBonusAttr keeps the events with a deck bonus for any of
// attrs, read through the eventdeckbonuses cardAttr index.
func (handler *EventHandler) filterEventsByDeckBonusAttr(ctx context.Context, region string, records []map[string]any, attrs []string) ([]map[string]any, error) {
	bonuses, err := handler.masterDataSync.ListByIndex(ctx, region, "eventdeckbonuses", "cardAttr", shared.SingleValueLookups(attrs))
	if err != nil {
		return nil, err
	}
	eventIDs := make(map[string]struct{})
	for _, attrBonuses := range bonuses {
		for _, bonus := range attrBonuses {
			if eventID := shared.NormalizeAnyID(bonus["eventId"]); eventID != "" {
				eventIDs[eventID] = struct{}{}
			}
		}
	}

	filtered := make([]map[string]any, 0, len(eventIDs))
	for _, record := range records {
		if _, ok := eventIDs[shared.NormalizeAnyID(record["id"])]; ok {
			filtered = append(filtered, record)
		}
	}
	return filtered, nil
}

// BuildListItems builds the event list items of records, full event records
// of region, exactly as the event list returns them.
func (handler *EventHandler) BuildListItems(ctx context.Context, region string, records []map[string]any) ([]map[string]any, error) {
	return handler.buildEventPage(ctx, region, records, nil)
}

// buildEventPage builds the list items of records, reading their units
// unless lookup already holds them.
func (handler *EventHandler) buildEventPage(ctx context.Context, region string, records []map[string]any, lookup *eventUnitLookup) ([]map[string]any, error) {
	if lookup == nil {
		loaded, err := handler.loadEventUnitLookup(ctx, region, records)
		if err != nil {
			return nil, err
		}
		lookup = &loaded
	}
	return handler.buildEventList(ctx, region, *lookup, records)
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

	items, err := handler.enrichEventRewardRanges(c.Request.Context(), region, rewards, nil)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "EVENT_QUERY_ERROR", "failed to query event rewards")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"items": items})
}

// enrichEventRewardRanges resolves the reward boxes of ranges. lookups holds
// the boxes and detail records already read for them; nil reads them here.
func (handler *EventHandler) enrichEventRewardRanges(ctx context.Context, region string, ranges []any, lookups *eventRewardLookups) ([]any, error) {
	if lookups == nil {
		var err error
		if lookups, err = handler.loadEventRewardLookups(ctx, region, ranges); err != nil {
			return nil, err
		}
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
			enriched, err := handler.enrichEventRankingRewards(ctx, region, rewards, lookups)
			if err != nil {
				return nil, err
			}
			result["eventRankingRewards"] = enriched
		}
		items = append(items, result)
	}

	return items, nil
}

func (handler *EventHandler) enrichEventRankingRewards(ctx context.Context, region string, rewards any, lookups *eventRewardLookups) ([]any, error) {
	items, ok := rewards.([]any)
	if !ok {
		items = []any{rewards}
	}
	if lookups == nil {
		var err error
		if lookups, err = handler.loadEventRewardLookups(ctx, region, []any{map[string]any{"eventRankingRewards": items}}); err != nil {
			return nil, err
		}
	}

	result := make([]any, 0, len(items))
	for _, item := range items {
		rewardRecord, ok := item.(map[string]any)
		if !ok {
			result = append(result, item)
			continue
		}

		reward := copyRecord(rewardRecord)
		resourceBox, err := handler.resolveRewardResourceBox(ctx, region, rewardRecord, lookups)
		if err != nil {
			return nil, err
		}
		if resourceBox != nil {
			reward["resourceBox"] = resourceBox
		}
		result = append(result, reward)
	}

	return result, nil
}

// resolveRewardResourceBox resolves one reward's box. lookups holds the boxes
// and detail records already read for the request; nil reads them for reward.
// It deliberately applies the regional fallback only to ranking reward
// resource boxes. Event and range master data remain strictly region-scoped.
func (handler *EventHandler) resolveRewardResourceBox(ctx context.Context, region string, reward map[string]any, lookups *eventRewardLookups) (map[string]any, error) {
	if handler == nil || handler.masterDataSync == nil {
		return nil, nil
	}
	if lookups == nil {
		var err error
		if lookups, err = handler.loadEventRewardLookups(ctx, region, []any{map[string]any{"eventRankingRewards": []any{reward}}}); err != nil {
			return nil, err
		}
	}

	source, ok := lookups.boxes[shared.NormalizeAnyID(reward["resourceBoxId"])]
	if !ok {
		return nil, nil
	}
	result := shared.PickFields(source.record, []string{"id", "resourceBoxPurpose", "resourceBoxType", "details"})
	details, _ := source.record["details"].([]any)
	enriched, err := handler.enrichRewardResourceBoxDetails(ctx, source.region, details, lookups.records[source.region])
	if err != nil {
		return nil, err
	}
	result["details"] = enriched
	return result, nil
}

type resolvedRewardResourceBox struct {
	record map[string]any
	region string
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
// prefetches the records their details name. A failed box read is returned:
// it must not pass for a missing box.
func (handler *EventHandler) loadEventRewardLookups(ctx context.Context, region string, ranges []any) (*eventRewardLookups, error) {
	lookups := &eventRewardLookups{boxes: map[string]resolvedRewardResourceBox{}, records: map[string]*shared.PrefetchedRecords{}}
	if handler == nil || handler.masterDataSync == nil {
		return lookups, nil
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
		var err error
		if pending, err = handler.loadEventRewardBoxes(ctx, sourceRegion, pending, lookups); err != nil {
			return nil, err
		}
	}

	for sourceRegion, details := range rewardBoxDetailsByRegion(lookups.boxes) {
		lookups.records[sourceRegion] = handler.prefetchRewardDetailRecords(ctx, sourceRegion, details)
	}
	return lookups, nil
}

// rewardBoxDetailsByRegion collects the details of boxes by the region each
// box came from.
func rewardBoxDetailsByRegion(boxes map[string]resolvedRewardResourceBox) map[string][]map[string]any {
	detailsByRegion := make(map[string][]map[string]any)
	for _, box := range boxes {
		details, _ := box.record["details"].([]any)
		for _, item := range details {
			if detail, ok := item.(map[string]any); ok {
				detailsByRegion[box.region] = append(detailsByRegion[box.region], detail)
			}
		}
	}
	return detailsByRegion
}

// loadEventRewardBoxes reads the pending ranking reward boxes from
// sourceRegion into lookups, and returns the IDs it found no usable box for.
func (handler *EventHandler) loadEventRewardBoxes(ctx context.Context, sourceRegion string, pending []string, lookups *eventRewardLookups) ([]string, error) {
	keys := make([]map[string]any, len(pending))
	for index, id := range pending {
		keys[index] = map[string]any{"id": id, "resourceBoxPurpose": "event_ranking_reward"}
	}
	boxes, err := handler.masterDataSync.GetByCompositeKeys(ctx, sourceRegion, "resourceboxes", keys)
	if err != nil {
		return nil, err
	}
	remaining := pending[:0:0]
	for index, id := range pending {
		if index < len(boxes) && boxes[index] != nil && isUsableEventRankingResourceBox(boxes[index]) {
			lookups.boxes[id] = resolvedRewardResourceBox{record: boxes[index], region: sourceRegion}
		} else {
			remaining = append(remaining, id)
		}
	}
	return remaining, nil
}

// prefetchRewardDetailRecords reads the items and titles details name, then
// the titles' groups. A failed batch read leaves those lookups to GetByID,
// whose errors the enrichment returns.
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

func (handler *EventHandler) enrichRewardResourceBoxDetails(ctx context.Context, region string, details []any, records *shared.PrefetchedRecords) ([]any, error) {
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
		honor, err := shared.RewardHonor(ctx, lookup, region, detailRecord)
		if err != nil {
			return nil, err
		}
		if honor != nil {
			detail["honor"] = honor
		}
		fields, err := shared.RewardItemFields(ctx, shared.RewardItemRecordLookup(lookup), region, detailRecord)
		if err != nil {
			return nil, err
		}
		for key, value := range fields {
			detail[key] = value
		}
		items = append(items, detail)
	}

	return items, nil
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
			if items, err = handler.enrichEventDeckBonuses(ctx, region, items); err != nil {
				return nil, fmt.Errorf("failed to query %s", dataset.Label)
			}
		}
		payload[dataset.ResponseKey] = items
	}

	return payload, nil
}

func (handler *EventHandler) enrichEventDeckBonuses(ctx context.Context, region string, items []map[string]any) ([]map[string]any, error) {
	if len(items) == 0 {
		return items, nil
	}

	enrichedItems := make([]map[string]any, 0, len(items))
	for _, item := range items {
		enrichedItem := copyRecord(item)
		if err := handler.enrichEventDeckBonus(ctx, region, enrichedItem); err != nil {
			return nil, err
		}
		enrichedItems = append(enrichedItems, enrichedItem)
	}

	return enrichedItems, nil
}

// enrichEventDeckBonus adds the bonus's character unit and character fields.
// A missing unit or character leaves its fields out; a read error is returned.
func (handler *EventHandler) enrichEventDeckBonus(ctx context.Context, region string, item map[string]any) error {
	gameCharacterUnitID := shared.NormalizeAnyID(item["gameCharacterUnitId"])
	if gameCharacterUnitID == "" {
		return nil
	}

	gameCharacterUnit, found, err := handler.masterDataSync.GetByID(ctx, region, "gamecharacterunits", gameCharacterUnitID)
	if err != nil || !found {
		return err
	}

	for key, value := range shared.PickFields(gameCharacterUnit, []string{"gameCharacterId", "unit", "colorCode"}) {
		item[key] = value
	}

	gameCharacterID := shared.NormalizeAnyID(gameCharacterUnit["gameCharacterId"])
	if gameCharacterID == "" {
		return nil
	}

	gameCharacter, found, err := handler.masterDataSync.GetByID(ctx, region, "gamecharacters", gameCharacterID)
	if err != nil || !found {
		return err
	}

	for key, value := range shared.PickFields(gameCharacter, []string{"firstName", "givenName"}) {
		item[key] = value
	}
	return nil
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
	previewRanges, err := handler.buildEventRewardPreview(ctx, region, rewardRanges)
	if err != nil {
		return nil, fmt.Errorf("failed to query event rewards")
	}

	event, err := handler.buildEventDetailWithUnits(ctx, region, record)
	if err != nil {
		return nil, fmt.Errorf("failed to query event")
	}

	isCurrent, err := handler.isCurrentEvent(ctx, region, eventID)
	if err != nil {
		return nil, fmt.Errorf("failed to query current event")
	}

	return gin.H{
		"event":            event,
		"availableRegions": availableRegions,
		"isCurrentEvent":   isCurrent,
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
// response cache when that can next change. A read error is returned, so it
// never passes for "not current".
func (handler *EventHandler) isCurrentEvent(ctx context.Context, region string, eventID string) (bool, error) {
	currentEvent, found, until, err := handler.masterDataSync.CurrentEventUntil(ctx, region, time.Now().UTC())
	if err != nil {
		return false, err
	}
	cachehint.ValidUntil(ctx, until)
	if !found {
		return false, nil
	}
	return shared.NormalizeAnyID(currentEvent["id"]) == shared.NormalizeAnyID(eventID), nil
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

func (handler *EventHandler) buildEventRewardPreview(ctx context.Context, region string, ranges []any) ([]any, error) {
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
	lookups, err := handler.loadEventRewardLookups(ctx, region, ranges)
	if err != nil {
		return nil, err
	}
	for offset := len(orderedIndices) - 1; offset >= 0; offset-- {
		index := orderedIndices[offset]
		if selected[index] || !eventRewardRangeHasDegree(ranges[index], lookups) {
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

// eventRewardRangeHasDegree reports whether a reward box of the range, as
// resolved in lookups, gives a title.
func eventRewardRangeHasDegree(item any, lookups *eventRewardLookups) bool {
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
		resourceBox, ok := lookups.boxes[shared.NormalizeAnyID(reward["resourceBoxId"])]
		if !ok {
			continue
		}
		details, ok := resourceBox.record["details"].([]any)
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

	return shared.BuildRecordsWithReleaseCondition(ctx, handler.masterDataSync, region, matches[0])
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
	return shared.PickFields(record, []string{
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

func (handler *EventHandler) buildEventList(ctx context.Context, region string, lookup eventUnitLookup, records []map[string]any) ([]map[string]any, error) {
	bannerUnits, err := handler.prefetchBannerGameCharacterUnits(ctx, region, lookup, records)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(records))
	for _, record := range records {
		item, err := handler.buildEventListItem(ctx, region, record, lookup, bannerUnits)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	return items, nil
}

// prefetchBannerGameCharacterUnits reads the banner character units of the
// records' stories with one batched read.
func (handler *EventHandler) prefetchBannerGameCharacterUnits(ctx context.Context, region string, lookup eventUnitLookup, records []map[string]any) (*shared.PrefetchedRecords, error) {
	if handler == nil || handler.masterDataSync == nil {
		return nil, nil
	}
	unitIDs := make([]string, 0, len(records))
	for _, record := range records {
		eventStory := lookup.findEventStory(shared.NormalizeAnyID(record["id"]))
		if eventStory != nil {
			unitIDs = append(unitIDs, shared.NormalizeAnyID(eventStory["bannerGameCharacterUnitId"]))
		}
	}
	return shared.PrefetchRecords(ctx, handler.masterDataSync, region, map[string][]string{"gamecharacterunits": unitIDs})
}

// buildEventListItem builds a list item, reading the banner character unit
// through bannerUnits. The item carries only the unit's gameCharacterId, so
// the character itself is not read.
func (handler *EventHandler) buildEventListItem(ctx context.Context, region string, record map[string]any, lookup eventUnitLookup, bannerUnits *shared.PrefetchedRecords) (map[string]any, error) {
	result := shared.PickFields(record, []string{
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
		return result, nil
	}

	eventStory := lookup.findEventStory(shared.NormalizeAnyID(record["id"]))
	if unit := handler.resolveEventUnitCode(record, eventStory, lookup); unit != "" {
		result["unit"] = unit
	}
	if eventStory == nil {
		return result, nil
	}
	bannerGameCharacterUnitID := shared.NormalizeAnyID(eventStory["bannerGameCharacterUnitId"])
	if bannerGameCharacterUnitID == "" {
		return result, nil
	}
	bannerUnit, found, err := bannerUnits.Lookup(ctx, region, "gamecharacterunits", bannerGameCharacterUnitID)
	if err != nil {
		return nil, err
	}
	if bannerGameCharacterID := bannerUnit["gameCharacterId"]; found && bannerGameCharacterID != nil {
		result["bannerGameCharacterId"] = bannerGameCharacterID
	}

	return result, nil
}

// buildEventDetailWithUnits builds the event detail of record, reading its
// story units first.
func (handler *EventHandler) buildEventDetailWithUnits(ctx context.Context, region string, record map[string]any) (map[string]any, error) {
	lookup, err := handler.loadEventUnitLookup(ctx, region, []map[string]any{record})
	if err != nil {
		return nil, err
	}
	return handler.buildEventDetail(ctx, region, record, lookup)
}

func (handler *EventHandler) buildEventDetail(ctx context.Context, region string, record map[string]any, lookup eventUnitLookup) (map[string]any, error) {
	result := buildEventBase(record)
	if record == nil || handler == nil || handler.masterDataSync == nil {
		return result, nil
	}

	eventStory := lookup.findEventStory(shared.NormalizeAnyID(record["id"]))

	if unit := handler.resolveEventUnit(record, eventStory, lookup); unit != nil {
		result["unit"] = unit
	}

	bannerGameCharacter, err := handler.resolveBannerGameCharacter(ctx, region, eventStory)
	if err != nil {
		return nil, err
	}
	if bannerGameCharacter != nil {
		result["bannerGameCharacter"] = bannerGameCharacter
	}

	if rawVirtualLiveID, hasVirtualLiveID := record["virtualLiveId"]; hasVirtualLiveID {
		delete(result, "virtualLiveId")
		virtualLive, err := handler.loadEventVirtualLive(ctx, region, shared.NormalizeAnyID(rawVirtualLiveID))
		if err != nil {
			return nil, err
		}
		result["virtualLive"] = virtualLive
	}

	return result, nil
}

// loadEventVirtualLive returns the summary of the event's virtual live, or nil
// when the ID is empty or the virtual live is missing.
func (handler *EventHandler) loadEventVirtualLive(ctx context.Context, region string, virtualLiveID string) (map[string]any, error) {
	if virtualLiveID == "" {
		return nil, nil
	}
	virtualLive, found, err := handler.masterDataSync.GetByID(ctx, region, "virtuallives", virtualLiveID)
	if err != nil || !found {
		return nil, err
	}
	return shared.PickFields(virtualLive, []string{"assetbundleName", "endAt", "id", "name", "startAt", "virtualLiveType"}), nil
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

// loadEventUnitLookup reads the stories and story units of events through the
// eventId and eventStoryId indexes, plus the small unit profile table. A read
// error is returned: falling back to the event row's own unit would answer a
// different unit, which the response cache would keep.
func (handler *EventHandler) loadEventUnitLookup(ctx context.Context, region string, events []map[string]any) (eventUnitLookup, error) {
	lookup := eventUnitLookup{}
	if handler == nil || handler.masterDataSync == nil {
		return lookup, nil
	}

	eventLookups := make([][]any, 0, len(events))
	for _, event := range events {
		if eventID := shared.NormalizeAnyID(event["id"]); eventID != "" {
			eventLookups = append(eventLookups, []any{eventID})
		}
	}
	// The unit profiles do not depend on the stories, so they are read
	// while the stories and their units are.
	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() error {
		storyLookups, err := handler.loadEventStories(groupCtx, region, eventLookups, &lookup)
		if err != nil {
			return err
		}
		return handler.loadEventStoryUnits(groupCtx, region, storyLookups, &lookup)
	})
	group.Go(func() error {
		return handler.loadUnitProfiles(groupCtx, region, &lookup)
	})
	if err := group.Wait(); err != nil {
		return eventUnitLookup{}, err
	}
	return lookup, nil
}

// loadEventStories reads the events' stories into lookup and returns their
// story ID lookups.
func (handler *EventHandler) loadEventStories(ctx context.Context, region string, eventLookups [][]any, lookup *eventUnitLookup) ([][]any, error) {
	stories, err := handler.masterDataSync.ListByIndex(ctx, region, "eventstories", "eventId", eventLookups)
	if err != nil {
		return nil, err
	}
	lookup.storyByEventID = make(map[string]map[string]any, len(eventLookups))
	storyLookups := make([][]any, 0, len(eventLookups))
	for _, story := range slices.Concat(stories...) {
		if eventID := shared.NormalizeAnyID(story["eventId"]); eventID != "" {
			lookup.storyByEventID[eventID] = story
		}
		if storyID := shared.NormalizeAnyID(story["id"]); storyID != "" {
			storyLookups = append(storyLookups, []any{storyID})
		}
	}
	return storyLookups, nil
}

// loadEventStoryUnits reads the stories' unit rows into lookup.
func (handler *EventHandler) loadEventStoryUnits(ctx context.Context, region string, storyLookups [][]any, lookup *eventUnitLookup) error {
	units, err := handler.masterDataSync.ListByIndex(ctx, region, "eventstoryunits", "eventStoryId", storyLookups)
	if err != nil {
		return err
	}
	lookup.unitsByStoryID = make(map[string][]map[string]any, len(storyLookups))
	for _, unit := range slices.Concat(units...) {
		if storyID := shared.NormalizeAnyID(unit["eventStoryId"]); storyID != "" {
			lookup.unitsByStoryID[storyID] = append(lookup.unitsByStoryID[storyID], unit)
		}
	}
	return nil
}

// loadUnitProfiles reads the region's unit profiles into lookup.
func (handler *EventHandler) loadUnitProfiles(ctx context.Context, region string, lookup *eventUnitLookup) error {
	profiles, err := handler.masterDataSync.ListAll(ctx, region, "unitprofiles")
	if err != nil {
		return err
	}
	lookup.profileByUnit = make(map[string]map[string]any, len(profiles))
	for _, profile := range profiles {
		if unit := shared.NormalizeComparableText(profile["unit"]); unit != "" {
			lookup.profileByUnit[unit] = profile
		}
	}
	return nil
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
	return shared.PrimaryEventStoryUnit(lookup.unitsByStoryID[storyID])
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

	return shared.PickFields(profile, []string{"unit", "unitName", "colorCode"})
}

func (handler *EventHandler) resolveEventUnitCode(record map[string]any, eventStory map[string]any, lookup eventUnitLookup) string {
	return shared.EventUnitCode(record, lookup.primaryEventStoryUnit(eventStory))
}

// resolveBannerGameCharacter returns the story's banner character unit with
// its character's name, or nil when the story has none or the unit is
// missing. A missing character leaves its name out; a read error is returned.
func (handler *EventHandler) resolveBannerGameCharacter(ctx context.Context, region string, eventStory map[string]any) (map[string]any, error) {
	if eventStory == nil {
		return nil, nil
	}

	bannerGameCharacterUnitID := shared.NormalizeAnyID(eventStory["bannerGameCharacterUnitId"])
	if bannerGameCharacterUnitID == "" {
		return nil, nil
	}

	gameCharacterUnit, found, err := handler.masterDataSync.GetByID(ctx, region, "gamecharacterunits", bannerGameCharacterUnitID)
	if err != nil || !found {
		return nil, err
	}

	result := shared.PickFields(gameCharacterUnit, []string{"gameCharacterId", "unit", "colorCode"})
	result["gameCharacterUnitId"] = gameCharacterUnit["id"]

	gameCharacterID := shared.NormalizeAnyID(gameCharacterUnit["gameCharacterId"])
	if gameCharacterID == "" {
		return result, nil
	}

	gameCharacter, found, err := handler.masterDataSync.GetByID(ctx, region, "gamecharacters", gameCharacterID)
	if err != nil {
		return nil, err
	}
	if !found {
		return result, nil
	}

	for key, value := range shared.PickFields(gameCharacter, []string{"firstName", "givenName"}) {
		result[key] = value
	}

	return result, nil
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
	Attrs   []string
}

func parseEventFilterOptions(c *gin.Context) eventFilterOptions {
	fields := map[string][]string{}
	for _, queryField := range []string{"id", "name", "event_type"} {
		if values := parseQueryValues(c, queryField); len(values) > 0 {
			fields[eventQueryFieldToRecordField(queryField)] = values
		}
	}

	units := parseQueryValues(c, "unit")
	attrs := normalizeQueryValues(parseQueryValues(c, "attr"))

	return eventFilterOptions{
		Enabled: len(fields) > 0 || len(units) > 0 || len(attrs) > 0,
		Fields:  fields,
		Units:   units,
		Attrs:   attrs,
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
