package telemetry

import (
	"bytes"
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// The tests share the global tracer provider, so they do not run in parallel.

func recordSpans(t *testing.T) *tracetest.InMemoryExporter {
	t.Helper()
	spans := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(append(TraceOptions(resource.Empty()), sdktrace.WithSyncer(spans))...)
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	return spans
}

func count(attrs []attribute.KeyValue, key attribute.Key) int {
	n := 0
	for _, a := range attrs {
		if a.Key == key {
			n++
		}
	}
	return n
}

func TestStart_FieldsReachChildSpansAndLogsOnce(t *testing.T) {
	spans := recordSpans(t)
	var out bytes.Buffer
	log := zap.New(stdoutCore{consoleCore(&out)})

	id := domain.NewID[struct{}]()
	ctx, root := obs.StartRoot(t.Context(), "root", [16]byte{})
	ctx, parent := obs.Start(ctx, "parent", obs.Campaign(id))
	ctx = obs.With(ctx, obs.Channel(domain.SMS))
	childCtx, child := otel.Tracer("library").Start(ctx, "child")
	log.With(zap.String("k", "v")).Info("hello", obs.Ctx(childCtx))
	child.End()
	parent.End()
	root.End()

	for _, span := range spans.GetSpans() {
		want := 1
		if span.Name == "root" {
			want = 0 // fields go down, never up
		}
		for _, key := range []attribute.Key{"campaign_id", "channel"} {
			if got := count(span.Attributes, key); got != want {
				t.Errorf("span %s has %s %d times, want %d", span.Name, key, got, want)
			}
		}
	}
	line := out.String()
	for _, want := range []string{"campaign_id", "channel", "trace_id", "span_id"} {
		if strings.Count(line, `"`+want+`"`) != 1 {
			t.Errorf("log should hold %s once: %s", want, line)
		}
	}
	var fields map[string]any
	if err := json.Unmarshal(out.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	if fields["span_id"] != child.SpanContext().SpanID().String() {
		t.Errorf("log span_id = %v, want the child span", fields["span_id"])
	}
}

func TestSampler_OnlyRealWorkStartsATrace(t *testing.T) {
	spans := recordSpans(t)
	library := otel.Tracer("library")
	for _, name := range []string{"SELECT", "river.insert_many", "river.work/periodic.wake", "river.work/ai.generate"} {
		ctx, span := library.Start(t.Context(), name)
		_, child := library.Start(ctx, name+"/child")
		child.End()
		span.End()
	}
	_, request := library.Start(t.Context(), "GET", trace.WithSpanKind(trace.SpanKindServer))
	request.End()

	var names []string
	for _, span := range spans.GetSpans() {
		names = append(names, span.Name)
	}
	slices.Sort(names)
	want := []string{"GET", "river.work/ai.generate", "river.work/ai.generate/child"}
	if !slices.Equal(names, want) {
		t.Errorf("traced %v, want %v", names, want)
	}
}

func TestStartRoot_UsesBatchAsTraceAndLinksBack(t *testing.T) {
	spans := recordSpans(t)
	jobCtx, job := otel.Tracer("library").Start(t.Context(), "river.work/delivery.send")
	batch := domain.NewBatchID()
	ctx, span := obs.StartRoot(jobCtx, "delivery.batch", batch, obs.Batch(batch))
	_, child := obs.Start(ctx, "provider.send")
	child.End()
	span.End()
	job.End()

	for _, s := range spans.GetSpans() {
		if s.Name == "river.work/delivery.send" {
			continue
		}
		if s.SpanContext.TraceID() != trace.TraceID(batch) {
			t.Errorf("span %s is in trace %s, want the batch", s.Name, s.SpanContext.TraceID())
		}
		if s.Name == "delivery.batch" && (len(s.Links) != 1 || s.Links[0].SpanContext.SpanID() != job.SpanContext().SpanID()) {
			t.Error("the batch does not link to the job that opened it")
		}
	}
}

func TestSetup_ExportsMetricsWithoutCollector(t *testing.T) {
	previous := otel.GetTracerProvider()
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	var out bytes.Buffer
	tel, err := Setup(t.Context(), "test", "http://127.0.0.1:1", &out)
	if err != nil {
		t.Fatal(err)
	}
	tel.Log.Info("still works")
	if !strings.Contains(out.String(), "still works") {
		t.Error("stdout log is missing while the collector is down")
	}
	_ = tel.Close(t.Context()) // the collector is unreachable on purpose
}
