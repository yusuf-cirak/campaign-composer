// Package obs carries the shared fields of a unit of work to every span and log below it.
package obs

import (
	"context"
	"errors"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const scope = "smart-campaign-composer"

type (
	fieldsKey struct{}
	rootKey   struct{}
)

// Fields returns the shared fields of ctx. The telemetry processors read them.
func Fields(ctx context.Context) []attribute.KeyValue {
	fields, _ := ctx.Value(fieldsKey{}).([]attribute.KeyValue)
	return fields
}

// With adds fields to the current span, to all child spans and to all logs of ctx.
func With(ctx context.Context, fields ...attribute.KeyValue) context.Context {
	trace.SpanFromContext(ctx).SetAttributes(fields...)
	old := Fields(ctx)
	merged := make([]attribute.KeyValue, 0, len(old)+len(fields))
	for _, f := range old {
		if !hasKey(fields, f.Key) {
			merged = append(merged, f)
		}
	}
	return context.WithValue(ctx, fieldsKey{}, append(merged, fields...))
}

// Tag adds fields to the logs and new spans of ctx, but not to the current span. It is for work on one
// of several campaigns.
func Tag(ctx context.Context, fields ...attribute.KeyValue) context.Context {
	return context.WithValue(ctx, fieldsKey{}, Fields(With(withoutSpan(ctx), fields...)))
}

// Event writes one line of a campaign's story, once the change is committed.
func Event(ctx context.Context, log *zap.Logger, name string, fields ...zap.Field) {
	log.Info("campaign event", append([]zap.Field{Ctx(ctx), zap.String("event", name)}, fields...)...)
}

func hasKey(fields []attribute.KeyValue, key attribute.Key) bool {
	for _, f := range fields {
		if f.Key == key {
			return true
		}
	}
	return false
}

func Campaign(id fmt.Stringer) attribute.KeyValue   { return attribute.Stringer("campaign_id", id) }
func Generation(id fmt.Stringer) attribute.KeyValue { return attribute.Stringer("generation_id", id) }
func Batch(id fmt.Stringer) attribute.KeyValue      { return attribute.Stringer("batch_id", id) }
func Job(id int64) attribute.KeyValue               { return attribute.Int64("job_id", id) }

func Channel[T ~string](channel T) attribute.KeyValue {
	return attribute.String("channel", string(channel))
}

// Start opens a span whose fields also reach its children and logs.
func Start(ctx context.Context, name string, fields ...attribute.KeyValue) (context.Context, trace.Span) {
	return otel.Tracer(scope).Start(Tag(ctx, fields...), name)
}

// withoutSpan keeps With from writing the new span's fields to its parent.
func withoutSpan(ctx context.Context) context.Context {
	return trace.ContextWithSpan(ctx, nil)
}

// StartRoot opens a span in its own trace and links it to the span of ctx. A zero traceID means a
// random one.
func StartRoot(
	ctx context.Context, name string, traceID [16]byte, fields ...attribute.KeyValue,
) (context.Context, trace.Span) {
	options := []trace.SpanStartOption{trace.WithNewRoot()}
	if parent := trace.SpanContextFromContext(ctx); parent.IsSampled() {
		options = append(options, trace.WithLinks(trace.Link{SpanContext: parent}))
	}
	ctx = Tag(ctx, fields...)
	started, span := otel.Tracer(scope).Start(
		context.WithValue(ctx, rootKey{}, trace.TraceID(traceID)), name, options...)
	// Spans below belong to this trace; the request to start a root must not reach them.
	return context.WithValue(started, rootKey{}, nil), span
}

// RootRequest tells the sampler and the ID generator that StartRoot is opening this span.
func RootRequest(ctx context.Context) (traceID trace.TraceID, isRoot bool) {
	traceID, isRoot = ctx.Value(rootKey{}).(trace.TraceID)
	return traceID, isRoot
}

// LinkToTrace links the current span to a trace known only by its ID, such as a batch.
func LinkToTrace(ctx context.Context, traceID [16]byte) {
	trace.SpanFromContext(ctx).AddLink(trace.Link{SpanContext: trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: traceID, SpanID: trace.SpanID(traceID[8:]), TraceFlags: trace.FlagsSampled,
	})})
}

// expected is implemented by errors that are a normal answer, such as a conflict.
type expected interface{ IsExpected() bool }

// End closes a span with its outcome. An expected error does not mark the span as failed.
func End(span trace.Span, err error) {
	defer span.End()
	if err == nil {
		return
	}
	var known expected
	if errors.As(err, &known) && known.IsExpected() {
		span.SetAttributes(attribute.String("result", err.Error()))
		return
	}
	span.SetStatus(codes.Error, err.Error())
}

// Fail marks a step that ended badly without a Go error, such as a refused AI call.
func Fail(span trace.Span, code string) {
	span.SetAttributes(attribute.String("error_code", code))
	span.SetStatus(codes.Error, code)
}

// Ctx is the log field that ties a log line to the trace and the shared fields of ctx.
func Ctx(ctx context.Context) zap.Field {
	return zap.Field{Key: "ctx", Type: zapcore.SkipType, Interface: ctx}
}

// Untraced returns a context whose database and Valkey calls open no spans. Fields stay for logs.
func Untraced(ctx context.Context) context.Context { return withoutSpan(ctx) }
