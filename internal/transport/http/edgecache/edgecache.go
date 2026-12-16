// Package edgecache sets the response headers that let Cloudflare and
// browsers cache successful public GET answers (docs/api.md, "Caching
// Headers").
//
// Every answer starts as `Cache-Control: private, no-store` (DefaultNoStore,
// installed host-wide). A GET of a classified route also gets
// `Access-Control-Allow-Origin: *`, and its 200 answer, if the route is
// cacheable, gets `Cache-Control: public, max-age=0`, a
// `Cloudflare-CDN-Cache-Control` freshness bounded by what the handler
// reported through cachehint, a `Cache-Tag`, and a weak ETag over its body.
package edgecache

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/transport/http/cachehint"
)

// Header names.
const (
	HeaderCDNCacheControl = "Cloudflare-CDN-Cache-Control"
	HeaderCacheTag        = "Cache-Tag"

	headerCacheControl  = "Cache-Control"
	headerAllowOrigin   = "Access-Control-Allow-Origin"
	headerETag          = "ETag"
	headerContentType   = "Content-Type"
	headerContentLength = "Content-Length"
	headerIfNoneMatch   = "If-None-Match"
)

const (
	cacheControlPublic  = "public, max-age=0"
	cacheControlNoStore = "private, no-store"
	// maxBufferBytes bounds the body buffered for the ETag. A larger body
	// streams through without one.
	maxBufferBytes = 4 << 20
)

// Tier names how long the edge may keep a route's 200 answers. Its lifetimes
// depend on whether the edge is purged after each sync (Options.Purged).
type Tier uint8

const (
	// TierNever is a public route that must not be cached.
	TierNever Tier = iota
	// TierLive answers change with schedules: events, gachas, virtual lives,
	// news, versions, and cross-region availability.
	TierLive
	// TierCatalogue answers change only with a sync.
	TierCatalogue
)

// Policy is the tier of a route's 200 answers.
type Policy struct {
	Tier Tier
	// CrossRegion marks a route whose answer depends on other regions' data
	// or sync state. Its answers are also tagged region-all, so a purge of
	// any region's tags (which always includes region-all) refreshes them.
	CrossRegion bool
}

// AcrossRegions returns policy marked CrossRegion.
func (policy Policy) AcrossRegions() Policy {
	policy.CrossRegion = true
	return policy
}

// The tiers.
var (
	Live      = Policy{Tier: TierLive}
	Catalogue = Policy{Tier: TierCatalogue}
	Never     = Policy{Tier: TierNever}
)

// Cacheable reports whether the edge may keep the route's 200 answers.
func (policy Policy) Cacheable() bool {
	return policy.Tier != TierNever
}

// Lifetime is the edge max-age (Fresh) and stale-while-revalidate (Stale) of
// a tier.
type Lifetime struct {
	Fresh time.Duration
	Stale time.Duration
}

// Lifetimes returns the tier lifetimes. Without a purge after each sync the
// edge only learns of new data when an answer expires, so freshness is short;
// with it (EDGE_CACHE_PURGE_ENABLED), a sync purges the region's tags and
// freshness is long.
func Lifetimes(purged bool) map[Tier]Lifetime {
	if purged {
		return map[Tier]Lifetime{
			TierLive:      {Fresh: 24 * time.Hour, Stale: 30 * 24 * time.Hour},
			TierCatalogue: {Fresh: 7 * 24 * time.Hour, Stale: 30 * 24 * time.Hour},
		}
	}
	return map[Tier]Lifetime{
		TierLive:      {Fresh: time.Minute, Stale: time.Hour},
		TierCatalogue: {Fresh: 5 * time.Minute, Stale: 7 * 24 * time.Hour},
	}
}

// Options configures Middleware.
type Options struct {
	// Routes classifies every public GET route pattern (gin FullPath).
	Routes map[string]Policy
	// Regions are the configured region codes, lower-cased. Only these are
	// written into Cache-Tag.
	Regions []string
	// Purged selects the long tier lifetimes (Lifetimes): the edge is purged
	// by tag after each successful region sync.
	Purged bool
	// MaxBufferBytes defaults to 4 MiB.
	MaxBufferBytes int
	// Now defaults to time.Now.
	Now func() time.Time
}

// Edge is the edge cache header middleware.
type Edge struct {
	options   Options
	regions   map[string]struct{}
	lifetimes map[Tier]Lifetime
}

