package musics

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"golang.org/x/sync/errgroup"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/transport/http/cachehint"
	"sekai-master-api/internal/transport/http/handlers/shared"
	"sekai-master-api/internal/transport/http/response"
	"sekai-master-api/internal/usecase"
)

const musicEnrichmentErrorMessage = "failed to enrich music"

// musicListReadConcurrency bounds the related reads one page of musics runs
// at once.
const musicListReadConcurrency = 6

type MusicHandler struct {
	masterDataSync *usecase.MasterDataSyncUsecase
}

var defaultSortableMusicFields = []string{
	"id",
	"seq",
	"title",
	"pronunciation",
	"lyricist",
	"composer",
	"arranger",
	"assetbundleName",
	"publishedAt",
	"fillerSec",
	"dancerCount",
	"selfDancerPosition",
	musicMasterLevelSortField,
	musicAppendLevelSortField,
}

const (
	musicMasterLevelSortField = "masterLevel"
	musicAppendLevelSortField = "appendLevel"
)

// musicLevelSortDifficulties maps the level sort fields to the
// musicDifficulty whose playLevel they order by.
var musicLevelSortDifficulties = map[string]string{
	musicMasterLevelSortField: "master",
	musicAppendLevelSortField: "append",
}

func NewMusicHandler(masterDataSync *usecase.MasterDataSyncUsecase) *MusicHandler {
	return &MusicHandler{masterDataSync: masterDataSync}
}

// ByID godoc
// @Summary Get music by id
// @Tags musics
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Music ID"
// @Success 200 {object} shared.MusicObjectResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /musics/{region}/{id} [get]
func (handler *MusicHandler) ByID(c *gin.Context) {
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
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "musics") {
		return
	}

	record, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "musics", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to query music")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "MUSIC_NOT_FOUND", "music not found")
		return
	}

	categories, err := handler.loadMusicCategoryRecords(c.Request.Context(), region, []string{id})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", musicEnrichmentErrorMessage)
		return
	}

	item, err := handler.buildMusic(c.Request.Context(), region, record, categories, handler.masterDataSync.GetByID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", musicEnrichmentErrorMessage)
		return
	}
	response.JSON(c, http.StatusOK, item)
}

// DifficultiesByID godoc
// @Summary Get music difficulties by music id
// @Tags musics
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Music ID"
// @Success 200 {object} shared.MusicDifficultiesResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /musics/{region}/{id}/difficulties [get]
func (handler *MusicHandler) DifficultiesByID(c *gin.Context) {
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
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "musics") {
		return
	}

	if _, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "musics", id); err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to query music")
		return
	} else if !found {
		response.Error(c, http.StatusNotFound, "MUSIC_NOT_FOUND", "music not found")
		return
	}

	difficulties, err := handler.loadMusicDifficultiesByMusicID(c.Request.Context(), region, id, false)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to query music difficulties")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"items": difficulties})
}

// AvailableRegionsByID godoc
// @Summary Get available regions for a music id
// @Description regions lists the successfully synced regions whose master data holds the music ID.
// @Description regionLimited is true when JP is successfully synced and holds musics, has no record with the ID,
// @Description and another successfully synced region has it (an overseas-only song); false otherwise, including
// @Description an ID no region has; null while JP is not successfully synced or holds no musics.
// @Tags musics
// @Produce json
// @Param id path string true "Music ID"
// @Success 200 {object} shared.MusicRegionAvailabilityResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /musics/regions/{id}/availability [get]
func (handler *MusicHandler) AvailableRegionsByID(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "id is required")
		return
	}

	syncedRegions, err := handler.masterDataSync.SuccessfulSyncRegions(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to query music available regions")
		return
	}
	availability, err := handler.loadMusicRegionAvailability(c.Request.Context(), syncedRegions, []string{id})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to query music available regions")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{
		"regions":       availability.regions(id),
		"regionLimited": availability.regionLimited(id),
	})
}

// List godoc
// @Summary List musics by page
// @Tags musics
// @Produce json
// @Param region path string true "Region"
// @Param page query int false "Page number"
// @Param page_size query int false "Page size"
// @Param spoiler query bool false "Include spoiler content"
// @Param name query string false "Fuzzy music name"
// @Param category query string false "Comma-separated music categories"
// @Param composer query string false "Comma-separated composer names"
// @Param arranger query string false "Comma-separated arranger names"
// @Param lyricist query string false "Comma-separated lyricist names"
// @Param tag query string false "Comma-separated music tags"
// @Param playLevel query string false "Music difficulty playLevel. Supports 30, >30, >=30, <30, <=30, or 26-30. Aliases: play_level, level"
// @Param hasAppend query bool false "Filter musics by whether they have append difficulty"
// @Param regionLimited query bool false "Filter musics by whether they are region-limited (see regionLimited on the items). Returns 503 REGION_DATA_NOT_READY while JP is not successfully synced or holds no musics"
// @Param sort_by query string false "Sort field. masterLevel and appendLevel order by the master or append difficulty playLevel; songs without that difficulty go last, and ties go by publishedAt descending, then id ascending" Enums(id,seq,title,pronunciation,lyricist,composer,arranger,assetbundleName,publishedAt,fillerSec,dancerCount,selfDancerPosition,masterLevel,appendLevel)
// @Param sort_order query string false "Sort order (asc|desc)"
// @Success 200 {object} shared.MusicListResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /musics/{region}/list [get]
func (handler *MusicHandler) List(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.TrimSpace(c.Param("region"))
	if region == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region is required")
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "musics") {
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

	filterOptions, ok := parseMusicListFilterOptions(c)
	if !ok {
		return
	}

	syncedRegions, err := handler.masterDataSync.SuccessfulSyncRegions(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MASTER_DATA_STATUS_ERROR", "failed to check master data sync status")
		return
	}
	query := &ListQuery{filters: filterOptions, sort: sortOptions}
	if !query.regionsReady(c, syncedRegions) {
		return
	}

	if !includeSpoilers && !sortOptions.Enabled && !filterOptions.Enabled() {
		records, pagination, err := shared.PublishedRecordsPage(c.Request.Context(), handler.masterDataSync, region, "musics", page, pageSize)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to list musics")
			return
		}
		items, err := handler.buildMusicList(c.Request.Context(), region, syncedRegions, nil, records, includeSpoilers)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to enrich musics")
			return
		}
		response.JSON(c, http.StatusOK, gin.H{
			"items":      items,
			"pagination": pagination,
		})
		return
	}

	if !includeSpoilers || sortOptions.Enabled || filterOptions.Enabled() {
		records, err := handler.masterDataSync.ListAll(c.Request.Context(), region, "musics")
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to list musics")
			return
		}
		if !includeSpoilers {
			records = shared.FilterSpoilerItemsContext(c.Request.Context(), records, time.Now().UTC())
		}
		records, ok := handler.applyListQuery(c, query, region, syncedRegions, records)
		if !ok {
			return
		}
		pagedRecords, pagination := shared.PaginateItems(records, page, pageSize)
		items, err := handler.buildMusicList(c.Request.Context(), region, syncedRegions, query.availability, pagedRecords, includeSpoilers)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to enrich musics")
			return
		}
		response.JSON(c, http.StatusOK, gin.H{
			"items":      items,
			"pagination": pagination,
		})
		return
	}

	records, total, err := handler.masterDataSync.ListByPage(c.Request.Context(), region, "musics", page, pageSize)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to list musics")
		return
	}

	totalPages := 0
	if pageSize > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	hasNext := page < totalPages

	items, err := handler.buildMusicList(c.Request.Context(), region, syncedRegions, nil, records, includeSpoilers)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to enrich musics")
		return
	}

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

// ListQuery is a music list request's filters and sort, as ParseListQuery
// reads them.
type ListQuery struct {
	filters musicListFilterOptions
	sort    shared.ListSortOptions
	// availability holds the region availability the region-limited filter
	// read, for the items it kept.
	availability *musicRegionAvailability
}

// ListQueryParams are the music list's filter and sort query parameters,
// without name.
var ListQueryParams = []string{"category", "composer", "arranger", "lyricist", "tag", "playLevel", "play_level", "level", "hasAppend", "regionLimited", "sort_by", "sort_order"}

// ParseListQuery reads the music list's filters and sort from c, as the list
// does, and answers 400 on an invalid value.
func ParseListQuery(c *gin.Context) (*ListQuery, bool) {
	sortOptions, ok := shared.ParseListSortOptions(c)
	if !ok {
		return nil, false
	}
	filterOptions, ok := parseMusicListFilterOptions(c)
	if !ok {
		return nil, false
	}
	return &ListQuery{filters: filterOptions, sort: sortOptions}, true
}

// Sorted reports whether query sets sort_by.
func (query *ListQuery) Sorted() bool {
	return query.sort.Enabled
}

// regionsReady answers 503 when query filters by regionLimited and JP, its
// reference region, is not among syncedRegions.
func (query *ListQuery) regionsReady(c *gin.Context, syncedRegions []string) bool {
	if query.filters.UseRegionLimited && !slices.Contains(syncedRegions, musicRegionLimitedReferenceRegion) {
		response.Error(c, http.StatusServiceUnavailable, "REGION_DATA_NOT_READY", "region data is updating or unavailable, please try again later")
		return false
	}
	return true
}

