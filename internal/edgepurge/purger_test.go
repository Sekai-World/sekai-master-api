package edgepurge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

const (
	testZone  = "zone-placeholder"
	testToken = "token-placeholder-do-not-log"
)

// answer is one scripted Cloudflare answer.
type answer struct {
	status     int
	body       string
	retryAfter string
}

var (
	okAnswer        = answer{status: http.StatusOK, body: `{"success":true,"errors":[],"messages":[],"result":{"id":"x"}}`}
	notOKAnswer     = answer{status: http.StatusOK, body: `{"success":false,"errors":[{"code":1134,"message":"temporarily unavailable"}]}`}
	unavailable     = answer{status: http.StatusServiceUnavailable, body: `{"success":false,"errors":[{"code":10000,"message":"upstream"}]}`}
	forbiddenAnswer = answer{status: http.StatusForbidden, body: `{"success":false,"errors":[{"code":10000,"message":"Authentication error"}]}`}
)

type received struct {
	at            time.Time
	path          string
	authorization string
	tags          []string
}

// cloudflare is a fake purge API that answers from a script; past its end it
// answers okAnswer.
type cloudflare struct {
	t        *testing.T
	server   *httptest.Server
	mu       sync.Mutex
	script   []answer
	requests []received
	arrived  chan struct{}
	block    chan struct{}
}

func newCloudflare(t *testing.T, script ...answer) *cloudflare {
	t.Helper()
	fake := &cloudflare{t: t, script: script, arrived: make(chan struct{}, 100)}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)
	return fake
}

func (fake *cloudflare) serve(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Tags []string `json:"tags"`
	}
	_ = json.NewDecoder(request.Body).Decode(&body)
	fake.mu.Lock()
	fake.requests = append(fake.requests, received{at: time.Now(), path: request.URL.Path, authorization: request.Header.Get("Authorization"), tags: body.Tags})
	next := okAnswer
	if len(fake.script) > 0 {
		next, fake.script = fake.script[0], fake.script[1:]
	}
	block := fake.block
	fake.mu.Unlock()
	fake.arrived <- struct{}{}
	if block != nil {
		select {
		case <-block:
		case <-request.Context().Done():
			return
		}
	}
	if next.retryAfter != "" {
		writer.Header().Set("Retry-After", next.retryAfter)
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(next.status)
	_, _ = writer.Write([]byte(next.body))
}

func (fake *cloudflare) received() []received {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return slices.Clone(fake.requests)
}

// waitForRequests waits until n requests arrived.
func (fake *cloudflare) waitForRequests(n int, within time.Duration) {
	fake.t.Helper()
	deadline := time.After(within)
	for len(fake.received()) < n {
		select {
		case <-fake.arrived:
		case <-deadline:
			fake.t.Fatalf("got %d purge requests, want %d", len(fake.received()), n)
		}
	}
}

// harness is a Purger with fast timings, its log, and its metric.
type harness struct {
	purger *Purger
	logs   *observer.ObservedLogs
	reader *sdkmetric.ManualReader
}

func newHarness(t *testing.T, baseURL string, tweak func(*Options)) *harness {
	t.Helper()
	previous := otel.GetMeterProvider()
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	t.Cleanup(func() { otel.SetMeterProvider(previous) })

	core, logs := observer.New(zap.DebugLevel)
	options := Options{
		ZoneID:         testZone,
		APIToken:       testToken,
		BaseURL:        baseURL,
		Regions:        []string{"jp", "EN"},
		ExtraTags:      []string{"site-pages"},
		Debounce:       30 * time.Millisecond,
		MinInterval:    time.Millisecond,
		BaseBackoff:    time.Millisecond,
		MaxBackoff:     5 * time.Millisecond,
		RequestTimeout: 2 * time.Second,
		Logger:         zap.New(core).Sugar(),
	}
	if tweak != nil {
		tweak(&options)
	}
	purger, err := New(options)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() { _ = purger.Close(context.Background()) })
	return &harness{purger: purger, logs: logs, reader: reader}
}

