package observability

import (
	"context"
	"errors"
	"log"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"sekai-master-api/internal/config"
	"sekai-master-api/internal/version"
)

const shutdownTimeout = 5 * time.Second

// OTLP/HTTP signal paths, appended to OTEL_EXPORTER_OTLP_ENDPOINT.
const (
	metricsSignalPath = "/v1/metrics"
	tracesSignalPath  = "/v1/traces"
)

func Setup(ctx context.Context, cfg config.Config) (func(), error) {
	if !cfg.OTELEnabled {
		return func() {}, nil
	}

	res, err := newResource(ctx, cfg)
	if err != nil {
		return nil, err
	}

	metricExporter, err := newMetricExporter(ctx, cfg)
	if err != nil {
		return nil, err
	}

	readerOptions := make([]metric.PeriodicReaderOption, 0, 1)
	if cfg.OTELMetricExportIntervalMS > 0 {
		readerOptions = append(readerOptions, metric.WithInterval(time.Duration(cfg.OTELMetricExportIntervalMS)*time.Millisecond))
	}

	meterProvider := metric.NewMeterProvider(
		metric.WithResource(res),
		metric.WithReader(metric.NewPeriodicReader(metricExporter, readerOptions...)),
	)
	var tracerProvider *sdktrace.TracerProvider
	if cfg.OTELTracingEnabled {
		traceExporter, traceErr := newTraceExporter(ctx, cfg)
		if traceErr != nil {
			shutdownProviders(meterProvider, nil)
			return nil, traceErr
		}
		tracerProvider = sdktrace.NewTracerProvider(
			sdktrace.WithResource(res),
			sdktrace.WithSampler(defaultTraceSampler(cfg.AppEnv)),
			sdktrace.WithBatcher(traceExporter),
		)
		otel.SetTracerProvider(tracerProvider)
	}
	otel.SetMeterProvider(meterProvider)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	runtimeOptions := make([]runtime.Option, 0, 2)
	runtimeOptions = append(runtimeOptions, runtime.WithMeterProvider(meterProvider))
	if cfg.OTELMetricExportIntervalMS > 0 {
		runtimeOptions = append(
			runtimeOptions,
			runtime.WithMinimumReadMemStatsInterval(time.Duration(cfg.OTELMetricExportIntervalMS)*time.Millisecond),
		)
	}

	if err := runtime.Start(runtimeOptions...); err != nil {
		shutdownProviders(meterProvider, tracerProvider)
		return nil, err
	}

	return func() {
		shutdownProviders(meterProvider, tracerProvider)
	}, nil
}

func defaultTraceSampler(appEnv string) sdktrace.Sampler {
	switch strings.ToLower(strings.TrimSpace(appEnv)) {
	case "development", "dev", "test":
		return sdktrace.ParentBased(sdktrace.AlwaysSample())
	default:
		return sdktrace.ParentBased(sdktrace.TraceIDRatioBased(0.1))
	}
}

func newResource(ctx context.Context, cfg config.Config) (*resource.Resource, error) {
	attributes := []attribute.KeyValue{
		attribute.String("service.name", defaultString(cfg.OTELServiceName, "sekai-master-api")),
		attribute.String("deployment.environment", strings.TrimSpace(cfg.AppEnv)),
	}

	if version := resolveServiceVersion(cfg.OTELServiceVersion); version != "" {
		attributes = append(attributes, attribute.String("service.version", version))
	}

	// The process detectors of resource.WithProcess, except the owner: it
	// calls os/user.Current, which fails in a cgo-less image running as a uid
	// without a passwd entry.
	return detectResource(
		ctx,
		resource.WithFromEnv(),
		resource.WithHost(),
		resource.WithOS(),
		resource.WithProcessPID(),
		resource.WithProcessExecutableName(),
		resource.WithProcessExecutablePath(),
		resource.WithProcessCommandArgs(),
		resource.WithProcessRuntimeName(),
		resource.WithProcessRuntimeVersion(),
		resource.WithProcessRuntimeDescription(),
		resource.WithTelemetrySDK(),
		resource.WithAttributes(attributes...),
	)
}

// detectResource builds the resource from options. A detector failure never
// stops the service: the resource the detectors did produce is kept. The SDK
// always returns a resource today; the nil check only guards against a
// future SDK that does not.
func detectResource(ctx context.Context, options ...resource.Option) (*resource.Resource, error) {
	res, err := resource.New(ctx, options...)
	if err != nil {
		if res == nil {
			return nil, err
		}
		log.Printf("otel resource detection incomplete, continuing with the detected attributes: %v", err)
	}

	return res, nil
}

// signalEndpointURL returns the export URL for one signal from
// OTEL_EXPORTER_OTLP_ENDPOINT, which is a base URL as in the OpenTelemetry
// specification: signalPath (/v1/metrics or /v1/traces) is appended to its
// path. A path that already ends in a signal path has it removed first, so a
// value written for one signal also serves the other. An empty endpoint
// returns "" (SDK defaults); an unparsable one is returned unchanged for the
// SDK to report.
func signalEndpointURL(endpoint string, signalPath string) string {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return ""
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}

	base := strings.TrimRight(parsed.Path, "/")
	for _, suffix := range []string{metricsSignalPath, tracesSignalPath} {
		base = strings.TrimSuffix(base, suffix)
	}
	parsed.Path = strings.TrimRight(base, "/") + signalPath
	parsed.RawPath = ""

	return parsed.String()
}

func newTraceExporter(ctx context.Context, cfg config.Config) (sdktrace.SpanExporter, error) {
	options := make([]otlptracehttp.Option, 0, 2)
	if endpoint := signalEndpointURL(cfg.OTELExporterOTLPEndpoint, tracesSignalPath); endpoint != "" {
		options = append(options, otlptracehttp.WithEndpointURL(endpoint))
	}
	if cfg.OTELExporterOTLPInsecure {
		options = append(options, otlptracehttp.WithInsecure())
	}

	return otlptracehttp.New(ctx, options...)
}

func newMetricExporter(ctx context.Context, cfg config.Config) (*otlpmetrichttp.Exporter, error) {
	options := make([]otlpmetrichttp.Option, 0, 2)
	if endpoint := signalEndpointURL(cfg.OTELExporterOTLPEndpoint, metricsSignalPath); endpoint != "" {
		options = append(options, otlpmetrichttp.WithEndpointURL(endpoint))
	}
	if cfg.OTELExporterOTLPInsecure {
		options = append(options, otlpmetrichttp.WithInsecure())
	}

	return otlpmetrichttp.New(ctx, options...)
}

func shutdownProviders(meterProvider *metric.MeterProvider, tracerProvider *sdktrace.TracerProvider) {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	var shutdownErr error
	if meterProvider != nil {
		shutdownErr = errors.Join(shutdownErr, meterProvider.Shutdown(ctx))
	}
	if tracerProvider != nil {
		shutdownErr = errors.Join(shutdownErr, tracerProvider.Shutdown(ctx))
	}
	if shutdownErr != nil {
		log.Printf("otel shutdown failed: %v", shutdownErr)
	}
}

func resolveServiceVersion(explicitVersion string) string {
	// Release builds carry the authoritative version baked in at link time;
	// prefer it before falling back to the explicit override and build info.
	if version.IsRelease() {
		return version.Version
	}

	if version := strings.TrimSpace(explicitVersion); version != "" {
		return version
	}

	buildInfo, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}

	version := strings.TrimSpace(buildInfo.Main.Version)
	if version == "" || version == "(devel)" {
		return ""
	}

	return version
}

func defaultString(value string, fallback string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fallback
	}

	return trimmed
}