// ApplyListQuery filters and sorts records, full music records of region
// without spoilers unless the request includes them, as the music list does
// for query. It answers c with an error and returns false when it fails.
func (handler *MusicHandler) ApplyListQuery(c *gin.Context, query *ListQuery, region string, syncedRegions []string, records []map[string]any) ([]map[string]any, bool) {
	if !query.regionsReady(c, syncedRegions) {
		return nil, false
	}
	return handler.applyListQuery(c, query, region, syncedRegions, records)
}

func (handler *MusicHandler) applyListQuery(c *gin.Context, query *ListQuery, region string, syncedRegions []string, records []map[string]any) ([]map[string]any, bool) {
	var err error
	if query.filters.Enabled() {
		records, err = handler.filterMusicRecords(c.Request.Context(), region, records, query.filters)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to filter musics")
			return nil, false
		}
	}
	// The region-limited filter reads availability for every remaining
	// music once; the page's items reuse that read, so an item always
	// agrees with the filter that kept it.
	if query.filters.UseRegionLimited {
		loaded, err := handler.loadMusicRegionAvailability(c.Request.Context(), syncedRegions, musicRecordIDs(records))
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to filter musics")
			return nil, false
		}
		if !loaded.referenceKnown() {
			response.Error(c, http.StatusServiceUnavailable, "REGION_DATA_NOT_READY", "region data is updating or unavailable, please try again later")
			return nil, false
		}
		query.availability = &loaded
		records = filterRegionLimitedMusics(records, query.availability, query.filters.RegionLimited)
	}
	if query.sort.Enabled {
		if !shared.ValidateSortField(c, query.sort.Field, records, defaultSortableMusicFields) {
			return nil, false
		}
		if difficulty, ok := musicLevelSortDifficulties[query.sort.Field]; ok {
			levels, err := handler.loadMusicDifficultyLevels(c.Request.Context(), region, difficulty)
			if err != nil {
				response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to sort musics")
				return nil, false
			}
			sortMusicRecordsByLevel(records, levels, query.sort.Descending)
		} else {
			shared.SortResponseItems(records, query.sort.Field, query.sort.Descending)
		}
	}
	return records, true
}

// BuildQueriedListItems builds the music list items of records, a page of
// what ApplyListQuery returned for query, as the music list does.
func (handler *MusicHandler) BuildQueriedListItems(ctx context.Context, query *ListQuery, region string, syncedRegions []string, records []map[string]any, includeSpoilers bool) ([]map[string]any, error) {
	return handler.buildMusicList(ctx, region, syncedRegions, query.availability, records, includeSpoilers)
}

type musicListFilterOptions struct {
	Name      string
	Category  map[string]struct{}
	Composer  map[string]struct{}
	Arranger  map[string]struct{}
	Lyricist  map[string]struct{}
	Tags      map[string]struct{}
	PlayLevel musicPlayLevelFilter
	HasAppend bool
	UseAppend bool
	// RegionLimited applies when UseRegionLimited is set.
	RegionLimited    bool
	UseRegionLimited bool
}

func (options musicListFilterOptions) Enabled() bool {
	return options.Name != "" ||
		len(options.Category) > 0 ||
		len(options.Composer) > 0 ||
		len(options.Arranger) > 0 ||
		len(options.Lyricist) > 0 ||
		len(options.Tags) > 0 ||
		options.PlayLevel.Enabled() ||
		options.UseAppend ||
		options.UseRegionLimited
}

func parseMusicListFilterOptions(c *gin.Context) (musicListFilterOptions, bool) {
	playLevelFilter, ok := parseMusicPlayLevelFilter(c)
	if !ok {
		return musicListFilterOptions{}, false
	}
	hasAppend, useAppend, ok := parseMusicListBool(c, "hasAppend")
	if !ok {
		return musicListFilterOptions{}, false
	}
	regionLimited, useRegionLimited, ok := parseMusicListBool(c, "regionLimited")
	if !ok {
		return musicListFilterOptions{}, false
	}

	return musicListFilterOptions{
		Name:      shared.NormalizeComparableText(c.Query("name")),
		Category:  parseMusicListQuerySet(c, "category"),
		Composer:  parseMusicListQuerySet(c, "composer"),
		Arranger:  parseMusicListQuerySet(c, "arranger"),
		Lyricist:  parseMusicListQuerySet(c, "lyricist"),
		Tags:      parseMusicListQuerySet(c, "tag"),
		PlayLevel: playLevelFilter,
		HasAppend: hasAppend,
		UseAppend: useAppend,

		RegionLimited:    regionLimited,
		UseRegionLimited: useRegionLimited,
	}, true
}

func parseMusicListQuerySet(c *gin.Context, key string) map[string]struct{} {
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

func parseMusicListBool(c *gin.Context, key string) (bool, bool, bool) {
	rawValue := strings.TrimSpace(c.Query(key))
	if rawValue == "" {
		return false, false, true
	}

	parsed, err := strconv.ParseBool(rawValue)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", key+" must be a boolean")
		return false, false, false
	}

	return parsed, true, true
}

type musicPlayLevelFilter struct {
	Equals       []float64
	Min          float64
	Max          float64
	HasMin       bool
	HasMax       bool
	MinInclusive bool
	MaxInclusive bool
}

func (filter musicPlayLevelFilter) Enabled() bool {
	return len(filter.Equals) > 0 || filter.HasMin || filter.HasMax
}

func parseMusicPlayLevelFilter(c *gin.Context) (musicPlayLevelFilter, bool) {
	filter := musicPlayLevelFilter{}

	for _, key := range []string{"playLevel", "play_level", "level"} {
		for _, rawValue := range c.QueryArray(key) {
			for _, part := range strings.Split(rawValue, ",") {
				if !parseMusicPlayLevelExpression(c, strings.TrimSpace(part), &filter) {
					return musicPlayLevelFilter{}, false
				}
			}
		}
	}

	return filter, true
}

func parseMusicPlayLevelExpression(c *gin.Context, rawValue string, filter *musicPlayLevelFilter) bool {
	if rawValue == "" {
		return true
	}

	if strings.HasPrefix(rawValue, ">=") {
		return parseMusicPlayLevelComparison(c, strings.TrimSpace(strings.TrimPrefix(rawValue, ">=")), true, true, filter)
	}
	if strings.HasPrefix(rawValue, ">") {
		return parseMusicPlayLevelComparison(c, strings.TrimSpace(strings.TrimPrefix(rawValue, ">")), false, true, filter)
	}
	if strings.HasPrefix(rawValue, "<=") {
		return parseMusicPlayLevelComparison(c, strings.TrimSpace(strings.TrimPrefix(rawValue, "<=")), true, false, filter)
	}
	if strings.HasPrefix(rawValue, "<") {
		return parseMusicPlayLevelComparison(c, strings.TrimSpace(strings.TrimPrefix(rawValue, "<")), false, false, filter)
	}
	if strings.Contains(rawValue, "-") {
		return parseMusicPlayLevelRange(c, rawValue, filter)
	}

	value, ok := parseMusicPlayLevelNumber(c, rawValue, "playLevel")
	if !ok {
		return false
	}
	filter.Equals = append(filter.Equals, value)
	return true
}

func parseMusicPlayLevelRange(c *gin.Context, rawValue string, filter *musicPlayLevelFilter) bool {
	parts := strings.Split(rawValue, "-")
	if len(parts) != 2 {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "playLevel range must contain two values")
		return false
	}

	minValue, ok := parseMusicPlayLevelNumber(c, parts[0], "playLevel")
	if !ok {
		return false
	}
	maxValue, ok := parseMusicPlayLevelNumber(c, parts[1], "playLevel")
	if !ok {
		return false
	}
	if minValue > maxValue {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "playLevel range minimum must be less than or equal to maximum")
		return false
	}

	filter.Min = minValue
	filter.Max = maxValue
	filter.HasMin = true
	filter.HasMax = true
	filter.MinInclusive = true
	filter.MaxInclusive = true
	return true
}

func parseMusicPlayLevelComparison(c *gin.Context, rawValue string, inclusive bool, isMin bool, filter *musicPlayLevelFilter) bool {
	value, ok := parseMusicPlayLevelNumber(c, rawValue, "playLevel")
	if !ok {
		return false
	}

	if isMin {
		filter.Min = value
		filter.HasMin = true
		filter.MinInclusive = inclusive
		return true
	}

	filter.Max = value
	filter.HasMax = true
	filter.MaxInclusive = inclusive
	return true
}

func parseMusicPlayLevelNumber(c *gin.Context, rawValue string, key string) (float64, bool) {
	parsedValue, err := strconv.ParseFloat(strings.TrimSpace(rawValue), 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", key+" must be a number")
		return 0, false
	}

	return parsedValue, true
}

