package responsecache

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	apimetric "go.opentelemetry.io/otel/metric"
	"golang.org/x/sync/singleflight"

	"sekai-master-api/internal/logging"
	"sekai-master-api/internal/transport/http/cachehint"
	"sekai-master-api/internal/transport/http/middleware"
)

// HeaderName tells clients how the cache answered: hit, miss, or bypass.
const HeaderName = "X-Cache"

// keyPrefix is versioned with the entry encoding (entryVersion), so a build
// never reads another encoding's entries.
const keyPrefix = "sekai-master-api:cache:v2:"

// minTTL is the shortest lifetime worth storing; a response that changes
// sooner is served uncached.
const minTTL = time.Second

// revisionRecheckTimeout bounds the revision read before a store, like the
// store's own 50 ms default (CACHE_REDIS_TIMEOUT_MS). Requests waiting on the
// same key are answered after it, so it stays short; a slow read only skips
// the store.
const revisionRecheckTimeout = 50 * time.Millisecond

// RevisionSource identifies stored data. Each method reports false while the
// data may be changing or the region is unavailable.
type RevisionSource interface {
	// RegionCacheRevision identifies the region's stored data.
	RegionCacheRevision(ctx context.Context, region string) (string, bool, error)
	// AllRegionsCacheRevision identifies every region's stored data and sync
	// state, for answers that read other regions.
	AllRegionsCacheRevision(ctx context.Context, region string) (string, bool, error)
}

// Options configures a Cache.
type Options struct {
	Store     Store
	Revisions RevisionSource
	// Routes are the gin route patterns (FullPath) that are cached. Each must
	// have a :region parameter, and its response must depend only on its
	// path, query, the region's stored data, the build, and time reported
	// through cachehint.
	Routes []string
	// AcrossRegionRoutes are the Routes whose response also depends on other
	// regions' data or sync state. They are keyed by
	// AllRegionsCacheRevision instead of RegionCacheRevision.
	AcrossRegionRoutes []string
	// Regions are the configured region codes. Only these become the region
	// label of sekai_http_cache_requests_total; any other is "unknown".
	Regions []string
	// Build identifies the binary, so a deploy never serves another build's
	// responses.
	Build         string
	TTL           time.Duration
	MaxEntryBytes int
	// Now defaults to time.Now.
	Now func() time.Time
}

// Cache is the response cache middleware.
type Cache struct {
	options Options
	// routes maps each cached route to whether it is keyed across regions.
	routes       map[string]bool
	flight       singleflight.Group
	requests     apimetric.Int64Counter
	regionLabels middleware.RegionLabels
}

// New returns a Cache for options.
func New(options Options) (*Cache, error) {
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.MaxEntryBytes <= 0 {
		options.MaxEntryBytes = 1 << 20
	}
	requests, err := otel.Meter("sekai-master-api/http").Int64Counter(
		"sekai_http_cache_requests_total",
		apimetric.WithDescription("Response cache lookups by route, region and result (hit, miss, bypass, skip, error)."),
	)
	if err != nil {
		return nil, err
	}
	routes := make(map[string]bool, len(options.Routes))
	for _, route := range options.Routes {
		routes[route] = false
	}
	for _, route := range options.AcrossRegionRoutes {
		if _, cached := routes[route]; !cached {
			return nil, fmt.Errorf("response cache: across-region route %s is not in Routes", route)
		}
		routes[route] = true
	}
	return &Cache{options: options, routes: routes, requests: requests, regionLabels: middleware.NewRegionLabels(options.Regions)}, nil
}

// Middleware caches the allowlisted routes and passes every other request on.
func (cache *Cache) Middleware() gin.HandlerFunc {
	return cache.handle
}

func (cache *Cache) handle(c *gin.Context) {
	route := c.FullPath()
	if _, allowed := cache.routes[route]; !allowed || c.Request.Method != http.MethodGet {
		c.Next()
		return
	}

	ctx := c.Request.Context()
	region := strings.ToLower(strings.TrimSpace(c.Param("region")))
	revision, ok, err := cache.revision(ctx, route, region)
	if err != nil || !ok {
		cache.bypass(c, route, region, err)
		return
	}

	key := cache.key(route, region, revision, c.Request.URL)
	raw, found, err := cache.options.Store.Get(ctx, key)
	if err != nil {
		cache.bypass(c, route, region, err)
		return
	}
	if found {
		if value, decodeErr := decodeEntry(raw); decodeErr == nil {
			cache.count(ctx, route, region, "hit")
			writeEntry(c, value, "hit")
			return
		}
	}

	// Concurrent misses for one key share a single handler run: the first
	// request runs the handler, the others replay its response.
	leader := false
	shared, _, _ := cache.flight.Do(key, func() (any, error) {
		leader = true
		return cache.fill(c, route, key, region, revision), nil
	})
	if leader {
		return
	}
	cache.count(ctx, route, region, "miss")
	if value, ok := shared.(*entry); ok && value != nil {
		writeEntry(c, *value, "miss")
		return
	}
	c.Header(HeaderName, "miss")
	c.Next()
}

