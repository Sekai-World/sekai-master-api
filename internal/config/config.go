package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// AppRole selects the runtime workload composition.
//
//   - AppRoleStandalone is the monolithic default: it exposes both the public
//     read/query API and the operational/admin surface, and owns migrations,
//     master-data auto-sync, and interrupted-sync recovery.
//   - AppRoleServe is the public read/query workload. It must not expose admin
//     API/UI routes, the internal sync-triggering webhook, or any write surface,
//     and it must not run migrations, auto-sync, or recovery.
//   - AppRoleControl is the operational/admin workload. It hosts the admin UI,
//     the OIDC-protected admin API (including sync endpoints), health/status,
//     and docs, and owns migrations, auto-sync, and interrupted-sync recovery.
//     It does not expose public data query endpoints.
type AppRole string

const (
	AppRoleStandalone AppRole = "standalone"
	AppRoleServe      AppRole = "serve"
	AppRoleControl    AppRole = "control"
)

func (role AppRole) IsValid() bool {
	switch role {
	case AppRoleStandalone, AppRoleServe, AppRoleControl:
		return true
	default:
		return false
	}
}

func resolveAppRole(raw string) AppRole {
	return ResolveAppRole(raw)
}

// ResolveAppRole normalizes a raw role string into a valid AppRole. Unknown or
// empty values fall back to AppRoleStandalone (the monolithic default).
func ResolveAppRole(raw string) AppRole {
	normalized := AppRole(strings.TrimSpace(strings.ToLower(raw)))
	if normalized.IsValid() {
		return normalized
	}
	return AppRoleStandalone
}

// OwnsSyncLifecycle reports whether the role owns migrations, master-data
// auto-sync, and interrupted-sync recovery. Only `standalone` and `control` own
// these lifecycle jobs; `serve` is a pure public read workload and must not run
// them.
func (cfg Config) OwnsSyncLifecycle() bool {
	return cfg.Role == AppRoleStandalone || cfg.Role == AppRoleControl
}

// NeedsAdminSurface reports whether the role mounts the admin UI, the
// OIDC-protected admin API, and the internal sync-triggering webhook. `serve`
// exposes only the public read/query API and therefore returns false.
func (cfg Config) NeedsAdminSurface() bool {
	return cfg.Role == AppRoleStandalone || cfg.Role == AppRoleControl
}

type Config struct {
	Port                          string
	Role                          AppRole
	AppEnv                        string
	LogLevel                      string
	LokiPushURL                   string
	OTELEnabled                   bool
	OTELTracingEnabled            bool
	OTELServiceName               string
	OTELServiceVersion            string
	OTELExporterOTLPEndpoint      string
	OTELExporterOTLPInsecure      bool
	OTELMetricExportIntervalMS    int
	DatabaseDriverName            string
	DatabaseURL                   string
	DatabaseMaxConns              int
	DatabaseMinConns              int
	DatabaseConnectTimeout        time.Duration
	DatabaseMaxConnLifetime       time.Duration
	DatabaseMaxConnIdleTime       time.Duration
	MasterDataStore               string
	CacheRedisAddr                string
	CacheRedisPassword            string
	CacheRedisDB                  int
	CacheRedisTimeout             time.Duration
	CacheTTL                      time.Duration
	CacheMaxEntryBytes            int
	EdgeCacheEnabled              bool
	EdgeCachePurgeEnabled         bool
	EdgeCachePurgeZoneID          string
	EdgeCachePurgeAPIToken        string
	EdgeCachePurgeExtraTags       []string
	EdgeCachePurgeAPIBaseURL      string
	MasterDataAutoSync            bool
	MasterDataRecoverInterrupted  bool
	MasterDataPollIntervalSeconds int
	MasterDataSyncTimeout         int
	MasterDataSyncJobTimeout      int
	MasterDataSyncLeaseEnabled    bool
	MasterDataSyncLeaseTTLSeconds int
	MasterDataSyncLeaseName       string
	ShutdownTimeoutSeconds        int
	MasterDataSyncConcurrency     int
	MasterDataFileConcurrency     int
	MasterDataResumeBaseDir       string
	MasterDataGitHubToken         string
	MasterDataHTTPTimeout         int
	MasterDataHTTPRetryCount      int
	MasterDataHTTPRetryBackoffMS  int
	MasterDataGitHubWebhookSecret string
	MasterDataRegions             []string
	MasterDataSources             map[string]MasterDataSource
	OIDCIssuerURL                 string
	OIDCInternalURL               string
	OIDCAudience                  string
	OIDCSkipIssuer                bool
	OIDCSkipAudCheck              bool
	OIDCClientID                  string
	OIDCAuthURL                   string
	OIDCTokenURL                  string
	OIDCRedirectURL               string
	OIDCScopes                    []string
	OIDCPrivateKeyPath            string
	OIDCPrivateKeyID              string
	OIDCAdminClaim                string
	OIDCAdminClaimValues          []string
}

