package responsecache

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"sekai-master-api/internal/transport/http/cachehint"
)

type memoryStore struct {
	mu      sync.Mutex
	entries map[string][]byte
	ttls    map[string]time.Duration
	getErr  error
	setErr  error
}

func newMemoryStore() *memoryStore {
	return &memoryStore{entries: map[string][]byte{}, ttls: map[string]time.Duration{}}
}

func (store *memoryStore) Get(_ context.Context, key string) ([]byte, bool, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.getErr != nil {
		return nil, false, store.getErr
	}
	value, ok := store.entries[key]
	return value, ok, nil
}

func (store *memoryStore) Set(_ context.Context, key string, value []byte, ttl time.Duration) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.setErr != nil {
		return store.setErr
	}
	store.entries[key] = value
	store.ttls[key] = ttl
	return nil
}

func (store *memoryStore) onlyTTL(t *testing.T) time.Duration {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.ttls) != 1 {
		t.Fatalf("expected one stored entry, got %d", len(store.ttls))
	}
	for _, ttl := range store.ttls {
		return ttl
	}
	return 0
}

type fakeRevisions struct {
	mu       sync.Mutex
	revision string
	ok       bool
	err      error
	// all and allOK answer AllRegionsCacheRevision.
	all   string
	allOK bool
}

func (revisions *fakeRevisions) RegionCacheRevision(_ context.Context, _ string) (string, bool, error) {
	revisions.mu.Lock()
	defer revisions.mu.Unlock()
	return revisions.revision, revisions.ok, revisions.err
}

func (revisions *fakeRevisions) AllRegionsCacheRevision(_ context.Context, _ string) (string, bool, error) {
	revisions.mu.Lock()
	defer revisions.mu.Unlock()
	return revisions.all, revisions.allOK, revisions.err
}

func (revisions *fakeRevisions) update(change func(*fakeRevisions)) {
	revisions.mu.Lock()
	defer revisions.mu.Unlock()
	change(revisions)
}

var testNow = time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)

// newTestRouter serves /api/v1/things/:region/list and, keyed across regions,
// /api/v1/things/:region/cross through the cache, and an uncached
// /api/v1/other/:region route. The handler's behavior comes from
// respond; outer runs around the cache.
func newTestRouter(t *testing.T, store Store, revisions RevisionSource, respond func(c *gin.Context), outer ...gin.HandlerFunc) (*gin.Engine, *atomic.Int64) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cache, err := New(Options{
		Store:              store,
		Revisions:          revisions,
		Routes:             []string{"/api/v1/things/:region/list", "/api/v1/things/:region/cross"},
		AcrossRegionRoutes: []string{"/api/v1/things/:region/cross"},
		Regions:            []string{"jp", "en"},
		Build:              "test",
		TTL:                time.Hour,
		MaxEntryBytes:      64,
		Now:                func() time.Time { return testNow },
	})
	if err != nil {
		t.Fatal(err)
	}
	calls := &atomic.Int64{}
	router := gin.New()
	v1 := router.Group("/api/v1")
	v1.Use(outer...)
	v1.Use(cache.Middleware())
	handler := func(c *gin.Context) {
		calls.Add(1)
		respond(c)
	}
	v1.GET("/things/:region/list", handler)
	v1.GET("/things/:region/cross", handler)
	v1.GET("/other/:region", handler)
	return router, calls
}

func get(router http.Handler, path string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	return response
}

func okJSON(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"region": c.Param("region"), "page": c.Query("page")})
}

func TestCacheServesHitAfterMiss(t *testing.T) {
	store := newMemoryStore()
	router, calls := newTestRouter(t, store, &fakeRevisions{revision: "c1@t1", ok: true}, okJSON)

	first := get(router, "/api/v1/things/jp/list?page=2")
	second := get(router, "/api/v1/things/jp/list?page=2")

	if first.Header().Get(HeaderName) != "miss" || second.Header().Get(HeaderName) != "hit" {
		t.Fatalf("X-Cache = %q then %q, want miss then hit", first.Header().Get(HeaderName), second.Header().Get(HeaderName))
	}
	if first.Body.String() != second.Body.String() || first.Code != second.Code {
		t.Fatalf("hit %d %q differs from miss %d %q", second.Code, second.Body.String(), first.Code, first.Body.String())
	}
	if second.Header().Get("Content-Type") != first.Header().Get("Content-Type") {
		t.Fatalf("hit content type %q, miss %q", second.Header().Get("Content-Type"), first.Header().Get("Content-Type"))
	}
	if calls.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", calls.Load())
	}
	if ttl := store.onlyTTL(t); ttl != time.Hour {
		t.Fatalf("ttl = %s, want the configured hour", ttl)
	}
}

