package observability

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"sekai-master-api/internal/config"
)

func TestDefaultTraceSampler(t *testing.T) {
	tests := []struct {
		name        string
		appEnv      string
		description string
	}{
		{name: "development", appEnv: "development", description: "AlwaysOnSampler"},
		{name: "test", appEnv: "test", description: "AlwaysOnSampler"},
		{name: "production", appEnv: "production", description: "TraceIDRatioBased"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sampler := defaultTraceSampler(tt.appEnv)
			if !strings.Contains(sampler.Description(), tt.description) {
				t.Fatalf("expected sampler description to contain %q, got %q", tt.description, sampler.Description())
			}
		})
	}
}

func TestSetupKeepsExistingTracerProviderWhenTracingDisabled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	originalProvider := otel.GetTracerProvider()
	testProvider := sdktrace.NewTracerProvider()
	otel.SetTracerProvider(testProvider)
	t.Cleanup(func() {
		otel.SetTracerProvider(originalProvider)
		_ = testProvider.Shutdown(context.Background())
	})

	shutdown, err := Setup(context.Background(), config.Config{
		AppEnv:                     "test",
		OTELEnabled:                true,
		OTELTracingEnabled:         false,
		OTELServiceName:            "sekai-master-api-test",
		OTELExporterOTLPEndpoint:   server.URL,
		OTELExporterOTLPInsecure:   true,
		OTELMetricExportIntervalMS: 60_000,
	})
	if err != nil {
		t.Fatalf("Setup() error = %v", err)
	}
	defer shutdown()

	if got := otel.GetTracerProvider(); got != testProvider {
		t.Fatalf("expected tracing-disabled setup to preserve the existing tracer provider")
	}
}

// failingDetector fails like the process owner detector does in a cgo-less
// image running as a uid without a passwd entry.
type failingDetector struct{}

func (failingDetector) Detect(context.Context) (*resource.Resource, error) {
	return nil, errors.New("user: Current requires cgo or $USER set in environment")
}

func TestDetectResourceKeepsDetectedAttributesWhenADetectorFails(t *testing.T) {
	res, err := detectResource(
		context.Background(),
		resource.WithDetectors(failingDetector{}),
		resource.WithAttributes(attribute.String("service.name", "sekai-master-api-test")),
	)
	if err != nil {
		t.Fatalf("detectResource() error = %v", err)
	}
	if res == nil {
		t.Fatal("detectResource() returned no resource")
	}
	if value, ok := res.Set().Value("service.name"); !ok || value.AsString() != "sekai-master-api-test" {
		t.Fatalf("service.name = %v (present %v), want sekai-master-api-test", value.AsString(), ok)
	}
}

func TestNewResourceOmitsProcessOwner(t *testing.T) {
	res, err := newResource(context.Background(), config.Config{AppEnv: "test"})
	if err != nil {
		t.Fatalf("newResource() error = %v", err)
	}
	if _, ok := res.Set().Value("process.owner"); ok {
		t.Fatal("newResource() must not detect process.owner")
	}
	if _, ok := res.Set().Value("process.pid"); !ok {
		t.Fatal("newResource() must keep the process.pid attribute")
	}
}

func TestSignalEndpointURL(t *testing.T) {
	tests := []struct {
		name     string
		endpoint string
		signal   string
		want     string
	}{
		{name: "empty keeps SDK defaults", endpoint: "  ", signal: metricsSignalPath, want: ""},
		{name: "base URL metrics", endpoint: "http://alloy:4318", signal: metricsSignalPath, want: "http://alloy:4318/v1/metrics"},
		{name: "base URL traces", endpoint: "http://alloy:4318", signal: tracesSignalPath, want: "http://alloy:4318/v1/traces"},
		{name: "trailing slash", endpoint: "http://alloy:4318/", signal: tracesSignalPath, want: "http://alloy:4318/v1/traces"},
		{name: "base path prefix", endpoint: "https://collector.example/otlp/", signal: metricsSignalPath, want: "https://collector.example/otlp/v1/metrics"},
		{name: "metrics path kept for metrics", endpoint: "http://alloy:4318/v1/metrics", signal: metricsSignalPath, want: "http://alloy:4318/v1/metrics"},
		{name: "metrics path becomes traces", endpoint: "http://alloy:4318/v1/metrics", signal: tracesSignalPath, want: "http://alloy:4318/v1/traces"},
		{name: "traces path with prefix and slash", endpoint: "http://gw/otlp/v1/traces/", signal: metricsSignalPath, want: "http://gw/otlp/v1/metrics"},
		{name: "unparsable returned unchanged", endpoint: "http://bad host:4318", signal: metricsSignalPath, want: "http://bad host:4318"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := signalEndpointURL(tt.endpoint, tt.signal); got != tt.want {
				t.Fatalf("signalEndpointURL(%q, %q) = %q, want %q", tt.endpoint, tt.signal, got, tt.want)
			}
		})
	}
}

func TestSetupExportsEachSignalToItsPath(t *testing.T) {
	var mu sync.Mutex
	paths := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		mu.Lock()
		paths[request.URL.Path] = true
		mu.Unlock()
		response.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	originalMeterProvider := otel.GetMeterProvider()
	originalTracerProvider := otel.GetTracerProvider()
	t.Cleanup(func() {
		otel.SetMeterProvider(originalMeterProvider)
		otel.SetTracerProvider(originalTracerProvider)
	})

	shutdown, err := Setup(context.Background(), config.Config{
		AppEnv:                     "test",
		OTELEnabled:                true,
		OTELTracingEnabled:         true,
		OTELServiceName:            "sekai-master-api-test",
		OTELExporterOTLPEndpoint:   server.URL,
		OTELExporterOTLPInsecure:   true,
		OTELMetricExportIntervalMS: 60_000,
	})
	if err != nil {
		t.Fatalf("Setup() error = %v", err)
	}
	_, span := otel.Tracer("otel-test").Start(context.Background(), "export")
	span.End()
	// Shutdown flushes the pending metric and span exports.
	shutdown()

	mu.Lock()
	defer mu.Unlock()
	for _, want := range []string{metricsSignalPath, tracesSignalPath} {
		if !paths[want] {
			t.Fatalf("no export reached %q; got paths %v", want, paths)
		}
	}
	if len(paths) != 2 {
		t.Fatalf("exports reached unexpected paths: %v", paths)
	}
}
