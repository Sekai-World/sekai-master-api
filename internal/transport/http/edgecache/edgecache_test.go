package edgecache

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/transport/http/cachehint"
	"sekai-master-api/internal/transport/http/responsecache"
)

var testNow = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (clock *clock) Now() time.Time {
	clock.mu.Lock()
	defer clock.mu.Unlock()
	return clock.now
}

func (clock *clock) advance(d time.Duration) {
	clock.mu.Lock()
	defer clock.mu.Unlock()
	clock.now = clock.now.Add(d)
}

type memoryStore struct {
	mu      sync.Mutex
	entries map[string][]byte
}

func (store *memoryStore) Get(_ context.Context, key string) ([]byte, bool, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	value, ok := store.entries[key]
	return value, ok, nil
}

func (store *memoryStore) Set(_ context.Context, key string, value []byte, _ time.Duration) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.entries[key] = value
	return nil
}

type readyRevisions struct{}

func (readyRevisions) RegionCacheRevision(context.Context, string) (string, bool, error) {
	return "c1@t1", true, nil
}

func (readyRevisions) AllRegionsCacheRevision(context.Context, string) (string, bool, error) {
	return "jp=success:c1@t1", true, nil
}

type testServer struct {
	router *gin.Engine
	clock  *clock
	calls  *atomic.Int64
}

// newTestServer serves, through the edge middleware and the response cache
// (allowlisted: /api/v1/cached/:region/list only):
//
//	/api/v1/cached/:region/list   Catalogue, response cache allowlisted
//	/api/v1/plain/:region         Catalogue, not allowlisted
//	/api/v1/live/:region          Live
//	/api/v1/global                Catalogue, region-less
//	/api/v1/cross/:region         Live, cross-region
//	/api/v1/health                Never
//	/api/v1/admin/thing           not classified
func newTestServer(t *testing.T, maxBuffer int, respond func(c *gin.Context, now time.Time)) *testServer {
	t.Helper()
	return newTestServerPurged(t, false, maxBuffer, respond)
}

