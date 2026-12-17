package http

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sekai-master-api/internal/config"
	"sekai-master-api/internal/edgepurge"
	"sekai-master-api/internal/startup"
)

func newEdgeCachePurgeTestRouter(t *testing.T, role config.AppRole, purger *edgepurge.Purger) http.Handler {
	t.Helper()
	startupState := startup.NewState()
	startupState.MarkReady()
	router, _, err := NewRouter(config.Config{
		Role:                  role,
		AppEnv:                "test",
		OIDCIssuerURL:         "https://auth.example.com",
		OIDCInternalURL:       "https://auth-internal.example.com",
		OIDCAudience:          "https://api.example.com",
		OIDCClientID:          "web-client",
		OIDCAuthURL:           "https://auth.example.com/application/o/authorize/",
		OIDCTokenURL:          "https://auth.example.com/application/o/token/",
		OIDCRedirectURL:       "http://localhost:18080/api/v1/admin/login/callback",
		OIDCScopes:            []string{"openid", "profile", "email"},
		OIDCPrivateKeyPath:    "/tmp/oidc-test-key.pem",
		EdgeCacheEnabled:      true,
		EdgeCachePurgeEnabled: true,
		MasterDataSources:     map[string]config.MasterDataSource{"jp": {Region: "jp"}},
	}, nil, mockVerifier{}, nil, nil, startupState, context.Background(), nil, purger)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}
	return router
}

func postEdgeCachePurge(router http.Handler, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/master-data/edge-cache/purge", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestEdgeCachePurgeRoute(t *testing.T) {
	var requests atomic.Int64
	cloudflare := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		_, _ = io.Copy(io.Discard, request.Body)
		_, _ = writer.Write([]byte(`{"success":true,"errors":[]}`))
	}))
	t.Cleanup(cloudflare.Close)
	purger, err := edgepurge.New(edgepurge.Options{
		ZoneID:      "zone-placeholder",
		APIToken:    "token-placeholder",
		BaseURL:     cloudflare.URL,
		Regions:     []string{"jp"},
		MinInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = purger.Close(context.Background()) })
	router := newEdgeCachePurgeTestRouter(t, config.AppRoleControl, purger)

	if response := postEdgeCachePurge(router, "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("without a token: %d, want 401", response.Code)
	}
	if response := postEdgeCachePurge(router, "invalid-token", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("with an invalid token: %d, want 401", response.Code)
	}
	if requests.Load() != 0 {
		t.Fatal("an unauthenticated request must not purge")
	}
	if response := postEdgeCachePurge(router, "valid-token", `{"regions":["kr"]}`); response.Code != http.StatusBadRequest {
		t.Fatalf("unknown region: %d %s, want 400", response.Code, response.Body.String())
	}
	response := postEdgeCachePurge(router, "valid-token", `{"regions":["JP"]}`)
	if response.Code != http.StatusOK || response.Body.String() != `{"status":"ok","tags":["region-all","region-jp"]}` {
		t.Fatalf("purge: %d %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("Cache-Control %q, want the admin answer never cached", response.Header().Get("Cache-Control"))
	}
	if requests.Load() != 1 {
		t.Fatalf("Cloudflare requests = %d, want 1", requests.Load())
	}
}

func TestEdgeCachePurgeRouteWithoutPurger(t *testing.T) {
	router := newEdgeCachePurgeTestRouter(t, config.AppRoleStandalone, nil)
	response := postEdgeCachePurge(router, "valid-token", "")
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), `"code":"EDGE_CACHE_PURGE_DISABLED"`) {
		t.Fatalf("without a purger: %d %s, want 503 EDGE_CACHE_PURGE_DISABLED", response.Code, response.Body.String())
	}
}

// The serve role mounts no admin routes, so it has no purge endpoint.
func TestEdgeCachePurgeRouteNotOnServeRole(t *testing.T) {
	router := newEdgeCachePurgeTestRouter(t, config.AppRoleServe, nil)
	if response := postEdgeCachePurge(router, "valid-token", ""); response.Code != http.StatusNotFound {
		t.Fatalf("serve role: %d, want 404", response.Code)
	}
}
