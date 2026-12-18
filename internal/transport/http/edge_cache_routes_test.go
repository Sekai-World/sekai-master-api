package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/config"
	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/startup"
	"sekai-master-api/internal/transport/http/edgecache"
	"sekai-master-api/internal/transport/http/responsecache"
	"sekai-master-api/internal/usecase"
)

func newEdgeCacheTestRouter(t *testing.T, role config.AppRole, enabled bool) *gin.Engine {
	t.Helper()
	return newEdgeCacheTestRouterWith(t, role, enabled, true, nil, nil)
}

func newEdgeCacheTestRouterWith(t *testing.T, role config.AppRole, enabled, ready bool, masterDataSync *usecase.MasterDataSyncUsecase, cacheStore responsecache.Store) *gin.Engine {
	t.Helper()
	startupState := startup.NewState()
	if ready {
		startupState.MarkReady()
	}
	router, _, err := NewRouter(config.Config{
		Role:               role,
		AppEnv:             "test",
		OIDCIssuerURL:      "https://auth.example.com",
		OIDCInternalURL:    "https://auth-internal.example.com",
		OIDCAudience:       "https://api.example.com",
		OIDCClientID:       "web-client",
		OIDCAuthURL:        "https://auth.example.com/application/o/authorize/",
		OIDCTokenURL:       "https://auth.example.com/application/o/token/",
		OIDCRedirectURL:    "http://localhost:18080/api/v1/admin/login/callback",
		OIDCScopes:         []string{"openid", "profile", "email"},
		OIDCPrivateKeyPath: "/tmp/oidc-test-key.pem",
		EdgeCacheEnabled:   enabled,
		CacheTTL:           time.Hour,
		MasterDataSources:  map[string]config.MasterDataSource{"jp": {Region: "jp"}},
	}, nil, mockVerifier{}, masterDataSync, nil, startupState, context.Background(), cacheStore, nil)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}
	return router
}

func isPublicAPIRoute(path string) bool {
	return strings.HasPrefix(path, "/api/v1/") &&
		!strings.HasPrefix(path, "/api/v1/admin") &&
		!strings.HasPrefix(path, "/api/v1/internal")
}

// Every public GET route must be classified for the edge cache headers, so a
// new route cannot be cached or left uncached by accident, and every entry
// must name a registered route.
func TestEdgeCacheRoutesClassifyEveryPublicGETRoute(t *testing.T) {
	registered := map[string]bool{}
	for _, role := range []config.AppRole{config.AppRoleStandalone, config.AppRoleServe, config.AppRoleControl} {
		for _, route := range newEdgeCacheTestRouter(t, role, true).Routes() {
			if route.Method != http.MethodGet || !isPublicAPIRoute(route.Path) {
				continue
			}
			registered[route.Path] = true
			if _, ok := edgeCacheRoutes[route.Path]; !ok {
				t.Errorf("public GET route %s (role %s) is not classified in edgeCacheRoutes", route.Path, role)
			}
		}
	}
	for route := range edgeCacheRoutes {
		if !registered[route] {
			t.Errorf("edgeCacheRoutes classifies %s, which is not a registered public GET route", route)
		}
	}
}

// The cross-region set is reviewed against the handlers (public_routes.go,
// edgeCacheRoutes); changing it must be deliberate.
func TestEdgeCacheCrossRegionRoutes(t *testing.T) {
	want := []string{
		"/api/v1/events/:region/:id/detail",
		"/api/v1/events/:region/:id/musics",
		"/api/v1/events/:region/:id/rewards",
		"/api/v1/musics/:region/list",
		"/api/v1/search/:region",
		"/api/v1/versions",
	}
	var got []string
	for route, policy := range edgeCacheRoutes {
		if strings.HasSuffix(route, "/availability") {
			if !policy.CrossRegion {
				t.Errorf("availability route %s is not marked AcrossRegions", route)
			}
			continue
		}
		if policy.CrossRegion {
			got = append(got, route)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("cross-region routes = %v, want %v", got, want)
	}
	for route, policy := range edgeCacheRoutes {
		if policy.CrossRegion && policy.Tier != edgecache.TierLive {
			t.Errorf("cross-region route %s is in tier %d, want the live tier", route, policy.Tier)
		}
	}
}

// expectEdgeHeaders fails unless every header in want has that value; an
// empty value means the header must be absent.
func expectEdgeHeaders(t *testing.T, label string, header http.Header, want map[string]string) {
	t.Helper()
	for name, value := range want {
		if got := header.Get(name); got != value {
			t.Fatalf("%s: %s = %q, want %q", label, name, got, value)
		}
	}
}

func serve(router http.Handler, method, path string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(method, path, nil))
	return response
}