// outcomes returns the purge metric by "trigger/outcome".
func (h *harness) outcomes(t *testing.T) map[string]int64 {
	t.Helper()
	var collected metricdata.ResourceMetrics
	if err := h.reader.Collect(context.Background(), &collected); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int64{}
	for _, scope := range collected.ScopeMetrics {
		for _, metric := range scope.Metrics {
			sum, ok := metric.Data.(metricdata.Sum[int64])
			if !ok || metric.Name != "sekai_edge_cache_purge_attempts_total" {
				continue
			}
			for _, point := range sum.DataPoints {
				trigger, _ := point.Attributes.Value(attribute.Key("trigger"))
				outcome, _ := point.Attributes.Value(attribute.Key("outcome"))
				counts[trigger.AsString()+"/"+outcome.AsString()] += point.Value
			}
		}
	}
	return counts
}

// expectNoTokenInLogs fails if any log entry carries the API token.
func (h *harness) expectNoTokenInLogs(t *testing.T) {
	t.Helper()
	for _, entry := range h.logs.All() {
		text := entry.Message + fmt.Sprint(entry.ContextMap())
		if strings.Contains(text, testToken) {
			t.Fatalf("log entry %q leaks the API token", text)
		}
	}
}

func TestPurgeRegionsRetriesAndOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		script   []answer
		wantErr  bool
		requests int
		outcomes map[string]int64
	}{
		{"success", []answer{okAnswer}, false, 1, map[string]int64{"manual/success": 1}},
		{"success false then success", []answer{notOKAnswer, okAnswer}, false, 2, map[string]int64{"manual/retry": 1, "manual/success": 1}},
		{"5xx then success", []answer{unavailable, {status: http.StatusBadGateway, body: "<html>"}, okAnswer}, false, 3, map[string]int64{"manual/retry": 2, "manual/success": 1}},
		{"final failure after max attempts", []answer{unavailable, unavailable, notOKAnswer, unavailable, okAnswer}, true, 4, map[string]int64{"manual/retry": 3, "manual/failed": 1}},
		{"4xx is not retried", []answer{forbiddenAnswer, okAnswer}, true, 1, map[string]int64{"manual/failed": 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := newCloudflare(t, tc.script...)
			h := newHarness(t, fake.server.URL+"/client/v4/", nil)

			tags, err := h.purger.PurgeRegions(context.Background(), []string{"jp"})
			if (err != nil) != tc.wantErr {
				t.Fatalf("PurgeRegions() error = %v, want error %v", err, tc.wantErr)
			}
			if err == nil && !slices.Equal(tags, []string{"region-all", "region-jp", "site-pages"}) {
				t.Fatalf("tags = %v", tags)
			}
			if err != nil && strings.Contains(err.Error(), testToken) {
				t.Fatalf("error %q leaks the API token", err)
			}
			requests := fake.received()
			if len(requests) != tc.requests {
				t.Fatalf("requests = %d, want %d", len(requests), tc.requests)
			}
			for _, request := range requests {
				if request.path != "/client/v4/zones/"+testZone+"/purge_cache" || request.authorization != "Bearer "+testToken {
					t.Fatalf("request to %s with Authorization %q", request.path, request.authorization)
				}
			}
			if got := h.outcomes(t); !mapsEqual(got, tc.outcomes) {
				t.Fatalf("outcomes = %v, want %v", got, tc.outcomes)
			}
			h.expectNoTokenInLogs(t)
		})
	}
}

func TestPurgeHonoursRetryAfter(t *testing.T) {
	fake := newCloudflare(t, answer{status: http.StatusTooManyRequests, body: `{"success":false,"errors":[{"code":971,"message":"rate limited"}]}`, retryAfter: "1"}, okAnswer)
	h := newHarness(t, fake.server.URL, nil)

	if _, err := h.purger.PurgeRegions(context.Background(), nil); err != nil {
		t.Fatalf("PurgeRegions() error = %v", err)
	}
	requests := fake.received()
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	if gap := requests[1].at.Sub(requests[0].at); gap < 900*time.Millisecond {
		t.Fatalf("retried after %s, want the 1s Retry-After", gap)
	}
	if got := h.outcomes(t); !mapsEqual(got, map[string]int64{"manual/retry": 1, "manual/success": 1}) {
		t.Fatalf("outcomes = %v", got)
	}
}