type MasterDataSource struct {
	Region string
	Owner  string
	Repo   string
	Ref    string
	Path   string
}

func Load() Config {
	loadEnvFiles()
	appEnv := getEnv("APP_ENV", "development")
	port := getEnv("APP_PORT", defaultAppPort(appEnv))
	logLevel := resolveLogLevel(strings.TrimSpace(getEnv("LOG_LEVEL", "")), appEnv)
	otelEnabled := getEnvBool("OTEL_ENABLED", false)

	return Config{
		Port:                          port,
		Role:                          resolveAppRole(getEnv("APP_ROLE", "")),
		AppEnv:                        appEnv,
		LogLevel:                      logLevel,
		LokiPushURL:                   strings.TrimSpace(getEnv("LOKI_PUSH_URL", "")),
		OTELEnabled:                   otelEnabled,
		OTELTracingEnabled:            getEnvBool("OTEL_TRACING_ENABLED", otelEnabled),
		OTELServiceName:               strings.TrimSpace(getEnv("OTEL_SERVICE_NAME", "sekai-master-api")),
		OTELServiceVersion:            strings.TrimSpace(getEnv("OTEL_SERVICE_VERSION", "")),
		OTELExporterOTLPEndpoint:      strings.TrimSpace(getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "")),
		OTELExporterOTLPInsecure:      getEnvBool("OTEL_EXPORTER_OTLP_INSECURE", false),
		OTELMetricExportIntervalMS:    getEnvInt("OTEL_METRIC_EXPORT_INTERVAL", 10000),
		DatabaseDriverName:            getEnv("DATABASE_DRIVER", ""),
		DatabaseURL:                   getEnv("DATABASE_URL", "postgres://sekai:sekai@localhost:5432/sekai?sslmode=disable"),
		DatabaseMaxConns:              getEnvInt("DATABASE_MAX_CONNS", 0),
		DatabaseMinConns:              getEnvInt("DATABASE_MIN_CONNS", 0),
		DatabaseConnectTimeout:        time.Duration(getEnvInt("DATABASE_CONNECT_TIMEOUT_SECONDS", 10)) * time.Second,
		DatabaseMaxConnLifetime:       time.Duration(getEnvInt("DATABASE_MAX_CONN_LIFETIME_SECONDS", 0)) * time.Second,
		DatabaseMaxConnIdleTime:       time.Duration(getEnvInt("DATABASE_MAX_CONN_IDLE_SECONDS", 0)) * time.Second,
		MasterDataStore:               strings.ToLower(strings.TrimSpace(getEnv("MASTER_DATA_STORE", ""))),
		CacheRedisAddr:                strings.TrimSpace(getEnv("CACHE_REDIS_ADDR", "")),
		CacheRedisPassword:            getEnv("CACHE_REDIS_PASSWORD", ""),
		CacheRedisDB:                  getEnvInt("CACHE_REDIS_DB", 0),
		CacheRedisTimeout:             time.Duration(getEnvInt("CACHE_REDIS_TIMEOUT_MS", 50)) * time.Millisecond,
		CacheTTL:                      time.Duration(getEnvInt("CACHE_TTL_SECONDS", 21600)) * time.Second,
		CacheMaxEntryBytes:            getEnvInt("CACHE_MAX_ENTRY_BYTES", 1<<20),
		EdgeCacheEnabled:              getEnvBool("EDGE_CACHE_ENABLED", false),
		EdgeCachePurgeEnabled:         getEnvBool("EDGE_CACHE_PURGE_ENABLED", false),
		EdgeCachePurgeZoneID:          strings.TrimSpace(getEnv("EDGE_CACHE_PURGE_ZONE_ID", "")),
		EdgeCachePurgeAPIToken:        strings.TrimSpace(getEnv("EDGE_CACHE_PURGE_API_TOKEN", "")),
		EdgeCachePurgeExtraTags:       normalizeCacheTags(getEnvList("EDGE_CACHE_PURGE_EXTRA_TAGS")),
		EdgeCachePurgeAPIBaseURL:      strings.TrimRight(strings.TrimSpace(getEnv("EDGE_CACHE_PURGE_API_BASE_URL", DefaultEdgeCachePurgeAPIBaseURL)), "/"),
		MasterDataAutoSync:            getEnvBool("MASTER_DATA_AUTO_SYNC", true),
		MasterDataRecoverInterrupted:  getEnvBool("MASTER_DATA_RECOVER_INTERRUPTED_SYNC", true),
		MasterDataPollIntervalSeconds: masterDataPollIntervalSeconds(getEnvInt("MASTER_DATA_POLL_INTERVAL_SECONDS", defaultMasterDataPollIntervalSeconds)),
		MasterDataResumeBaseDir:       strings.TrimSpace(getEnv("MASTER_DATA_RESUME_BASE_DIR", "tmp/master-data-sync-resume")),
		MasterDataSyncTimeout:         getEnvInt("MASTER_DATA_SYNC_TIMEOUT_SECONDS", 0),
		MasterDataSyncJobTimeout:      getEnvInt("MASTER_DATA_SYNC_JOB_TIMEOUT_SECONDS", 1800),
		MasterDataSyncLeaseEnabled:    getEnvBool("MASTER_DATA_SYNC_LEASE_ENABLED", true),
		MasterDataSyncLeaseTTLSeconds: getEnvInt("MASTER_DATA_SYNC_LEASE_TTL_SECONDS", 60),
		MasterDataSyncLeaseName:       strings.TrimSpace(getEnv("MASTER_DATA_SYNC_LEASE_NAME", "master-data-sync")),
		ShutdownTimeoutSeconds:        getEnvInt("SHUTDOWN_TIMEOUT_SECONDS", 25),
		MasterDataSyncConcurrency:     getEnvInt("MASTER_DATA_SYNC_CONCURRENCY", defaultMasterDataSyncConcurrency(appEnv)),
		MasterDataFileConcurrency:     getEnvInt("MASTER_DATA_REGION_FILE_CONCURRENCY", defaultMasterDataFileConcurrency(appEnv)),
		MasterDataGitHubToken:         strings.TrimSpace(getEnv("MASTER_DATA_GITHUB_TOKEN", "")),
		MasterDataHTTPTimeout:         getEnvInt("MASTER_DATA_HTTP_TIMEOUT_SECONDS", 20),
		MasterDataHTTPRetryCount:      getEnvInt("MASTER_DATA_HTTP_RETRY_COUNT", 3),
		MasterDataHTTPRetryBackoffMS:  getEnvInt("MASTER_DATA_HTTP_RETRY_BACKOFF_MS", 300),
		MasterDataGitHubWebhookSecret: strings.TrimSpace(getEnv("MASTER_DATA_GITHUB_WEBHOOK_SECRET", "")),
		MasterDataRegions:             getEnvList("MASTER_DATA_REGIONS"),
		MasterDataSources:             loadMasterDataSources(getEnvList("MASTER_DATA_REGIONS")),
		OIDCIssuerURL:                 strings.TrimSpace(getEnv("OIDC_ISSUER_URL", "")),
		OIDCInternalURL:               strings.TrimSpace(getEnv("OIDC_INTERNAL_URL", "")),
		OIDCAudience:                  strings.TrimSpace(getEnv("OIDC_AUDIENCE", "")),
		OIDCSkipIssuer:                strings.EqualFold(getEnv("OIDC_SKIP_ISSUER_CHECK", "false"), "true"),
		OIDCSkipAudCheck:              strings.EqualFold(getEnv("OIDC_SKIP_AUDIENCE_CHECK", "false"), "true"),
		OIDCClientID:                  strings.TrimSpace(getEnv("OIDC_CLIENT_ID", "")),
		OIDCAuthURL:                   strings.TrimSpace(getEnv("OIDC_AUTH_URL", "")),
		OIDCTokenURL:                  strings.TrimSpace(getEnv("OIDC_TOKEN_URL", "")),
		OIDCRedirectURL:               strings.TrimSpace(getEnv("OIDC_REDIRECT_URL", "http://localhost:"+port+"/api/v1/admin/login/callback")),
		OIDCScopes:                    getEnvListWithFallback("OIDC_SCOPES", []string{"openid", "profile", "email"}),
		OIDCPrivateKeyPath:            strings.TrimSpace(getEnv("OIDC_PRIVATE_KEY_PATH", "")),
		OIDCPrivateKeyID:              strings.TrimSpace(getEnv("OIDC_PRIVATE_KEY_ID", "")),
		OIDCAdminClaim:                strings.TrimSpace(getEnv("OIDC_ADMIN_CLAIM", "")),
		OIDCAdminClaimValues:          getEnvList("OIDC_ADMIN_CLAIM_VALUES"),
	}
}

