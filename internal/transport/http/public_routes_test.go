package http

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"sekai-master-api/internal/config"
	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/transport/http/responsecache"
	"sekai-master-api/internal/usecase"
)

// The response cache keys a route by every region's revision exactly when
// edgeCacheRoutes marks it AcrossRegions; that set is reviewed against the
// handlers, so changing it must be deliberate. Availability answers have no
// region to key by and stay uncached.
func TestCachedRoutesAreClassifiedAndKeyedAcrossRegions(t *testing.T) {
	for _, route := range cachedRoutes {
		policy, ok := edgeCacheRoutes[route]
		if !ok || !policy.Cacheable() {
			t.Errorf("cached route %s is not an edge-cacheable route", route)
		}
		if !strings.Contains(route+"/", "/:region/") {
			t.Errorf("cached route %s has no :region parameter", route)
		}
	}
	want := []string{"/api/v1/events/:region/:id/detail", "/api/v1/musics/:region/list", "/api/v1/search/:region"}
	if got := crossRegionCachedRoutes(); !slices.Equal(got, want) {
		t.Fatalf("cross-region cached routes = %v, want %v", got, want)
	}
}

// cachedRouteTestData holds one record of every entity the newly cached
// routes read, so each answers 200.
func cachedRouteTestData() map[string][]map[string]any {
	now := time.Now().UnixMilli()
	return map[string][]map[string]any{
		"cards":        {{"id": 1, "characterId": 1, "cardRarityType": "rarity_4", "attr": "cool", "releaseAt": now - 86_400_000}},
		"cardRarities": {{"cardRarityType": "rarity_4", "seq": 4}},
		"events":       {{"id": 1, "name": "event", "startAt": now - 86_400_000, "closedAt": now - 3_600_000}},
		"musics":       {{"id": 1, "title": "song", "publishedAt": now - 86_400_000}},
		"honors":       {{"id": 1, "name": "honor"}},
		"bondshonors":  {{"id": 1, "seq": 1, "gameCharacterUnitId1": 1, "gameCharacterUnitId2": 2}},
		"eventstories": {{"id": 1, "eventId": 1}},
	}
}

// Every newly cached route answers through the router from the response
// cache on its second request.
func TestNewlyCachedRoutesRoundTripMissThenHit(t *testing.T) {
	statuses := &edgeTestStatuses{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success", SourceCommit: "c1", UpdatedAt: time.Now().UTC()}}}
	syncUsecase := usecase.NewMasterDataSyncUsecase(nil, nil, &edgeTestMasterData{records: cachedRouteTestData()}, statuses, nil, 1)
	router := newEdgeCacheTestRouterWith(t, config.AppRoleServe, true, true, syncUsecase, &edgeTestStore{})

	for _, path := range []string{
		"/api/v1/events/jp/1/bonuses",
		"/api/v1/events/jp/1/cards",
		"/api/v1/bondsHonors/jp/list",
		"/api/v1/cards/jp/1/detail",
		"/api/v1/cards/jp/list",
		"/api/v1/musics/jp/1/detail",
		"/api/v1/honors/jp/list",
		"/api/v1/eventStories/jp/list",
		"/api/v1/musics/jp/list",
		"/api/v1/search/jp?q=song",
	} {
		miss := serve(router, http.MethodGet, path)
		hit := serve(router, http.MethodGet, path)
		if miss.Code != http.StatusOK || miss.Header().Get(responsecache.HeaderName) != "miss" || hit.Header().Get(responsecache.HeaderName) != "hit" {
			t.Errorf("%s: %d X-Cache %q then %q, want 200 miss then hit: %s", path, miss.Code, miss.Header().Get(responsecache.HeaderName), hit.Header().Get(responsecache.HeaderName), miss.Body.String())
			continue
		}
		if hit.Body.String() != miss.Body.String() {
			t.Errorf("%s: hit %q differs from miss %q", path, hit.Body.String(), miss.Body.String())
		}
	}
}

// The cross-region cached routes read every region's sync state: another
// region's sync or failure changes their key, and a configured region's running
// sync, or the requested region's, bypasses the cache.
func TestCrossRegionCachedRoutesFollowOtherRegions(t *testing.T) {
	updatedAt := time.Now().UTC()
	status := func(region, state string, minute int) masterdata.SyncStatus {
		return masterdata.SyncStatus{Region: region, Status: state, SourceCommit: region + "1", UpdatedAt: updatedAt.Add(time.Duration(minute) * time.Minute)}
	}
	jp := status("jp", "success", 0)
	en := status("en", "success", 0)
	steps := []struct {
		name     string
		region   string
		statuses []masterdata.SyncStatus
		want     string
	}{
		{"first", "jp", []masterdata.SyncStatus{jp}, "miss"},
		{"same state", "jp", []masterdata.SyncStatus{jp}, "hit"},
		{"another region synced", "jp", []masterdata.SyncStatus{jp, en}, "miss"},
		{"same state again", "jp", []masterdata.SyncStatus{jp, en}, "hit"},
		{"another region re-synced", "jp", []masterdata.SyncStatus{jp, status("en", "success", 1)}, "miss"},
		{"another region running", "jp", []masterdata.SyncStatus{jp, status("en", "running", 2)}, "bypass"},
		{"another region failed", "jp", []masterdata.SyncStatus{jp, status("en", "failed", 3)}, "miss"},
		{"another region pending", "jp", []masterdata.SyncStatus{jp, status("en", "pending", 4)}, "miss"},
		{"requested region running", "jp", []masterdata.SyncStatus{status("jp", "running", 5), en}, "bypass"},
		{"other requested region", "en", []masterdata.SyncStatus{jp, en}, "miss"},
		{"other requested region again", "en", []masterdata.SyncStatus{jp, en}, "hit"},
		{"JP failed", "en", []masterdata.SyncStatus{status("jp", "failed", 6), en}, "miss"},
	}
	for _, route := range []string{"/api/v1/musics/%s/list", "/api/v1/events/%s/1/detail"} {
		statuses := &edgeTestStatuses{}
		sources := []masterdata.Source{{Region: "jp"}, {Region: "en"}}
		syncUsecase := usecase.NewMasterDataSyncUsecase(sources, nil, &edgeTestMasterData{records: cachedRouteTestData()}, statuses, nil, 1)
		router := newEdgeCacheTestRouterWith(t, config.AppRoleServe, true, true, syncUsecase, &edgeTestStore{})
		for _, step := range steps {
			statuses.statuses = step.statuses
			path := fmt.Sprintf(route, step.region)
			response := serve(router, http.MethodGet, path)
			// A bypassed answer may be the handler's 503: this fake status store
			// keeps no previous stable status for a running region.
			if response.Header().Get(responsecache.HeaderName) != step.want || (step.want != "bypass" && response.Code != http.StatusOK) {
				t.Fatalf("%s %s: %d X-Cache %q, want %s: %s", path, step.name, response.Code, response.Header().Get(responsecache.HeaderName), step.want, response.Body.String())
			}
		}
	}
}