func TestNetworkFailureIsCountedAndLoggedWithoutToken(t *testing.T) {
	fake := newCloudflare(t)
	fake.server.Close()
	h := newHarness(t, fake.server.URL, nil)

	_, err := h.purger.PurgeRegions(context.Background(), []string{"en"})
	if err == nil {
		t.Fatal("PurgeRegions() = nil, want a network error")
	}
	if strings.Contains(err.Error(), testToken) {
		t.Fatalf("error %q leaks the API token", err)
	}
	if got := h.outcomes(t); !mapsEqual(got, map[string]int64{"manual/retry": 3, "manual/failed": 1}) {
		t.Fatalf("outcomes = %v", got)
	}
	if failures := h.logs.FilterMessage("edge cache purge failed").Len(); failures != 1 {
		t.Fatalf("logged %d final failures, want 1", failures)
	}
	h.expectNoTokenInLogs(t)
}

func TestRegionSyncedCoalescesIntoOneRequest(t *testing.T) {
	fake := newCloudflare(t)
	h := newHarness(t, fake.server.URL, func(options *Options) { options.Debounce = 100 * time.Millisecond })

	for _, region := range []string{"jp", "en", " JP ", "zz"} {
		h.purger.RegionSynced(region, true)
	}
	fake.waitForRequests(1, 2*time.Second)
	time.Sleep(150 * time.Millisecond)

	requests := fake.received()
	if len(requests) != 1 {
		t.Fatalf("requests = %d, want the regions merged into 1", len(requests))
	}
	if want := []string{"region-all", "region-en", "region-jp", "site-pages"}; !slices.Equal(requests[0].tags, want) {
		t.Fatalf("tags = %v, want %v (de-duplicated, configured regions only)", requests[0].tags, want)
	}
	if got := h.outcomes(t); !mapsEqual(got, map[string]int64{"background/success": 1}) {
		t.Fatalf("outcomes = %v", got)
	}

	// A region finishing later starts a new window; the first purge's
	// follow-up is not due yet, so it is not sent with it.
	h.purger.RegionSynced("en", true)
	fake.waitForRequests(2, 2*time.Second)
	if want := []string{"region-all", "region-en", "site-pages"}; !slices.Equal(fake.received()[1].tags, want) {
		t.Fatalf("second tags = %v, want %v", fake.received()[1].tags, want)
	}
}

func TestRequestsStayWithinRateLimit(t *testing.T) {
	if perMinute := int(time.Minute / DefaultMinInterval); perMinute >= 5 {
		t.Fatalf("DefaultMinInterval allows %d requests a minute, want fewer than Cloudflare's 5", perMinute)
	}
	const interval = 40 * time.Millisecond
	fake := newCloudflare(t, unavailable, okAnswer)
	h := newHarness(t, fake.server.URL, func(options *Options) { options.MinInterval = interval })

	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, err := h.purger.PurgeRegions(context.Background(), []string{"jp"}); err != nil {
				t.Errorf("PurgeRegions() error = %v", err)
			}
		})
	}
	wg.Wait()

	requests := fake.received()
	if len(requests) != 4 {
		t.Fatalf("requests = %d, want 3 purges and 1 retry", len(requests))
	}
	slices.SortFunc(requests, func(a, b received) int { return a.at.Compare(b.at) })
	const tolerance = 10 * time.Millisecond
	for index := 1; index < len(requests); index++ {
		if elapsed := requests[index].at.Sub(requests[0].at); elapsed < time.Duration(index)*interval-tolerance {
			t.Fatalf("request %d came %s after the first, want at least %s (retries included)", index, elapsed, time.Duration(index)*interval)
		}
	}
}

