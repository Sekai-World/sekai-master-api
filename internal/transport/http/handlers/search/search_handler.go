package search

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"golang.org/x/sync/errgroup"

	"sekai-master-api/internal/domain/masterdata"
	cardhandlers "sekai-master-api/internal/transport/http/handlers/cards"
	eventhandlers "sekai-master-api/internal/transport/http/handlers/events"
	musichandlers "sekai-master-api/internal/transport/http/handlers/musics"
	"sekai-master-api/internal/transport/http/handlers/shared"
	"sekai-master-api/internal/transport/http/response"
	"sekai-master-api/internal/usecase"
)

const (
	maxSearchQueryRunes   = 100
	defaultSearchPageSize = 5
	maxSearchPageSize     = 100
	// searchReadConcurrency bounds the store reads one search runs at once.
	// It covers all of them, the four sync status reads and five regions'
	// projections for each of three kinds, so a projection decodes while the
	// others are read; the database pool bounds the queries in flight.
	searchReadConcurrency = 19
)

// SearchHandler answers the cross-language search over musics, cards, and
// events.
type SearchHandler struct {
	masterDataSync *usecase.MasterDataSyncUsecase
	kinds          []searchKind
}

// searchKind is one kind of result: the entity, the search projection
// fields its names are matched in, the field it is ordered by, and the list's
// own item builder, which gets the page's full records. With type set to the
// kind, a search also takes the list's filter and sort parameters, params:
// parseListQuery reads them with the list's code, and listRecords reads the
// records the list filters, by ID.
type searchKind struct {
	name           string
	nameFields     []string
	orderField     string
	build          func(ctx context.Context, region string, syncedRegions []string, records []map[string]any, includeSpoilers bool) ([]map[string]any, error)
	params         []string
	parseListQuery func(c *gin.Context) (kindListQuery, bool)
	listRecords    func(ctx context.Context, region string, ids []string) ([]map[string]any, error)
}

// kindListQuery is a kind's list filters and sort, as its list handler parsed
// them. apply filters and sorts records as the list does, answering c and
// returning false when it fails; build builds a page of what apply returned.
type kindListQuery struct {
	sorted bool
	apply  func(c *gin.Context, region string, syncedRegions []string, records []map[string]any) ([]map[string]any, bool)
	build  func(ctx context.Context, region string, syncedRegions []string, records []map[string]any, includeSpoilers bool) ([]map[string]any, error)
}