func defaultMasterDataSyncConcurrency(appEnv string) int {
	if isDevelopmentEnv(appEnv) {
		return 1
	}

	return 3
}

func defaultMasterDataFileConcurrency(appEnv string) int {
	if isDevelopmentEnv(appEnv) {
		return 2
	}

	return 8
}

func isDevelopmentEnv(appEnv string) bool {
	return strings.EqualFold(appEnv, "development") || strings.EqualFold(appEnv, "dev")
}

func defaultAppPort(appEnv string) string {
	if isDevelopmentEnv(appEnv) {
		return "18080"
	}

	return "8080"
}

func loadEnvFiles() {
	appEnv := detectAppEnv()
	for _, path := range dotenvLoadOrder(appEnv) {
		_ = godotenv.Load(path)
	}
}

func detectAppEnv() string {
	if appEnv := strings.TrimSpace(os.Getenv("APP_ENV")); appEnv != "" {
		return appEnv
	}

	for _, path := range []string{".env.local", ".env"} {
		envMap, err := godotenv.Read(path)
		if err != nil {
			continue
		}

		if appEnv := strings.TrimSpace(envMap["APP_ENV"]); appEnv != "" {
			return appEnv
		}
	}

	return "development"
}

func dotenvLoadOrder(appEnv string) []string {
	normalizedEnv := strings.ToLower(strings.TrimSpace(appEnv))
	if normalizedEnv == "" {
		normalizedEnv = "development"
	}

	return []string{
		fmt.Sprintf(".env.%s.local", normalizedEnv),
		".env.local",
		fmt.Sprintf(".env.%s", normalizedEnv),
		".env",
	}
}

