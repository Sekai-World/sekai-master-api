package gachas

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/transport/http/cachehint"
	"sekai-master-api/internal/transport/http/handlers/testutil"
	"sekai-master-api/internal/usecase"
)

type fakeGachaHandlerCache struct {
	byID             map[string]map[string]map[string]map[string]any
	listByEntity     map[string]map[string][]map[string]any
	hasRecords       map[string]map[string]bool
	listAllCalls     []string
	listByPageCalls  int
	getByIDCalls     []gachaGetByIDCall
	listAllErr       error
	getByIDErr       error
	getByIDErrEntity string
}

type gachaGetByIDCall struct {
	region string
	entity string
	id     string
}

type fakeGachaHandlerStatusStore struct {
	statuses []masterdata.SyncStatus
}

func newReadyGachaHandler(cache *fakeGachaHandlerCache) *GachaHandler {
	statusStore := &fakeGachaHandlerStatusStore{
		statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}},
	}
	syncUsecase := usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1)
	return NewGachaHandler(syncUsecase)
}

func newGachaTestRouter(handler *GachaHandler) *gin.Engine {
	router := gin.New()
	router.GET("/api/v1/gachas/:region/:id/rate-choice-wishes", handler.RateChoiceWishesByID)
	router.GET("/api/v1/gachas/:region/list", handler.List)
	router.GET("/api/v1/gachas/:region/:id", handler.ByID)
	return router
}

func newGachaListTestCache(records []map[string]any) *fakeGachaHandlerCache {
	return &fakeGachaHandlerCache{
		listByEntity: map[string]map[string][]map[string]any{
			"jp": {"gachas": records},
		},
		hasRecords: map[string]map[string]bool{
			"jp": {"gachas": true},
		},
	}
}

func serveGachaRequest(router http.Handler, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	return resp
}

func serveGachaListRequest(cache *fakeGachaHandlerCache, path string) *httptest.ResponseRecorder {
	return serveGachaRequest(newGachaTestRouter(newReadyGachaHandler(cache)), path)
}

func assertGachaStatus(t *testing.T, response *httptest.ResponseRecorder, expected int) {
	t.Helper()
	if response.Code != expected {
		t.Fatalf("expected status %d, got %d: %s", expected, response.Code, response.Body.String())
	}
}

type gachaListTestResponse struct {
	Items      []map[string]any `json:"items"`
	Pagination struct {
		Page       int  `json:"page"`
		PageSize   int  `json:"page_size"`
		Total      int  `json:"total"`
		TotalPages int  `json:"total_pages"`
		HasNext    bool `json:"has_next"`
	} `json:"pagination"`
}

func decodeGachaListResponse(t *testing.T, response *httptest.ResponseRecorder) gachaListTestResponse {
	t.Helper()
	var body gachaListTestResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	return body
}

type gachaErrorTestResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func decodeGachaErrorResponse(t *testing.T, response *httptest.ResponseRecorder) gachaErrorTestResponse {
	t.Helper()
	var body gachaErrorTestResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	return body
}

func (store *fakeGachaHandlerStatusStore) Save(_ context.Context, _ masterdata.SyncStatus) error {
	return nil
}

func (store *fakeGachaHandlerStatusStore) List(_ context.Context) ([]masterdata.SyncStatus, error) {
	return store.statuses, nil
}

func (cache *fakeGachaHandlerCache) StoreRegion(_ context.Context, _ string, _ map[string]any) error {
	return nil
}

func (cache *fakeGachaHandlerCache) GetByID(_ context.Context, region string, entity string, id string) (map[string]any, bool, error) {
	cache.getByIDCalls = append(cache.getByIDCalls, gachaGetByIDCall{
		region: strings.ToLower(strings.TrimSpace(region)),
		entity: strings.ToLower(strings.TrimSpace(entity)),
		id:     id,
	})
	if cache.getByIDErr != nil && (cache.getByIDErrEntity == "" || cache.getByIDErrEntity == strings.ToLower(strings.TrimSpace(entity))) {
		return nil, false, cache.getByIDErr
	}
	regionData, ok := cache.byID[strings.ToLower(strings.TrimSpace(region))]
	if !ok {
		return nil, false, nil
	}
	entityData, ok := regionData[strings.ToLower(strings.TrimSpace(entity))]
	if !ok {
		return nil, false, nil
	}
	record, ok := entityData[id]
	if !ok {
		return nil, false, nil
	}
	return record, true, nil
}

func (cache *fakeGachaHandlerCache) ListAll(_ context.Context, region string, entity string) ([]map[string]any, error) {
	cache.listAllCalls = append(cache.listAllCalls, strings.ToLower(strings.TrimSpace(entity)))
	if cache.listAllErr != nil {
		return nil, cache.listAllErr
	}
	regionData, ok := cache.listByEntity[strings.ToLower(strings.TrimSpace(region))]
	if !ok {
		return []map[string]any{}, nil
	}
	return copyGachaTestItems(regionData[strings.ToLower(strings.TrimSpace(entity))]), nil
}

