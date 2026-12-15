package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// Metric region label values for a :region parameter that is not a
// configured region, and for a route without a :region parameter. The
// parameter is user input, so only configured regions become label values.
const (
	RegionLabelUnknown = "unknown"
	RegionLabelNone    = "none"
)

// RegionLabels maps a request's region to a bounded metric label value.
type RegionLabels map[string]struct{}

// NewRegionLabels returns the labels for the configured regions.
func NewRegionLabels(regions []string) RegionLabels {
	labels := make(RegionLabels, len(regions))
	for _, region := range regions {
		labels[strings.ToLower(strings.TrimSpace(region))] = struct{}{}
	}
	return labels
}

// Of returns region, normalized, when it is configured, and
// RegionLabelUnknown otherwise.
func (labels RegionLabels) Of(region string) string {
	region = strings.ToLower(strings.TrimSpace(region))
	if _, ok := labels[region]; ok {
		return region
	}
	return RegionLabelUnknown
}

// Request returns the label for c's :region parameter, or RegionLabelNone
// when its route has none.
func (labels RegionLabels) Request(c *gin.Context) string {
	region, ok := c.Params.Get("region")
	if !ok {
		return RegionLabelNone
	}
	return labels.Of(region)
}