func TestCacheKeysOnQueryRegionAndRevision(t *testing.T) {
	store := newMemoryStore()
	revisions := &fakeRevisions{revision: "c1@t1", ok: true}
	router, calls := newTestRouter(t, store, revisions, okJSON)

	get(router, "/api/v1/things/jp/list?a=1&b=2")
	if response := get(router, "/api/v1/things/jp/list?b=2&a=1"); response.Header().Get(HeaderName) != "hit" {
		t.Fatalf("reordered query: X-Cache = %q, want hit", response.Header().Get(HeaderName))
	}
	if response := get(router, "/api/v1/things/en/list?a=1&b=2"); response.Header().Get(HeaderName) != "miss" {
		t.Fatalf("other region: X-Cache = %q, want miss", response.Header().Get(HeaderName))
	}

	revisions.mu.Lock()
	revisions.revision = "c1@t2"
	revisions.mu.Unlock()
	if response := get(router, "/api/v1/things/jp/list?a=1&b=2"); response.Header().Get(HeaderName) != "miss" {
		t.Fatalf("new sync revision: X-Cache = %q, want miss", response.Header().Get(HeaderName))
	}
	if calls.Load() != 3 {
		t.Fatalf("handler ran %d times, want 3", calls.Load())
	}
}

// A route keyed across regions follows every region's revision, not the
// requested region's, both for the key and for the recheck after the handler.
func TestCacheKeysAcrossRegionRoutesOnAllRegions(t *testing.T) {
	const path = "/api/v1/things/jp/cross"
	revisions := &fakeRevisions{revision: "c1@t1", ok: true, all: "jp=success:c1@t1", allOK: true}
	router, _ := newTestRouter(t, newMemoryStore(), revisions, okJSON)
	for _, step := range []struct {
		name   string
		change func(*fakeRevisions)
		want   string
	}{
		{"first", func(*fakeRevisions) {}, "miss"},
		{"same state", func(*fakeRevisions) {}, "hit"},
		{"region revision alone", func(revisions *fakeRevisions) { revisions.revision = "c1@t2" }, "hit"},
		{"another region synced", func(revisions *fakeRevisions) { revisions.all = "en=success:c2@t2,jp=success:c1@t1" }, "miss"},
		{"same state again", func(*fakeRevisions) {}, "hit"},
		{"another region running", func(revisions *fakeRevisions) { revisions.allOK = false }, "bypass"},
		{"another region failed", func(revisions *fakeRevisions) {
			revisions.all, revisions.allOK = "en=failed:c3@t3,jp=success:c1@t1", true
		}, "miss"},
	} {
		revisions.update(step.change)
		if response := get(router, path); response.Header().Get(HeaderName) != step.want {
			t.Fatalf("%s: X-Cache = %q, want %s", step.name, response.Header().Get(HeaderName), step.want)
		}
	}

	store := newMemoryStore()
	revisions = &fakeRevisions{revision: "c1@t1", ok: true, all: "jp=success:c1@t1", allOK: true}
	router, _ = newTestRouter(t, store, revisions, func(c *gin.Context) {
		okJSON(c)
		revisions.update(func(revisions *fakeRevisions) { revisions.all = "en=success:c2@t2,jp=success:c1@t1" })
	})
	if get(router, path); len(store.entries) != 0 {
		t.Fatalf("stored %d entries after another region synced during the handler, want none", len(store.entries))
	}
}

func TestNewRejectsAcrossRegionRouteOutsideRoutes(t *testing.T) {
	if _, err := New(Options{Routes: []string{"/a/:region"}, AcrossRegionRoutes: []string{"/b/:region"}}); err == nil {
		t.Fatal("expected an across-region route outside Routes to be rejected")
	}
}