func (cache *fakeGachaHandlerCache) ListByPage(ctx context.Context, region string, entity string, page int, pageSize int) ([]map[string]any, int, error) {
	cache.listByPageCalls++
	records, err := cache.ListAll(ctx, region, entity)
	if err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	if start >= len(records) {
		return []map[string]any{}, len(records), nil
	}
	end := start + pageSize
	if end > len(records) {
		end = len(records)
	}
	return records[start:end], len(records), nil
}

func (cache *fakeGachaHandlerCache) HasEntityRecords(_ context.Context, region string, entity string) (bool, error) {
	if cache.hasRecords == nil {
		return false, nil
	}
	return cache.hasRecords[strings.ToLower(strings.TrimSpace(region))][strings.ToLower(strings.TrimSpace(entity))], nil
}

func copyGachaTestItems(source []map[string]any) []map[string]any {
	items := make([]map[string]any, 0, len(source))
	for _, item := range source {
		copied := make(map[string]any, len(item))
		for key, value := range item {
			copied[key] = value
		}
		items = append(items, copied)
	}
	return items
}

func TestGachaRecordEndpointsUsePersistedEntityRecords(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeGachaHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"gachas": {
					"10": {"id": 10, "name": "First Gacha", "gachaType": "normal"},
				},
			},
		},
		listByEntity: map[string]map[string][]map[string]any{
			"jp": {
				"gachas": {
					{"id": 10, "name": "First Gacha", "gachaType": "normal"},
				},
			},
		},
		hasRecords: map[string]map[string]bool{
			"jp": {"gachas": true},
		},
	}

	handler := newReadyGachaHandler(cache)
	router := newGachaTestRouter(handler)

	testCases := []struct {
		name string
		path string
	}{
		{name: "by id", path: "/api/v1/gachas/jp/10"},
		{name: "list", path: "/api/v1/gachas/jp/list?page=1&page_size=20"},
		{name: "rate choice wishes", path: "/api/v1/gachas/jp/10/rate-choice-wishes"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assertGachaStatus(t, serveGachaRequest(router, testCase.path), http.StatusOK)
		})
	}
}

func TestGachaListOngoingFiltersBeforeSortingAndPagination(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	cache := newGachaListTestCache([]map[string]any{
		{"id": 9, "startAt": now.Add(-4 * time.Hour).UnixMilli(), "endAt": now.Add(-2 * time.Hour).UnixMilli()},
		{"id": 4, "startAt": now.Add(-3 * time.Hour).UnixMilli(), "endAt": now.Add(3 * time.Hour).UnixMilli()},
		{"id": 3, "startAt": now.Add(-2 * time.Hour).UnixMilli(), "endAt": now.Add(2 * time.Hour).UnixMilli()},
		{"id": 8, "startAt": now.Add(time.Hour).UnixMilli(), "endAt": now.Add(2 * time.Hour).UnixMilli()},
	})

	resp := serveGachaListRequest(
		cache,
		"/api/v1/gachas/jp/list?ongoing=true&page=2&page_size=1&sort_by=startAt&sort_order=asc",
	)
	assertGachaStatus(t, resp, http.StatusOK)
	body := decodeGachaListResponse(t, resp)
	if len(body.Items) != 1 || body.Items[0]["id"] != float64(3) {
		t.Fatalf("expected page 2 to contain ongoing gacha id 3, got %v", body.Items)
	}
	if body.Pagination.Page != 2 || body.Pagination.PageSize != 1 || body.Pagination.Total != 2 ||
		body.Pagination.TotalPages != 2 || body.Pagination.HasNext {
		t.Fatalf("unexpected pagination: %+v", body.Pagination)
	}
	if cache.listByPageCalls != 0 {
		t.Fatalf("expected ongoing query to use the full list before pagination, got %d ListByPage calls", cache.listByPageCalls)
	}
	if len(cache.listAllCalls) != 1 || cache.listAllCalls[0] != "gachas" {
		t.Fatalf("expected one gacha ListAll call, got %v", cache.listAllCalls)
	}
}

func TestGachaListWithoutOngoingPreservesExistingPagination(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cache := newGachaListTestCache([]map[string]any{
		{"id": 1},
		{"id": 2},
		{"id": 3},
	})

	resp := serveGachaListRequest(cache, "/api/v1/gachas/jp/list?spoiler=true&page=1&page_size=2")
	assertGachaStatus(t, resp, http.StatusOK)
	body := decodeGachaListResponse(t, resp)
	if len(body.Items) != 2 || body.Items[0]["id"] != float64(1) || body.Items[1]["id"] != float64(2) {
		t.Fatalf("expected the first two unfiltered gachas, got %v", body.Items)
	}
	if body.Pagination.Total != 3 {
		t.Fatalf("expected unfiltered total 3, got %d", body.Pagination.Total)
	}
	if cache.listByPageCalls != 1 {
		t.Fatalf("expected the default query to use ListByPage, got %d calls", cache.listByPageCalls)
	}
}

