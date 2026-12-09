package http

import (
	"slices"
	"testing"
)

// The music list and availability answers depend on other regions' sync
// status (JP decides regionLimited), not only on the requested region's data,
// so the response cache must not keep them. Event music items carry
// availableRegions, read across every successfully synced region.
func TestCachedRoutesExcludeMusicRegionAvailability(t *testing.T) {
	for _, route := range []string{
		"/api/v1/musics/:region/list",
		"/api/v1/musics/regions/:id/availability",
		"/api/v1/events/:region/:id/musics",
	} {
		if slices.Contains(cachedRoutes, route) {
			t.Fatalf("cachedRoutes must not contain %s", route)
		}
	}
}