func TestEdgeCacheSwitchOffSendsNoEdgeHeaders(t *testing.T) {
	router := newEdgeCacheTestRouter(t, config.AppRoleStandalone, false)
	for _, request := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/health"},
		{http.MethodGet, "/api/v1/versions/jp"},
		{http.MethodGet, "/api/v1/cards/jp/list"},
		{http.MethodGet, "/api/v1/admin/profile"},
		{http.MethodGet, "/api/v1/missing"},
		{http.MethodOptions, "/api/v1/cards/jp/list"},
	} {
		response := serve(router, request.method, request.path)
		expectEdgeHeaders(t, request.method+" "+request.path+" (off)", response.Header(), map[string]string{
			"Cache-Control":                "",
			"Cloudflare-CDN-Cache-Control": "",
			"Cache-Tag":                    "",
			"ETag":                         "",
			"Access-Control-Allow-Origin":  "",
		})
	}
}

func TestEdgeCacheSwitchOnNeverPublicOutsideClassifiedAnswers(t *testing.T) {
	router := newEdgeCacheTestRouter(t, config.AppRoleStandalone, true)
	for _, tc := range []struct {
		method string
		path   string
		status int
		cors   string
	}{
		// Without master data the handler answers 503.
		{http.MethodGet, "/api/v1/cards/jp/list", http.StatusServiceUnavailable, "*"},
		{http.MethodGet, "/api/v1/health", http.StatusOK, "*"},
		{http.MethodGet, "/api/v1/admin/profile", http.StatusUnauthorized, ""},
		{http.MethodGet, "/api/v1/admin/login", 0, ""},
		{http.MethodPost, "/api/v1/internal/github/webhooks/master-data", 0, ""},
		{http.MethodGet, "/api/v1/missing", http.StatusNotFound, ""},
		{http.MethodGet, "/no/such/path", http.StatusNotFound, ""},
		{http.MethodOptions, "/api/v1/cards/jp/list", http.StatusNotFound, ""},
		{http.MethodGet, "/livez", 0, ""},
	} {
		expectNoStore(t, router, tc.method, tc.path, tc.status, tc.cors)
	}

	notReady := newEdgeCacheTestRouterWith(t, config.AppRoleStandalone, true, false, nil, nil)
	expectNoStore(t, notReady, http.MethodGet, "/api/v1/cards/jp/list", http.StatusServiceUnavailable, "")
}

// expectNoStore fails unless the answer has status (0: any), is private,
// no-store without an edge freshness, and carries cors as its
// Access-Control-Allow-Origin.
func expectNoStore(t *testing.T, router http.Handler, method, path string, status int, cors string) {
	t.Helper()
	response := serve(router, method, path)
	label := method + " " + path
	if status != 0 && response.Code != status {
		t.Fatalf("%s: status %d, want %d", label, response.Code, status)
	}
	expectEdgeHeaders(t, label, response.Header(), map[string]string{
		"Cache-Control":                "private, no-store",
		"Cloudflare-CDN-Cache-Control": "",
		"Access-Control-Allow-Origin":  cors,
	})
}