func TestGachaListRejectsInvalidOngoing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cache := newGachaListTestCache(nil)

	resp := serveGachaListRequest(cache, "/api/v1/gachas/jp/list?ongoing=maybe")
	assertGachaStatus(t, resp, http.StatusBadRequest)
	body := decodeGachaErrorResponse(t, resp)
	if body.Error.Code != "INVALID_REQUEST" || body.Error.Message != "ongoing must be a boolean" {
		t.Fatalf("unexpected error response: %+v", body.Error)
	}
	if len(cache.listAllCalls) != 0 || cache.listByPageCalls != 0 {
		t.Fatalf("expected invalid ongoing query not to list records, got ListAll=%v ListByPage=%d", cache.listAllCalls, cache.listByPageCalls)
	}
}

func TestFilterOngoingGachasIncludesBothTimeBoundaries(t *testing.T) {
	now := time.UnixMilli(1_700_000_000_000).UTC()
	filtered := filterOngoingGachas(context.Background(), []map[string]any{
		{"id": 1, "startAt": now.UnixMilli(), "endAt": now.Add(time.Hour).UnixMilli()},
		{"id": 2, "startAt": now.Add(-time.Hour).UnixMilli(), "endAt": now.UnixMilli()},
		{"id": 3, "startAt": now.Add(time.Millisecond).UnixMilli(), "endAt": now.Add(time.Hour).UnixMilli()},
		{"id": 4, "startAt": now.Add(-time.Hour).UnixMilli(), "endAt": now.Add(-time.Millisecond).UnixMilli()},
		{"id": 5, "startAt": "invalid", "endAt": now.Add(time.Hour).UnixMilli()},
		{"id": 6, "startAt": now.Add(-time.Hour).UnixMilli()},
	}, now)

	if len(filtered) != 2 || filtered[0]["id"] != 1 || filtered[1]["id"] != 2 {
		t.Fatalf("expected boundary-inclusive ongoing ids [1 2], got %v", filtered)
	}
}

func TestFilterOngoingGachasReportsTheNextChange(t *testing.T) {
	now := time.UnixMilli(1_700_000_000_000).UTC()
	records := []map[string]any{
		{"id": 1, "startAt": now.Add(-time.Hour).UnixMilli(), "endAt": now.Add(3 * time.Hour).UnixMilli()},
		{"id": 2, "startAt": now.Add(2 * time.Hour).UnixMilli(), "endAt": now.Add(5 * time.Hour).UnixMilli()},
		{"id": 3, "startAt": now.Add(-5 * time.Hour).UnixMilli(), "endAt": now.Add(-time.Hour).UnixMilli()},
	}
	for _, tt := range []struct {
		name string
		drop int
		want time.Time
	}{
		{name: "an upcoming gacha starts first", want: now.Add(2 * time.Hour)},
		{name: "an ongoing gacha ends first", drop: 1, want: now.Add(3*time.Hour + time.Millisecond)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			input := append([]map[string]any(nil), records...)
			if tt.drop > 0 {
				input = append(input[:tt.drop], input[tt.drop+1:]...)
			}
			ctx, hint := cachehint.WithHint(context.Background())
			filterOngoingGachas(ctx, input, now)
			if until, ok := hint.Until(); !ok || !until.Equal(tt.want) {
				t.Fatalf("reported %v %t, want %v", until, ok, tt.want)
			}
		})
	}
}

func TestGachaListReportsWhenItsAnswerChanges(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	startAt := now.Add(2 * time.Hour).Truncate(time.Millisecond)
	endAt := now.Add(time.Hour).Truncate(time.Millisecond)
	cache := &fakeGachaHandlerCache{listByEntity: map[string]map[string][]map[string]any{"jp": {"gachas": {
		{"id": 1, "gachaType": "ceil", "name": "ongoing", "assetbundleName": "a", "startAt": now.Add(-time.Hour).UnixMilli(), "endAt": endAt.UnixMilli()},
		{"id": 2, "gachaType": "ceil", "name": "upcoming", "assetbundleName": "b", "startAt": startAt.UnixMilli(), "endAt": startAt.Add(time.Hour).UnixMilli()},
	}}}, hasRecords: map[string]map[string]bool{"jp": {"gachas": true}}}
	for _, tt := range []struct {
		query string
		want  time.Time
	}{
		// The upcoming gacha is a spoiler until it starts.
		{query: "", want: startAt},
		// With spoilers shown, only the ongoing filter bounds the answer.
		{query: "?spoiler=true&ongoing=true", want: endAt.Add(time.Millisecond)},
	} {
		var hint *cachehint.Hint
		router := gin.New()
		router.GET("/api/v1/gachas/:region/list", func(c *gin.Context) {
			ctx, captured := cachehint.WithHint(c.Request.Context())
			c.Request = c.Request.WithContext(ctx)
			hint = captured
			c.Next()
		}, newReadyGachaHandler(cache).List)

		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/gachas/jp/list"+tt.query, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%q: status %d: %s", tt.query, response.Code, response.Body.String())
		}
		if until, ok := hint.Until(); !ok || !until.Equal(tt.want) {
			t.Fatalf("%q: reported %v %t, want %v", tt.query, until, ok, tt.want)
		}
	}
}

