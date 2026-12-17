// Package edgepurge purges Cloudflare's edge cache by tag (docs/api.md,
// "Purging"): in the background whenever a sync may have changed a region's
// answers and once at process start, and on demand from the admin API.
//
// With long edge lifetimes a missed purge is days of stale answers while an
// extra purge is one cheap request, so background purges err on the side of
// purging. They never block or fail the sync. Tags that arrive close together
// are merged into one request after a short debounce; every request (retries
// and manual purges included) waits for a shared slot so this process stays
// under Cloudflare's purge rate limit; failed requests are retried with
// backoff, and a background purge that still fails is requeued and tried again
// later, without delaying tags that arrive meanwhile. Each purge after a sync
// is followed by one more purge of the same tags once a minute has passed
// since that purge, for answers that were computed from the old data and
// reached the edge after it; the startup purge is not followed up. On Close,
// everything ready is sent at once, bounded by the given context; whatever is
// not sent by then, and follow-ups not yet due, is dropped (counted as failed
// when a send was cut short), and the purge at the next process start covers
// it.
package edgepurge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	apimetric "go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"
)

// Tag names, as edgecache writes them into Cache-Tag.
const (
	TagMasterData = "master-data"
	TagRegionAll  = "region-all"
	regionPrefix  = "region-"
)

// Defaults. MinInterval keeps one process at 4 requests a minute, under
// Cloudflare's free-plan limit of 5 purge requests a minute.
const (
	DefaultDebounce       = 10 * time.Second
	DefaultMinInterval    = 15 * time.Second
	DefaultMaxAttempts    = 4
	DefaultBaseBackoff    = 2 * time.Second
	DefaultMaxBackoff     = time.Minute
	DefaultFlushTimeout   = 3 * time.Minute
	DefaultRequestTimeout = 10 * time.Second
	DefaultRequeueDelay   = 5 * time.Minute
	DefaultFollowUpDelay  = time.Minute
	// maxTagsPerRequest is Cloudflare's limit of tags in one purge request.
	maxTagsPerRequest = 100
	maxResponseBytes  = 64 << 10
)

// Triggers, the trigger label of the purge metric.
const (
	// TriggerBackground: after a sync, at process start, follow-ups, and
	// requeued purges.
	TriggerBackground = "background"
	TriggerManual     = "manual"
)

// Outcomes, the outcome label of the purge metric.
const (
	outcomeSuccess = "success"
	outcomeRetry   = "retry"
	outcomeFailed  = "failed"
)

var (
	// ErrNotConfigured is returned by a nil Purger: purging is off in this
	// process.
	ErrNotConfigured = errors.New("edge cache purge is not configured")
	// ErrUnknownRegion is returned for a region that is not configured.
	ErrUnknownRegion = errors.New("region is not configured")
)

// Options configures a Purger. ZoneID, APIToken, and BaseURL are required;
// zero durations and counts take the defaults.
type Options struct {
	ZoneID   string
	APIToken string
	// BaseURL is the Cloudflare API v4 base, without a trailing slash.
	BaseURL string
	// Regions are the configured region codes. Only their tags are sent.
	Regions []string
	// ExtraTags are sent with every purge.
	ExtraTags []string

	Debounce       time.Duration
	MinInterval    time.Duration
	MaxAttempts    int
	BaseBackoff    time.Duration
	MaxBackoff     time.Duration
	FlushTimeout   time.Duration
	RequestTimeout time.Duration
	// RequeueDelay is how long a background purge that failed every attempt
	// waits before it is tried again.
	RequeueDelay time.Duration
	// FollowUpDelay is how long after a background purge its tags are purged
	// once more.
	FollowUpDelay time.Duration
	HTTPClient    *http.Client
	Logger        *zap.SugaredLogger
}

// Purger sends Cloudflare purge-by-tag requests. A nil Purger is valid: it
// ignores RegionSynced, Close does nothing, and PurgeRegions returns
// ErrNotConfigured.
type Purger struct {
	options  Options
	regions  map[string]struct{}
	endpoint string
	logger   *zap.SugaredLogger
	attempts apimetric.Int64Counter

	slotMu   sync.Mutex
	nextSlot time.Time

	pendingMu sync.Mutex
	// fresh tags wait for the debounce, requeued tags for the requeue delay;
	// the value says whether a success schedules a follow-up. followUps maps
	// a tag to the moment its follow-up is due. All three are keyed by tag,
	// so they stay small however often purges are requeued.
	fresh     map[string]bool
	requeued  map[string]bool
	followUps map[string]time.Time
	closed    bool

	wake      chan struct{}
	closing   chan struct{}
	closeOnce sync.Once
	done      chan struct{}
	runCtx    context.Context
	runCancel context.CancelFunc
}