// fill runs the handler, stores a cacheable response, and returns it for
// requests waiting on the same key (nil when it is not cacheable).
func (cache *Cache) fill(c *gin.Context, route, key, region, revision string) *entry {
	hintCtx, hint := cachehint.WithHint(c.Request.Context())
	c.Request = c.Request.WithContext(hintCtx)
	recorder := &recorder{ResponseWriter: c.Writer, limit: cache.options.MaxEntryBytes}
	c.Writer = recorder
	c.Header(HeaderName, "miss")

	c.Next()

	cache.count(hintCtx, route, region, "miss")
	if recorder.Status() != http.StatusOK || recorder.overflow {
		return nil
	}
	value := &entry{
		status:      http.StatusOK,
		contentType: recorder.Header().Get("Content-Type"),
		body:        bytes.Clone(recorder.body.Bytes()),
	}

	ttl := cache.options.TTL
	if until, ok := hint.Until(); ok {
		value.validUntil = until
		if remaining := until.Sub(cache.options.Now()); remaining < ttl {
			ttl = remaining
		}
	}
	if ttl < minTTL {
		return value
	}
	// The response is already sent; storing it must not depend on the client
	// staying connected.
	storeCtx := context.WithoutCancel(hintCtx)
	if !cache.revisionUnchanged(storeCtx, route, region, revision) {
		return value
	}
	if err := cache.options.Store.Set(storeCtx, key, encodeEntry(*value), ttl); err != nil {
		cache.count(hintCtx, route, region, "error")
		logging.FromContext(hintCtx).Warnw("response cache store failed", "component", "response-cache", "route", route, "error", err)
	}
	return value
}

// revisionUnchanged reports whether the route's revision (cache.revision) is
// still the one the key was made with. A sync that started or finished while the handler
// ran may have changed the data the handler read, so its answer must not be
// stored under the old revision: that skip counts as "skip". A failed read
// skips the store too and counts as "error".
func (cache *Cache) revisionUnchanged(ctx context.Context, route, region, revision string) bool {
	ctx, cancel := context.WithTimeout(ctx, revisionRecheckTimeout)
	defer cancel()
	current, ok, err := cache.revision(ctx, route, region)
	if err != nil {
		cache.count(ctx, route, region, "error")
		logging.FromContext(ctx).Warnw("response cache revision recheck failed", "component", "response-cache", "route", route, "error", err)
		return false
	}
	if !ok || current != revision {
		cache.count(ctx, route, region, "skip")
		return false
	}
	return true
}

// revision identifies the data route's answers for region depend on: the
// region's revision, or every region's for a route keyed across regions.
func (cache *Cache) revision(ctx context.Context, route, region string) (string, bool, error) {
	if cache.routes[route] {
		return cache.options.Revisions.AllRegionsCacheRevision(ctx, region)
	}
	return cache.options.Revisions.RegionCacheRevision(ctx, region)
}

func (cache *Cache) bypass(c *gin.Context, route, region string, err error) {
	result := "bypass"
	if err != nil {
		result = "error"
		logging.FromContext(c.Request.Context()).Warnw("response cache bypassed", "component", "response-cache", "route", route, "error", err)
	}
	cache.count(c.Request.Context(), route, region, result)
	c.Header(HeaderName, "bypass")
	c.Next()
}

func (cache *Cache) count(ctx context.Context, route, region, result string) {
	cache.requests.Add(ctx, 1, apimetric.WithAttributes(
		attribute.String("route", route),
		attribute.String("region", cache.regionLabels.Of(region)),
		attribute.String("result", result),
	))
}

// key hashes everything a cached response depends on.
func (cache *Cache) key(route, region, revision string, requestURL *url.URL) string {
	hash := sha256.New()
	for _, part := range []string{cache.options.Build, region, revision, route, requestURL.Path, normalizedQuery(requestURL.Query())} {
		hash.Write([]byte(part))
		hash.Write([]byte{0})
	}
	return keyPrefix + hex.EncodeToString(hash.Sum(nil))
}

// normalizedQuery sorts the keys and keeps each key's values in order.
func normalizedQuery(values url.Values) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		for _, value := range values[key] {
			parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(value))
		}
	}
	return strings.Join(parts, "&")
}

// writeEntry answers with a stored or shared response. The handler does not
// run, so the entry reports the validity the handler reported, for the layers
// around the cache (the edge cache headers).
func writeEntry(c *gin.Context, value entry, result string) {
	cachehint.ValidUntil(c.Request.Context(), value.validUntil)
	c.Header(HeaderName, result)
	c.Data(value.status, value.contentType, value.body)
	c.Abort()
}

// recorder copies the response body, up to limit bytes, while writing it.
type recorder struct {
	gin.ResponseWriter
	body     bytes.Buffer
	limit    int
	overflow bool
}

func (writer *recorder) Write(data []byte) (int, error) {
	writer.capture(len(data), func() { writer.body.Write(data) })
	return writer.ResponseWriter.Write(data)
}

func (writer *recorder) WriteString(data string) (int, error) {
	writer.capture(len(data), func() { writer.body.WriteString(data) })
	return writer.ResponseWriter.WriteString(data)
}

func (writer *recorder) capture(size int, write func()) {
	if writer.overflow {
		return
	}
	if writer.body.Len()+size > writer.limit {
		writer.overflow = true
		writer.body.Reset()
		return
	}
	write()
}
