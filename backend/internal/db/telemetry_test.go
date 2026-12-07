//go:build integration

package db_test

import (
	"context"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
)

// TestQueriesTracedWithoutArguments (plan Task 2.6): every query gets a client span named after the sqlc query
// (or the SQL verb) with the SQL text, never its arguments; the pool reports its connections.
func TestQueriesTracedWithoutArguments(t *testing.T) {
	spans := tracetest.NewInMemoryExporter()
	reader := sdkmetric.NewManualReader()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans)))
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.NewServer(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var n int
	if err := pool.QueryRow(ctx, "-- name: EchoNumber :one\nSELECT $1::int", 424242).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "select 1"); err != nil {
		t.Fatal(err)
	}

	names := map[string]map[string]string{}
	for _, s := range spans.GetSpans() {
		attrs := map[string]string{}
		for _, a := range s.Attributes {
			attrs[string(a.Key)] = a.Value.String()
			if strings.Contains(a.Value.String(), "424242") {
				t.Fatalf("span %q attribute %s carries a query argument", s.Name, a.Key)
			}
		}
		names[s.Name] = attrs
	}
	echo, ok := names["EchoNumber"]
	if !ok {
		t.Fatalf("no span named after the sqlc query; spans: %v", names)
	}
	if echo["db.system.name"] != "postgresql" || !strings.Contains(echo["db.query.text"], "SELECT $1::int") {
		t.Fatalf("EchoNumber attributes = %v", echo)
	}
	if _, ok := names["SELECT"]; !ok {
		t.Fatalf("a query without a sqlc name is named by its verb; spans: %v", names)
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &rm); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if sum, ok := m.Data.(metricdata.Sum[int64]); ok && len(sum.DataPoints) > 0 {
				found[m.Name] = true
			}
		}
	}
	for _, name := range []string{"db.client.connection.count", "db.client.connection.max"} {
		if !found[name] {
			t.Errorf("no %s metric (got %v)", name, found)
		}
	}
}