// A real handler answers 200 through router -> edge cache headers ->
// response cache, then again from the response cache.
func TestEdgeCacheThroughRouterAndResponseCache(t *testing.T) {
	now := time.Now().UTC()
	reveal := now.Add(10 * time.Minute).Truncate(time.Second)
	cache := &edgeTestMasterData{records: map[string][]map[string]any{"events": {
		{"id": 1, "name": "past", "startAt": now.Add(-48 * time.Hour).UnixMilli(), "closedAt": now.Add(-24 * time.Hour).UnixMilli()},
		{"id": 2, "name": "upcoming", "startAt": reveal.UnixMilli(), "closedAt": reveal.Add(time.Hour).UnixMilli()},
	}}}
	statuses := &edgeTestStatuses{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success", SourceCommit: "c1", UpdatedAt: now}}}
	syncUsecase := usecase.NewMasterDataSyncUsecase(nil, nil, cache, statuses, nil, 1)
	router := newEdgeCacheTestRouterWith(t, config.AppRoleServe, true, true, syncUsecase, &edgeTestStore{})

	miss := serve(router, http.MethodGet, "/api/v1/events/jp/list")
	hit := serve(router, http.MethodGet, "/api/v1/events/jp/list")
	for name, response := range map[string]*httptest.ResponseRecorder{"miss": miss, "hit": hit} {
		header := response.Header()
		if response.Code != http.StatusOK || header.Get("ETag") == "" {
			t.Fatalf("%s: %d ETag %q: %s", name, response.Code, header.Get("ETag"), response.Body.String())
		}
		expectEdgeHeaders(t, name, header, map[string]string{
			responsecache.HeaderName:      name,
			"Cache-Control":               "public, max-age=0",
			"Cache-Tag":                   "master-data,region-jp",
			"Access-Control-Allow-Origin": "*",
		})
		// Live is 60 s fresh; the hidden event's reveal, 599-600 s away,
		// bounds max-age plus stale-while-revalidate.
		cdn := header.Get("Cloudflare-CDN-Cache-Control")
		if cdn != "max-age=60, stale-while-revalidate=539" && cdn != "max-age=60, stale-while-revalidate=540" {
			t.Fatalf("%s CDN %q, want max-age=60 and stale bounded by the reveal", name, cdn)
		}
		if strings.Contains(response.Body.String(), "upcoming") {
			t.Fatalf("%s body shows the hidden event: %s", name, response.Body.String())
		}
	}
	if miss.Body.String() != hit.Body.String() || miss.Header().Get("ETag") != hit.Header().Get("ETag") {
		t.Fatalf("hit differs from miss: %q vs %q", hit.Body.String(), miss.Body.String())
	}
}

type edgeTestMasterData struct {
	records map[string][]map[string]any
}

func (cache *edgeTestMasterData) StoreRegion(context.Context, string, map[string]any) error {
	return nil
}

func (cache *edgeTestMasterData) GetByID(_ context.Context, _, entity, id string) (map[string]any, bool, error) {
	for _, record := range cache.records[entity] {
		if masterdata.FormatRecordID(record["id"]) == id {
			return record, true, nil
		}
	}
	return nil, false, nil
}

func (cache *edgeTestMasterData) ListAll(_ context.Context, _, entity string) ([]map[string]any, error) {
	return cache.records[entity], nil
}

func (cache *edgeTestMasterData) ListByPage(_ context.Context, _, entity string, page, pageSize int) ([]map[string]any, int, error) {
	records := cache.records[entity]
	start := min((page-1)*pageSize, len(records))
	return records[start:min(start+pageSize, len(records))], len(records), nil
}

func (cache *edgeTestMasterData) HasEntityRecords(_ context.Context, _, entity string) (bool, error) {
	return len(cache.records[entity]) > 0, nil
}

type edgeTestStatuses struct {
	statuses []masterdata.SyncStatus
}

func (store *edgeTestStatuses) Save(context.Context, masterdata.SyncStatus) error { return nil }

func (store *edgeTestStatuses) List(context.Context) ([]masterdata.SyncStatus, error) {
	return store.statuses, nil
}

// edgeTestStore is an in-memory response cache store.
type edgeTestStore struct {
	entries sync.Map
}

func (store *edgeTestStore) Get(_ context.Context, key string) ([]byte, bool, error) {
	value, ok := store.entries.Load(key)
	if !ok {
		return nil, false, nil
	}
	return value.([]byte), true, nil
}

func (store *edgeTestStore) Set(_ context.Context, key string, value []byte, _ time.Duration) error {
	store.entries.Store(key, value)
	return nil
}