// newTestServerPurged is newTestServer with Options.Purged.
func newTestServerPurged(t *testing.T, purged bool, maxBuffer int, respond func(c *gin.Context, now time.Time)) *testServer {
	t.Helper()
	gin.SetMode(gin.TestMode)
	server := &testServer{clock: &clock{now: testNow}, calls: &atomic.Int64{}}
	edge := New(Options{
		Routes: map[string]Policy{
			"/api/v1/cached/:region/list": Catalogue,
			"/api/v1/plain/:region":       Catalogue,
			"/api/v1/live/:region":        Live,
			"/api/v1/global":              Catalogue,
			"/api/v1/cross/:region":       Live.AcrossRegions(),
			"/api/v1/health":              Never,
		},
		Regions:        []string{"jp", "en"},
		Purged:         purged,
		MaxBufferBytes: maxBuffer,
		Now:            server.clock.Now,
	})
	cache, err := responsecache.New(responsecache.Options{
		Store:     &memoryStore{entries: map[string][]byte{}},
		Revisions: readyRevisions{},
		Routes:    []string{"/api/v1/cached/:region/list"},
		Build:     "test",
		TTL:       time.Hour,
		Now:       server.clock.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(DefaultNoStore(), gin.CustomRecovery(func(c *gin.Context, _ any) { c.AbortWithStatus(http.StatusInternalServerError) }))
	v1 := router.Group("/api/v1")
	v1.Use(edge.Middleware(), cache.Middleware())
	handler := func(c *gin.Context) {
		server.calls.Add(1)
		respond(c, server.clock.Now())
	}
	for _, path := range []string{"/cached/:region/list", "/plain/:region", "/live/:region", "/global", "/cross/:region", "/health", "/admin/thing"} {
		v1.GET(path, handler)
	}
	v1.POST("/plain/:region", handler)
	server.router = router
	return server
}

func (server *testServer) do(method, path string, header map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	for key, value := range header {
		request.Header.Set(key, value)
	}
	response := httptest.NewRecorder()
	server.router.ServeHTTP(response, request)
	return response
}

func (server *testServer) get(path string) *httptest.ResponseRecorder {
	return server.do(http.MethodGet, path, nil)
}

func okJSON(c *gin.Context, _ time.Time) {
	c.JSON(http.StatusOK, gin.H{"region": c.Param("region")})
}

func validFor(d time.Duration) func(*gin.Context, time.Time) {
	return func(c *gin.Context, now time.Time) {
		cachehint.ValidUntil(c.Request.Context(), now.Add(d))
		okJSON(c, now)
	}
}

// expectHeaders fails unless every header in want has that value; an empty
// value means the header must be absent.
func expectHeaders(t *testing.T, label string, header http.Header, want map[string]string) {
	t.Helper()
	for name, value := range want {
		if got := header.Get(name); got != value {
			t.Fatalf("%s: %s = %q, want %q", label, name, got, value)
		}
	}
}

// expectResponse fails unless response has status and body.
func expectResponse(t *testing.T, label string, response *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if response.Code != status || response.Body.String() != body {
		t.Fatalf("%s: %d %q, want %d %q", label, response.Code, response.Body.String(), status, body)
	}
}

const (
	publicCacheControl  = "public, max-age=0"
	noStoreCacheControl = "private, no-store"
)

// noStoreHeaders are the headers of an answer that is not cacheable.
var noStoreHeaders = map[string]string{
	"Cache-Control":       noStoreCacheControl,
	HeaderCDNCacheControl: "",
	HeaderCacheTag:        "",
	"ETag":                "",
}

// withHeaders returns base plus extra.
func withHeaders(base, extra map[string]string) map[string]string {
	merged := make(map[string]string, len(base)+len(extra))
	for name, value := range base {
		merged[name] = value
	}
	for name, value := range extra {
		merged[name] = value
	}
	return merged
}

func TestTierHeaders(t *testing.T) {
	for _, tc := range []struct {
		path string
		cdn  string
		tag  string
		body string
	}{
		{"/api/v1/plain/jp", "max-age=300, stale-while-revalidate=604800", "master-data,region-jp", `{"region":"jp"}`},
		{"/api/v1/cached/en/list", "max-age=300, stale-while-revalidate=604800", "master-data,region-en", `{"region":"en"}`},
		{"/api/v1/live/jp", "max-age=60, stale-while-revalidate=3600", "master-data,region-jp", `{"region":"jp"}`},
		{"/api/v1/global", "max-age=300, stale-while-revalidate=604800", "master-data,region-all", `{"region":""}`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			response := newTestServer(t, 0, okJSON).get(tc.path)
			expectResponse(t, tc.path, response, http.StatusOK, tc.body)
			expectHeaders(t, tc.path, response.Header(), map[string]string{
				"Cache-Control":                    publicCacheControl,
				HeaderCDNCacheControl:              tc.cdn,
				HeaderCacheTag:                     tc.tag,
				"Access-Control-Allow-Origin":      "*",
				"Vary":                             "",
				"Access-Control-Allow-Credentials": "",
			})
			if !strings.HasPrefix(response.Header().Get("ETag"), `W/"`) {
				t.Fatalf("ETag %q, want a weak tag", response.Header().Get("ETag"))
			}
		})
	}
}

func TestLifetimeBoundedByValidUntil(t *testing.T) {
	for _, tc := range []struct {
		name  string
		path  string
		valid time.Duration
		cdn   string
	}{
		{"catalogue within fresh", "/api/v1/plain/jp", 90 * time.Second, "max-age=90, stale-while-revalidate=0"},
		{"catalogue within stale", "/api/v1/plain/jp", 10 * time.Minute, "max-age=300, stale-while-revalidate=300"},
		{"catalogue fractional second", "/api/v1/plain/jp", 1500 * time.Millisecond, "max-age=1, stale-while-revalidate=0"},
		{"live within stale", "/api/v1/live/jp", 30 * time.Minute, "max-age=60, stale-while-revalidate=1740"},
		{"live beyond stale", "/api/v1/live/jp", 48 * time.Hour, "max-age=60, stale-while-revalidate=3600"},
		{"response cache miss", "/api/v1/cached/jp/list", 10 * time.Minute, "max-age=300, stale-while-revalidate=300"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := newTestServer(t, 0, validFor(tc.valid)).get(tc.path)
			expectHeaders(t, tc.name, response.Header(), map[string]string{HeaderCDNCacheControl: tc.cdn, "Cache-Control": publicCacheControl})
		})
	}
}