func (cfg Config) IsDevelopment() bool {
	return isDevelopmentEnv(cfg.AppEnv)
}

// ValidateMasterDataStore checks the optional MASTER_DATA_STORE setting.
// Master data lives in PostgreSQL (docs/postgres-master-data-store.md); the
// setting is still accepted so existing deployments keep starting, but any
// value other than postgres fails.
func (cfg Config) ValidateMasterDataStore() error {
	switch cfg.MasterDataStore {
	case "", "postgres":
		return nil
	default:
		return fmt.Errorf("unsupported MASTER_DATA_STORE %q: master data is stored in PostgreSQL (the Redis master-data store was removed); unset MASTER_DATA_STORE or set it to postgres", cfg.MasterDataStore)
	}
}

// ValidateDatabaseDriver checks the optional DATABASE_DRIVER setting.
// PostgreSQL is the only supported database; the setting is still accepted
// for compatibility when it names PostgreSQL, and any other value (such as the
// removed "sqlite") fails startup instead of silently changing the database.
func (cfg Config) ValidateDatabaseDriver() error {
	switch strings.ToLower(strings.TrimSpace(cfg.DatabaseDriverName)) {
	case "", "pgx", "postgres", "postgresql":
		return nil
	default:
		return fmt.Errorf("unsupported DATABASE_DRIVER %q: PostgreSQL is the only supported database (SQLite support was removed); unset DATABASE_DRIVER or set it to pgx", cfg.DatabaseDriverName)
	}
}

