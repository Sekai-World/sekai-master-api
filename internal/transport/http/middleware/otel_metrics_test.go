package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestHTTPMetricsCountsRequestsByConfiguredRegion(t *testing.T) {
	previous := otel.GetMeterProvider()
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	t.Cleanup(func() { otel.SetMeterProvider(previous) })

	handler, err := HTTPMetrics([]string{"jp", " EN "})
	if err != nil {
		t.Fatalf("HTTPMetrics() error = %v", err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(handler)
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }
	router.GET("/api/v1/:region/cards", ok)
	router.GET("/livez", ok)

	for _, path := range []string{"/api/v1/jp/cards", "/api/v1/JP/cards", "/api/v1/en/cards", "/api/v1/zz/cards", "/livez", "/missing"} {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}

	var collected metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &collected); err != nil {
		t.Fatal(err)
	}
	byRegion := map[string]int64{}
	histogramHasRegion := false
	for _, scope := range collected.ScopeMetrics {
		for _, metric := range scope.Metrics {
			switch data := metric.Data.(type) {
			case metricdata.Sum[int64]:
				if metric.Name != "sekai_http_server_requests_total" {
					continue
				}
				for _, point := range data.DataPoints {
					region, _ := point.Attributes.Value(attribute.Key("region"))
					byRegion[region.AsString()] += point.Value
				}
			case metricdata.Histogram[float64]:
				for _, point := range data.DataPoints {
					if _, found := point.Attributes.Value(attribute.Key("region")); found {
						histogramHasRegion = true
					}
				}
			}
		}
	}

	want := map[string]int64{"jp": 2, "en": 1, RegionLabelUnknown: 1, RegionLabelNone: 2}
	if len(byRegion) != len(want) {
		t.Fatalf("requests by region = %v, want %v", byRegion, want)
	}
	for region, count := range want {
		if byRegion[region] != count {
			t.Fatalf("requests by region = %v, want %v", byRegion, want)
		}
	}
	if histogramHasRegion {
		t.Fatal("the duration histogram must not carry a region label")
	}
}