// The tier lifetimes in both modes: short without a purge after each sync,
// long with it, and in both still bounded by cachehint.ValidUntil.
func TestTierLifetimesInBothModes(t *testing.T) {
	const day = 24 * time.Hour
	for _, tc := range []struct {
		name   string
		purged bool
		path   string
		valid  time.Duration
		cdn    string
	}{
		{"short catalogue", false, "/api/v1/plain/jp", 0, "max-age=300, stale-while-revalidate=604800"},
		{"short live", false, "/api/v1/live/jp", 0, "max-age=60, stale-while-revalidate=3600"},
		{"short cross-region", false, "/api/v1/cross/jp", 0, "max-age=60, stale-while-revalidate=3600"},
		{"purged catalogue", true, "/api/v1/plain/jp", 0, "max-age=604800, stale-while-revalidate=2592000"},
		{"purged catalogue through the response cache", true, "/api/v1/cached/jp/list", 0, "max-age=604800, stale-while-revalidate=2592000"},
		{"purged region-less catalogue", true, "/api/v1/global", 0, "max-age=604800, stale-while-revalidate=2592000"},
		{"purged live", true, "/api/v1/live/jp", 0, "max-age=86400, stale-while-revalidate=2592000"},
		{"purged cross-region", true, "/api/v1/cross/jp", 0, "max-age=86400, stale-while-revalidate=2592000"},
		{"purged live within fresh", true, "/api/v1/live/jp", 10 * time.Minute, "max-age=600, stale-while-revalidate=0"},
		{"purged live within stale", true, "/api/v1/live/jp", 3 * day, "max-age=86400, stale-while-revalidate=172800"},
		{"purged catalogue within fresh", true, "/api/v1/plain/jp", 2 * day, "max-age=172800, stale-while-revalidate=0"},
		{"purged catalogue within stale", true, "/api/v1/plain/jp", 10 * day, "max-age=604800, stale-while-revalidate=259200"},
		{"purged catalogue beyond stale", true, "/api/v1/plain/jp", 60 * day, "max-age=604800, stale-while-revalidate=2592000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			respond := okJSON
			if tc.valid > 0 {
				respond = validFor(tc.valid)
			}
			response := newTestServerPurged(t, tc.purged, 0, respond).get(tc.path)
			expectHeaders(t, tc.name, response.Header(), map[string]string{HeaderCDNCacheControl: tc.cdn, "Cache-Control": publicCacheControl})
		})
	}
	for _, purged := range []bool{false, true} {
		expectHeaders(t, "never route", newTestServerPurged(t, purged, 0, okJSON).get("/api/v1/health").Header(), noStoreHeaders)
		expectHeaders(t, "changes within a second", newTestServerPurged(t, purged, 0, validFor(500*time.Millisecond)).get("/api/v1/live/jp").Header(), noStoreHeaders)
	}
}