func TestGachaDetailEnrichesTicketBehaviorsAndDeduplicatesLookups(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeGachaHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"gachas": {
					"100": {
						"id": 100,
						"gachaBehaviors": []any{
							map[string]any{"id": 1, "costResourceType": "gacha_ticket", "costResourceId": json.Number("007")},
							map[string]any{"id": 2, "costResourceType": "gacha_ticket", "costResourceId": " 7 "},
							map[string]any{"id": 3, "costResourceType": "jewel", "costResourceId": 7},
						},
					},
				},
				"gachatickets": {
					"7": {"id": 7, "assetbundleName": "gacha_ticket_007"},
				},
			},
		},
		hasRecords: map[string]map[string]bool{
			"jp": {"gachas": true},
		},
	}

	handler := newReadyGachaHandler(cache)
	result, err := handler.buildGachaDetail(context.Background(), "jp", cache.byID["jp"]["gachas"]["100"])
	if err != nil {
		t.Fatalf("build gacha detail: %v", err)
	}

	behaviors, ok := result["gachaBehaviors"].([]map[string]any)
	if !ok {
		t.Fatalf("expected projected gacha behaviors, got %T", result["gachaBehaviors"])
	}
	if len(behaviors) != 3 {
		t.Fatalf("expected 3 behaviors, got %d", len(behaviors))
	}
	for _, index := range []int{0, 1} {
		if behaviors[index]["costResourceAssetbundleName"] != "gacha_ticket_007" {
			t.Fatalf("expected behavior %d ticket asset bundle, got %v", index, behaviors[index]["costResourceAssetbundleName"])
		}
	}
	if _, found := behaviors[2]["costResourceAssetbundleName"]; found {
		t.Fatal("did not expect ticket asset bundle for non-ticket behavior")
	}

	var ticketLookups []gachaGetByIDCall
	for _, call := range cache.getByIDCalls {
		if call.entity == "gachatickets" {
			ticketLookups = append(ticketLookups, call)
		}
	}
	if len(ticketLookups) != 1 || ticketLookups[0].id != "7" {
		t.Fatalf("expected one normalized ticket lookup for id 7, got %+v", ticketLookups)
	}
}

func TestNormalizeGachaTicketID(t *testing.T) {
	testCases := []struct {
		name  string
		value any
		want  string
	}{
		{name: "trimmed leading zeros", value: " 0007 ", want: "7"},
		{name: "large string preserves exact value", value: "9007199254740993", want: "9007199254740993"},
		{name: "large json number preserves exact value", value: json.Number("9007199254740993"), want: "9007199254740993"},
		{name: "exact integer", value: int64(7), want: "7"},
		{name: "exact integral float", value: float64(7), want: "7"},
		{name: "exact large integral float", value: float64(9007199254740992), want: "9007199254740992"},
		{name: "negative string", value: "-7", want: ""},
		{name: "negative numeric", value: int64(-7), want: ""},
		{name: "fractional string", value: "7.0", want: ""},
		{name: "fractional numeric", value: float64(7.5), want: ""},
		{name: "exponent string", value: "7e0", want: ""},
		{name: "exponent json number", value: json.Number("7e0"), want: ""},
		{name: "malformed string", value: "ticket-7", want: ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := normalizeGachaTicketID(testCase.value); got != testCase.want {
				t.Fatalf("normalizeGachaTicketID(%v) = %q, want %q", testCase.value, got, testCase.want)
			}
		})
	}
}

func TestGachaDetailOmitsMissingOrMalformedTicketMetadata(t *testing.T) {
	cache := &fakeGachaHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"gachatickets": {
					"7": {"id": 7},
				},
			},
		},
	}
	handler := newReadyGachaHandler(cache)
	record := map[string]any{
		"gachaBehaviors": []any{
			map[string]any{"id": 1, "costResourceType": "gacha_ticket", "costResourceId": 7},
			map[string]any{"id": 2, "costResourceType": "gacha_ticket", "costResourceId": map[string]any{"id": 7}},
			map[string]any{"id": 3, "costResourceType": "gacha_ticket", "costResourceId": 8},
			map[string]any{"id": 4, "costResourceType": "gacha_ticket", "costResourceId": " 008 "},
		},
	}

	result, err := handler.buildGachaDetail(context.Background(), "jp", record)
	if err != nil {
		t.Fatalf("build gacha detail: %v", err)
	}
	behaviors := result["gachaBehaviors"].([]map[string]any)
	for index, behavior := range behaviors {
		if _, found := behavior["costResourceAssetbundleName"]; found {
			t.Fatalf("did not expect ticket asset bundle for behavior %d: %v", index, behavior)
		}
	}
	if len(cache.getByIDCalls) != 2 {
		t.Fatalf("expected valid and missing ticket lookups only once each, got %+v", cache.getByIDCalls)
	}
	if cache.getByIDCalls[0].id != "7" || cache.getByIDCalls[1].id != "8" {
		t.Fatalf("expected normalized ticket lookups for ids 7 and 8, got %+v", cache.getByIDCalls)
	}
}