func (handler *MusicHandler) filterMusicRecords(ctx context.Context, region string, records []map[string]any, options musicListFilterOptions) ([]map[string]any, error) {
	if len(records) == 0 || !options.Enabled() {
		return records, nil
	}

	var playLevels map[string][]float64
	if options.PlayLevel.Enabled() {
		var err error
		playLevels, err = handler.loadMusicPlayLevels(ctx, region)
		if err != nil {
			return nil, err
		}
	}

	var tags map[string]map[string]struct{}
	if len(options.Tags) > 0 {
		var err error
		tags, err = handler.loadMusicTags(ctx, region)
		if err != nil {
			return nil, err
		}
	}

	var appendMusicIDs map[string]struct{}
	if options.UseAppend {
		var err error
		appendMusicIDs, err = handler.loadAppendMusicIDs(ctx, region)
		if err != nil {
			return nil, err
		}
	}

	var musicCategories map[string][]string
	if len(options.Category) > 0 {
		var err error
		musicCategories, err = handler.loadMusicCategoryRecords(ctx, region, nil)
		if err != nil {
			return nil, err
		}
	}

	filtered := make([]map[string]any, 0, len(records))
	for _, record := range records {
		if !musicMatchesFilterOptions(record, options, playLevels, tags, appendMusicIDs, musicCategories) {
			continue
		}
		filtered = append(filtered, record)
	}

	return filtered, nil
}

func (handler *MusicHandler) loadMusicPlayLevels(ctx context.Context, region string) (map[string][]float64, error) {
	difficulties, err := handler.masterDataSync.ListAll(ctx, region, "musicdifficulties")
	if err != nil {
		return nil, err
	}

	playLevels := make(map[string][]float64, len(difficulties))
	for _, difficulty := range difficulties {
		musicID := shared.NormalizeAnyID(difficulty["musicId"])
		if musicID == "" {
			continue
		}
		playLevel, ok := musicNumericValue(difficulty["playLevel"])
		if !ok {
			continue
		}
		playLevels[musicID] = append(playLevels[musicID], playLevel)
	}

	return playLevels, nil
}

// loadMusicDifficultyLevels returns each music's playLevel for one
// difficulty, keyed by music ID, from the musicdifficulties list projection.
func (handler *MusicHandler) loadMusicDifficultyLevels(ctx context.Context, region string, difficulty string) (map[string]float64, error) {
	projection, err := handler.masterDataSync.LoadProjection(ctx, region, "musicdifficulties")
	if err != nil {
		return nil, err
	}

	levels := map[string]float64{}
	for row := range projection.Len() {
		difficultyType, _ := projection.Value("musicDifficulty", row)
		if shared.NormalizeComparableText(difficultyType) != difficulty {
			continue
		}
		musicIDValue, _ := projection.Value("musicId", row)
		musicID := shared.NormalizeAnyID(musicIDValue)
		playLevelValue, _ := projection.Value("playLevel", row)
		playLevel, ok := musicNumericValue(playLevelValue)
		if musicID == "" || !ok {
			continue
		}
		levels[musicID] = playLevel
	}

	return levels, nil
}

// sortMusicRecordsByLevel orders records by their level in levels, ascending
// or descending. Musics without a level go last either way; ties go by
// publishedAt descending, then id ascending.
func sortMusicRecordsByLevel(records []map[string]any, levels map[string]float64, descending bool) {
	slices.SortStableFunc(records, func(left map[string]any, right map[string]any) int {
		leftLevel, leftOK := levels[shared.NormalizeAnyID(left["id"])]
		rightLevel, rightOK := levels[shared.NormalizeAnyID(right["id"])]
		if leftOK != rightOK {
			if leftOK {
				return -1
			}
			return 1
		}
		if leftOK && leftLevel != rightLevel {
			if descending {
				return cmp.Compare(rightLevel, leftLevel)
			}
			return cmp.Compare(leftLevel, rightLevel)
		}
		if comparison := compareMusicPublishedAtDescending(left["publishedAt"], right["publishedAt"]); comparison != 0 {
			return comparison
		}
		return compareMusicIDsAscending(left["id"], right["id"])
	})
}

// compareMusicPublishedAtDescending puts later publishedAt first and musics
// without one last.
func compareMusicPublishedAtDescending(left any, right any) int {
	if (left == nil) != (right == nil) {
		if left == nil {
			return 1
		}
		return -1
	}
	if left == nil {
		return 0
	}
	return -shared.CompareSortableValues(left, right)
}

func compareMusicIDsAscending(left any, right any) int {
	if left == nil || right == nil {
		return shared.CompareIDValues(left, right)
	}
	return shared.CompareSortableValues(left, right)
}

func (handler *MusicHandler) loadMusicTags(ctx context.Context, region string) (map[string]map[string]struct{}, error) {
	tagRecords, err := handler.masterDataSync.ListAll(ctx, region, "musictags")
	if err != nil {
		return nil, err
	}

	tags := make(map[string]map[string]struct{}, len(tagRecords))
	for _, tagRecord := range tagRecords {
		musicID := shared.NormalizeAnyID(tagRecord["musicId"])
		musicTag := shared.NormalizeComparableText(tagRecord["musicTag"])
		if musicID == "" || musicTag == "" {
			continue
		}
		if tags[musicID] == nil {
			tags[musicID] = map[string]struct{}{}
		}
		tags[musicID][musicTag] = struct{}{}
	}

	return tags, nil
}

func (handler *MusicHandler) loadAppendMusicIDs(ctx context.Context, region string) (map[string]struct{}, error) {
	difficulties, err := handler.masterDataSync.ListAll(ctx, region, "musicdifficulties")
	if err != nil {
		return nil, err
	}

	appendMusicIDs := map[string]struct{}{}
	for _, difficulty := range difficulties {
		musicID := shared.NormalizeAnyID(difficulty["musicId"])
		difficultyType := shared.NormalizeComparableText(difficulty["musicDifficulty"])
		if musicID == "" || difficultyType != "append" {
			continue
		}
		appendMusicIDs[musicID] = struct{}{}
	}

	return appendMusicIDs, nil
}

func musicMatchesFilterOptions(record map[string]any, options musicListFilterOptions, playLevels map[string][]float64, tags map[string]map[string]struct{}, appendMusicIDs map[string]struct{}, musicCategories map[string][]string) bool {
	if !musicMatchesNameFilter(record, options) {
		return false
	}
	if len(options.Category) > 0 && !musicCategoryMatchesOptions(record, options.Category, musicCategories) {
		return false
	}
	if !musicMatchesCreatorFilters(record, options) {
		return false
	}
	if len(options.Tags) > 0 && !musicTagsMatchAny(tags[shared.NormalizeAnyID(record["id"])], options.Tags) {
		return false
	}
	if options.UseAppend && musicHasAppend(appendMusicIDs, shared.NormalizeAnyID(record["id"])) != options.HasAppend {
		return false
	}
	if options.PlayLevel.Enabled() && !musicMatchesPlayLevelFilter(playLevels[shared.NormalizeAnyID(record["id"])], options.PlayLevel) {
		return false
	}
	return true
}

func musicMatchesNameFilter(record map[string]any, options musicListFilterOptions) bool {
	return options.Name == "" ||
		musicValueContains(record["title"], options.Name) ||
		musicValueContains(record["pronunciation"], options.Name)
}

func musicMatchesCreatorFilters(record map[string]any, options musicListFilterOptions) bool {
	if len(options.Composer) > 0 && !musicValueContainsAny(record["composer"], options.Composer) {
		return false
	}
	if len(options.Arranger) > 0 && !musicValueContainsAny(record["arranger"], options.Arranger) {
		return false
	}
	if len(options.Lyricist) > 0 && !musicValueContainsAny(record["lyricist"], options.Lyricist) {
		return false
	}
	return true
}

func musicTagsMatchAny(tags map[string]struct{}, queries map[string]struct{}) bool {
	for query := range queries {
		if _, ok := tags[query]; ok {
			return true
		}
	}

	return false
}

func musicHasAppend(appendMusicIDs map[string]struct{}, musicID string) bool {
	if musicID == "" {
		return false
	}
	_, ok := appendMusicIDs[musicID]
	return ok
}

func musicMatchesPlayLevelFilter(playLevels []float64, filter musicPlayLevelFilter) bool {
	for _, playLevel := range playLevels {
		if musicPlayLevelSatisfiesFilter(playLevel, filter) {
			return true
		}
	}

	return false
}

func musicPlayLevelSatisfiesFilter(playLevel float64, filter musicPlayLevelFilter) bool {
	if len(filter.Equals) > 0 {
		for _, expected := range filter.Equals {
			if playLevel == expected {
				return true
			}
		}
		return false
	}

	if filter.HasMin {
		if filter.MinInclusive && playLevel < filter.Min {
			return false
		}
		if !filter.MinInclusive && playLevel <= filter.Min {
			return false
		}
	}

	if filter.HasMax {
		if filter.MaxInclusive && playLevel > filter.Max {
			return false
		}
		if !filter.MaxInclusive && playLevel >= filter.Max {
			return false
		}
	}

	return true
}

func musicNumericValue(value any) (float64, bool) {
	if value == nil {
		return 0, false
	}

	parsed, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprintf("%v", value)), 64)
	if err != nil {
		return 0, false
	}

	return parsed, true
}

func musicValueContainsAny(value any, queries map[string]struct{}) bool {
	for query := range queries {
		if musicValueContains(value, query) {
			return true
		}
	}

	return false
}