func NewSearchHandler(masterDataSync *usecase.MasterDataSyncUsecase, musics *musichandlers.MusicHandler, cards *cardhandlers.CardHandler, events *eventhandlers.EventHandler) *SearchHandler {
	handler := &SearchHandler{masterDataSync: masterDataSync}
	handler.kinds = []searchKind{
		{
			name: "musics", nameFields: []string{"title", "pronunciation"}, orderField: "publishedAt",
			build:  musics.BuildListItems,
			params: musichandlers.ListQueryParams,
			parseListQuery: func(c *gin.Context) (kindListQuery, bool) {
				query, ok := musichandlers.ParseListQuery(c)
				if !ok {
					return kindListQuery{}, false
				}
				return kindListQuery{
					sorted: query.Sorted(),
					apply: func(c *gin.Context, region string, syncedRegions []string, records []map[string]any) ([]map[string]any, bool) {
						return musics.ApplyListQuery(c, query, region, syncedRegions, records)
					},
					build: func(ctx context.Context, region string, syncedRegions []string, records []map[string]any, includeSpoilers bool) ([]map[string]any, error) {
						return musics.BuildQueriedListItems(ctx, query, region, syncedRegions, records, includeSpoilers)
					},
				}, true
			},
			listRecords: handler.recordsByID("musics"),
		},
		{
			name: "cards", nameFields: []string{"prefix"}, orderField: "releaseAt",
			build: func(ctx context.Context, region string, _ []string, records []map[string]any, _ bool) ([]map[string]any, error) {
				return cards.BuildListItems(ctx, region, records)
			},
			params: cardhandlers.ListQueryParams,
			parseListQuery: func(c *gin.Context) (kindListQuery, bool) {
				query, ok := cardhandlers.ParseListQuery(c, cardhandlers.SearchSupplyTypeParam)
				if !ok {
					return kindListQuery{}, false
				}
				return kindListQuery{
					sorted: query.Sorted(),
					apply: func(c *gin.Context, region string, _ []string, records []map[string]any) ([]map[string]any, bool) {
						return cards.ApplyListQuery(c, query, region, records)
					},
					build: func(ctx context.Context, region string, _ []string, records []map[string]any, _ bool) ([]map[string]any, error) {
						return cards.BuildListItems(ctx, region, records)
					},
				}, true
			},
			listRecords: cards.ListRecordsByID,
		},
		{
			name: "events", nameFields: []string{"name"}, orderField: "startAt",
			build: func(ctx context.Context, region string, _ []string, records []map[string]any, _ bool) ([]map[string]any, error) {
				return events.BuildListItems(ctx, region, records)
			},
			params: eventhandlers.ListQueryParams,
			parseListQuery: func(c *gin.Context) (kindListQuery, bool) {
				query, ok := eventhandlers.ParseListQuery(c)
				if !ok {
					return kindListQuery{}, false
				}
				return kindListQuery{
					sorted: query.Sorted(),
					apply: func(c *gin.Context, region string, _ []string, records []map[string]any) ([]map[string]any, bool) {
						return events.ApplyListQuery(c, query, region, records)
					},
					build: func(ctx context.Context, region string, _ []string, records []map[string]any, _ bool) ([]map[string]any, error) {
						return events.BuildQueriedListItems(ctx, query, region, records)
					},
				}, true
			},
			listRecords: handler.recordsByID("events"),
		},
	}
	return handler
}

