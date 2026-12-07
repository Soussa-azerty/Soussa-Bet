package db

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

const scope = "soussabet/db"

// queryTracer gives every query a client span named after its sqlc query ("-- name: GetThing :one") or its SQL
// verb, with the SQL text and never the arguments (which hold mobiles, amounts, codes).
type queryTracer struct{}

func (queryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	ctx, _ = otel.Tracer(scope).Start(ctx, spanName(data.SQL), trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attribute.String("db.system.name", "postgresql"), attribute.String("db.query.text", data.SQL)))
	return ctx
}

func (queryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	span := trace.SpanFromContext(ctx)
	if data.Err != nil {
		span.RecordError(data.Err)
		span.SetStatus(codes.Error, "query failed")
	}
	span.End()
}

func spanName(sql string) string {
	sql = strings.TrimSpace(sql)
	if rest, ok := strings.CutPrefix(sql, "-- name: "); ok {
		if name, _, _ := strings.Cut(rest, " "); name != "" {
			return name
		}
	}
	if verb, _, _ := strings.Cut(sql, " "); verb != "" {
		return strings.ToUpper(verb)
	}
	return "postgresql"
}

// observePool reports the pool's connections at each metrics collection (OpenTelemetry database conventions).
func observePool(pool *pgxpool.Pool) error {
	meter := otel.Meter(scope)
	count, err := meter.Int64ObservableUpDownCounter("db.client.connection.count", metric.WithUnit("{connection}"),
		metric.WithDescription("Connections in the pool, by state."))
	if err != nil {
		return err
	}
	limit, err := meter.Int64ObservableUpDownCounter("db.client.connection.max", metric.WithUnit("{connection}"),
		metric.WithDescription("The pool's connection limit (pool_max_conns)."))
	if err != nil {
		return err
	}
	used := metric.WithAttributes(attribute.String("db.client.connection.state", "used"))
	idle := metric.WithAttributes(attribute.String("db.client.connection.state", "idle"))
	_, err = meter.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		s := pool.Stat()
		o.ObserveInt64(count, int64(s.AcquiredConns()), used)
		o.ObserveInt64(count, int64(s.IdleConns()), idle)
		o.ObserveInt64(limit, int64(s.MaxConns()))
		return nil
	}, count, limit)
	return err
}