// New returns an Edge for options.
func New(options Options) *Edge {
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.MaxBufferBytes <= 0 {
		options.MaxBufferBytes = maxBufferBytes
	}
	regions := make(map[string]struct{}, len(options.Regions))
	for _, region := range options.Regions {
		regions[strings.ToLower(strings.TrimSpace(region))] = struct{}{}
	}
	return &Edge{options: options, regions: regions, lifetimes: Lifetimes(options.Purged)}
}

// DefaultNoStore marks every answer `Cache-Control: private, no-store`
// unless something later in the chain sets its own Cache-Control. Install it
// on the engine, before any middleware that may answer (the startup gate),
// so that admin, internal, docs, probe, startup-gate and unmatched-route
// answers never fall back to an edge default TTL. It also runs for the
// engine's 404 answers.
func DefaultNoStore() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header(headerCacheControl, cacheControlNoStore)
		c.Next()
	}
}

// EngineHandlers returns the engine-wide handlers (DefaultNoStore), or none
// for a nil Edge.
func (edge *Edge) EngineHandlers() []gin.HandlerFunc {
	if edge == nil {
		return nil
	}
	return []gin.HandlerFunc{DefaultNoStore()}
}

// Middleware sets the headers on GET requests of the classified routes and
// passes every other request on untouched.
func (edge *Edge) Middleware() gin.HandlerFunc {
	return edge.handle
}

// RouteHandlers returns Middleware for the route group, or none for a nil
// Edge.
func (edge *Edge) RouteHandlers() []gin.HandlerFunc {
	if edge == nil {
		return nil
	}
	return []gin.HandlerFunc{edge.Middleware()}
}

func (edge *Edge) handle(c *gin.Context) {
	policy, classified := edge.options.Routes[c.FullPath()]
	if !classified || c.Request.Method != http.MethodGet {
		c.Next()
		return
	}

	c.Header(headerAllowOrigin, "*")
	if !policy.Cacheable() {
		c.Header(headerCacheControl, cacheControlNoStore)
		c.Next()
		return
	}

	ctx, hint := cachehint.WithHint(c.Request.Context())
	c.Request = c.Request.WithContext(ctx)
	original := c.Writer
	writer := &bufferedWriter{
		ResponseWriter: original,
		status:         original.Status(),
		limit:          edge.options.MaxBufferBytes,
	}
	writer.onStream = func() { edge.setHeaders(c, policy, hint, writer.status, nil) }
	c.Writer = writer
	completed := false
	defer func() {
		// A panic leaves the buffer unsent: the recovery middleware answers
		// on the original writer, and that answer is never cached.
		if !completed {
			c.Writer = original
			if !writer.streaming {
				original.Header().Set(headerCacheControl, cacheControlNoStore)
			}
		}
	}()

	c.Next()

	completed = true
	c.Writer = original
	writer.finish(func(body []byte) bool {
		return edge.setHeaders(c, policy, hint, writer.status, body)
	})
}

// setHeaders sets the cache headers for an answer with status. With a body
// it also sets the ETag and reports whether the request's If-None-Match
// matches it.
func (edge *Edge) setHeaders(c *gin.Context, policy Policy, hint *cachehint.Hint, status int, body []byte) bool {
	header := c.Writer.Header()
	fresh, stale, ok := edge.lifetime(policy, hint)
	if status != http.StatusOK || !ok {
		header.Set(headerCacheControl, cacheControlNoStore)
		return false
	}
	header.Set(headerCacheControl, cacheControlPublic)
	header.Set(HeaderCDNCacheControl, "max-age="+strconv.FormatInt(fresh, 10)+", stale-while-revalidate="+strconv.FormatInt(stale, 10))
	header.Set(HeaderCacheTag, edge.cacheTag(c, policy))
	if body == nil {
		return false
	}
	etag := entityTag(header.Get(headerContentType), body)
	header.Set(headerETag, etag)
	return etagMatches(c.GetHeader(headerIfNoneMatch), etag)
}

// lifetime returns the edge freshness and stale-while-revalidate seconds,
// bounded so that neither outlives the moment the handler reported. It
// reports false when the answer changes within a second.
func (edge *Edge) lifetime(policy Policy, hint *cachehint.Hint) (int64, int64, bool) {
	lifetime := edge.lifetimes[policy.Tier]
	fresh := int64(lifetime.Fresh / time.Second)
	stale := int64(lifetime.Stale / time.Second)
	until, reported := hint.Until()
	if !reported {
		return fresh, stale, true
	}
	remaining := int64(until.Sub(edge.options.Now()) / time.Second)
	if remaining < 1 {
		return 0, 0, false
	}
	fresh = min(fresh, remaining)
	stale = min(stale, remaining-fresh)
	return fresh, stale, true
}

