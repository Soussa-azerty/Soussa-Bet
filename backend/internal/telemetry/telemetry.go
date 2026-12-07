// Package telemetry sends traces, metrics and logs over OTLP/HTTP (plan Task 2.6) to the collector next to the
// api (deploy/compose/app.yml), which ships them to Grafana Cloud (EU). Without OTLP_ENDPOINT everything stays
// off and logs go to stderr only.
package telemetry

import (
	"context"
	"errors"
	"log/slog"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"soussabet/backend/internal/buildinfo"
	"soussabet/backend/internal/config"
)

// Init sets the global tracer, meter and logger providers and returns their shutdown, which flushes what's
// buffered (call it after the server has drained).
func Init(ctx context.Context, cfg config.Config) (shutdown func(context.Context) error, err error) {
	if cfg.OTLPEndpoint == "" {
		return func(context.Context) error { return nil }, nil
	}
	// OTEL_SERVICE_NAME (soussabet-api, soussabet-worker) and OTEL_RESOURCE_ATTRIBUTES (service.instance.id = the
	// VM) come from the environment and win over the defaults here.
	res, err := resource.New(ctx,
		resource.WithAttributes(
			attribute.String("service.name", "soussabet"),
			attribute.String("service.version", buildinfo.Version),
			attribute.String("deployment.environment.name", cfg.Env),
		),
		resource.WithFromEnv(), resource.WithTelemetrySDK())
	if err != nil {
		return nil, err
	}
	traces, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(cfg.OTLPEndpoint+"/v1/traces"))
	if err != nil {
		return nil, err
	}
	metrics, err := otlpmetrichttp.New(ctx, otlpmetrichttp.WithEndpointURL(cfg.OTLPEndpoint+"/v1/metrics"))
	if err != nil {
		return nil, err
	}
	logs, err := otlploghttp.New(ctx, otlploghttp.WithEndpointURL(cfg.OTLPEndpoint+"/v1/logs"))
	if err != nil {
		return nil, err
	}
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(traces), sdktrace.WithResource(res))
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metrics)), sdkmetric.WithResource(res))
	lp := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewBatchProcessor(logs)), sdklog.WithResource(res))
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	otel.SetLoggerProvider(lp)
	return func(ctx context.Context) error {
		return errors.Join(tp.Shutdown(ctx), mp.Shutdown(ctx), lp.Shutdown(ctx))
	}, nil
}

// LogHandler sends slog records to the global logger provider (dropped until Init sets one); the api pairs it
// with its stderr JSON handler through slog.NewMultiHandler.
func LogHandler() slog.Handler { return otelslog.NewHandler("soussabet") }