// New starts a Purger. Close it on shutdown.
func New(options Options) (*Purger, error) {
	options.ZoneID = strings.TrimSpace(options.ZoneID)
	options.APIToken = strings.TrimSpace(options.APIToken)
	options.BaseURL = strings.TrimRight(strings.TrimSpace(options.BaseURL), "/")
	if options.ZoneID == "" || options.APIToken == "" || options.BaseURL == "" {
		return nil, errors.New("edge cache purge needs a zone id, an API token, and an API base URL")
	}
	applyDefaults(&options)
	attempts, err := otel.Meter("sekai-master-api/edge-cache").Int64Counter(
		"sekai_edge_cache_purge_attempts_total",
		apimetric.WithDescription("Cloudflare purge-by-tag attempts by trigger (background, manual) and outcome (success; retry: failed and retried; failed: given up)."),
	)
	if err != nil {
		return nil, err
	}

	regions := make(map[string]struct{}, len(options.Regions))
	for _, region := range options.Regions {
		if region = normalize(region); region != "" {
			regions[region] = struct{}{}
		}
	}
	extra := make([]string, 0, len(options.ExtraTags))
	for _, tag := range options.ExtraTags {
		if tag = normalize(tag); tag != "" {
			extra = append(extra, tag)
		}
	}
	options.ExtraTags = extra

	runCtx, runCancel := context.WithCancel(context.Background())
	purger := &Purger{
		options:   options,
		regions:   regions,
		endpoint:  options.BaseURL + "/zones/" + url.PathEscape(options.ZoneID) + "/purge_cache",
		logger:    options.Logger.With("component", "edge-cache-purge"),
		attempts:  attempts,
		fresh:     map[string]bool{},
		requeued:  map[string]bool{},
		followUps: map[string]time.Time{},
		wake:      make(chan struct{}, 1),
		closing:   make(chan struct{}),
		done:      make(chan struct{}),
		runCtx:    runCtx,
		runCancel: runCancel,
	}
	go purger.run()
	return purger, nil
}

func applyDefaults(options *Options) {
	if options.Debounce <= 0 {
		options.Debounce = DefaultDebounce
	}
	if options.MinInterval <= 0 {
		options.MinInterval = DefaultMinInterval
	}
	if options.MaxAttempts <= 0 {
		options.MaxAttempts = DefaultMaxAttempts
	}
	if options.BaseBackoff <= 0 {
		options.BaseBackoff = DefaultBaseBackoff
	}
	if options.MaxBackoff <= 0 {
		options.MaxBackoff = DefaultMaxBackoff
	}
	if options.FlushTimeout <= 0 {
		options.FlushTimeout = DefaultFlushTimeout
	}
	if options.RequestTimeout <= 0 {
		options.RequestTimeout = DefaultRequestTimeout
	}
	if options.RequeueDelay <= 0 {
		options.RequeueDelay = DefaultRequeueDelay
	}
	if options.FollowUpDelay <= 0 {
		options.FollowUpDelay = DefaultFollowUpDelay
	}
	if options.HTTPClient == nil {
		options.HTTPClient = &http.Client{}
	}
	if options.Logger == nil {
		options.Logger = zap.S()
	}
}

