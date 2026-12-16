package admin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/edgepurge"
)

type fakeEdgeCachePurger struct {
	calls   int
	regions []string
	tags    []string
	err     error
}

func (purger *fakeEdgeCachePurger) PurgeRegions(_ context.Context, regions []string) ([]string, error) {
	purger.calls++
	purger.regions = regions
	return purger.tags, purger.err
}

// A chunked request (no Content-Length) with an empty body purges everything;
// a chunked body with regions is read too.
func TestEdgeCachePurgeChunkedBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for body, wantRegions := range map[string][]string{"": nil, `{"regions":["jp"]}`: {"jp"}} {
		purger := &fakeEdgeCachePurger{tags: []string{"master-data"}}
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/master-data/edge-cache/purge", io.NopCloser(strings.NewReader(body)))
		ctx.Request.ContentLength = -1
		ctx.Request.TransferEncoding = []string{"chunked"}

		NewEdgeCacheAdminHandler(purger).Purge(ctx)

		if recorder.Code != http.StatusOK || purger.calls != 1 || !slices.Equal(purger.regions, wantRegions) {
			t.Fatalf("chunked body %q: %d %s, purger called %d times with %v", body, recorder.Code, recorder.Body.String(), purger.calls, purger.regions)
		}
	}
}

func TestEdgeCachePurge(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name        string
		purger      *fakeEdgeCachePurger
		body        string
		wantStatus  int
		wantBody    string
		wantRegions []string
		wantCalls   int
	}{
		{"not configured", nil, "", http.StatusServiceUnavailable, `"code":"EDGE_CACHE_PURGE_DISABLED"`, nil, 0},
		{"purger reports not configured", &fakeEdgeCachePurger{err: edgepurge.ErrNotConfigured}, "", http.StatusServiceUnavailable, `"code":"EDGE_CACHE_PURGE_DISABLED"`, nil, 1},
		{"invalid json", &fakeEdgeCachePurger{}, `{"regions":`, http.StatusBadRequest, `"code":"INVALID_REQUEST"`, nil, 0},
		{"regions of the wrong type", &fakeEdgeCachePurger{}, `{"regions":"jp"}`, http.StatusBadRequest, `"code":"INVALID_REQUEST"`, nil, 0},
		{"unknown region", &fakeEdgeCachePurger{err: fmt.Errorf("%w: %q", edgepurge.ErrUnknownRegion, "zz")}, `{"regions":["zz"]}`, http.StatusBadRequest, `region is not configured: \"zz\"`, []string{"zz"}, 1},
		{"cloudflare failure", &fakeEdgeCachePurger{err: errors.New("cloudflare purge answered 503: upstream")}, "", http.StatusBadGateway, `"code":"EDGE_CACHE_PURGE_FAILED"`, nil, 1},
		{"empty body purges everything", &fakeEdgeCachePurger{tags: []string{"master-data", "site-pages"}}, "", http.StatusOK, `{"status":"ok","tags":["master-data","site-pages"]}`, nil, 1},
		{"empty object purges everything", &fakeEdgeCachePurger{tags: []string{"master-data"}}, `{}`, http.StatusOK, `{"status":"ok","tags":["master-data"]}`, nil, 1},
		{"regions", &fakeEdgeCachePurger{tags: []string{"region-all", "region-jp"}}, `{"regions":["jp"]}`, http.StatusOK, `{"status":"ok","tags":["region-all","region-jp"]}`, []string{"jp"}, 1},
		{"whitespace body purges everything", &fakeEdgeCachePurger{tags: []string{"master-data"}}, " \n ", http.StatusOK, `{"status":"ok","tags":["master-data"]}`, nil, 1},
		{"too many regions", &fakeEdgeCachePurger{}, `{"regions":[` + strings.Repeat(`"jp",`, maxEdgeCachePurgeRegions) + `"jp"]}`, http.StatusBadRequest, `too many regions`, nil, 0},
		{"body too large", &fakeEdgeCachePurger{}, `{"regions":["` + strings.Repeat("x", maxEdgeCachePurgeBodyBytes) + `"]}`, http.StatusBadRequest, `"code":"INVALID_REQUEST"`, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var purger EdgeCachePurger
			if tc.purger != nil {
				purger = tc.purger
			}
			handler := NewEdgeCacheAdminHandler(purger)
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/master-data/edge-cache/purge", strings.NewReader(tc.body))
			ctx.Request.Header.Set("Content-Type", "application/json")

			handler.Purge(ctx)

			if recorder.Code != tc.wantStatus || !strings.Contains(recorder.Body.String(), tc.wantBody) {
				t.Fatalf("answer %d %s, want %d containing %s", recorder.Code, recorder.Body.String(), tc.wantStatus, tc.wantBody)
			}
			if tc.purger != nil {
				if tc.purger.calls != tc.wantCalls || !slices.Equal(tc.purger.regions, tc.wantRegions) {
					t.Fatalf("purger called %d times with %v, want %d with %v", tc.purger.calls, tc.purger.regions, tc.wantCalls, tc.wantRegions)
				}
			}
		})
	}
}