// DefaultEdgeCachePurgeAPIBaseURL is the Cloudflare API v4 base URL.
const DefaultEdgeCachePurgeAPIBaseURL = "https://api.cloudflare.com/client/v4"

// ValidateEdgeCachePurge checks the purge settings. A role that owns the sync
// lifecycle purges the edge after each successful region sync, so with
// EDGE_CACHE_PURGE_ENABLED it needs the zone id and the API token. The serve
// role only uses the flag to select the long edge lifetimes and needs
// neither.
func (cfg Config) ValidateEdgeCachePurge() error {
	if !cfg.EdgeCachePurgeEnabled || !cfg.OwnsSyncLifecycle() {
		return nil
	}
	var missing []string
	if cfg.EdgeCachePurgeZoneID == "" {
		missing = append(missing, "EDGE_CACHE_PURGE_ZONE_ID")
	}
	if cfg.EdgeCachePurgeAPIToken == "" {
		missing = append(missing, "EDGE_CACHE_PURGE_API_TOKEN")
	}
	if len(missing) > 0 {
		return fmt.Errorf("EDGE_CACHE_PURGE_ENABLED=true in role %s requires %s", cfg.Role, strings.Join(missing, " and "))
	}
	return validateEdgeCachePurgeAPIBaseURL(cfg.EdgeCachePurgeAPIBaseURL)
}

// validateEdgeCachePurgeAPIBaseURL requires an absolute https URL, so the API
// token never travels in clear text; plain http is accepted only for a
// loopback host (tests).
func validateEdgeCachePurgeAPIBaseURL(raw string) error {
	parsed, err := url.Parse(raw)
	if raw == "" || err != nil || parsed.Host == "" {
		return fmt.Errorf("EDGE_CACHE_PURGE_API_BASE_URL %q must be an absolute https URL", raw)
	}
	switch parsed.Scheme {
	case "https":
		return nil
	case "http":
		host := parsed.Hostname()
		if ip := net.ParseIP(host); host == "localhost" || (ip != nil && ip.IsLoopback()) {
			return nil
		}
	}
	return fmt.Errorf("EDGE_CACHE_PURGE_API_BASE_URL %q must use https (http only for a loopback host)", raw)
}

// normalizeCacheTags trims, lower-cases (Cloudflare cache tags are
// case-insensitive), and de-duplicates tags, keeping their first order.
func normalizeCacheTags(tags []string) []string {
	normalized := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" {
			continue
		}
		if _, duplicate := seen[tag]; duplicate {
			continue
		}
		seen[tag] = struct{}{}
		normalized = append(normalized, tag)
	}
	return normalized
}

func (cfg Config) NormalizedOIDCIssuerURL() string {
	return normalizeOIDCIssuerURL(cfg.OIDCIssuerURL)
}

func (cfg Config) NormalizedOIDCInternalURL() string {
	return normalizeOIDCIssuerURL(cfg.OIDCInternalURL)
}

func (cfg Config) OIDCAuthorizationURL() string {
	return cfg.OIDCAuthURL
}