func musicValueContains(value any, query string) bool {
	if query == "" || value == nil {
		return false
	}

	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			if musicValueContains(item, query) {
				return true
			}
		}
		return false
	case []string:
		for _, item := range typed {
			if musicValueContains(item, query) {
				return true
			}
		}
		return false
	case map[string]any:
		for _, item := range typed {
			if musicValueContains(item, query) {
				return true
			}
		}
		return false
	default:
		return strings.Contains(shared.NormalizeComparableText(value), query)
	}
}

// BuildListItems builds the music list items of records, full music records
// of region, exactly as the music list returns them. syncedRegions are the
// successfully synced regions (SuccessfulSyncRegions).
func (handler *MusicHandler) BuildListItems(ctx context.Context, region string, syncedRegions []string, records []map[string]any, includeSpoilers bool) ([]map[string]any, error) {
	return handler.buildMusicList(ctx, region, syncedRegions, nil, records, includeSpoilers)
}

// buildMusicList enriches a page of musics. availability, when the caller
// already read it for these musics, is reused; otherwise it is read for the
// page.
func (handler *MusicHandler) buildMusicList(ctx context.Context, region string, syncedRegions []string, availability *musicRegionAvailability, records []map[string]any, includeSpoilers bool) ([]map[string]any, error) {
	musicIDs := make([]string, 0, len(records))
	for _, record := range records {
		if musicID := shared.NormalizeAnyID(record["id"]); musicID != "" {
			musicIDs = append(musicIDs, musicID)
		}
	}
	// The page's related reads are independent; only the difficulties'
	// release conditions wait for the difficulties.
	var (
		difficultyRecords []map[string]any
		tags              map[string][]string
		categories        map[string][]string
		vocalCharacterIDs map[string][]string
		related           *shared.PrefetchedRecords
	)
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(musicListReadConcurrency)
	if availability == nil {
		group.Go(func() error {
			loaded, err := handler.loadMusicRegionAvailability(groupCtx, syncedRegions, musicRecordIDs(records))
			availability = &loaded
			return err
		})
	}
	group.Go(func() (err error) {
		if handler == nil || handler.masterDataSync == nil {
			return nil
		}
		difficultyRecords, err = handler.musicRecordsByMusicID(groupCtx, region, "musicdifficulties", musicIDs)
		if err != nil {
			return fmt.Errorf("list music difficulties: %w", err)
		}
		return nil
	})
	group.Go(func() (err error) {
		tags, err = handler.loadMusicTagRecords(groupCtx, region, musicIDs)
		return err
	})
	group.Go(func() (err error) {
		categories, err = handler.loadMusicCategoryRecords(groupCtx, region, musicIDs)
		return err
	})
	group.Go(func() (err error) {
		vocalCharacterIDs, err = handler.loadMusicVocalCharacterIDs(groupCtx, region, musicIDs, includeSpoilers)
		return err
	})
	group.Go(func() (err error) {
		related, err = handler.prefetchMusicRelations(groupCtx, region, records)
		return err
	})
	if err := group.Wait(); err != nil {
		return nil, err
	}
	difficulties, err := handler.buildMusicListDifficulties(ctx, region, difficultyRecords, related)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(records))
	for _, record := range records {
		musicID := shared.NormalizeAnyID(record["id"])
		item, err := handler.buildMusic(ctx, region, record, categories, related.Lookup)
		if err != nil {
			return nil, err
		}
		// A missing map entry is a typed nil slice, which an `any` comparison
		// with nil does not catch; nonNilSlice keeps these fields `[]` in JSON.
		item["difficulties"] = nonNilSlice(difficulties[musicID])
		item["tags"] = nonNilSlice(tags[musicID])
		item["vocalCharacterIds"] = nonNilSlice(vocalCharacterIDs[musicID])
		recordID := masterdata.RecordID(record)
		item["availableRegions"] = availability.regions(recordID)
		item["regionLimited"] = availability.regionLimited(recordID)
		items = append(items, item)
	}

	return items, nil
}

// musicRegionLimitedReferenceRegion is the region whose master data decides
// whether a music is region-limited: a music the other regions have but JP
// lacks exists only on overseas servers. JP-only musics are mostly release lag
// and are not region-limited.
const musicRegionLimitedReferenceRegion = "jp"

// musicRegionAvailability holds which successfully synced regions hold each
// music ID, and which of them hold any music at all.
type musicRegionAvailability struct {
	syncedRegions []string
	presence      usecase.RecordKeyPresence
}

// loadMusicRegionAvailability checks every music ID against every successfully
// synced region in one batched store read.
func (handler *MusicHandler) loadMusicRegionAvailability(ctx context.Context, syncedRegions []string, musicIDs []string) (musicRegionAvailability, error) {
	presence, err := handler.masterDataSync.ExistingRecordKeys(ctx, syncedRegions, "musics", musicIDs)
	if err != nil {
		return musicRegionAvailability{}, fmt.Errorf("check music regions: %w", err)
	}
	return musicRegionAvailability{syncedRegions: syncedRegions, presence: presence}, nil
}