func TestManualPurgeTags(t *testing.T) {
	fake := newCloudflare(t)
	h := newHarness(t, fake.server.URL, func(options *Options) { options.ExtraTags = []string{" Site-Pages ", "site-pages"} })

	for _, tc := range []struct {
		regions []string
		want    []string
	}{
		{nil, []string{"master-data", "site-pages"}},
		{[]string{" ", ""}, []string{"master-data", "site-pages"}},
		{[]string{"JP", "en", "jp"}, []string{"region-all", "region-en", "region-jp", "site-pages"}},
	} {
		tags, err := h.purger.PurgeRegions(context.Background(), tc.regions)
		if err != nil || !slices.Equal(tags, tc.want) {
			t.Fatalf("PurgeRegions(%v) = %v, %v; want %v", tc.regions, tags, err, tc.want)
		}
	}

	before := len(fake.received())
	if _, err := h.purger.PurgeRegions(context.Background(), []string{"jp", "zz"}); !errors.Is(err, ErrUnknownRegion) {
		t.Fatalf("PurgeRegions(zz) error = %v, want ErrUnknownRegion", err)
	}
	if len(fake.received()) != before {
		t.Fatal("an unknown region must not send a request")
	}
}

func TestUnconfiguredPurgerIsNoOp(t *testing.T) {
	var purger *Purger
	purger.RegionSynced("jp", true)
	if err := purger.Close(context.Background()); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	if _, err := purger.PurgeRegions(context.Background(), nil); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("PurgeRegions() error = %v, want ErrNotConfigured", err)
	}

	for _, options := range []Options{
		{APIToken: testToken, BaseURL: "http://127.0.0.1"},
		{ZoneID: testZone, BaseURL: "http://127.0.0.1"},
		{ZoneID: testZone, APIToken: testToken},
	} {
		if _, err := New(options); err == nil || strings.Contains(err.Error(), testToken) {
			t.Fatalf("New(incomplete) error = %v, want an error without the token", err)
		}
	}
}