func TestLifetimeBoundedByValidUntilOnResponseCacheHit(t *testing.T) {
	server := newTestServer(t, 0, validFor(10*time.Minute))
	first := server.get("/api/v1/cached/jp/list")
	server.clock.advance(2 * time.Minute)
	second := server.get("/api/v1/cached/jp/list")

	if second.Header().Get(responsecache.HeaderName) != "hit" || server.calls.Load() != 1 {
		t.Fatalf("X-Cache %q after %d handler runs, want a hit after 1", second.Header().Get(responsecache.HeaderName), server.calls.Load())
	}
	if got := second.Header().Get(HeaderCDNCacheControl); got != "max-age=300, stale-while-revalidate=180" {
		t.Fatalf("hit CDN %q, want the remaining 8 minutes", got)
	}
	if first.Header().Get("ETag") == "" || first.Header().Get("ETag") != second.Header().Get("ETag") || first.Body.String() != second.Body.String() {
		t.Fatalf("hit ETag %q body %q, miss ETag %q body %q", second.Header().Get("ETag"), second.Body.String(), first.Header().Get("ETag"), first.Body.String())
	}

	server.clock.advance(8*time.Minute - 500*time.Millisecond)
	third := server.get("/api/v1/cached/jp/list")
	expectHeaders(t, "hit 0.5s before the change", third.Header(), withHeaders(noStoreHeaders, map[string]string{responsecache.HeaderName: "hit"}))
}

func TestNotCacheableAnswersAreNoStore(t *testing.T) {
	for _, tc := range []struct {
		name    string
		path    string
		respond func(*gin.Context, time.Time)
	}{
		{"changes within a second", "/api/v1/plain/jp", validFor(900 * time.Millisecond)},
		{"already changed", "/api/v1/live/jp", validFor(-time.Minute)},
		{"not found", "/api/v1/plain/jp", func(c *gin.Context, _ time.Time) { c.JSON(http.StatusNotFound, gin.H{"error": "missing"}) }},
		{"region not ready", "/api/v1/cached/jp/list", func(c *gin.Context, _ time.Time) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "not ready"})
		}},
		{"never route", "/api/v1/health", okJSON},
		{"panic", "/api/v1/plain/jp", func(*gin.Context, time.Time) { panic("boom") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectHeaders(t, tc.name, newTestServer(t, 0, tc.respond).get(tc.path).Header(), noStoreHeaders)
		})
	}
}

// Unclassified routes and other methods keep only the engine-wide no-store
// default: no CORS, no edge headers, and the same body.
func TestUnclassifiedAndOtherMethodsUntouched(t *testing.T) {
	server := newTestServer(t, 0, okJSON)
	for want, response := range map[string]*httptest.ResponseRecorder{
		`{"region":""}`:   server.get("/api/v1/admin/thing"),
		`{"region":"jp"}`: server.do(http.MethodPost, "/api/v1/plain/jp", nil),
	} {
		expectHeaders(t, want, response.Header(), withHeaders(noStoreHeaders, map[string]string{"Access-Control-Allow-Origin": ""}))
		expectResponse(t, want, response, http.StatusOK, want)
	}
}

func TestETagAndNotModified(t *testing.T) {
	for _, path := range []string{"/api/v1/plain/jp", "/api/v1/cached/jp/list"} {
		t.Run(path, func(t *testing.T) {
			server := newTestServer(t, 0, okJSON)
			first := server.get(path)
			etag := first.Header().Get("ETag")
			if etag == "" {
				t.Fatal("no ETag on a cacheable answer")
			}

			for _, ifNoneMatch := range []string{etag, strings.TrimPrefix(etag, "W/"), `"other", ` + etag, "*"} {
				response := server.do(http.MethodGet, path, map[string]string{"If-None-Match": ifNoneMatch})
				label := "If-None-Match " + ifNoneMatch
				expectResponse(t, label, response, http.StatusNotModified, "")
				expectHeaders(t, label, response.Header(), map[string]string{
					"ETag":                etag,
					HeaderCDNCacheControl: first.Header().Get(HeaderCDNCacheControl),
					"Cache-Control":       publicCacheControl,
					HeaderCacheTag:        "master-data,region-jp",
				})
			}

			mismatch := server.do(http.MethodGet, path, map[string]string{"If-None-Match": `W/"stale"`})
			expectResponse(t, "mismatched If-None-Match", mismatch, http.StatusOK, first.Body.String())
			if other := server.get(strings.Replace(path, "/jp", "/en", 1)); other.Header().Get("ETag") == etag {
				t.Fatal("different bodies share an ETag")
			}
		})
	}
}