// musicRecordIDs returns the record IDs of records, formatted as stored keys.
func musicRecordIDs(records []map[string]any) []string {
	ids := make([]string, 0, len(records))
	for _, record := range records {
		if id := masterdata.RecordID(record); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// regions returns the successfully synced regions holding musicID, in the
// order of syncedRegions.
func (availability musicRegionAvailability) regions(musicID string) []string {
	return shared.RegionsHoldingKey(availability.syncedRegions, availability.presence, musicID)
}

// referenceKnown reports whether the reference region is successfully synced
// and holds musics, so a music missing from it is really missing.
func (availability musicRegionAvailability) referenceKnown() bool {
	return slices.Contains(availability.syncedRegions, musicRegionLimitedReferenceRegion) &&
		availability.presence.HoldsEntity[musicRegionLimitedReferenceRegion]
}

// isRegionLimited reports whether the reference region lacks musicID while
// another successfully synced region holds it. An ID no region holds is not
// region-limited.
func (availability musicRegionAvailability) isRegionLimited(musicID string) bool {
	if musicID == "" {
		return false
	}
	if _, ok := availability.presence.Keys[musicRegionLimitedReferenceRegion][musicID]; ok {
		return false
	}
	for region, keys := range availability.presence.Keys {
		if region == musicRegionLimitedReferenceRegion {
			continue
		}
		if _, ok := keys[musicID]; ok {
			return true
		}
	}
	return false
}

// regionLimited returns whether musicID is region-limited, or nil while the
// answer is unknown (see referenceKnown).
func (availability musicRegionAvailability) regionLimited(musicID string) *bool {
	if !availability.referenceKnown() {
		return nil
	}
	limited := availability.isRegionLimited(musicID)
	return &limited
}

// filterRegionLimitedMusics keeps the records whose region-limited state
// equals want. availability must know the reference region.
func filterRegionLimitedMusics(records []map[string]any, availability *musicRegionAvailability, want bool) []map[string]any {
	filtered := make([]map[string]any, 0, len(records))
	for _, record := range records {
		if availability.isRegionLimited(masterdata.RecordID(record)) == want {
			filtered = append(filtered, record)
		}
	}
	return filtered
}

// musicRecordsByMusicID reads entity's records of musicIDs through the musicId
// index, in stored order per music. A nil musicIDs reads every record, which
// only list filters over all musics need.
func (handler *MusicHandler) musicRecordsByMusicID(ctx context.Context, region string, entity string, musicIDs []string) ([]map[string]any, error) {
	if musicIDs == nil {
		return handler.masterDataSync.ListAll(ctx, region, entity)
	}
	lookups := make([][]any, 0, len(musicIDs))
	for _, musicID := range musicIDs {
		lookups = append(lookups, []any{musicID})
	}
	matches, err := handler.masterDataSync.ListByIndex(ctx, region, entity, "musicId", lookups)
	if err != nil {
		return nil, err
	}
	return slices.Concat(matches...), nil
}

// buildMusicListDifficulties builds the list difficulties of
// difficultyRecords per music ID, reading their release conditions into
// related with one batched read.
func (handler *MusicHandler) buildMusicListDifficulties(ctx context.Context, region string, difficultyRecords []map[string]any, related *shared.PrefetchedRecords) (map[string][]map[string]any, error) {
	var lookup shared.RecordLookup
	if handler != nil && handler.masterDataSync != nil {
		conditionIDs := make([]string, 0, len(difficultyRecords))
		for _, difficulty := range difficultyRecords {
			conditionIDs = append(conditionIDs, shared.NormalizeAnyID(difficulty["releaseConditionId"]))
		}
		if err := related.Add(ctx, map[string][]string{"releaseconditions": conditionIDs}); err != nil {
			return nil, err
		}
		lookup = related.Lookup
	}

	difficulties := make(map[string][]map[string]any, len(difficultyRecords))
	for _, difficulty := range difficultyRecords {
		musicID := shared.NormalizeAnyID(difficulty["musicId"])
		if musicID == "" {
			continue
		}
		item, err := buildMusicDifficultyWithLookup(ctx, lookup, region, difficulty, true)
		if err != nil {
			return nil, err
		}
		difficulties[musicID] = append(difficulties[musicID], item)
	}

	return difficulties, nil
}

func (handler *MusicHandler) loadMusicTagRecords(ctx context.Context, region string, musicIDs []string) (map[string][]string, error) {
	if handler == nil || handler.masterDataSync == nil {
		return map[string][]string{}, nil
	}

	tagRecords, err := handler.musicRecordsByMusicID(ctx, region, "musictags", musicIDs)
	if err != nil {
		return nil, fmt.Errorf("list music tags: %w", err)
	}

	tags := make(map[string][]string, len(tagRecords))
	for _, tagRecord := range tagRecords {
		musicID := shared.NormalizeAnyID(tagRecord["musicId"])
		musicTag := strings.TrimSpace(fmt.Sprintf("%v", tagRecord["musicTag"]))
		if musicID == "" || musicTag == "" {
			continue
		}
		tags[musicID] = append(tags[musicID], musicTag)
	}

	return tags, nil
}

// loadMusicVocalCharacterIDs returns, per music ID, the distinct game
// character IDs that sing any of its vocals (characters and overrideCharas),
// sorted numerically. Outside characters are left out, and so are vocals that
// are not published yet unless includeSpoilers.
func (handler *MusicHandler) loadMusicVocalCharacterIDs(ctx context.Context, region string, musicIDs []string, includeSpoilers bool) (map[string][]string, error) {
	if handler == nil || handler.masterDataSync == nil {
		return map[string][]string{}, nil
	}

	vocalRecords, err := handler.musicRecordsByMusicID(ctx, region, "musicvocals", musicIDs)
	if err != nil {
		return nil, fmt.Errorf("list music vocals: %w", err)
	}
	if !includeSpoilers {
		vocalRecords = filterPublishedMusicVocals(ctx, vocalRecords, time.Now().UTC())
	}

	return aggregateMusicVocalCharacterIDs(vocalRecords), nil
}

// filterPublishedMusicVocals drops vocals whose archivePublishedAt is still
// ahead, and tells the response cache when the first of them is published,
// since the answer changes then. A new vocal of an already published music,
// such as an Another Vocal, is synced days before its archivePublishedAt.
func filterPublishedMusicVocals(ctx context.Context, vocals []map[string]any, now time.Time) []map[string]any {
	nowMillis := now.UnixMilli()
	firstReveal := int64(0)
	published := make([]map[string]any, 0, len(vocals))
	for _, vocal := range vocals {
		publishedAt, ok := shared.ParseTimestampMillis(vocal["archivePublishedAt"])
		if ok && publishedAt > nowMillis {
			if firstReveal == 0 || publishedAt < firstReveal {
				firstReveal = publishedAt
			}
			continue
		}
		published = append(published, vocal)
	}
	if firstReveal > 0 {
		cachehint.ValidUntil(ctx, time.UnixMilli(firstReveal))
	}
	return published
}

func aggregateMusicVocalCharacterIDs(vocalRecords []map[string]any) map[string][]string {
	seen := make(map[string]map[string]struct{}, len(vocalRecords))
	ids := make(map[string][]string, len(vocalRecords))
	for _, vocal := range vocalRecords {
		musicID := shared.NormalizeAnyID(vocal["musicId"])
		if musicID == "" {
			continue
		}
		for _, field := range []string{"characters", "overrideCharas"} {
			for _, character := range musicVocalCharacterMaps(vocal[field]) {
				if musicVocalCharacterEntity(character) != "gamecharacters" {
					continue
				}
				characterID := shared.NormalizeAnyID(character["characterId"])
				if characterID == "" {
					continue
				}
				if seen[musicID] == nil {
					seen[musicID] = map[string]struct{}{}
				}
				if _, exists := seen[musicID][characterID]; exists {
					continue
				}
				seen[musicID][characterID] = struct{}{}
				ids[musicID] = append(ids[musicID], characterID)
			}
		}
	}
	for musicID := range ids {
		slices.SortFunc(ids[musicID], compareNumericIDs)
	}
	return ids
}

func nonNilSlice[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

// compareNumericIDs orders numeric IDs by value before non-numeric IDs, which
// sort as strings, so the order stays total when the two kinds are mixed.
func compareNumericIDs(left, right string) int {
	leftNumber, leftErr := strconv.Atoi(left)
	rightNumber, rightErr := strconv.Atoi(right)
	switch {
	case leftErr == nil && rightErr == nil:
		return cmp.Compare(leftNumber, rightNumber)
	case leftErr == nil:
		return -1
	case rightErr == nil:
		return 1
	default:
		return strings.Compare(left, right)
	}
}

func (handler *MusicHandler) loadMusicCategoryRecords(ctx context.Context, region string, musicIDs []string) (map[string][]string, error) {
	if handler == nil || handler.masterDataSync == nil {
		return map[string][]string{}, nil
	}

	categoryRecords, err := handler.musicRecordsByMusicID(ctx, region, "musiccategories", musicIDs)
	if err != nil {
		return nil, fmt.Errorf("list musiccategories: %w", err)
	}

	return aggregateMusicCategoryRecords(categoryRecords), nil
}

func aggregateMusicCategoryRecords(categoryRecords []map[string]any) map[string][]string {
	categories := make(map[string][]string, len(categoryRecords))
	for _, categoryRecord := range categoryRecords {
		musicID := shared.NormalizeAnyID(categoryRecord["musicId"])
		musicCategory := normalizeMusicCategoryName(categoryRecord["musicCategoryName"])
		if musicCategory == "" {
			musicCategory = normalizeMusicCategoryName(categoryRecord["musicCategory"])
		}
		if musicID == "" || musicCategory == "" {
			continue
		}
		categories[musicID] = append(categories[musicID], musicCategory)
	}

	return categories
}

func (handler *MusicHandler) buildMusicVideos(ctx context.Context, region string, musicID string, musicRecord map[string]any, categoryRecords []map[string]any) ([]shared.MusicVideoResponse, error) {
	targetMusicID := shared.NormalizeAnyID(musicID)
	categories := musicVideoCategoriesForMusic(targetMusicID, musicRecord, categoryRecords)
	if len(categories) == 0 {
		return []shared.MusicVideoResponse{}, nil
	}

	variantIDs := uniqueMusicVideoVariantIDs(categories)
	variantsByID, vocalIDs, err := handler.loadMusicVideoAssetVariants(ctx, region, variantIDs)
	if err != nil {
		return nil, err
	}
	validVocalIDs, err := handler.loadValidMusicVideoVocalIDs(ctx, region, targetMusicID, vocalIDs)
	if err != nil {
		return nil, err
	}

	return assembleMusicVideoResponses(targetMusicID, categories, variantsByID, validVocalIDs), nil
}

func musicVideoCategoriesForMusic(targetMusicID string, musicRecord map[string]any, categoryRecords []map[string]any) []musicVideoCategory {
	categories, categoryRowsExist := matchingMusicVideoCategoryRows(targetMusicID, categoryRecords)
	if !categoryRowsExist {
		return extractEmbeddedMusicVideoCategories(musicRecord)
	}
	return categories
}

func matchingMusicVideoCategoryRows(targetMusicID string, categoryRecords []map[string]any) ([]musicVideoCategory, bool) {
	categories := make([]musicVideoCategory, 0, len(categoryRecords))
	categoryRowsExist := false
	for _, categoryRecord := range categoryRecords {
		if shared.NormalizeAnyID(categoryRecord["musicId"]) != targetMusicID {
			continue
		}
		categoryRowsExist = true

		category := musicVideoCategoryName(categoryRecord)
		if category == "" {
			continue
		}
		variantID, hasVariantID := musicVideoVariantReference(categoryRecord)
		categories = append(categories, musicVideoCategory{
			name:               category,
			variantID:          variantID,
			hasExplicitVariant: hasVariantID,
		})
	}
	return categories, categoryRowsExist
}

func uniqueMusicVideoVariantIDs(categories []musicVideoCategory) []string {
	variantIDs := make([]string, 0, len(categories))
	seenVariantIDs := make(map[string]struct{}, len(categories))
	for _, category := range categories {
		if !category.hasExplicitVariant || category.variantID == "" {
			continue
		}
		if _, exists := seenVariantIDs[category.variantID]; exists {
			continue
		}
		seenVariantIDs[category.variantID] = struct{}{}
		variantIDs = append(variantIDs, category.variantID)
	}
	return variantIDs
}

func (handler *MusicHandler) loadMusicVideoAssetVariants(ctx context.Context, region string, variantIDs []string) (map[string]musicVideoAssetVariant, []string, error) {
	variantsByID := make(map[string]musicVideoAssetVariant, len(variantIDs))
	vocalIDs := make([]string, 0, len(variantIDs))
	if len(variantIDs) == 0 {
		return variantsByID, vocalIDs, nil
	}

	variantRecords, err := handler.masterDataSync.GetByIDs(ctx, region, "musicassetvariants", variantIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("get musicassetvariants: %w", err)
	}

	seenVocalIDs := make(map[string]struct{}, len(variantIDs))
	for index, variantID := range variantIDs {
		if index >= len(variantRecords) {
			continue
		}
		variant, valid := parseMusicVideoAssetVariant(variantRecords[index], variantID)
		if !valid {
			continue
		}
		variantsByID[variantID] = variant
		if variant.musicVocalID == "" {
			continue
		}
		if _, exists := seenVocalIDs[variant.musicVocalID]; exists {
			continue
		}
		seenVocalIDs[variant.musicVocalID] = struct{}{}
		vocalIDs = append(vocalIDs, variant.musicVocalID)
	}
	return variantsByID, vocalIDs, nil
}

func parseMusicVideoAssetVariant(record map[string]any, variantID string) (musicVideoAssetVariant, bool) {
	if record == nil || shared.NormalizeAnyID(record["id"]) != variantID {
		return musicVideoAssetVariant{}, false
	}
	if shared.NormalizeComparableText(record["musicAssetType"]) != "mv" {
		return musicVideoAssetVariant{}, false
	}
	assetbundleName, valid := safeMusicVideoAssetbundleName(record["assetbundleName"])
	if !valid {
		return musicVideoAssetVariant{}, false
	}
	return musicVideoAssetVariant{
		assetbundleName: assetbundleName,
		musicVocalID:    shared.NormalizeAnyID(record["musicVocalId"]),
	}, true
}

func (handler *MusicHandler) loadValidMusicVideoVocalIDs(ctx context.Context, region string, targetMusicID string, vocalIDs []string) (map[string]struct{}, error) {
	validVocalIDs := make(map[string]struct{}, len(vocalIDs))
	if len(vocalIDs) == 0 {
		return validVocalIDs, nil
	}

	vocalRecords, err := handler.masterDataSync.GetByIDs(ctx, region, "musicvocals", vocalIDs)
	if err != nil {
		return nil, fmt.Errorf("get musicvocals: %w", err)
	}
	for index, vocalID := range vocalIDs {
		if index >= len(vocalRecords) {
			continue
		}
		vocalRecord := vocalRecords[index]
		if vocalRecord == nil || shared.NormalizeAnyID(vocalRecord["id"]) != vocalID {
			continue
		}
		if shared.NormalizeAnyID(vocalRecord["musicId"]) != targetMusicID {
			continue
		}
		validVocalIDs[vocalID] = struct{}{}
	}
	return validVocalIDs, nil
}

func assembleMusicVideoResponses(targetMusicID string, categories []musicVideoCategory, variantsByID map[string]musicVideoAssetVariant, validVocalIDs map[string]struct{}) []shared.MusicVideoResponse {
	defaultAssetbundleName := musicVideoDefaultAssetbundleName(targetMusicID)
	musicVideos := make([]shared.MusicVideoResponse, 0, len(categories))
	for _, category := range categories {
		video, valid := musicVideoResponseForCategory(defaultAssetbundleName, category, variantsByID, validVocalIDs)
		if !valid {
			continue
		}
		musicVideos = append(musicVideos, video)
	}
	return musicVideos
}

func musicVideoResponseForCategory(defaultAssetbundleName string, category musicVideoCategory, variantsByID map[string]musicVideoAssetVariant, validVocalIDs map[string]struct{}) (shared.MusicVideoResponse, bool) {
	assetbundleName := defaultAssetbundleName
	musicVocalID := ""
	if category.hasExplicitVariant {
		if category.variantID == "" {
			return shared.MusicVideoResponse{}, false
		}
		variant, exists := variantsByID[category.variantID]
		if !exists {
			return shared.MusicVideoResponse{}, false
		}
		assetbundleName = variant.assetbundleName
		musicVocalID = variant.musicVocalID
		if musicVocalID != "" {
			if _, valid := validVocalIDs[musicVocalID]; !valid {
				return shared.MusicVideoResponse{}, false
			}
		}
	}

	return shared.MusicVideoResponse{
		Category:        category.name,
		AssetbundleName: assetbundleName,
		MusicVocalID:    musicVocalID,
	}, true
}

type musicVideoCategory struct {
	name               string
	variantID          string
	hasExplicitVariant bool
}

type musicVideoAssetVariant struct {
	assetbundleName string
	musicVocalID    string
}

func musicVideoCategoryName(record map[string]any) string {
	category, ok := record["musicCategoryName"].(string)
	if !ok || strings.TrimSpace(category) == "" {
		category, ok = record["musicCategory"].(string)
		if !ok {
			return ""
		}
	}

	switch strings.TrimSpace(category) {
	case "original", "mv_2d":
		return strings.TrimSpace(category)
	default:
		return ""
	}
}

func musicVideoVariantReference(record map[string]any) (string, bool) {
	value, present := record["musicAssetVariantId"]
	if !present {
		return "", false
	}
	variantID, valid := parseMusicAssetVariantID(value)
	if !valid {
		return "", true
	}
	return variantID, true
}

func parseMusicAssetVariantID(value any) (string, bool) {
	switch value := value.(type) {
	case string:
		return canonicalMusicAssetVariantID(value)
	case json.Number:
		return canonicalMusicAssetVariantID(string(value))
	case int:
		if value < 0 {
			return "", false
		}
		return strconv.FormatInt(int64(value), 10), true
	case int8:
		if value < 0 {
			return "", false
		}
		return strconv.FormatInt(int64(value), 10), true
	case int16:
		if value < 0 {
			return "", false
		}
		return strconv.FormatInt(int64(value), 10), true
	case int32:
		if value < 0 {
			return "", false
		}
		return strconv.FormatInt(int64(value), 10), true
	case int64:
		if value < 0 {
			return "", false
		}
		return strconv.FormatInt(value, 10), true
	case uint:
		return strconv.FormatUint(uint64(value), 10), true
	case uint8:
		return strconv.FormatUint(uint64(value), 10), true
	case uint16:
		return strconv.FormatUint(uint64(value), 10), true
	case uint32:
		return strconv.FormatUint(uint64(value), 10), true
	case uint64:
		return strconv.FormatUint(value, 10), true
	case float32:
		return canonicalMusicAssetVariantFloat(float64(value))
	case float64:
		return canonicalMusicAssetVariantFloat(value)
	default:
		return "", false
	}
}

func canonicalMusicAssetVariantID(value string) (string, bool) {
	parsed, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return "", false
	}
	return strconv.FormatUint(parsed, 10), true
}

func canonicalMusicAssetVariantFloat(value float64) (string, bool) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || math.Trunc(value) != value {
		return "", false
	}
	return canonicalMusicAssetVariantID(strconv.FormatFloat(value, 'f', 0, 64))
}

func extractEmbeddedMusicVideoCategories(record map[string]any) []musicVideoCategory {
	categories := make([]musicVideoCategory, 0)
	for _, key := range []string{"categories", "category", "musicCategory"} {
		categories = append(categories, collectEmbeddedMusicVideoCategories(record[key])...)
	}
	return categories
}

func collectEmbeddedMusicVideoCategories(value any) []musicVideoCategory {
	switch value := value.(type) {
	case []any:
		categories := make([]musicVideoCategory, 0, len(value))
		for _, item := range value {
			categories = append(categories, collectEmbeddedMusicVideoCategories(item)...)
		}
		return categories
	case []string:
		categories := make([]musicVideoCategory, 0, len(value))
		for _, item := range value {
			categories = append(categories, collectEmbeddedMusicVideoCategories(item)...)
		}
		return categories
	case []map[string]any:
		categories := make([]musicVideoCategory, 0, len(value))
		for _, item := range value {
			categories = append(categories, collectEmbeddedMusicVideoCategories(item)...)
		}
		return categories
	case map[string]any:
		category := musicVideoCategoryName(value)
		if category == "" {
			return nil
		}
		variantID, hasVariantID := musicVideoVariantReference(value)
		return []musicVideoCategory{{
			name:               category,
			variantID:          variantID,
			hasExplicitVariant: hasVariantID,
		}}
	case string:
		category := musicVideoCategoryName(map[string]any{"musicCategoryName": value})
		if category == "" {
			return nil
		}
		return []musicVideoCategory{{name: category}}
	default:
		return nil
	}
}

func safeMusicVideoAssetbundleName(value any) (string, bool) {
	assetbundleName, ok := value.(string)
	if !ok {
		return "", false
	}
	for _, character := range assetbundleName {
		if unicode.IsControl(character) {
			return "", false
		}
	}

	assetbundleName = strings.TrimSpace(assetbundleName)
	if assetbundleName == "" || assetbundleName == "." || strings.Contains(assetbundleName, "..") || strings.ContainsAny(assetbundleName, `/\?#%`) {
		return "", false
	}
	return assetbundleName, true
}

func musicVideoDefaultAssetbundleName(musicID string) string {
	id, err := strconv.Atoi(musicID)
	if err != nil {
		return musicID
	}
	return fmt.Sprintf("%04d", id)
}

func normalizeMusicCategoryName(value any) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprintf("%v", value))
}