// Search godoc
// @Summary Search musics, cards, and events across languages
// @Description Matches q (case-insensitive substring) against music titles and pronunciations, card prefixes, and event names in every successfully synced region, and returns the region's own records with a matching ID, newest first, as the items of each kind's list.
// @Description With type, the search also takes that kind's list filters and sort, with the list's names, values, and errors, except name (400; q is the search text) and the card list's type, which is cardType here. They need type (400 otherwise), and another kind's filter is a 400. sort_by orders as the list does; without it the order stays newest first.
// @Tags search
// @Produce json
// @Param region path string true "Region"
// @Param q query string true "Search text, at most 100 characters"
// @Param type query string false "Only this kind" Enums(musics,cards,events)
// @Param page query int false "Page number of each kind"
// @Param page_size query int false "Page size of each kind (default 5, max 100)"
// @Param spoiler query bool false "Include spoiler content"
// @Param sort_by query string false "With type: the kind's list sort field (see the list). Without it, newest first"
// @Param sort_order query string false "With type: sort order (asc|desc)"
// @Param category query string false "type=musics: comma-separated music categories"
// @Param composer query string false "type=musics: comma-separated composer names"
// @Param arranger query string false "type=musics: comma-separated arranger names"
// @Param lyricist query string false "type=musics: comma-separated lyricist names"
// @Param tag query string false "type=musics: comma-separated music tags"
// @Param playLevel query string false "type=musics: difficulty playLevel, as on the music list. Aliases: play_level, level"
// @Param hasAppend query bool false "type=musics: whether the music has an append difficulty"
// @Param regionLimited query bool false "type=musics: whether the music is region-limited"
// @Param character query string false "type=cards: comma-separated character IDs"
// @Param skill query string false "type=cards: comma-separated skill descriptionSpriteName values"
// @Param cardType query string false "type=cards: the card list's type filter, comma-separated card supply IDs or card supply types"
// @Param rarity query string false "type=cards: comma-separated card rarity types"
// @Param supportUnit query string false "type=cards: comma-separated support units"
// @Param has3dmvCutIn query bool false "type=cards: only cards that have another3dmvCutIns entries"
// @Param unit query string false "type=cards: comma-separated character units; type=events: comma-separated event units"
// @Param attr query string false "type=cards: comma-separated card attributes; type=events: comma-separated deck bonus attributes"
// @Param id query string false "type=events: comma-separated event IDs"
// @Param event_type query string false "type=events: comma-separated event types"
// @Success 200 {object} shared.SearchResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Failure 500 {object} shared.ErrorResponse
// @Router /search/{region} [get]
func (handler *SearchHandler) Search(c *gin.Context) {
	if handler.masterDataSync == nil {
		response.Error(c, http.StatusServiceUnavailable, "MASTER_DATA_DISABLED", "master data service is not ready")
		return
	}

	region := strings.ToLower(strings.TrimSpace(c.Param("region")))
	if region == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "region is required")
		return
	}
	query, ok := parseSearchQuery(c)
	if !ok {
		return
	}
	kinds, ok := handler.parseSearchKinds(c)
	if !ok {
		return
	}
	page, pageSize, ok := parseSearchPage(c)
	if !ok {
		return
	}
	includeSpoilers, ok := shared.ParseSpoilerOption(c)
	if !ok {
		return
	}
	listQuery, refined, ok := handler.parseListQuery(c, kinds)
	if !ok {
		return
	}

	ctx := c.Request.Context()
	data, err := handler.loadSearchData(ctx, region, kinds)
	if errors.Is(err, errSearchStatus) {
		response.Error(c, http.StatusInternalServerError, "MASTER_DATA_STATUS_ERROR", "failed to check master data sync status")
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "SEARCH_QUERY_ERROR", "failed to search")
		return
	}
	if slices.Contains(data.ready, false) {
		response.Error(c, http.StatusServiceUnavailable, "REGION_DATA_NOT_READY", "region data is updating or unavailable, please try again later")
		return
	}

	regions := matchRegions(region, data.syncedRegions)
	if refined {
		projections := make([]*masterdata.Projection, len(regions))
		for regionPosition, matchRegion := range regions {
			projections[regionPosition] = data.projections[matchRegion][0]
		}
		handler.searchRefined(c, kinds[0], listQuery, region, data.syncedRegions, projections, query, page, pageSize, includeSpoilers)
		return
	}
	results := make([]gin.H, len(kinds))
	group, groupCtx := errgroup.WithContext(ctx)
	for position, kind := range kinds {
		projections := make([]*masterdata.Projection, len(regions))
		for regionPosition, matchRegion := range regions {
			projections[regionPosition] = data.projections[matchRegion][position]
		}
		group.Go(func() error {
			result, err := handler.searchKind(groupCtx, kind, region, data.syncedRegions, projections, query, page, pageSize, includeSpoilers)
			results[position] = result
			return err
		})
	}
	if err := group.Wait(); err != nil {
		response.Error(c, http.StatusInternalServerError, "SEARCH_QUERY_ERROR", "failed to search")
		return
	}

	body := gin.H{}
	for position, kind := range kinds {
		body[kind.name] = results[position]
	}
	response.JSON(c, http.StatusOK, body)
}

func parseSearchQuery(c *gin.Context) (string, bool) {
	raw := strings.TrimSpace(c.Query("q"))
	if raw == "" {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "q is required")
		return "", false
	}
	if utf8.RuneCountInString(raw) > maxSearchQueryRunes {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "q must be at most "+strconv.Itoa(maxSearchQueryRunes)+" characters")
		return "", false
	}
	return shared.NormalizeComparableText(raw), true
}

func (handler *SearchHandler) parseSearchKinds(c *gin.Context) ([]searchKind, bool) {
	raw := strings.TrimSpace(c.Query("type"))
	if raw == "" {
		return handler.kinds, true
	}
	for _, kind := range handler.kinds {
		if kind.name == raw {
			return []searchKind{kind}, true
		}
	}
	response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "type must be one of musics, cards, events")
	return nil, false
}