func TestGachaDetailOnlyCopiesNonEmptyStringTicketAssetbundleName(t *testing.T) {
	cache := &fakeGachaHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"gachatickets": {
					"7": {"assetbundleName": 123},
					"8": {"assetbundleName": "  ticket_008  "},
					"9": {"assetbundleName": "   "},
				},
			},
		},
	}
	handler := newReadyGachaHandler(cache)
	record := map[string]any{
		"gachaBehaviors": []any{
			map[string]any{"id": 1, "costResourceType": "gacha_ticket", "costResourceId": 7},
			map[string]any{"id": 2, "costResourceType": "gacha_ticket", "costResourceId": 8},
			map[string]any{"id": 3, "costResourceType": "gacha_ticket", "costResourceId": 9},
		},
	}

	result, err := handler.buildGachaDetail(context.Background(), "jp", record)
	if err != nil {
		t.Fatalf("build gacha detail: %v", err)
	}
	behaviors := result["gachaBehaviors"].([]map[string]any)
	if _, found := behaviors[0]["costResourceAssetbundleName"]; found {
		t.Fatalf("did not expect non-string asset bundle name: %v", behaviors[0])
	}
	if behaviors[1]["costResourceAssetbundleName"] != "ticket_008" {
		t.Fatalf("expected trimmed asset bundle name, got %v", behaviors[1]["costResourceAssetbundleName"])
	}
	if _, found := behaviors[2]["costResourceAssetbundleName"]; found {
		t.Fatalf("did not expect empty asset bundle name: %v", behaviors[2])
	}
}

func TestGachaDetailPropagatesTicketLookupError(t *testing.T) {
	cache := &fakeGachaHandlerCache{getByIDErr: errors.New("store unavailable")}
	handler := newReadyGachaHandler(cache)
	record := map[string]any{
		"gachaBehaviors": []any{
			map[string]any{"costResourceType": "gacha_ticket", "costResourceId": 7},
		},
	}

	if _, err := handler.buildGachaDetail(context.Background(), "jp", record); err == nil {
		t.Fatal("expected ticket lookup error")
	}
}

func TestGachaDetailEndpointReturnsQueryErrorWhenTicketLookupFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cache := &fakeGachaHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"gachas": {
					"100": {
						"id": 100,
						"gachaBehaviors": []any{
							map[string]any{"costResourceType": "gacha_ticket", "costResourceId": 7},
						},
					},
				},
			},
		},
		hasRecords: map[string]map[string]bool{
			"jp": {"gachas": true},
		},
		getByIDErr:       errors.New("store unavailable"),
		getByIDErrEntity: "gachatickets",
	}

	handler := newReadyGachaHandler(cache)
	router := gin.New()
	router.GET("/api/v1/gachas/:region/:id", handler.ByID)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/gachas/jp/100", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d: %s", resp.Code, resp.Body.String())
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body.Error.Code != "GACHA_QUERY_ERROR" {
		t.Fatalf("expected GACHA_QUERY_ERROR, got %q", body.Error.Code)
	}
}

func TestGachaRecordEndpointsPreserveNotReadyResponseContract(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeGachaHandlerCache{
		hasRecords: map[string]map[string]bool{
			"jp": {"gachas": false},
		},
	}
	statusStore := &fakeGachaHandlerStatusStore{
		statuses: []masterdata.SyncStatus{},
	}
	syncUsecase := usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1)
	handler := NewGachaHandler(syncUsecase)
	router := newGachaTestRouter(handler)

	testCases := []struct {
		name string
		path string
	}{
		{name: "by id", path: "/api/v1/gachas/jp/10"},
		{name: "list", path: "/api/v1/gachas/jp/list?page=1&page_size=20"},
		{name: "rate choice wishes", path: "/api/v1/gachas/jp/10/rate-choice-wishes"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			resp := serveGachaRequest(router, testCase.path)
			assertGachaStatus(t, resp, http.StatusServiceUnavailable)
			body := decodeGachaErrorResponse(t, resp)
			if body.Error.Code != "REGION_NOT_READY" {
				t.Fatalf("expected REGION_NOT_READY, got %q", body.Error.Code)
			}
			if body.Error.Message != "master data for this region is not available" {
				t.Fatalf("unexpected error message: %q", body.Error.Message)
			}
		})
	}
}