func resolveMusicCategories(record map[string]any, aggregatedCategories map[string][]string, musicID string) []string {
	if aggregated, ok := aggregatedCategories[musicID]; ok && len(aggregated) > 0 {
		return aggregated
	}
	if embedded := extractEmbeddedMusicCategories(record); len(embedded) > 0 {
		return embedded
	}
	return []string{}
}

func extractEmbeddedMusicCategories(record map[string]any) []string {
	collected := make([]string, 0)
	for _, key := range []string{"categories", "category", "musicCategory"} {
		collected = append(collected, collectMusicCategoryValues(record[key])...)
	}
	return collected
}

func collectMusicCategoryValues(value any) []string {
	switch typed := value.(type) {
	case []any:
		return normalizeMusicCategorySlice(typed)
	case []string:
		return normalizeMusicCategorySlice(toStringSlice(typed))
	default:
		if name := embeddedMusicCategoryName(value); name != "" {
			return []string{name}
		}
		return []string{}
	}
}

// embeddedMusicCategoryName reads one embedded category: a plain name, as in the EN
// master data, or an object that carries the name, as in the KR, TW, and CN master
// data ({"musicCategoryName": "mv"}).
func embeddedMusicCategoryName(value any) string {
	object, ok := value.(map[string]any)
	if !ok {
		return shared.NormalizeComparableText(value)
	}
	for _, key := range []string{"musicCategoryName", "musicCategory"} {
		if name, ok := object[key].(string); ok {
			if normalized := shared.NormalizeComparableText(name); normalized != "" {
				return normalized
			}
		}
	}
	return ""
}

