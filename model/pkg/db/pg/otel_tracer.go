package pg

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type tracer struct {
	tracer trace.Tracer
}

func newTracer() pgx.QueryTracer {
	return &tracer{
		tracer: otel.Tracer("thesis/pgx"),
	}
}

func (t *tracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	attrs := []attribute.KeyValue{
		attribute.String("db.system", "postgresql"),
		attribute.String("db.statement", data.SQL),
	}

	ctx, span := t.tracer.Start(ctx, "pgx.query",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attrs...),
	)

	return trace.ContextWithSpan(ctx, span)
}

func (t *tracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	span := trace.SpanFromContext(ctx)
	if span == nil {
		return
	}

	defer span.End()

	if data.Err != nil && !errors.Is(data.Err, context.Canceled) && !errors.Is(data.Err, context.DeadlineExceeded) {
		span.RecordError(data.Err)
		span.SetStatus(codes.Error, data.Err.Error())
	}

	if ct := data.CommandTag.String(); ct != "" {
		span.SetAttributes(attribute.String("db.command_tag", ct))
	}
}