// parseListQuery reads the list filter and sort parameters of a search for
// kinds. They need type, and only those of the requested kind's list apply;
// name is not taken, since q is the search text. With none of them set, it
// returns refined false. A parameter counts as set when it has a non-blank
// value, as the lists read them.
func (handler *SearchHandler) parseListQuery(c *gin.Context, kinds []searchKind) (kindListQuery, bool, bool) {
	if queryParamSet(c, "name") {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "name is not supported; q is the search text")
		return kindListQuery{}, false, false
	}
	refined := false
	for _, kind := range handler.kinds {
		for _, param := range kind.params {
			if !queryParamSet(c, param) {
				continue
			}
			if len(kinds) != 1 {
				response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", param+" requires type")
				return kindListQuery{}, false, false
			}
			if !slices.Contains(kinds[0].params, param) {
				response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", param+" does not apply to type "+kinds[0].name)
				return kindListQuery{}, false, false
			}
			refined = true
		}
	}
	if !refined {
		return kindListQuery{}, false, true
	}
	listQuery, ok := kinds[0].parseListQuery(c)
	return listQuery, true, ok
}

// queryParamSet reports whether any of the request's values of param is not
// blank.
func queryParamSet(c *gin.Context, param string) bool {
	for _, value := range c.QueryArray(param) {
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

func parseSearchPage(c *gin.Context) (int, int, bool) {
	page := 1
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "page must be a positive integer")
			return 0, 0, false
		}
		page = parsed
	}
	pageSize := defaultSearchPageSize
	if raw := strings.TrimSpace(c.Query("page_size")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 || parsed > maxSearchPageSize {
			response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "page_size must be an integer from 1 to "+strconv.Itoa(maxSearchPageSize))
			return 0, 0, false
		}
		pageSize = parsed
	}
	return page, pageSize, true
}

// errSearchStatus marks a failed sync status or readiness read.
var errSearchStatus = errors.New("search: read sync status")

// searchData is what a search reads before matching: whether region is ready
// for each kind, the successfully synced regions, and each kind's list
// projection (in the order of kinds) per region.
type searchData struct {
	ready         []bool
	syncedRegions []string
	projections   map[string][]*masterdata.Projection
}

// loadSearchData reads, a bounded number at once and in one round, the
// successfully synced regions, whether region is ready for each kind, and the
// kinds' search projections of region and of every configured region. A
// successfully synced region that is not configured is read after.
func (handler *SearchHandler) loadSearchData(ctx context.Context, region string, kinds []searchKind) (searchData, error) {
	data := searchData{ready: make([]bool, len(kinds)), projections: map[string][]*masterdata.Projection{}}
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(searchReadConcurrency)
	group.Go(func() error {
		regions, err := handler.masterDataSync.SuccessfulSyncRegions(groupCtx)
		if err != nil {
			return fmt.Errorf("%w: %w", errSearchStatus, err)
		}
		data.syncedRegions = regions
		return nil
	})
	for position, kind := range kinds {
		group.Go(func() error {
			ready, err := shared.RegionReadyForEntity(groupCtx, handler.masterDataSync, region, kind.name)
			if err != nil {
				return fmt.Errorf("%w: %w", errSearchStatus, err)
			}
			data.ready[position] = ready
			return nil
		})
	}
	handler.loadProjections(groupCtx, group, data.projections, matchRegions(region, handler.masterDataSync.ConfiguredRegions()), kinds)
	if err := group.Wait(); err != nil {
		return data, err
	}

	var missing []string
	for _, synced := range data.syncedRegions {
		if _, loaded := data.projections[synced]; !loaded {
			missing = append(missing, synced)
		}
	}
	if len(missing) == 0 {
		return data, nil
	}
	group, groupCtx = errgroup.WithContext(ctx)
	group.SetLimit(searchReadConcurrency)
	handler.loadProjections(groupCtx, group, data.projections, missing, kinds)
	return data, group.Wait()
}

