package httpx

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

const meterName = "soussabet/httpx"

// route carries the template that served a request back out to withTelemetry. It's a pointer in the context,
// so it survives the r.WithContext copies middleware makes.
type route struct{ pattern string }

// RecordRoute wraps a routing ServeMux, with nothing in between: ServeMux sets r.Pattern only on the request it
// receives, so this is the one place that can read it. Every feature mux handed to NewServer goes through it.
func RecordRoute(mux http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r)
		if rt, ok := r.Context().Value(routeKey).(*route); ok && rt.pattern == "" {
			rt.pattern = r.Pattern
		}
	})
}

// Seconds, per the OpenTelemetry HTTP conventions (the SDK's default boundaries are sized for milliseconds).
var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10}

// withTelemetry gives each request except the health checks one server span and one duration measurement,
// labelled with method, route template and status only: never the URL, whose query can hold a phone number.
func withTelemetry(next http.Handler) http.Handler {
	tracer := otel.Tracer(meterName)
	duration, err := otel.Meter(meterName).Float64Histogram("http.server.request.duration",
		metric.WithUnit("s"), metric.WithDescription("Duration of HTTP server requests."),
		metric.WithExplicitBucketBoundaries(durationBuckets...))
	if err != nil {
		otel.Handle(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		method := knownMethod(r.Method)
		rt := &route{}
		// A new trace per request: a traceparent header from the internet isn't trusted.
		ctx, span := tracer.Start(context.WithValue(r.Context(), routeKey, rt), method,
			trace.WithSpanKind(trace.SpanKindServer), trace.WithNewRoot())
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r.WithContext(ctx))

		attrs := []attribute.KeyValue{
			attribute.String("http.request.method", method),
			attribute.Int("http.response.status_code", sw.status),
		}
		if path := routePath(rt.pattern); path != "" {
			attrs = append(attrs, attribute.String("http.route", path))
			span.SetName(method + " " + path)
		}
		span.SetAttributes(attrs...)
		if sw.status >= http.StatusInternalServerError {
			span.SetStatus(codes.Error, http.StatusText(sw.status))
		}
		span.End()
		duration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(attrs...))
	})
}

// routePath turns a ServeMux pattern ("GET /api/things/{id}", "GET example.tn/x") into the http.route template.
func routePath(pattern string) string {
	if _, rest, ok := strings.Cut(pattern, " "); ok {
		pattern = rest
	}
	if i := strings.IndexByte(pattern, '/'); i > 0 {
		pattern = pattern[i:]
	}
	return pattern
}

// knownMethod keeps the method label to a fixed set (OpenTelemetry's _OTHER for anything else).
func knownMethod(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
		http.MethodOptions, http.MethodConnect, http.MethodTrace:
		return m
	}
	return "_OTHER"
}

// observeReadiness exports soussabet.ready (1 or 0) at every metrics collection: /readyz isn't reachable through
// the tunnel, so this gauge (and its absence when the api is down) is what the readiness alert watches.
func observeReadiness(checks []ReadyCheck) {
	_, err := otel.Meter(meterName).Int64ObservableGauge("soussabet.ready",
		metric.WithDescription("1 while every readiness check passes, else 0."),
		metric.WithInt64Callback(func(ctx context.Context, o metric.Int64Observer) error {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			if ready(ctx, checks) != nil {
				o.Observe(0)
			} else {
				o.Observe(1)
			}
			return nil
		}))
	if err != nil {
		otel.Handle(err)
	}
}

func ready(ctx context.Context, checks []ReadyCheck) error {
	for _, check := range checks {
		if err := check(ctx); err != nil {
			return err
		}
	}
	return nil
}