func toStringSlice(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

func normalizeMusicCategorySlice(values []any) []string {
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		if name := embeddedMusicCategoryName(value); name != "" {
			normalized = append(normalized, name)
		}
	}
	return normalized
}

func musicCategoryMatchesOptions(record map[string]any, queries map[string]struct{}, musicCategories map[string][]string) bool {
	musicID := shared.NormalizeAnyID(record["id"])
	if aggregated, ok := musicCategories[musicID]; ok && len(aggregated) > 0 {
		return musicStringSliceContainsAny(aggregated, queries)
	}
	// Match category names exactly, as for aggregated categories: "mv" must not match "mv_2d".
	return musicStringSliceContainsAny(extractEmbeddedMusicCategories(record), queries)
}

func musicStringSliceContainsAny(values []string, queries map[string]struct{}) bool {
	for _, value := range values {
		if _, ok := queries[shared.NormalizeComparableText(value)]; ok {
			return true
		}
	}
	return false
}

func (handler *MusicHandler) loadMusicDifficultiesByMusicID(ctx context.Context, region string, musicID string, compact bool) ([]map[string]any, error) {
	difficultyRecords, err := handler.musicRecordsByMusicID(ctx, region, "musicdifficulties", []string{musicID})
	if err != nil {
		return nil, err
	}

	targetMusicID := shared.NormalizeAnyID(musicID)
	difficulties := make([]map[string]any, 0)
	for _, difficulty := range difficultyRecords {
		if shared.NormalizeAnyID(difficulty["musicId"]) != targetMusicID {
			continue
		}
		item, err := handler.buildMusicDifficulty(ctx, region, difficulty, compact)
		if err != nil {
			return nil, err
		}
		difficulties = append(difficulties, item)
	}

	return difficulties, nil
}

func (handler *MusicHandler) buildMusicDifficulty(ctx context.Context, region string, difficulty map[string]any, compact bool) (map[string]any, error) {
	var lookup shared.RecordLookup
	if handler.masterDataSync != nil {
		lookup = handler.masterDataSync.GetByID
	}
	return buildMusicDifficultyWithLookup(ctx, lookup, region, difficulty, compact)
}

// buildMusicDifficultyWithLookup builds a difficulty, reading its release
// condition through lookup.
func buildMusicDifficultyWithLookup(ctx context.Context, lookup shared.RecordLookup, region string, difficulty map[string]any, compact bool) (map[string]any, error) {
	result, err := shared.BuildRecordWithReleaseConditionLookup(ctx, lookup, region, difficulty)
	if err != nil {
		return nil, err
	}
	if compact {
		delete(result, "id")
		delete(result, "musicId")
		delete(result, "totalNoteCount")
	}
	return result, nil
}

// prefetchMusicRelations reads the release conditions, creator artists, and
// live stages of records with one batched read per entity.
func (handler *MusicHandler) prefetchMusicRelations(ctx context.Context, region string, records []map[string]any) (*shared.PrefetchedRecords, error) {
	ids := map[string][]string{}
	for _, record := range records {
		ids["releaseconditions"] = append(ids["releaseconditions"], shared.NormalizeAnyID(record["releaseConditionId"]))
		ids["musicartists"] = append(ids["musicartists"], shared.NormalizeAnyID(record["creatorArtistId"]))
		ids["livestages"] = append(ids["livestages"], shared.NormalizeAnyID(record["liveStageId"]))
	}
	return shared.PrefetchRecords(ctx, handler.masterDataSync, region, ids)
}

// buildMusic builds a music's fields, reading its release condition, creator
// artist, and live stage through lookup.
func (handler *MusicHandler) buildMusic(ctx context.Context, region string, record map[string]any, aggregatedCategories map[string][]string, lookup shared.RecordLookup) (map[string]any, error) {
	if handler == nil || handler.masterDataSync == nil {
		lookup = nil
	}
	result, err := shared.BuildRecordWithReleaseConditionLookup(ctx, lookup, region, record)
	if err != nil {
		return nil, err
	}

	if handler == nil || handler.masterDataSync == nil {
		return result, nil
	}

	result["categories"] = resolveMusicCategories(record, aggregatedCategories, shared.NormalizeAnyID(record["id"]))

	if err := attachCreatorArtist(ctx, lookup, region, record, result); err != nil {
		return nil, err
	}
	if err := attachLiveStage(ctx, lookup, region, record, result); err != nil {
		return nil, err
	}

	return result, nil
}

func attachCreatorArtist(ctx context.Context, lookup shared.RecordLookup, region string, record map[string]any, result map[string]any) error {
	rawCreatorArtistID, hasCreatorArtistID := record["creatorArtistId"]
	if !hasCreatorArtistID {
		return nil
	}
	delete(result, "creatorArtistId")

	creatorArtistLookupID := shared.NormalizeAnyID(rawCreatorArtistID)
	if creatorArtistLookupID == "" {
		result["creatorArtist"] = nil
		return nil
	}

	creatorArtist, found, err := lookup(ctx, region, "musicartists", creatorArtistLookupID)
	if err != nil {
		return fmt.Errorf("get music artist %s: %w", creatorArtistLookupID, err)
	}
	if !found {
		result["creatorArtist"] = nil
	} else {
		result["creatorArtist"] = creatorArtist
	}
	return nil
}

func attachLiveStage(ctx context.Context, lookup shared.RecordLookup, region string, record map[string]any, result map[string]any) error {
	rawLiveStageID, hasLiveStageID := record["liveStageId"]
	if !hasLiveStageID {
		return nil
	}
	delete(result, "liveStageId")

	liveStageLookupID := shared.NormalizeAnyID(rawLiveStageID)
	if liveStageLookupID == "" {
		result["liveStage"] = nil
		return nil
	}

	liveStage, found, err := lookup(ctx, region, "livestages", liveStageLookupID)
	if err != nil {
		return fmt.Errorf("get live stage %s: %w", liveStageLookupID, err)
	}
	if !found {
		result["liveStage"] = nil
	} else {
		result["liveStage"] = liveStage
	}
	return nil
}

// VocalsByID godoc
// @Summary Get music vocals by music id
// @Description Returns the vocal variants for a specific music. Vocals whose archivePublishedAt is in the future are hidden unless spoiler=true.
// @Tags musics
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Music ID"
// @Param spoiler query bool false "Include vocals that are not published yet"
// @Success 200 {object} shared.MusicVocalsResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /musics/{region}/{id}/vocals [get]
func (handler *MusicHandler) VocalsByID(c *gin.Context) {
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
	includeSpoilers, ok := shared.ParseSpoilerOption(c)
	if !ok {
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "musics") {
		return
	}

	if _, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "musics", id); err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to query music")
		return
	} else if !found {
		response.Error(c, http.StatusNotFound, "MUSIC_NOT_FOUND", "music not found")
		return
	}

	vocals, err := handler.buildMusicVocalsByMusicID(c.Request.Context(), region, id, includeSpoilers)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to query music vocals")
		return
	}

	response.JSON(c, http.StatusOK, gin.H{"items": vocals})
}

