package edgecache

import (
	"context"
	"net/http"
	"net/http/httptest"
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
			server := newTestServer(t, 0, okJSON)
			response := server.get(tc.path)
			header := response.Header()
			if response.Code != http.StatusOK || header.Get("Cache-Control") != "public, max-age=0" || header.Get(HeaderCDNCacheControl) != tc.cdn {
				t.Fatalf("%d Cache-Control %q CDN %q, want 200 public and %q", response.Code, header.Get("Cache-Control"), header.Get(HeaderCDNCacheControl), tc.cdn)
			}
			if header.Get(HeaderCacheTag) != tc.tag || header.Get("Access-Control-Allow-Origin") != "*" || !strings.HasPrefix(header.Get("ETag"), `W/"`) {
				t.Fatalf("Cache-Tag %q ACAO %q ETag %q", header.Get(HeaderCacheTag), header.Get("Access-Control-Allow-Origin"), header.Get("ETag"))
			}
			if header.Get("Vary") != "" || header.Get("Access-Control-Allow-Credentials") != "" {
				t.Fatalf("Vary %q credentials %q, want neither", header.Get("Vary"), header.Get("Access-Control-Allow-Credentials"))
			}
			if response.Body.String() != tc.body {
				t.Fatalf("body %q, want %q", response.Body.String(), tc.body)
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
			server := newTestServer(t, 0, validFor(tc.valid))
			response := server.get(tc.path)
			if got := response.Header().Get(HeaderCDNCacheControl); got != tc.cdn || response.Header().Get("Cache-Control") != "public, max-age=0" {
				t.Fatalf("CDN %q Cache-Control %q, want %q public", got, response.Header().Get("Cache-Control"), tc.cdn)
			}
		})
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
	if third.Header().Get(responsecache.HeaderName) != "hit" || third.Header().Get("Cache-Control") != "private, no-store" || third.Header().Get(HeaderCDNCacheControl) != "" {
		t.Fatalf("hit 0.5s before the change: X-Cache %q Cache-Control %q CDN %q, want hit no-store", third.Header().Get(responsecache.HeaderName), third.Header().Get("Cache-Control"), third.Header().Get(HeaderCDNCacheControl))
	}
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
			server := newTestServer(t, 0, tc.respond)
			header := server.get(tc.path).Header()
			if header.Get("Cache-Control") != "private, no-store" {
				t.Fatalf("Cache-Control %q, want private, no-store", header.Get("Cache-Control"))
			}
			for _, name := range []string{HeaderCDNCacheControl, HeaderCacheTag, "ETag"} {
				if header.Get(name) != "" {
					t.Fatalf("%s = %q on a not cacheable answer", name, header.Get(name))
				}
			}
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
		header := response.Header()
		for _, name := range []string{HeaderCDNCacheControl, HeaderCacheTag, "ETag", "Access-Control-Allow-Origin"} {
			if header.Get(name) != "" {
				t.Fatalf("%s = %q, want it unset", name, header.Get(name))
			}
		}
		if header.Get("Cache-Control") != "private, no-store" {
			t.Fatalf("Cache-Control %q, want the private, no-store default", header.Get("Cache-Control"))
		}
		if response.Code != http.StatusOK || response.Body.String() != want {
			t.Fatalf("response changed: %d %q, want 200 %q", response.Code, response.Body.String(), want)
		}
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
				header := response.Header()
				if response.Code != http.StatusNotModified || response.Body.Len() != 0 {
					t.Fatalf("If-None-Match %q: %d with %d bytes, want 304 without a body", ifNoneMatch, response.Code, response.Body.Len())
				}
				if header.Get("ETag") != etag || header.Get(HeaderCDNCacheControl) != first.Header().Get(HeaderCDNCacheControl) || header.Get("Cache-Control") != "public, max-age=0" || header.Get(HeaderCacheTag) != "master-data,region-jp" {
					t.Fatalf("304 headers %v, want the 200's cache headers", header)
				}
			}

			if response := server.do(http.MethodGet, path, map[string]string{"If-None-Match": `W/"stale"`}); response.Code != http.StatusOK || response.Body.String() != first.Body.String() {
				t.Fatalf("mismatched If-None-Match: %d %q, want the full 200", response.Code, response.Body.String())
			}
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
		{"ok", http.StatusOK, "public, max-age=0"},
		{"error", http.StatusInternalServerError, "private, no-store"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestServer(t, 64, func(c *gin.Context, _ time.Time) {
				c.Status(tc.status)
				_, _ = c.Writer.WriteString(body[:40])
				_, _ = c.Writer.WriteString(body[40:])
			})
			response := server.get("/api/v1/plain/jp")
			if response.Code != tc.status || response.Body.String() != body {
				t.Fatalf("%d %d bytes, want %d with the whole body", response.Code, response.Body.Len(), tc.status)
			}
			if response.Header().Get("ETag") != "" || response.Header().Get("Cache-Control") != tc.cacheControl {
				t.Fatalf("ETag %q Cache-Control %q, want no ETag and %q", response.Header().Get("ETag"), response.Header().Get("Cache-Control"), tc.cacheControl)
			}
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
		if response.Code != http.StatusNotFound || response.Header().Get("Cache-Control") != "private, no-store" || response.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("%s %s: %d Cache-Control %q ACAO %q, want 404 no-store without CORS", request.method, request.path, response.Code, response.Header().Get("Cache-Control"), response.Header().Get("Access-Control-Allow-Origin"))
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
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "public, max-age=0" || response.Body.String() != `{"a":1}` {
		t.Fatalf("%d Cache-Control %q body %q, want the 200 that was started", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}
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
		header := response.Header()
		if header.Get(HeaderCDNCacheControl) != "max-age=90, stale-while-revalidate=0" || header.Get("ETag") != responses[0].Header().Get("ETag") || response.Body.String() != responses[0].Body.String() {
			t.Fatalf("response %d: CDN %q ETag %q body %q, want the leader's clamped answer", index, header.Get(HeaderCDNCacheControl), header.Get("ETag"), response.Body.String())
		}
	}
}