func TestGachaAvailabilityEndpointUsesPersistedEntityRecords(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeGachaHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"gachas": {
					"10": {"id": 10, "name": "First Gacha"},
				},
			},
		},
		hasRecords: map[string]map[string]bool{
			"jp": {"gachas": true},
		},
	}

	handler := newReadyGachaHandler(cache)
	router := gin.New()
	router.GET("/api/v1/gachas/regions/:id/availability", handler.AvailableRegionsByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/gachas/regions/10/availability", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	testutil.AssertRegionAvailabilityResponse(t, resp, []string{"jp"})
}

func TestRateChoiceWishesEndpointFiltersProjectsAndSortsPersistedRecords(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeGachaHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"gachas": {
					"100": {
						"id":                         json.Number("100"),
						"rateChoiceGachaWishGroupId": json.Number("42"),
					},
				},
			},
		},
		listByEntity: map[string]map[string][]map[string]any{
			"jp": {
				"gachas": {
					{"id": 10, "name": "First Gacha", "gachaType": "normal"},
				},
				"ratechoicegachawishes": {
					{"id": float64(10), "groupId": float64(42), "lotteryType": "ten", "selectCount": float64(2), "seq": float64(2)},
					{"id": json.Number("2"), "groupId": int64(42), "lotteryType": "two", "selectCount": json.Number("1"), "seq": json.Number("1")},
					{"id": int(3), "groupId": uint64(42), "lotteryType": "three", "selectCount": int(4), "seq": int(1)},
					{"id": int(1), "groupId": int(7), "lotteryType": "excluded", "selectCount": int(9), "seq": int(0)},
				},
			},
		},
		hasRecords: map[string]map[string]bool{
			"jp": {"gachas": true},
		},
	}

	handler := newReadyGachaHandler(cache)
	router := gin.New()
	router.GET("/api/v1/gachas/:region/:id/rate-choice-wishes", handler.RateChoiceWishesByID)
	router.GET("/api/v1/gachas/:region/:id", handler.ByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/gachas/jp/100/rate-choice-wishes", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body struct {
		GachaID                    any              `json:"gachaId"`
		RateChoiceGachaWishGroupID any              `json:"rateChoiceGachaWishGroupId"`
		Items                      []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body.GachaID != float64(100) {
		t.Fatalf("expected gachaId 100, got %v", body.GachaID)
	}
	if body.RateChoiceGachaWishGroupID != float64(42) {
		t.Fatalf("expected rateChoiceGachaWishGroupId 42, got %v", body.RateChoiceGachaWishGroupID)
	}
	if len(body.Items) != 3 {
		t.Fatalf("expected 3 matching wishes, got %d", len(body.Items))
	}

	for index, expectedID := range []float64{2, 3, 10} {
		if body.Items[index]["id"] != expectedID {
			t.Fatalf("expected item %d id %v, got %v", index, expectedID, body.Items[index]["id"])
		}
		if len(body.Items[index]) != 5 {
			t.Fatalf("expected projected item %d to contain 5 fields, got %v", index, body.Items[index])
		}
	}
	if body.Items[0]["lotteryType"] != "two" || body.Items[1]["lotteryType"] != "three" || body.Items[2]["lotteryType"] != "ten" {
		t.Fatalf("unexpected item order: %v", body.Items)
	}
}

func TestRateChoiceWishesEndpointReturnsEmptyItemsWhenGachaHasNoConfiguration(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeGachaHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"gachas": {
					"100": {"id": 100},
				},
			},
		},
		listByEntity: map[string]map[string][]map[string]any{
			"jp": {
				"ratechoicegachawishes": {
					{"id": 1, "groupId": 42},
				},
			},
		},
		hasRecords: map[string]map[string]bool{
			"jp": {"gachas": true},
		},
	}

	handler := newReadyGachaHandler(cache)
	router := gin.New()
	router.GET("/api/v1/gachas/:region/:id/rate-choice-wishes", handler.RateChoiceWishesByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/gachas/jp/100/rate-choice-wishes", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body struct {
		RateChoiceGachaWishGroupID any              `json:"rateChoiceGachaWishGroupId"`
		Items                      []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body.RateChoiceGachaWishGroupID != nil {
		t.Fatalf("expected null rateChoiceGachaWishGroupId, got %v", body.RateChoiceGachaWishGroupID)
	}
	if body.Items == nil || len(body.Items) != 0 {
		t.Fatalf("expected empty items array, got %v", body.Items)
	}
	if len(cache.listAllCalls) != 0 {
		t.Fatalf("expected no rate choice wish query without configuration, got %v", cache.listAllCalls)
	}
}

func TestRateChoiceWishesEndpointReturnsNotFoundWhenGachaIsMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeGachaHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {"gachas": {}},
		},
		hasRecords: map[string]map[string]bool{
			"jp": {"gachas": true},
		},
	}

	handler := newReadyGachaHandler(cache)
	router := gin.New()
	router.GET("/api/v1/gachas/:region/:id/rate-choice-wishes", handler.RateChoiceWishesByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/gachas/jp/100/rate-choice-wishes", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", resp.Code, resp.Body.String())
	}

	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body.Error.Code != "GACHA_NOT_FOUND" {
		t.Fatalf("expected GACHA_NOT_FOUND, got %q", body.Error.Code)
	}
}