func TestCacheBypassesWhileRegionIsNotSynced(t *testing.T) {
	store := newMemoryStore()
	router, calls := newTestRouter(t, store, &fakeRevisions{ok: false}, okJSON)

	for range 2 {
		if response := get(router, "/api/v1/things/jp/list"); response.Header().Get(HeaderName) != "bypass" || response.Code != http.StatusOK {
			t.Fatalf("X-Cache = %q code %d, want bypass 200", response.Header().Get(HeaderName), response.Code)
		}
	}
	if calls.Load() != 2 || len(store.entries) != 0 {
		t.Fatalf("handler ran %d times with %d entries stored, want 2 and 0", calls.Load(), len(store.entries))
	}
}

func TestCacheBypassesOnErrors(t *testing.T) {
	for name, setup := range map[string]func(*memoryStore, *fakeRevisions){
		"revision error":  func(_ *memoryStore, revisions *fakeRevisions) { revisions.err = errors.New("db down") },
		"redis get error": func(store *memoryStore, _ *fakeRevisions) { store.getErr = errors.New("redis down") },
	} {
		t.Run(name, func(t *testing.T) {
			store := newMemoryStore()
			revisions := &fakeRevisions{revision: "c1@t1", ok: true}
			setup(store, revisions)
			router, calls := newTestRouter(t, store, revisions, okJSON)

			response := get(router, "/api/v1/things/jp/list")
			if response.Header().Get(HeaderName) != "bypass" || response.Code != http.StatusOK || calls.Load() != 1 {
				t.Fatalf("X-Cache = %q code %d calls %d, want bypass 200 1", response.Header().Get(HeaderName), response.Code, calls.Load())
			}
		})
	}

	t.Run("redis set error", func(t *testing.T) {
		store := newMemoryStore()
		store.setErr = errors.New("redis down")
		router, _ := newTestRouter(t, store, &fakeRevisions{revision: "c1@t1", ok: true}, okJSON)
		if response := get(router, "/api/v1/things/jp/list"); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"region":"jp"`) {
			t.Fatalf("store error changed the response: %d %q", response.Code, response.Body.String())
		}
	})
}

func TestCacheStoresOnlyCompleteOKResponses(t *testing.T) {
	for name, respond := range map[string]func(*gin.Context){
		"not ready":  func(c *gin.Context) { c.JSON(http.StatusServiceUnavailable, gin.H{"error": "not ready"}) },
		"not found":  func(c *gin.Context) { c.JSON(http.StatusNotFound, gin.H{"error": "missing"}) },
		"over limit": func(c *gin.Context) { c.String(http.StatusOK, strings.Repeat("x", 65)) },
	} {
		t.Run(name, func(t *testing.T) {
			store := newMemoryStore()
			router, calls := newTestRouter(t, store, &fakeRevisions{revision: "c1@t1", ok: true}, respond)
			first := get(router, "/api/v1/things/jp/list")
			second := get(router, "/api/v1/things/jp/list")
			if second.Header().Get(HeaderName) != "miss" || calls.Load() != 2 || len(store.entries) != 0 {
				t.Fatalf("X-Cache %q, calls %d, entries %d: want miss, 2, 0", second.Header().Get(HeaderName), calls.Load(), len(store.entries))
			}
			if first.Body.String() != second.Body.String() {
				t.Fatalf("responses differ: %q vs %q", first.Body.String(), second.Body.String())
			}
		})
	}
}

// A sync that starts or finishes while the handler runs changes the data the
// answer was computed from, so the answer is sent but not stored under the
// revision read before the handler ran.
func TestCacheSkipsStoreWhenRevisionChangesDuringHandler(t *testing.T) {
	for name, test := range map[string]struct {
		change     func(*fakeRevisions)
		wantResult string
	}{
		"new revision":   {change: func(revisions *fakeRevisions) { revisions.revision = "c1@t2" }, wantResult: "skip"},
		"sync running":   {change: func(revisions *fakeRevisions) { revisions.ok = false }, wantResult: "skip"},
		"revision error": {change: func(revisions *fakeRevisions) { revisions.err = errors.New("db down") }, wantResult: "error"},
	} {
		t.Run(name, func(t *testing.T) {
			reader := useManualMeterReader(t)
			store := newMemoryStore()
			revisions := &fakeRevisions{revision: "c1@t1", ok: true}
			router, _ := newTestRouter(t, store, revisions, func(c *gin.Context) {
				okJSON(c)
				revisions.mu.Lock()
				test.change(revisions)
				revisions.mu.Unlock()
			})

			response := get(router, "/api/v1/things/jp/list")
			if response.Code != http.StatusOK || response.Header().Get(HeaderName) != "miss" || !strings.Contains(response.Body.String(), `"region":"jp"`) {
				t.Fatalf("got %d X-Cache %q %q, want the handler's 200 miss", response.Code, response.Header().Get(HeaderName), response.Body.String())
			}
			if len(store.entries) != 0 {
				t.Fatalf("stored %d entries, want none", len(store.entries))
			}
			if got := cacheResultCounts(t, reader); got["miss"] != 1 || got[test.wantResult] != 1 {
				t.Fatalf("counted %v, want one miss and one %s", got, test.wantResult)
			}
		})
	}
}

// useManualMeterReader makes caches created during the test count into the
// returned reader.
func useManualMeterReader(t *testing.T) *sdkmetric.ManualReader {
	t.Helper()
	previous := otel.GetMeterProvider()
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	t.Cleanup(func() { otel.SetMeterProvider(previous) })
	return reader
}

// cacheResultCounts sums sekai_http_cache_requests_total by result.
func cacheResultCounts(t *testing.T, reader *sdkmetric.ManualReader) map[string]int64 {
	t.Helper()
	return cacheCountsBy(t, reader, "result")
}

// cacheCountsBy sums sekai_http_cache_requests_total by the label key.
func cacheCountsBy(t *testing.T, reader *sdkmetric.ManualReader, key attribute.Key) map[string]int64 {
	t.Helper()
	var collected metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &collected); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int64{}
	for _, scope := range collected.ScopeMetrics {
		for _, metric := range scope.Metrics {
			sum, ok := metric.Data.(metricdata.Sum[int64])
			if !ok || metric.Name != "sekai_http_cache_requests_total" {
				continue
			}
			for _, point := range sum.DataPoints {
				value, _ := point.Attributes.Value(key)
				counts[value.AsString()] += point.Value
			}
		}
	}
	return counts
}

// The region label carries only configured regions, so a user-supplied
// :region cannot add series.
func TestCacheCountsByConfiguredRegion(t *testing.T) {
	reader := useManualMeterReader(t)
	router, _ := newTestRouter(t, newMemoryStore(), &fakeRevisions{revision: "c1@t1", ok: true}, okJSON)

	get(router, "/api/v1/things/jp/list")
	get(router, "/api/v1/things/JP/list")
	get(router, "/api/v1/things/en/list")
	get(router, "/api/v1/things/zz/list")

	want := map[string]int64{"jp": 2, "en": 1, "unknown": 1}
	if got := cacheCountsBy(t, reader, "region"); len(got) != len(want) || got["jp"] != want["jp"] || got["en"] != want["en"] || got["unknown"] != want["unknown"] {
		t.Fatalf("counted by region %v, want %v", got, want)
	}
}

func TestCacheBoundsTTLByReportedValidity(t *testing.T) {
	store := newMemoryStore()
	router, _ := newTestRouter(t, store, &fakeRevisions{revision: "c1@t1", ok: true}, func(c *gin.Context) {
		cachehint.ValidUntil(c.Request.Context(), testNow.Add(10*time.Minute))
		cachehint.ValidUntil(c.Request.Context(), testNow.Add(20*time.Minute))
		okJSON(c)
	})

	get(router, "/api/v1/things/jp/list")
	if ttl := store.onlyTTL(t); ttl != 10*time.Minute {
		t.Fatalf("ttl = %s, want the earliest reported 10m", ttl)
	}
}

func TestCacheSkipsResponsesAboutToChange(t *testing.T) {
	store := newMemoryStore()
	router, calls := newTestRouter(t, store, &fakeRevisions{revision: "c1@t1", ok: true}, func(c *gin.Context) {
		cachehint.ValidUntil(c.Request.Context(), testNow.Add(200*time.Millisecond))
		okJSON(c)
	})

	get(router, "/api/v1/things/jp/list")
	get(router, "/api/v1/things/jp/list")
	if calls.Load() != 2 || len(store.entries) != 0 {
		t.Fatalf("calls %d, entries %d: want 2 and 0", calls.Load(), len(store.entries))
	}
}

// The handler does not run on a hit, so the hit reports the stored validity
// into a hint installed around the cache (the edge cache headers).
func TestCacheReportsValidityToOuterHint(t *testing.T) {
	validUntil := testNow.Add(10 * time.Minute)
	var reported []time.Time
	outer := func(c *gin.Context) {
		ctx, hint := cachehint.WithHint(c.Request.Context())
		c.Request = c.Request.WithContext(ctx)
		c.Next()
		until, _ := hint.Until()
		reported = append(reported, until)
	}
	router, _ := newTestRouter(t, newMemoryStore(), &fakeRevisions{revision: "c1@t1", ok: true}, func(c *gin.Context) {
		cachehint.ValidUntil(c.Request.Context(), validUntil)
		okJSON(c)
	}, outer)

	miss := get(router, "/api/v1/things/jp/list")
	hit := get(router, "/api/v1/things/jp/list")
	if miss.Header().Get(HeaderName) != "miss" || hit.Header().Get(HeaderName) != "hit" {
		t.Fatalf("X-Cache = %q then %q, want miss then hit", miss.Header().Get(HeaderName), hit.Header().Get(HeaderName))
	}
	if len(reported) != 2 {
		t.Fatalf("outer hint read %d times, want 2", len(reported))
	}
	for index, until := range reported {
		if !until.Equal(validUntil) {
			t.Fatalf("request %d reported %s to the outer hint, want %s", index, until, validUntil)
		}
	}
}

func TestCacheLeavesOtherRoutesAlone(t *testing.T) {
	store := newMemoryStore()
	router, calls := newTestRouter(t, store, &fakeRevisions{revision: "c1@t1", ok: true}, okJSON)

	for range 2 {
		if response := get(router, "/api/v1/other/jp"); response.Header().Get(HeaderName) != "" {
			t.Fatalf("uncached route got X-Cache %q", response.Header().Get(HeaderName))
		}
	}
	if calls.Load() != 2 || len(store.entries) != 0 {
		t.Fatalf("calls %d, entries %d: want 2 and 0", calls.Load(), len(store.entries))
	}
}

func TestCacheRunsOneHandlerForConcurrentMisses(t *testing.T) {
	store := newMemoryStore()
	release := make(chan struct{})
	entered := make(chan struct{}, 8)
	router, calls := newTestRouter(t, store, &fakeRevisions{revision: "c1@t1", ok: true}, func(c *gin.Context) {
		entered <- struct{}{}
		<-release
		okJSON(c)
	})

	var wg sync.WaitGroup
	responses := make([]*httptest.ResponseRecorder, 5)
	wg.Add(1)
	go func() {
		defer wg.Done()
		responses[0] = get(router, "/api/v1/things/jp/list")
	}()
	<-entered
	for index := 1; index < len(responses); index++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			responses[index] = get(router, "/api/v1/things/jp/list")
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", calls.Load())
	}
	for index, response := range responses {
		if response.Code != http.StatusOK || response.Body.String() != responses[0].Body.String() {
			t.Fatalf("response %d = %d %q, want %q", index, response.Code, response.Body.String(), responses[0].Body.String())
		}
	}
}

func TestEntryRoundTrip(t *testing.T) {
	for _, body := range []string{"", `{"a":1}`, strings.Repeat(`{"large":true}`, 500)} {
		for _, validUntil := range []time.Time{{}, testNow.Add(90 * time.Second)} {
			value := entry{status: http.StatusOK, contentType: "application/json; charset=utf-8", body: []byte(body), validUntil: validUntil}
			decoded, err := decodeEntry(encodeEntry(value))
			if err != nil || decoded.status != value.status || decoded.contentType != value.contentType || string(decoded.body) != body || !decoded.validUntil.Equal(validUntil) {
				t.Fatalf("round trip of %d bytes until %s: %+v, %v", len(body), validUntil, decoded, err)
			}
		}
	}
	// A version 1 entry (no validUntil) must not be served: its edge
	// lifetime would ignore the reported validity.
	// The buffer is a well-formed version 2 entry relabelled as version 1, so
	// only the version check can reject it.
	versionOne := encodeEntry(entry{status: http.StatusOK, contentType: "application/json", body: []byte(`{"a":1}`)})
	versionOne[0] = 1
	if _, err := decodeEntry(versionOne); err == nil {
		t.Fatal("expected a version 1 entry to be rejected")
	}
	if len(encodeEntry(entry{status: 200, body: []byte(strings.Repeat("a", 4096))})) >= 4096 {
		t.Fatal("expected a large body to be compressed")
	}
	if _, err := decodeEntry([]byte{9, 0, 0}); err == nil {
		t.Fatal("expected a malformed entry to fail")
	}
}