// loadProjections starts reading each kind's search projection of regions on
// group into projections, indexed by region, then kind.
func (handler *SearchHandler) loadProjections(ctx context.Context, group *errgroup.Group, projections map[string][]*masterdata.Projection, regions []string, kinds []searchKind) {
	for _, region := range regions {
		byKind := make([]*masterdata.Projection, len(kinds))
		projections[region] = byKind
		for position, kind := range kinds {
			group.Go(func() error {
				projection, err := handler.masterDataSync.LoadProjection(ctx, region, masterdata.SearchProjection(kind.name))
				byKind[position] = projection
				return err
			})
		}
	}
}

// matchRegions returns region and the other regions, region first.
func matchRegions(region string, others []string) []string {
	regions := []string{region}
	for _, other := range others {
		if other != region {
			regions = append(regions, other)
		}
	}
	return regions
}

// searchKind answers one kind: its records in region whose names match query
// in any of projections (region's own first), without spoilers unless
// includeSpoilers, newest first, one page of them as list items.
func (handler *SearchHandler) searchKind(ctx context.Context, kind searchKind, region string, syncedRegions []string, projections []*masterdata.Projection, query string, page, pageSize int, includeSpoilers bool) (gin.H, error) {
	rows := matchingRows(projections, kind.nameFields, query)
	if !includeSpoilers {
		rows = shared.FilterSpoilerItemsContext(ctx, rows, time.Now().UTC())
	}
	sortNewestFirst(rows, kind.orderField)
	pagedRows, pagination := shared.PaginateItems(rows, page, pageSize)
	items, err := handler.buildItems(ctx, kind, region, syncedRegions, pagedRows, includeSpoilers)
	if err != nil {
		return nil, err
	}
	return gin.H{"items": items, "pagination": pagination}, nil
}

// searchRefined answers a search of one kind with its list's filters and
// sort: the region's records whose names match query in any of projections,
// read as the list reads them, then filtered and sorted by the list's own
// code (newest first without sort_by), one page of them as list items.
func (handler *SearchHandler) searchRefined(c *gin.Context, kind searchKind, listQuery kindListQuery, region string, syncedRegions []string, projections []*masterdata.Projection, query string, page, pageSize int, includeSpoilers bool) {
	ctx := c.Request.Context()
	rows := matchingRows(projections, kind.nameFields, query)
	if !includeSpoilers {
		rows = shared.FilterSpoilerItemsContext(ctx, rows, time.Now().UTC())
	}
	ids := make([]string, len(rows))
	for position, row := range rows {
		ids[position] = masterdata.RecordID(row)
	}
	records := []map[string]any{}
	if len(ids) > 0 {
		var err error
		if records, err = kind.listRecords(ctx, region, ids); err != nil {
			response.Error(c, http.StatusInternalServerError, "SEARCH_QUERY_ERROR", "failed to search")
			return
		}
	}
	records, ok := listQuery.apply(c, region, syncedRegions, records)
	if !ok {
		return
	}
	if !listQuery.sorted {
		sortNewestFirst(records, kind.orderField)
	}
	pagedRecords, pagination := shared.PaginateItems(records, page, pageSize)
	items, err := listQuery.build(ctx, region, syncedRegions, pagedRecords, includeSpoilers)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "SEARCH_QUERY_ERROR", "failed to search")
		return
	}
	response.JSON(c, http.StatusOK, gin.H{kind.name: gin.H{"items": items, "pagination": pagination}})
}

// matchingRows returns the rows of the first projection, region's own, whose
// record ID has a name field containing query in any of projections. The
// projections are matched concurrently.
func matchingRows(projections []*masterdata.Projection, fields []string, query string) []map[string]any {
	queryRunes := []rune(query)
	matchedByProjection := make([][]string, len(projections))
	var group sync.WaitGroup
	for position, projection := range projections {
		group.Go(func() {
			matchedByProjection[position] = matchingKeys(projection, fields, query, queryRunes)
		})
	}
	group.Wait()

	matched := map[string]struct{}{}
	for _, keys := range matchedByProjection {
		for _, key := range keys {
			matched[key] = struct{}{}
		}
	}
	own := projections[0]
	rows := make([]map[string]any, 0, len(matched))
	for row, key := range own.Keys {
		if _, ok := matched[key]; ok {
			rows = append(rows, own.Row(row))
		}
	}
	return rows
}