func (cfg Config) OIDCTokenEndpoint() string {
	return cfg.OIDCTokenURL
}

func normalizeOIDCIssuerURL(raw string) string {
	issuer := strings.TrimSpace(raw)
	if issuer == "" {
		return ""
	}

	trimmedIssuer := strings.TrimRight(issuer, "/")
	for _, suffix := range []string{
		"/.well-known/openid-configuration",
		"/oauth/v2/authorize",
		"/oauth/v2/token",
		"/oauth/v2/userinfo",
	} {
		if strings.HasSuffix(strings.ToLower(trimmedIssuer), suffix) {
			return trimmedIssuer[:len(trimmedIssuer)-len(suffix)]
		}
	}

	return issuer
}

func getEnv(key string, fallback string) string {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback
	}
	return value
}

const (
	defaultMasterDataPollIntervalSeconds = 1800
	minMasterDataPollIntervalSeconds     = 60
)

// masterDataPollIntervalSeconds normalizes the poll interval: zero or negative
// disables polling, a positive value below the minimum is raised to it.
func masterDataPollIntervalSeconds(value int) int {
	if value <= 0 {
		return 0
	}
	return max(value, minMasterDataPollIntervalSeconds)
}

func getEnvBool(key string, fallback bool) bool {
	value := strings.TrimSpace(getEnv(key, ""))
	if value == "" {
		return fallback
	}

	return strings.EqualFold(value, "true") || value == "1" || strings.EqualFold(value, "yes")
}

func getEnvInt(key string, fallback int) int {
	value := strings.TrimSpace(getEnv(key, ""))
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}

	return parsed
}

func getEnvList(key string) []string {
	raw := strings.TrimSpace(getEnv(key, ""))
	if raw == "" {
		return nil
	}

	parts := strings.Split(raw, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}
		values = append(values, value)
	}

	return values
}

func getEnvListWithFallback(key string, fallback []string) []string {
	values := getEnvList(key)
	if len(values) > 0 {
		return values
	}

	return append([]string(nil), fallback...)
}

func loadMasterDataSources(regions []string) map[string]MasterDataSource {
	sources := make(map[string]MasterDataSource)
	for _, region := range regions {
		normalizedRegion := strings.ToLower(strings.TrimSpace(region))
		if normalizedRegion == "" {
			continue
		}

		envSuffix := regionEnvSuffix(normalizedRegion)
		owner := strings.TrimSpace(getEnv("MASTER_DATA_GITHUB_OWNER_"+envSuffix, ""))
		repo := strings.TrimSpace(getEnv("MASTER_DATA_GITHUB_REPO_"+envSuffix, ""))
		if owner == "" || repo == "" {
			continue
		}

		source := MasterDataSource{
			Region: normalizedRegion,
			Owner:  owner,
			Repo:   repo,
			Ref:    strings.TrimSpace(getEnv("MASTER_DATA_GITHUB_REF_"+envSuffix, "main")),
			Path:   strings.Trim(strings.TrimSpace(getEnv("MASTER_DATA_GITHUB_PATH_"+envSuffix, "")), "/"),
		}
		sources[normalizedRegion] = source
	}

	return sources
}

func regionEnvSuffix(region string) string {
	re := regexp.MustCompile(`[^A-Z0-9]+`)
	upper := strings.ToUpper(strings.TrimSpace(region))
	normalized := re.ReplaceAllString(upper, "_")
	return strings.Trim(normalized, "_")
}

func resolveLogLevel(explicitLogLevel string, appEnv string) string {
	trimmedLevel := strings.ToLower(strings.TrimSpace(explicitLogLevel))
	if trimmedLevel != "" {
		return trimmedLevel
	}

	if isProductionEnv(appEnv) {
		return "info"
	}

	return "debug"
}

func isProductionEnv(appEnv string) bool {
	normalized := strings.ToLower(strings.TrimSpace(appEnv))
	return normalized == "production" || normalized == "prod"
}