// cacheTag names the answer for a purge by tag: every answer carries
// master-data; region-less and cross-region routes carry region-all; routes
// with a configured :region carry region-<region>. A region that is not
// configured is never written into the header.
func (edge *Edge) cacheTag(c *gin.Context, policy Policy) string {
	tag := "master-data"
	param, hasRegion := c.Params.Get("region")
	if policy.CrossRegion || !hasRegion {
		tag += ",region-all"
	}
	if hasRegion {
		region := strings.ToLower(strings.TrimSpace(param))
		if _, ok := edge.regions[region]; ok {
			tag += ",region-" + region
		}
	}
	return tag
}

// entityTag is a weak ETag over the content type and the body.
func entityTag(contentType string, body []byte) string {
	hash := sha256.New()
	hash.Write([]byte(contentType))
	hash.Write([]byte{0})
	hash.Write(body)
	return `W/"` + hex.EncodeToString(hash.Sum(nil)[:16]) + `"`
}

// etagMatches applies the weak comparison of If-None-Match (RFC 9110,
// 13.1.2).
func etagMatches(ifNoneMatch, etag string) bool {
	if ifNoneMatch == "" {
		return false
	}
	want := strings.TrimPrefix(etag, "W/")
	for candidate := range strings.SplitSeq(ifNoneMatch, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || strings.TrimPrefix(candidate, "W/") == want {
			return true
		}
	}
	return false
}

// bufferedWriter holds the status and body until the handler returns, so
// the headers can depend on the final status, the reported validity, and
// the body. A body over limit is streamed instead: the headers are decided
// when it overflows, without an ETag.
type bufferedWriter struct {
	gin.ResponseWriter
	status    int
	written   bool
	body      bytes.Buffer
	limit     int
	streaming bool
	onStream  func()
}

// WriteHeader ignores a status change once the body has started, as gin's
// writer does.
func (writer *bufferedWriter) WriteHeader(code int) {
	if writer.streaming || writer.written || code <= 0 {
		return
	}
	writer.status = code
}

func (writer *bufferedWriter) WriteHeaderNow() {
	if writer.streaming {
		writer.ResponseWriter.WriteHeaderNow()
		return
	}
	writer.written = true
}

func (writer *bufferedWriter) Write(data []byte) (int, error) {
	writer.written = true
	if !writer.streaming && writer.body.Len()+len(data) > writer.limit {
		if err := writer.stream(); err != nil {
			return 0, err
		}
	}
	if writer.streaming {
		return writer.ResponseWriter.Write(data)
	}
	return writer.body.Write(data)
}

func (writer *bufferedWriter) WriteString(data string) (int, error) {
	return writer.Write([]byte(data))
}

func (writer *bufferedWriter) Status() int {
	return writer.status
}

func (writer *bufferedWriter) Size() int {
	if writer.streaming {
		return writer.ResponseWriter.Size()
	}
	if !writer.written {
		return -1
	}
	return writer.body.Len()
}

func (writer *bufferedWriter) Written() bool {
	return writer.written
}

// Flush is deferred until the response is streamed: flushing earlier would
// send the headers before they are decided.
func (writer *bufferedWriter) Flush() {
	if writer.streaming {
		writer.ResponseWriter.Flush()
	}
}

// stream decides the headers and sends what is buffered.
func (writer *bufferedWriter) stream() error {
	writer.streaming = true
	writer.onStream()
	writer.ResponseWriter.WriteHeader(writer.status)
	buffered := writer.body.Bytes()
	writer.body = bytes.Buffer{}
	if len(buffered) == 0 {
		return nil
	}
	_, err := writer.ResponseWriter.Write(buffered)
	return err
}

// finish sends a buffered response once. decide sets the headers for the
// body and reports whether the request is answered by 304 Not Modified.
func (writer *bufferedWriter) finish(decide func(body []byte) bool) {
	if writer.streaming {
		return
	}
	underlying := writer.ResponseWriter
	if decide(writer.body.Bytes()) {
		header := underlying.Header()
		header.Del(headerContentType)
		header.Del(headerContentLength)
		underlying.WriteHeader(http.StatusNotModified)
		underlying.WriteHeaderNow()
		return
	}
	underlying.WriteHeader(writer.status)
	if writer.body.Len() > 0 {
		_, _ = underlying.Write(writer.body.Bytes())
		return
	}
	if writer.written {
		underlying.WriteHeaderNow()
	}
}