// matchingKeys returns the keys of projection's rows with a name field
// containing query, which queryRunes holds as runes.
func matchingKeys(projection *masterdata.Projection, fields []string, query string, queryRunes []rune) []string {
	var keys []string
	for row, key := range projection.Keys {
		for _, field := range fields {
			if nameMatches(projection, field, row, query, queryRunes) {
				keys = append(keys, key)
				break
			}
		}
	}
	return keys
}

// nameMatches reports whether a row's field, normalized with
// shared.NormalizeComparableText, contains query. String columns are compared
// in place, without building the normalized text.
func nameMatches(projection *masterdata.Projection, field string, row int, query string, queryRunes []rune) bool {
	column := projection.Columns[field]
	if column != nil && column.Kind == masterdata.ColumnString {
		return (column.Missing == nil || !column.Missing[row]) && containsLowered(column.Strings[row], queryRunes)
	}
	value, ok := projection.Value(field, row)
	return ok && strings.Contains(shared.NormalizeComparableText(value), query)
}

// containsLowered reports whether strings.ToLower(value) contains query, a
// non-empty lowercased and trimmed text given as runes, as
// strings.Contains(shared.NormalizeComparableText(value), query) does: the
// trim cannot change the result, since query neither starts nor ends with
// space. strings.ToLower maps each rune (an invalid byte as utf8.RuneError)
// with unicode.ToLower, so comparing rune by rune matches it without
// allocating.
func containsLowered(value string, query []rune) bool {
	for start := 0; start < len(value); {
		if lowerHasPrefix(value[start:], query) {
			return true
		}
		_, width := utf8.DecodeRuneInString(value[start:])
		start += width
	}
	return false
}

// lowerHasPrefix reports whether strings.ToLower(value) starts with query.
func lowerHasPrefix(value string, query []rune) bool {
	for _, want := range query {
		if value == "" {
			return false
		}
		got, width := utf8.DecodeRuneInString(value)
		if unicode.ToLower(got) != want {
			return false
		}
		value = value[width:]
	}
	return true
}

// sortNewestFirst orders rows by field descending, rows without it last, and
// ties by id descending.
func sortNewestFirst(rows []map[string]any, field string) {
	slices.SortStableFunc(rows, func(left, right map[string]any) int {
		leftValue, leftOK := left[field]
		rightValue, rightOK := right[field]
		switch {
		case leftOK && rightOK:
			if comparison := shared.CompareSortableValues(rightValue, leftValue); comparison != 0 {
				return comparison
			}
		case leftOK:
			return -1
		case rightOK:
			return 1
		}
		return shared.CompareSortableValues(right["id"], left["id"])
	})
}

// buildItems builds a page of kind's list items for region from the page's
// full records, read in one batch.
func (handler *SearchHandler) buildItems(ctx context.Context, kind searchKind, region string, syncedRegions []string, rows []map[string]any, includeSpoilers bool) ([]map[string]any, error) {
	records := []map[string]any{}
	if len(rows) > 0 {
		ids := make([]string, len(rows))
		for position, row := range rows {
			ids[position] = masterdata.RecordID(row)
		}
		var err error
		if records, err = handler.recordsByID(kind.name)(ctx, region, ids); err != nil {
			return nil, err
		}
	}
	return kind.build(ctx, region, syncedRegions, records, includeSpoilers)
}

// recordsByID returns a reader of entity's full records of a region by ID,
// in one batch, in the order of the IDs; IDs without a record are left out.
func (handler *SearchHandler) recordsByID(entity string) func(ctx context.Context, region string, ids []string) ([]map[string]any, error) {
	return func(ctx context.Context, region string, ids []string) ([]map[string]any, error) {
		fetched, err := handler.masterDataSync.GetByIDs(ctx, region, entity, ids)
		if err != nil {
			return nil, err
		}
		records := make([]map[string]any, 0, len(fetched))
		for _, record := range fetched {
			if record != nil {
				records = append(records, record)
			}
		}
		return records, nil
	}
}
