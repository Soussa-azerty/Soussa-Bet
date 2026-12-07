package telemetry_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"soussabet/backend/internal/config"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/telemetry"
)

type ctxHop struct{}

// TestMetricsRecorded (plan Task 2.6): one request through the server gives a span named after the route
// template and a duration measurement labelled with http.route. A WithContext hop sits between the host router
// and the routing mux, as session middleware will from M4.
func TestMetricsRecorded(t *testing.T) {
	spans := tracetest.NewInMemoryExporter()
	reader := sdkmetric.NewManualReader()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans)))
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/things/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	hop := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpx.RecordRoute(mux).ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxHop{}, true)))
	})
	cfg := config.Config{Hosts: struct{ Player, Office, Hooks string }{"example.tn", "office.example.tn", "hooks.example.tn"}}
	h := httpx.NewServer(cfg, hop, http.NotFoundHandler(), http.NotFoundHandler()).Handler

	for _, target := range []string{"/api/things/42?q=%2B21622123456", "/readyz", "/healthz"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Host = "example.tn"
		h.ServeHTTP(httptest.NewRecorder(), req)
	}

	got := spans.GetSpans()
	if len(got) != 1 {
		t.Fatalf("spans = %d, want 1 (health checks make none)", len(got))
	}
	if got[0].Name != "GET /api/things/{id}" {
		t.Fatalf("span name = %q, want %q", got[0].Name, "GET /api/things/{id}")
	}
	attrs := map[attribute.Key]string{}
	for _, a := range got[0].Attributes {
		attrs[a.Key] = a.Value.String()
		if strings.Contains(a.Value.String(), "21622") {
			t.Fatalf("span attribute %s carries the query string (a phone number): %q", a.Key, a.Value.String())
		}
	}
	if attrs["http.route"] != "/api/things/{id}" || attrs["http.request.method"] != "GET" || attrs["http.response.status_code"] != "200" {
		t.Fatalf("span attributes = %v", attrs)
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	hist := findHistogram(t, rm, "http.server.request.duration")
	if len(hist.DataPoints) != 1 {
		t.Fatalf("duration data points = %d, want 1", len(hist.DataPoints))
	}
	dp := hist.DataPoints[0]
	if route, _ := dp.Attributes.Value("http.route"); route.AsString() != "/api/things/{id}" {
		t.Fatalf("duration http.route = %q", route.AsString())
	}
	// Seconds, so the bucket boundaries must be second-sized (the SDK's defaults are sized for milliseconds).
	want := []float64{0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10}
	if !slices.Equal(dp.Bounds, want) {
		t.Fatalf("bounds = %v, want %v", dp.Bounds, want)
	}
}

// TestReadinessGauge: soussabet.ready is 1 while every check passes and 0 when one fails (the alert's input:
// /readyz isn't reachable through the tunnel).
func TestReadinessGauge(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	failing := false
	check := func(context.Context) error {
		if failing {
			return context.DeadlineExceeded
		}
		return nil
	}
	_ = httpx.NewServer(config.Config{}, http.NotFoundHandler(), http.NotFoundHandler(), http.NotFoundHandler(), check)

	for _, tc := range []struct {
		failing bool
		want    int64
	}{{false, 1}, {true, 0}} {
		failing = tc.failing
		var rm metricdata.ResourceMetrics
		if err := reader.Collect(context.Background(), &rm); err != nil {
			t.Fatal(err)
		}
		g := findGauge(t, rm, "soussabet.ready")
		if len(g.DataPoints) != 1 || g.DataPoints[0].Value != tc.want {
			t.Fatalf("failing=%v: soussabet.ready = %+v, want %d", tc.failing, g.DataPoints, tc.want)
		}
	}
}

// TestInitExportsOverOTLP: with OTLP_ENDPOINT set, traces, metrics and logs reach the collector's OTLP/HTTP
// paths by the time shutdown returns.
func TestInitExportsOverOTLP(t *testing.T) {
	var mu sync.Mutex
	paths := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths[r.URL.Path] = true
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx := context.Background()
	shutdown, err := telemetry.Init(ctx, config.Config{Env: "staging", OTLPEndpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, span := otel.Tracer("test").Start(ctx, "work")
	span.End()
	counter, _ := otel.Meter("test").Int64Counter("work.done")
	counter.Add(ctx, 1)
	if err := telemetry.LogHandler().Handle(ctx, slog.NewRecord(time.Now(), slog.LevelInfo, "hello", 0)); err != nil {
		t.Fatal(err)
	}
	if err := shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, p := range []string{"/v1/traces", "/v1/metrics", "/v1/logs"} {
		if !paths[p] {
			t.Errorf("nothing posted to %s (got %v)", p, paths)
		}
	}
}

func TestInitWithoutEndpointIsOff(t *testing.T) {
	shutdown, err := telemetry.Init(context.Background(), config.Config{Env: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func findHistogram(t *testing.T, rm metricdata.ResourceMetrics, name string) metricdata.Histogram[float64] {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if h, ok := m.Data.(metricdata.Histogram[float64]); ok && m.Name == name {
				return h
			}
		}
	}
	t.Fatalf("no histogram %s", name)
	return metricdata.Histogram[float64]{}
}

func findGauge(t *testing.T, rm metricdata.ResourceMetrics, name string) metricdata.Gauge[int64] {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if g, ok := m.Data.(metricdata.Gauge[int64]); ok && m.Name == name {
				return g
			}
		}
	}
	t.Fatalf("no gauge %s", name)
	return metricdata.Gauge[int64]{}
}