func normalize(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// RegionSynced schedules a purge after a region's sync may have changed its
// answers. With wroteData (the store was or may have been written) it purges
// the region's tags, region-all, and the extra tags. Without it (the run
// failed before writing, so only the region's sync state changed) it purges
// region-all only, keeping the edge copies of the region's own data and of
// whatever the extra tags name, which are still correct. It never blocks: the purge runs after the
// debounce, merged with whatever else is due, and is followed up once. A
// region that is not configured is ignored.
func (purger *Purger) RegionSynced(region string, wroteData bool) {
	if purger == nil {
		return
	}
	region = normalize(region)
	if _, ok := purger.regions[region]; !ok {
		purger.logger.Warnw("edge cache purge skipped for an unconfigured region", "region", region)
		return
	}
	if wroteData {
		purger.enqueue(purger.regionTags([]string{region}), true)
		return
	}
	// Not the extra tags: they name other caches built from this data (site
	// pages), whose copies are still correct too.
	purger.enqueue([]string{TagRegionAll}, true)
}

// PurgeEverything schedules a purge of master-data (every answer of this API)
// and the extra tags, without a follow-up. The sync-owning process calls it
// at start, so a purge lost when a previous process died is still sent.
func (purger *Purger) PurgeEverything() {
	if purger == nil {
		return
	}
	purger.enqueue(uniqueSorted(append([]string{TagMasterData}, purger.options.ExtraTags...)), false)
}

func (purger *Purger) enqueue(tags []string, followUp bool) {
	purger.pendingMu.Lock()
	if purger.closed {
		purger.pendingMu.Unlock()
		purger.logger.Warnw("edge cache purge dropped after shutdown", "tags", tags)
		return
	}
	for _, tag := range tags {
		purger.fresh[tag] = purger.fresh[tag] || followUp
	}
	purger.pendingMu.Unlock()
	select {
	case purger.wake <- struct{}{}:
	default:
	}
}

// PurgeRegions purges now and returns the tags it purged: the regions' tags,
// region-all, and the extra tags, or, without regions, master-data (every
// answer of this API) and the extra tags. It waits for a request slot and
// retries like a sync purge, bounded by ctx. A region that is not configured
// fails with ErrUnknownRegion before anything is sent.
func (purger *Purger) PurgeRegions(ctx context.Context, regions []string) ([]string, error) {
	if purger == nil {
		return nil, ErrNotConfigured
	}
	normalized := make([]string, 0, len(regions))
	for _, region := range regions {
		region = normalize(region)
		if region == "" {
			continue
		}
		if _, ok := purger.regions[region]; !ok {
			return nil, fmt.Errorf("%w: %q", ErrUnknownRegion, region)
		}
		normalized = append(normalized, region)
	}
	var tags []string
	if len(normalized) == 0 {
		tags = uniqueSorted(append([]string{TagMasterData}, purger.options.ExtraTags...))
	} else {
		tags = purger.regionTags(normalized)
	}
	if err := purger.purge(ctx, TriggerManual, tags); err != nil {
		return nil, err
	}
	return tags, nil
}

// regionTags returns the tags to purge after regions changed.
func (purger *Purger) regionTags(regions []string) []string {
	tags := make([]string, 0, len(regions)+1+len(purger.options.ExtraTags))
	for _, region := range regions {
		tags = append(tags, regionPrefix+region)
	}
	tags = append(tags, TagRegionAll)
	tags = append(tags, purger.options.ExtraTags...)
	return uniqueSorted(tags)
}

func uniqueSorted(tags []string) []string {
	slices.Sort(tags)
	return slices.Compact(tags)
}

// Close sends everything pending at once and stops the Purger. The flush is
// bounded by ctx: when ctx ends first (or has already ended), the request in
// flight is cancelled and the rest is dropped and counted as failed. Close is
// safe to call more than once.
func (purger *Purger) Close(ctx context.Context) error {
	if purger == nil {
		return nil
	}
	purger.closeOnce.Do(func() {
		purger.pendingMu.Lock()
		purger.closed = true
		purger.pendingMu.Unlock()
		close(purger.closing)
	})
	defer purger.runCancel()
	select {
	case <-purger.done:
		return nil
	case <-ctx.Done():
		purger.runCancel()
		<-purger.done
		return fmt.Errorf("edge cache purge flush cut short by shutdown: %w", ctx.Err())
	}
}

// run schedules the background purges on three timers: the debounce for
// fresh tags, the requeue delay for failed ones, and the earliest due
// follow-up. Whichever fires first flushes everything ready: fresh and
// requeued tags, and the follow-ups that are due. A follow-up is never sent
// before it is due.
func (purger *Purger) run() {
	defer close(purger.done)
	var window, requeue, followUp <-chan time.Time
	for {
		select {
		case <-purger.wake:
			if window == nil {
				window = time.After(purger.options.Debounce)
			}
			continue
		case <-window:
			window = nil
		case <-requeue:
			requeue = nil
		case <-followUp:
			followUp = nil
		case <-purger.closing:
			purger.flushOnClose()
			return
		}
		if failed := purger.flush(); failed && requeue == nil {
			requeue = time.After(purger.options.RequeueDelay)
		}
		followUp = purger.nextFollowUp()
	}
}

// batch is one flush: its tags, those that get a follow-up on success, and
// the requeue flags of everything taken.
type batch struct {
	tags     []string
	follow   []string
	requeued map[string]bool
}

// take removes and returns fresh and requeued tags and the follow-ups due by
// now.
func (purger *Purger) take(now time.Time) batch {
	purger.pendingMu.Lock()
	defer purger.pendingMu.Unlock()
	taken := batch{requeued: map[string]bool{}}
	for _, set := range []map[string]bool{purger.fresh, purger.requeued} {
		for tag, follow := range set {
			taken.requeued[tag] = taken.requeued[tag] || follow
		}
		clear(set)
	}
	for tag, due := range purger.followUps {
		if due.After(now) {
			continue
		}
		delete(purger.followUps, tag)
		if _, ok := taken.requeued[tag]; !ok {
			taken.requeued[tag] = false
		}
	}
	for tag, follow := range taken.requeued {
		taken.tags = append(taken.tags, tag)
		if follow {
			taken.follow = append(taken.follow, tag)
		}
	}
	slices.Sort(taken.tags)
	return taken
}

// flush purges everything ready and reports whether it failed. On success the
// tags that asked for one get a follow-up due FollowUpDelay later; on failure
// everything taken is requeued.
func (purger *Purger) flush() (failed bool) {
	taken := purger.take(time.Now())
	if len(taken.tags) == 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(purger.runCtx, purger.options.FlushTimeout)
	defer cancel()
	// purge logs and counts its own failure.
	if err := purger.purge(ctx, TriggerBackground, taken.tags); err != nil {
		if purger.runCtx.Err() != nil {
			return false
		}
		purger.pendingMu.Lock()
		for tag, follow := range taken.requeued {
			purger.requeued[tag] = purger.requeued[tag] || follow
		}
		purger.pendingMu.Unlock()
		purger.logger.Warnw("edge cache purge requeued", "tags", taken.tags, "retry_in", purger.options.RequeueDelay.String())
		return true
	}
	due := time.Now().Add(purger.options.FollowUpDelay)
	purger.pendingMu.Lock()
	for _, tag := range taken.follow {
		purger.followUps[tag] = due
	}
	purger.pendingMu.Unlock()
	return false
}

// nextFollowUp returns a timer for the earliest due follow-up, or nil.
func (purger *Purger) nextFollowUp() <-chan time.Time {
	purger.pendingMu.Lock()
	defer purger.pendingMu.Unlock()
	var earliest time.Time
	for _, due := range purger.followUps {
		if earliest.IsZero() || due.Before(earliest) {
			earliest = due
		}
	}
	if earliest.IsZero() {
		return nil
	}
	return time.After(max(time.Until(earliest), 0))
}

// flushOnClose sends fresh and requeued tags and due follow-ups once; on
// failure they are dropped (counted as failed by purge). Follow-ups not yet
// due are dropped: sending them early would defeat their purpose, and the
// purge at the next process start covers them.
func (purger *Purger) flushOnClose() {
	taken := purger.take(time.Now())
	if len(taken.tags) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(purger.runCtx, purger.options.FlushTimeout)
	defer cancel()
	if err := purger.purge(ctx, TriggerBackground, taken.tags); err != nil {
		purger.logger.Errorw("edge cache purge dropped at shutdown", "tags", taken.tags)
	}
}

// purge sends tags in requests of at most 100 tags.
func (purger *Purger) purge(ctx context.Context, trigger string, tags []string) error {
	for chunk := range slices.Chunk(tags, maxTagsPerRequest) {
		if err := purger.purgeChunk(ctx, trigger, chunk); err != nil {
			return err
		}
	}
	return nil
}

// purgeChunk sends one request, retrying retryable failures with backoff (or
// Retry-After, when longer) up to MaxAttempts.
func (purger *Purger) purgeChunk(ctx context.Context, trigger string, tags []string) error {
	for attempt := 1; ; attempt++ {
		err := purger.waitForSlot(ctx)
		var retryAfter time.Duration
		if err == nil {
			retryAfter, err = purger.send(ctx, tags)
		}
		if err == nil {
			purger.record(ctx, trigger, outcomeSuccess)
			purger.logger.Infow("edge cache purged", "trigger", trigger, "tags", tags, "attempt", attempt)
			return nil
		}
		var failure *purgeError
		retryable := !errors.As(err, &failure) || failure.retryable
		if !retryable || attempt >= purger.options.MaxAttempts || ctx.Err() != nil {
			purger.record(context.WithoutCancel(ctx), trigger, outcomeFailed)
			purger.logger.Errorw("edge cache purge failed", "trigger", trigger, "tags", tags, "attempts", attempt, "error", err)
			return fmt.Errorf("purge edge cache tags %v: %w", tags, err)
		}
		purger.record(ctx, trigger, outcomeRetry)
		wait := max(purger.backoff(attempt), retryAfter)
		purger.logger.Warnw("edge cache purge attempt failed; retrying", "trigger", trigger, "tags", tags, "attempt", attempt, "retry_in", wait.String(), "error", err)
		if err := sleep(ctx, wait); err != nil {
			purger.record(context.WithoutCancel(ctx), trigger, outcomeFailed)
			purger.logger.Errorw("edge cache purge failed", "trigger", trigger, "tags", tags, "attempts", attempt, "error", err)
			return fmt.Errorf("purge edge cache tags %v: %w", tags, err)
		}
	}
}

func (purger *Purger) record(ctx context.Context, trigger, outcome string) {
	purger.attempts.Add(ctx, 1, apimetric.WithAttributes(
		attribute.String("trigger", trigger),
		attribute.String("outcome", outcome),
	))
}

// backoff is BaseBackoff doubled per failed attempt, at most MaxBackoff.
func (purger *Purger) backoff(attempt int) time.Duration {
	wait := purger.options.BaseBackoff
	for range attempt - 1 {
		wait *= 2
		if wait >= purger.options.MaxBackoff {
			return purger.options.MaxBackoff
		}
	}
	return min(wait, purger.options.MaxBackoff)
}

// waitForSlot reserves the next request slot, MinInterval after the previous
// one, and waits for it.
func (purger *Purger) waitForSlot(ctx context.Context) error {
	purger.slotMu.Lock()
	now := time.Now()
	slot := now
	if purger.nextSlot.After(now) {
		slot = purger.nextSlot
	}
	purger.nextSlot = slot.Add(purger.options.MinInterval)
	purger.slotMu.Unlock()
	return sleep(ctx, slot.Sub(now))
}

func sleep(ctx context.Context, wait time.Duration) error {
	if wait <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// purgeError is a failed purge request. Its message never contains the API
// token.
type purgeError struct {
	status    int
	retryable bool
	message   string
}

func (err *purgeError) Error() string {
	if err.status == 0 {
		return err.message
	}
	return fmt.Sprintf("cloudflare purge answered %d: %s", err.status, err.message)
}

type purgeResponse struct {
	Success bool `json:"success"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
}

// send posts one purge request. It returns the Retry-After of a failed answer.
func (purger *Purger) send(ctx context.Context, tags []string) (time.Duration, error) {
	body, err := json.Marshal(map[string][]string{"tags": tags})
	if err != nil {
		return 0, &purgeError{message: "encode purge request: " + err.Error()}
	}
	requestCtx, cancel := context.WithTimeout(ctx, purger.options.RequestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost, purger.endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, &purgeError{message: "build purge request: " + err.Error()}
	}
	request.Header.Set("Authorization", "Bearer "+purger.options.APIToken)
	request.Header.Set("Content-Type", "application/json")

	response, err := purger.options.HTTPClient.Do(request)
	if err != nil {
		// A transport error names the URL (zone id, no token); keep only the
		// cause so the message stays short.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return 0, &purgeError{retryable: true, message: "send purge request: " + err.Error()}
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	retryAfter := parseRetryAfter(response.Header.Get("Retry-After"), time.Now())

	var decoded purgeResponse
	decodeErr := json.Unmarshal(raw, &decoded)
	if response.StatusCode == http.StatusOK && decodeErr == nil && decoded.Success {
		return 0, nil
	}
	return retryAfter, &purgeError{
		status:    response.StatusCode,
		retryable: response.StatusCode == http.StatusOK || response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500,
		message:   describeFailure(decoded, decodeErr),
	}
}

func describeFailure(decoded purgeResponse, decodeErr error) string {
	if decodeErr != nil {
		return "unreadable response body"
	}
	messages := make([]string, 0, len(decoded.Errors))
	for _, item := range decoded.Errors {
		messages = append(messages, strconv.Itoa(item.Code)+" "+item.Message)
	}
	if len(messages) == 0 {
		return "success is false"
	}
	return strings.Join(messages, "; ")
}

// parseRetryAfter reads delay-seconds or an HTTP date; anything else is 0.
func parseRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		return max(time.Duration(seconds)*time.Second, 0)
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(at.Sub(now), 0)
	}
	return 0
}