func TestBodyOverBufferStreamsWithoutETag(t *testing.T) {
	body := strings.Repeat("x", 100)
	for _, tc := range []struct {
		name         string
		status       int
		cacheControl string
	}{
		{"ok", http.StatusOK, publicCacheControl},
		{"error", http.StatusInternalServerError, noStoreCacheControl},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestServer(t, 64, func(c *gin.Context, _ time.Time) {
				c.Status(tc.status)
				_, _ = c.Writer.WriteString(body[:40])
				_, _ = c.Writer.WriteString(body[40:])
			})
			response := server.get("/api/v1/plain/jp")
			expectResponse(t, tc.name, response, tc.status, body)
			expectHeaders(t, tc.name, response.Header(), map[string]string{"ETag": "", "Cache-Control": tc.cacheControl})
		})
	}
}

func TestCacheTagWritesOnlyConfiguredRegions(t *testing.T) {
	for path, want := range map[string]string{
		"/api/v1/plain/jp":             "master-data,region-jp",
		"/api/v1/plain/EN":             "master-data,region-en",
		"/api/v1/plain/kr":             "master-data",
		"/api/v1/plain/jp%0D%0Ax:%20y": "master-data",
		"/api/v1/global":               "master-data,region-all",
		"/api/v1/cross/jp":             "master-data,region-all,region-jp",
		"/api/v1/cross/kr":             "master-data,region-all",
	} {
		server := newTestServer(t, 0, okJSON)
		if got := server.get(path).Header().Get(HeaderCacheTag); got != want {
			t.Fatalf("%s: Cache-Tag %q, want %q", path, got, want)
		}
	}
}

func TestUnmatchedRouteIsNoStore(t *testing.T) {
	server := newTestServer(t, 0, okJSON)
	for _, request := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/missing"},
		{http.MethodOptions, "/api/v1/plain/jp"},
		{http.MethodHead, "/api/v1/plain/jp"},
	} {
		response := server.do(request.method, request.path, nil)
		label := request.method + " " + request.path
		expectHeaders(t, label, response.Header(), withHeaders(noStoreHeaders, map[string]string{"Access-Control-Allow-Origin": ""}))
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s: %d, want 404", label, response.Code)
		}
	}
}

// A status set after the body has started is ignored, as gin ignores it.
func TestStatusAfterBodyIsIgnored(t *testing.T) {
	server := newTestServer(t, 0, func(c *gin.Context, _ time.Time) {
		_, _ = c.Writer.WriteString(`{"a":1}`)
		c.Status(http.StatusInternalServerError)
	})
	response := server.get("/api/v1/plain/jp")
	expectResponse(t, "status after body", response, http.StatusOK, `{"a":1}`)
	expectHeaders(t, "status after body", response.Header(), map[string]string{"Cache-Control": publicCacheControl})
}

// Concurrent misses share one handler run in the response cache; the
// requests that wait replay its entry, and must get the same clamped headers.
func TestResponseCacheFollowersGetTheSameClampedHeaders(t *testing.T) {
	release := make(chan struct{})
	entered := make(chan struct{}, 8)
	server := newTestServer(t, 0, func(c *gin.Context, now time.Time) {
		entered <- struct{}{}
		<-release
		validFor(90*time.Second)(c, now)
	})

	responses := make([]*httptest.ResponseRecorder, 4)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		responses[0] = server.get("/api/v1/cached/jp/list")
	}()
	<-entered
	for index := 1; index < len(responses); index++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			responses[index] = server.get("/api/v1/cached/jp/list")
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()

	if server.calls.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", server.calls.Load())
	}
	for index, response := range responses {
		label := "response " + strconv.Itoa(index)
		expectResponse(t, label, response, http.StatusOK, responses[0].Body.String())
		expectHeaders(t, label, response.Header(), map[string]string{
			HeaderCDNCacheControl: "max-age=90, stale-while-revalidate=0",
			"ETag":                responses[0].Header().Get("ETag"),
		})
	}
}