func TestRateChoiceWishesEndpointReturnsQueryErrorWhenListAllFails(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeGachaHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"gachas": {
					"100": {"id": 100, "rateChoiceGachaWishGroupId": 42},
				},
			},
		},
		hasRecords: map[string]map[string]bool{
			"jp": {"gachas": true},
		},
		listAllErr: errors.New("store unavailable"),
	}

	handler := newReadyGachaHandler(cache)
	router := gin.New()
	router.GET("/api/v1/gachas/:region/:id/rate-choice-wishes", handler.RateChoiceWishesByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/gachas/jp/100/rate-choice-wishes", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d: %s", resp.Code, resp.Body.String())
	}

	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body.Error.Code != "GACHA_QUERY_ERROR" {
		t.Fatalf("expected GACHA_QUERY_ERROR, got %q", body.Error.Code)
	}
}

func TestRateChoiceWishesEndpointSkipsMalformedProjectedValues(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &fakeGachaHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {
				"gachas": {
					"100": {"id": 100, "rateChoiceGachaWishGroupId": "42"},
				},
			},
		},
		listByEntity: map[string]map[string][]map[string]any{
			"jp": {
				"ratechoicegachawishes": {
					{"id": "1", "groupId": 42.0, "lotteryType": "valid", "selectCount": "2", "seq": json.Number("1")},
					{"id": "2", "groupId": "42", "lotteryType": "missing-count", "seq": 2},
					{"id": "3", "groupId": "42", "lotteryType": "fractional-count", "selectCount": "2.5", "seq": 3},
					{"id": "4", "groupId": "42", "lotteryType": 99, "selectCount": 4, "seq": 4},
					{"id": "5", "groupId": "42", "lotteryType": "overflow-seq", "selectCount": 5, "seq": "999999999999999999999999999"},
				},
			},
		},
		hasRecords: map[string]map[string]bool{
			"jp": {"gachas": true},
		},
	}

	handler := newReadyGachaHandler(cache)
	router := gin.New()
	router.GET("/api/v1/gachas/:region/:id/rate-choice-wishes", handler.RateChoiceWishesByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/gachas/jp/100/rate-choice-wishes", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
	}

	var body struct {
		Items []struct {
			ID          any    `json:"id"`
			LotteryType string `json:"lotteryType"`
			SelectCount int    `json:"selectCount"`
			Seq         int    `json:"seq"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(body.Items) != 1 {
		t.Fatalf("expected one valid item, got %d: %s", len(body.Items), resp.Body.String())
	}
	if body.Items[0].ID != "1" || body.Items[0].LotteryType != "valid" || body.Items[0].SelectCount != 2 || body.Items[0].Seq != 1 {
		t.Fatalf("unexpected valid item: %+v", body.Items[0])
	}
}

// projectionGachaCache answers projection reads from the fake's lists without
// counting them as full-entity reads.
type projectionGachaCache struct {
	*fakeGachaHandlerCache
	projectionCalls []string
}

func (cache *projectionGachaCache) LoadProjection(_ context.Context, region string, entity string) (*masterdata.Projection, error) {
	cache.projectionCalls = append(cache.projectionCalls, entity)
	records := cache.listByEntity[region][entity]
	keys := make([]string, len(records))
	for position, record := range records {
		keys[position], _ = masterdata.CanonicalKeyPart(record["id"])
	}
	return masterdata.BuildProjection(entity, keys, records), nil
}

func TestGachaListReadsTheGachaProjection(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &projectionGachaCache{fakeGachaHandlerCache: newGachaListTestCache([]map[string]any{
		{"id": 1, "name": "first", "startAt": 1000, "gachaDetails": []any{map[string]any{"cardId": 1}}},
		{"id": 2, "name": "second", "startAt": 2000},
	})}
	statusStore := &fakeGachaHandlerStatusStore{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}}}
	router := newGachaTestRouter(NewGachaHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1)))

	ids := func(path string) []any {
		t.Helper()
		resp := serveGachaRequest(router, path)
		assertGachaStatus(t, resp, http.StatusOK)
		body := decodeGachaListResponse(t, resp)
		result := make([]any, 0, len(body.Items))
		for _, item := range body.Items {
			if _, leaked := item["gachaDetails"]; leaked {
				t.Fatalf("expected list items without detail fields, got %v", item)
			}
			result = append(result, item["id"])
		}
		return result
	}

	if got := ids("/api/v1/gachas/jp/list?sort_by=id&sort_order=desc"); !reflect.DeepEqual(got, []any{2.0, 1.0}) {
		t.Fatalf("expected descending ids, got %v", got)
	}
	if got := ids("/api/v1/gachas/jp/list"); !reflect.DeepEqual(got, []any{1.0, 2.0}) {
		t.Fatalf("expected stored order, got %v", got)
	}
	if len(cache.listAllCalls) != 0 || !reflect.DeepEqual(cache.projectionCalls, []string{"gachas", "gachas"}) {
		t.Fatalf("expected projection reads and no full gachas read, got projection=%v list=%v", cache.projectionCalls, cache.listAllCalls)
	}
}

// keyIndexGachaCache also answers index-key reads from the fake's lists, as
// the PostgreSQL store does without reading records.
type keyIndexGachaCache struct {
	*projectionGachaCache
	keyIndexCalls []string
}

func (cache *keyIndexGachaCache) ListKeysByIndex(_ context.Context, region string, entity string, index string, lookups [][]any) ([][]string, error) {
	cache.keyIndexCalls = append(cache.keyIndexCalls, entity+":"+index)
	results := make([][]string, len(lookups))
	for position, lookup := range lookups {
		key, _ := masterdata.IndexLookupKey(lookup...)
		results[position] = []string{}
		for _, record := range cache.listByEntity[region][entity] {
			for _, recordIndexKey := range masterdata.IndexKeys(record, index) {
				if recordIndexKey == key {
					recordKey, _ := masterdata.CanonicalKeyPart(record["id"])
					results[position] = append(results[position], recordKey)
					break
				}
			}
		}
	}
	return results, nil
}

func TestGachaListFiltersByCardInPoolOrPickups(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cache := &keyIndexGachaCache{projectionGachaCache: &projectionGachaCache{fakeGachaHandlerCache: newGachaListTestCache([]map[string]any{
		{"id": 1, "name": "pool only", "startAt": 3000, "endAt": 4000,
			"gachaDetails": []any{map[string]any{"cardId": 10}, map[string]any{"cardId": 11}}},
		{"id": 2, "name": "pickup", "startAt": 1000, "endAt": 2000,
			"gachaDetails": []any{map[string]any{"cardId": 10}}, "gachaPickups": []any{map[string]any{"cardId": 10}}},
		{"id": 3, "name": "pickup outside pool", "startAt": 2000, "endAt": 3000,
			"gachaDetails": []any{map[string]any{"cardId": 12}}, "gachaPickups": []any{map[string]any{"cardId": 13}}},
	})}}
	statusStore := &fakeGachaHandlerStatusStore{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}}}
	router := newGachaTestRouter(NewGachaHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1)))

	for _, testCase := range []struct {
		query string
		want  []any
	}{
		{query: "card_id=10", want: []any{1.0, 2.0}},
		{query: "card_id=11,13", want: []any{1.0, 3.0}},
		{query: "card_id=10&sort_by=startAt", want: []any{2.0, 1.0}},
		{query: "card_id=10&page=2&page_size=1", want: []any{2.0}},
		{query: "card_id=99", want: []any{}},
		{query: "card_id=10,,10", want: []any{1.0, 2.0}},
	} {
		resp := serveGachaRequest(router, "/api/v1/gachas/jp/list?"+testCase.query)
		assertGachaStatus(t, resp, http.StatusOK)
		body := decodeGachaListResponse(t, resp)
		got := make([]any, 0, len(body.Items))
		for _, item := range body.Items {
			if _, leaked := item["gachaDetails"]; leaked {
				t.Fatalf("expected list items without detail fields, got %v", item)
			}
			got = append(got, item["id"])
		}
		if !reflect.DeepEqual(got, testCase.want) {
			t.Fatalf("%s: got ids %v, want %v", testCase.query, got, testCase.want)
		}
	}
	if len(cache.listAllCalls) != 0 {
		t.Fatalf("expected no full gachas read, got %v", cache.listAllCalls)
	}

	assertGachaStatus(t, serveGachaRequest(router, "/api/v1/gachas/jp/list?card_id=abc"), http.StatusBadRequest)
}

// A failed gachas read answers 500, with or without the card filter.
func TestGachaListByCardFailsWhenGachaReadFails(t *testing.T) {
	gin.SetMode(gin.TestMode)

	fake := &keyIndexGachaCache{projectionGachaCache: &projectionGachaCache{fakeGachaHandlerCache: newGachaListTestCache([]map[string]any{
		{"id": 1, "name": "pool", "gachaDetails": []any{map[string]any{"cardId": 10}}},
	})}}
	cache := &testutil.FailingReadCache{MasterDataCache: fake, FailList: "gachas"}
	statusStore := &fakeGachaHandlerStatusStore{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}}}
	router := newGachaTestRouter(NewGachaHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1)))

	assertGachaStatus(t, serveGachaRequest(router, "/api/v1/gachas/jp/list?card_id=10"), http.StatusInternalServerError)
	assertGachaStatus(t, serveGachaRequest(router, "/api/v1/gachas/jp/list"), http.StatusInternalServerError)
}