// On shutdown a pending purge is flushed at once instead of waiting for the
// debounce, and regions finishing afterwards are dropped.
func TestCloseFlushesPendingPurge(t *testing.T) {
	fake := newCloudflare(t)
	h := newHarness(t, fake.server.URL, func(options *Options) { options.Debounce = time.Hour })

	h.purger.RegionSynced("jp", true)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := h.purger.Close(ctx); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	requests := fake.received()
	if len(requests) != 1 || !slices.Equal(requests[0].tags, []string{"region-all", "region-jp", "site-pages"}) {
		t.Fatalf("requests = %+v, want the pending purge flushed", requests)
	}

	h.purger.RegionSynced("en", true)
	if err := h.purger.Close(ctx); err != nil {
		t.Fatalf("second Close() = %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if len(fake.received()) != 1 {
		t.Fatal("a region finishing after Close must not be purged")
	}
}

// A flush that outlives the shutdown deadline is cancelled, logged, and
// counted as failed; Close returns promptly with an error.
func TestCloseDropsFlushAtDeadline(t *testing.T) {
	fake := newCloudflare(t)
	block := make(chan struct{})
	fake.mu.Lock()
	fake.block = block
	fake.mu.Unlock()
	t.Cleanup(func() { close(block) })
	h := newHarness(t, fake.server.URL, func(options *Options) { options.Debounce = time.Hour })

	h.purger.RegionSynced("jp", true)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	started := time.Now()
	err := h.purger.Close(ctx)
	if err == nil {
		t.Fatal("Close() = nil, want the deadline error")
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("Close() took %s, want it bounded by the deadline", elapsed)
	}
	if got := h.outcomes(t); got["background/failed"] != 1 || got["background/success"] != 0 {
		t.Fatalf("outcomes = %v, want one failed sync purge", got)
	}
	h.expectNoTokenInLogs(t)
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	for value, want := range map[string]time.Duration{
		"":                              0,
		"7":                             7 * time.Second,
		"-3":                            0,
		"soon":                          0,
		"Wed, 16 Dec 2026 12:00:30 GMT": 30 * time.Second,
		"Wed, 16 Dec 2026 11:59:00 GMT": 0,
	} {
		if got := parseRetryAfter(value, now); got != want {
			t.Fatalf("parseRetryAfter(%q) = %s, want %s", value, got, want)
		}
	}
}

func TestBackoffDoublesUpToMax(t *testing.T) {
	purger := &Purger{options: Options{BaseBackoff: 2 * time.Second, MaxBackoff: time.Minute}}
	for attempt, want := range map[int]time.Duration{1: 2 * time.Second, 2: 4 * time.Second, 3: 8 * time.Second, 6: time.Minute, 40: time.Minute} {
		if got := purger.backoff(attempt); got != want {
			t.Fatalf("backoff(%d) = %s, want %s", attempt, got, want)
		}
	}
}

func mapsEqual(got, want map[string]int64) bool {
	if len(got) != len(want) {
		return false
	}
	for key, value := range want {
		if got[key] != value {
			return false
		}
	}
	return true
}

// The sync-owning process purges everything once at start, covering purges
// lost when a previous process died.
func TestPurgeEverythingSendsMasterData(t *testing.T) {
	fake := newCloudflare(t)
	h := newHarness(t, fake.server.URL, nil)

	h.purger.PurgeEverything()
	fake.waitForRequests(1, 2*time.Second)
	if want := []string{"master-data", "site-pages"}; !slices.Equal(fake.received()[0].tags, want) {
		t.Fatalf("tags = %v, want %v", fake.received()[0].tags, want)
	}
}

// A background purge that fails every attempt is counted as failed, kept,
// and tried again after the requeue delay.
func TestFailedBackgroundPurgeIsRequeued(t *testing.T) {
	fake := newCloudflare(t, unavailable, unavailable, unavailable, unavailable, okAnswer)
	h := newHarness(t, fake.server.URL, func(options *Options) {
		options.RequeueDelay = 50 * time.Millisecond
		options.FollowUpDelay = time.Hour
	})

	h.purger.RegionSynced("jp", true)
	fake.waitForRequests(5, 3*time.Second)
	requests := fake.received()
	for _, request := range requests {
		if !slices.Equal(request.tags, []string{"region-all", "region-jp", "site-pages"}) {
			t.Fatalf("tags = %v, want the jp tags on every attempt", request.tags)
		}
	}
	if gap := requests[4].at.Sub(requests[3].at); gap < 50*time.Millisecond {
		t.Fatalf("requeued after %s, want the requeue delay", gap)
	}
	want := map[string]int64{"background/retry": 3, "background/failed": 1, "background/success": 1}
	deadline := time.Now().Add(2 * time.Second)
	for got := h.outcomes(t); !mapsEqual(got, want); got = h.outcomes(t) {
		if time.Now().After(deadline) {
			t.Fatalf("outcomes = %v, want %v", got, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// After a background purge succeeds, its tags are purged once more after the
// follow-up delay, and only once.
func TestBackgroundPurgeIsFollowedUpOnce(t *testing.T) {
	fake := newCloudflare(t)
	h := newHarness(t, fake.server.URL, func(options *Options) { options.FollowUpDelay = 80 * time.Millisecond })

	h.purger.RegionSynced("en", true)
	fake.waitForRequests(2, 2*time.Second)
	time.Sleep(250 * time.Millisecond)

	requests := fake.received()
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want the purge and one follow-up", len(requests))
	}
	if !slices.Equal(requests[0].tags, requests[1].tags) {
		t.Fatalf("follow-up tags %v, want %v", requests[1].tags, requests[0].tags)
	}
	if gap := requests[1].at.Sub(requests[0].at); gap < 80*time.Millisecond {
		t.Fatalf("followed up after %s, want the follow-up delay", gap)
	}
}

// Close with a context that has already ended drops what is pending at once.
func TestCloseWithExpiredContextDrops(t *testing.T) {
	fake := newCloudflare(t)
	h := newHarness(t, fake.server.URL, func(options *Options) {
		options.Debounce = time.Hour
		options.MinInterval = time.Hour
	})
	if _, err := h.purger.PurgeRegions(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	h.purger.RegionSynced("jp", true)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	if err := h.purger.Close(ctx); err == nil {
		t.Fatal("Close() = nil, want the context error")
	}
	if time.Since(started) > time.Second {
		t.Fatal("Close() with an ended context must return at once")
	}
	if got := len(fake.received()); got != 1 {
		t.Fatalf("requests = %d, want only the manual purge", got)
	}
}

// A run that failed before writing changed only the region's sync state: it
// purges region-all only, keeping the region's own edge copies.
func TestRegionSyncedWithoutDataPurgesOnlyRegionAll(t *testing.T) {
	fake := newCloudflare(t)
	h := newHarness(t, fake.server.URL, nil)

	h.purger.RegionSynced("jp", false)
	fake.waitForRequests(1, 2*time.Second)
	if want := []string{"region-all"}; !slices.Equal(fake.received()[0].tags, want) {
		t.Fatalf("tags = %v, want %v", fake.received()[0].tags, want)
	}
}

// Tags enqueued while a requeue is pending start their own debounce instead
// of waiting for the requeue.
func TestFreshTagsAreNotDelayedByAPendingRequeue(t *testing.T) {
	fake := newCloudflare(t, forbiddenAnswer)
	h := newHarness(t, fake.server.URL, func(options *Options) {
		options.RequeueDelay = time.Hour
		options.FollowUpDelay = time.Hour
	})

	h.purger.RegionSynced("jp", true)
	fake.waitForRequests(1, 2*time.Second)
	started := time.Now()
	h.purger.RegionSynced("en", true)
	fake.waitForRequests(2, 2*time.Second)
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("fresh tags went out after %s, want the 30ms debounce", elapsed)
	}
	// The requeued jp tags ride along in the fresh request.
	if want := []string{"region-all", "region-en", "region-jp", "site-pages"}; !slices.Equal(fake.received()[1].tags, want) {
		t.Fatalf("tags = %v, want %v", fake.received()[1].tags, want)
	}
}

// A follow-up is sent only when due: fresh tags arriving meanwhile go out on
// their own, and every tag is followed up once, no earlier than the delay
// after its latest purge (region-all and site-pages, purged again with en,
// follow up with en's).
func TestFollowUpIsNotPulledForward(t *testing.T) {
	const followUpDelay = 300 * time.Millisecond
	fake := newCloudflare(t)
	h := newHarness(t, fake.server.URL, func(options *Options) { options.FollowUpDelay = followUpDelay })

	h.purger.RegionSynced("jp", true)
	fake.waitForRequests(1, 2*time.Second)
	first := fake.received()[0]
	if !slices.Equal(first.tags, []string{"region-all", "region-jp", "site-pages"}) {
		t.Fatalf("first tags = %v", first.tags)
	}
	time.Sleep(50 * time.Millisecond)
	h.purger.RegionSynced("en", true)
	fake.waitForRequests(2, 2*time.Second)
	if want := []string{"region-all", "region-en", "site-pages"}; !slices.Equal(fake.received()[1].tags, want) {
		t.Fatalf("fresh tags = %v, want %v without the jp follow-up", fake.received()[1].tags, want)
	}

	fake.waitForRequests(4, 3*time.Second)
	time.Sleep(2 * followUpDelay)
	requests := fake.received()
	if len(requests) != 4 {
		t.Fatalf("requests = %d, want 2 purges and their 2 follow-ups", len(requests))
	}
	var followedUp []string
	for _, request := range requests[2:] {
		followedUp = append(followedUp, request.tags...)
		purgedAt := first.at
		if !slices.Contains(request.tags, "region-jp") {
			purgedAt = requests[1].at
		}
		if gap := request.at.Sub(purgedAt); gap < followUpDelay {
			t.Fatalf("follow-up %v after %s, want at least %s", request.tags, gap, followUpDelay)
		}
	}
	slices.Sort(followedUp)
	if want := []string{"region-all", "region-en", "region-jp", "site-pages"}; !slices.Equal(followedUp, want) {
		t.Fatalf("followed-up tags = %v, want each of %v once", followedUp, want)
	}
}

// The startup purge is not followed up.
func TestPurgeEverythingHasNoFollowUp(t *testing.T) {
	fake := newCloudflare(t)
	h := newHarness(t, fake.server.URL, func(options *Options) { options.FollowUpDelay = 50 * time.Millisecond })

	h.purger.PurgeEverything()
	fake.waitForRequests(1, 2*time.Second)
	time.Sleep(200 * time.Millisecond)
	if got := len(fake.received()); got != 1 {
		t.Fatalf("requests = %d, want the startup purge only", got)
	}
}