// DetailByID godoc
// @Summary Get music detail composite by id
// @Description Returns music base info, difficulties, vocals, tags, playable music videos, and original video links in a single response. Vocals whose archivePublishedAt is in the future are hidden unless spoiler=true.
// @Tags musics
// @Produce json
// @Param region path string true "Region"
// @Param id path string true "Music ID"
// @Param spoiler query bool false "Include vocals that are not published yet"
// @Success 200 {object} shared.MusicDetailResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 404 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /musics/{region}/{id}/detail [get]
func (handler *MusicHandler) DetailByID(c *gin.Context) {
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
	includeSpoilers, ok := shared.ParseSpoilerOption(c)
	if !ok {
		return
	}
	if !shared.EnsureRegionReadyForEntityRecords(c, handler.masterDataSync, region, "musics") {
		return
	}

	record, found, err := handler.masterDataSync.GetByID(c.Request.Context(), region, "musics", id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to query music")
		return
	}
	if !found {
		response.Error(c, http.StatusNotFound, "MUSIC_NOT_FOUND", "music not found")
		return
	}

	ctx := c.Request.Context()

	categoryRecords, err := handler.musicRecordsByMusicID(ctx, region, "musiccategories", []string{id})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", musicEnrichmentErrorMessage)
		return
	}
	categories := aggregateMusicCategoryRecords(categoryRecords)

	musicVideos, err := handler.buildMusicVideos(ctx, region, id, record, categoryRecords)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", musicEnrichmentErrorMessage)
		return
	}

	music, err := handler.buildMusic(ctx, region, record, categories, handler.masterDataSync.GetByID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", musicEnrichmentErrorMessage)
		return
	}

	difficulties, err := handler.loadMusicDifficultiesByMusicID(ctx, region, id, false)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to query music difficulties")
		return
	}

	vocals, err := handler.buildMusicVocalsByMusicID(ctx, region, id, includeSpoilers)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to query music vocals")
		return
	}

	tags, err := handler.buildMusicTagsByMusicID(ctx, region, id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to query music tags")
		return
	}

	musicOriginals, err := handler.buildMusicOriginalsByMusicID(ctx, region, id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MUSIC_QUERY_ERROR", "failed to query music originals")
		return
	}

	musicCategories := resolveMusicCategories(record, categories, shared.NormalizeAnyID(record["id"]))

	response.JSON(c, http.StatusOK, gin.H{
		"music":          music,
		"difficulties":   difficulties,
		"vocals":         vocals,
		"tags":           tags,
		"categories":     musicCategories,
		"musicVideos":    musicVideos,
		"musicOriginals": musicOriginals,
	})
}

func (handler *MusicHandler) buildMusicOriginalsByMusicID(ctx context.Context, region string, musicID string) ([]shared.MusicOriginalResponse, error) {
	originals := make([]shared.MusicOriginalResponse, 0)
	if handler == nil || handler.masterDataSync == nil {
		return originals, nil
	}

	targetMusicID, ok := normalizeMusicOriginalID(musicID)
	if !ok {
		return originals, nil
	}

	matches, err := handler.masterDataSync.ListByIndex(ctx, region, "musicoriginals", "musicId", [][]any{{musicID}})
	if err != nil {
		return nil, fmt.Errorf("list musicoriginals: %w", err)
	}
	if len(matches) == 0 {
		return originals, nil
	}

	for _, record := range matches[0] {
		if record == nil {
			continue
		}

		id, idOK := normalizeMusicOriginalID(record["id"])
		relatedMusicID, musicIDOK := normalizeMusicOriginalID(record["musicId"])
		videoLink, videoLinkOK := record["videoLink"].(string)
		videoLink = strings.TrimSpace(videoLink)
		if !idOK || !musicIDOK || relatedMusicID != targetMusicID || !videoLinkOK || videoLink == "" {
			continue
		}

		originals = append(originals, shared.MusicOriginalResponse{
			ID:        id,
			MusicID:   relatedMusicID,
			VideoLink: videoLink,
		})
	}

	return originals, nil
}

func normalizeMusicOriginalID(value any) (string, bool) {
	switch typed := value.(type) {
	case string, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, json.Number:
	case float32:
		if math.IsNaN(float64(typed)) || math.IsInf(float64(typed), 0) || math.Trunc(float64(typed)) != float64(typed) {
			return "", false
		}
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) || math.Trunc(typed) != typed {
			return "", false
		}
	default:
		return "", false
	}

	id := shared.NormalizeAnyID(value)
	return id, id != ""
}

func (handler *MusicHandler) buildMusicVocalsByMusicID(ctx context.Context, region string, musicID string, includeSpoilers bool) ([]map[string]any, error) {
	if handler == nil || handler.masterDataSync == nil {
		return nil, nil
	}

	records, err := handler.musicRecordsByMusicID(ctx, region, "musicvocals", []string{musicID})
	if err != nil {
		return nil, fmt.Errorf("list musicvocals: %w", err)
	}
	if !includeSpoilers {
		records = filterPublishedMusicVocals(ctx, records, time.Now().UTC())
	}

	targetMusicID := shared.NormalizeAnyID(musicID)
	vocals := make([]map[string]any, 0, len(records))
	characterIDsByEntity := make(map[string][]string)
	for _, record := range records {
		if record == nil || shared.NormalizeAnyID(record["musicId"]) != targetMusicID {
			continue
		}
		vocals = append(vocals, record)
		collectMusicVocalCharacterIDs(characterIDsByEntity, record)
	}

	characters, err := shared.PrefetchRecords(ctx, handler.masterDataSync, region, characterIDsByEntity)
	if err != nil {
		return nil, fmt.Errorf("prefetch music vocal characters: %w", err)
	}

	items := make([]map[string]any, 0, len(vocals))
	for _, vocal := range vocals {
		item, err := shared.BuildRecordWithReleaseConditionResult(ctx, handler.masterDataSync, region, cloneMusicVocalRecord(vocal))
		if err != nil {
			return nil, err
		}
		enrichMusicVocalCharacterNames(item, characters)
		items = append(items, item)
	}

	return items, nil
}

func collectMusicVocalCharacterIDs(idsByEntity map[string][]string, vocal map[string]any) {
	for _, field := range []string{"characters", "overrideCharas"} {
		for _, character := range musicVocalCharacterMaps(vocal[field]) {
			entity := musicVocalCharacterEntity(character)
			id := shared.NormalizeAnyID(character["characterId"])
			if entity != "" && id != "" {
				idsByEntity[entity] = append(idsByEntity[entity], id)
			}
		}
	}
}

func musicVocalCharacterEntity(character map[string]any) string {
	characterType := "game_character"
	if rawType, exists := character["characterType"]; exists {
		var ok bool
		characterType, ok = rawType.(string)
		if !ok {
			return ""
		}
	}

	switch characterType {
	case "game_character":
		return "gamecharacters"
	case "outside_character":
		return "outsidecharacters"
	default:
		return ""
	}
}

func musicVocalCharacterMaps(value any) []map[string]any {
	switch entries := value.(type) {
	case []any:
		characters := make([]map[string]any, 0, len(entries))
		for _, entry := range entries {
			if character, ok := entry.(map[string]any); ok {
				characters = append(characters, character)
			}
		}
		return characters
	case []map[string]any:
		return entries
	default:
		return nil
	}
}

func enrichMusicVocalCharacterNames(vocal map[string]any, characters *shared.PrefetchedRecords) {
	for _, field := range []string{"characters", "overrideCharas"} {
		for _, character := range musicVocalCharacterMaps(vocal[field]) {
			if character == nil {
				continue
			}
			character["name"] = musicVocalCharacterName(character, characters)
		}
	}
}

func musicVocalCharacterName(character map[string]any, prefetched *shared.PrefetchedRecords) any {
	entity := musicVocalCharacterEntity(character)
	id := shared.NormalizeAnyID(character["characterId"])
	if entity == "" || id == "" {
		return nil
	}

	record, found := prefetched.Record(entity, id)
	if !found {
		return nil
	}

	switch entity {
	case "gamecharacters":
		nameParts := make([]string, 0, 2)
		for _, key := range []string{"firstName", "givenName"} {
			if name := musicVocalNameString(record[key]); name != "" {
				nameParts = append(nameParts, name)
			}
		}
		if len(nameParts) == 0 {
			return nil
		}
		return strings.Join(nameParts, " ")
	case "outsidecharacters":
		if name := musicVocalNameString(record["name"]); name != "" {
			return name
		}
	}

	return nil
}

func musicVocalNameString(value any) string {
	name, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(name)
}

func cloneMusicVocalRecord(record map[string]any) map[string]any {
	if record == nil {
		return nil
	}
	return cloneMusicVocalValue(record).(map[string]any)
}

func cloneMusicVocalValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		if typed == nil {
			return typed
		}
		cloned := make(map[string]any, len(typed))
		for key, nested := range typed {
			cloned[key] = cloneMusicVocalValue(nested)
		}
		return cloned
	case []any:
		if typed == nil {
			return typed
		}
		cloned := make([]any, len(typed))
		for index, nested := range typed {
			cloned[index] = cloneMusicVocalValue(nested)
		}
		return cloned
	case []map[string]any:
		if typed == nil {
			return typed
		}
		cloned := make([]map[string]any, len(typed))
		for index, nested := range typed {
			cloned[index] = cloneMusicVocalRecord(nested)
		}
		return cloned
	default:
		return value
	}
}

func (handler *MusicHandler) buildMusicTagsByMusicID(ctx context.Context, region string, musicID string) ([]string, error) {
	if handler == nil || handler.masterDataSync == nil {
		return nil, nil
	}

	tagRecords, err := handler.musicRecordsByMusicID(ctx, region, "musictags", []string{musicID})
	if err != nil {
		return nil, fmt.Errorf("list musictags: %w", err)
	}

	targetMusicID := shared.NormalizeAnyID(musicID)
	tags := make([]string, 0)
	for _, tagRecord := range tagRecords {
		if shared.NormalizeAnyID(tagRecord["musicId"]) != targetMusicID {
			continue
		}
		musicTag := strings.TrimSpace(fmt.Sprintf("%v", tagRecord["musicTag"]))
		if musicTag != "" {
			tags = append(tags, musicTag)
		}
	}

	return tags, nil
}
