package http

import (
	"slices"
	"testing"
)

// The music list and availability answers depend on other regions' sync
// status (JP decides regionLimited), not only on the requested region's data,
// so the response cache must not keep them.
func TestCachedRoutesExcludeMusicRegionAvailability(t *testing.T) {
	for _, route := range []string{
		"/api/v1/musics/:region/list",
		"/api/v1/musics/regions/:id/availability",
	} {
		if slices.Contains(cachedRoutes, route) {
			t.Fatalf("cachedRoutes must not contain %s", route)
		}
	}
}
