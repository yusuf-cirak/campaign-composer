// Package telemetry builds the exporters and processors of traces, metrics and logs.
package telemetry

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/bridges/otelzap"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"smart-campaign-composer/internal/obs"
)

// Telemetry owns the providers of one process.
type Telemetry struct {
	Log     *zap.Logger
	Metrics http.Handler
	stop    []func(context.Context) error
}

// Setup installs the global providers. An empty endpoint exports nothing, but /metrics still works.
func Setup(ctx context.Context, service, endpoint string, stdout io.Writer) (*Telemetry, error) {
	// Without an instance, the numbers of two workers would overwrite each other.
	host, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("reading the host name: %w", err)
	}
	res := resource.NewSchemaless(
		attribute.String("service.name", service), attribute.String("service.instance.id", host))
	registry := prometheus.NewRegistry()
	registry.MustRegister(collectors.NewGoCollector())
	promReader, err := otelprom.New(otelprom.WithRegisterer(registry), otelprom.WithoutScopeInfo())
	if err != nil {
		return nil, fmt.Errorf("creating prometheus exporter: %w", err)
	}

	traces := TraceOptions(res)
	metrics := []sdkmetric.Option{sdkmetric.WithResource(res), sdkmetric.WithReader(promReader)}
	logs := []sdklog.LoggerProviderOption{sdklog.WithResource(res), sdklog.WithProcessor(logFields{})}
	if endpoint != "" {
		endpoint = strings.TrimRight(endpoint, "/")
		spanExporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(endpoint+"/v1/traces"))
		if err != nil {
			return nil, fmt.Errorf("creating trace exporter: %w", err)
		}
		metricExporter, err := otlpmetrichttp.New(ctx, otlpmetrichttp.WithEndpointURL(endpoint+"/v1/metrics"))
		if err != nil {
			return nil, fmt.Errorf("creating metric exporter: %w", err)
		}
		logExporter, err := otlploghttp.New(ctx, otlploghttp.WithEndpointURL(endpoint+"/v1/logs"))
		if err != nil {
			return nil, fmt.Errorf("creating log exporter: %w", err)
		}
		const metricInterval = 15 * time.Second
		traces = append(traces, sdktrace.WithBatcher(spanExporter, sdktrace.WithBatchTimeout(time.Second)))
		metrics = append(metrics, sdkmetric.WithReader(
			sdkmetric.NewPeriodicReader(metricExporter, sdkmetric.WithInterval(metricInterval))))
		logs = append(logs, sdklog.WithProcessor(sdklog.NewBatchProcessor(logExporter)))
	}

	tracerProvider := sdktrace.NewTracerProvider(traces...)
	meterProvider := sdkmetric.NewMeterProvider(metrics...)
	loggerProvider := sdklog.NewLoggerProvider(logs...)
	otel.SetTracerProvider(tracerProvider)
	otel.SetMeterProvider(meterProvider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	console := stdoutCore{consoleCore(stdout)}
	// Exporter failures go to stdout only: sending them to the broken exporter would loop.
	exporterLog := zap.New(zapcore.NewSamplerWithOptions(console, time.Minute, 1, 0))
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		exporterLog.Warn("telemetry export failed", zap.Error(err))
	}))
	core := zapcore.NewTee(console, &levelCore{
		Core: otelzap.NewCore(service, otelzap.WithLoggerProvider(loggerProvider)), level: zapcore.InfoLevel,
	})
	return &Telemetry{
		Log:     zap.New(core),
		Metrics: promhttp.HandlerFor(registry, promhttp.HandlerOpts{}),
		stop:    []func(context.Context) error{tracerProvider.Shutdown, meterProvider.Shutdown, loggerProvider.Shutdown},
	}, nil
}

// Close flushes what is left. It gives up after a few seconds when the collector is down.
func (t *Telemetry) Close(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	problems := make([]error, 0, len(t.stop))
	for _, stop := range t.stop {
		problems = append(problems, stop(ctx))
	}
	return errors.Join(problems...)
}

// TraceOptions are the trace rules of the application, shared with tests.
func TraceOptions(res *resource.Resource) []sdktrace.TracerProviderOption {
	return []sdktrace.TracerProviderOption{
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(rootSampler{})),
		sdktrace.WithIDGenerator(idGenerator{}),
		sdktrace.WithSpanProcessor(spanFields{}),
	}
}

// PeriodicPrefix marks the jobs that run on a timer. An empty run of them starts no trace.
const PeriodicPrefix = "periodic."

// rootSampler lets only requests, real jobs and our own roots start a trace, so that ownerless SQL
// and idle timers do not bury the traces somebody looks for.
type rootSampler struct{}

func (rootSampler) ShouldSample(p sdktrace.SamplingParameters) sdktrace.SamplingResult {
	job, isJob := strings.CutPrefix(p.Name, "river.work/")
	_, isOurs := obs.RootRequest(p.ParentContext)
	isRealJob := isJob && !strings.HasPrefix(job, PeriodicPrefix)
	if p.Kind == trace.SpanKindServer || isRealJob || isOurs {
		return sdktrace.SamplingResult{Decision: sdktrace.RecordAndSample}
	}
	return sdktrace.SamplingResult{Decision: sdktrace.Drop}
}

func (rootSampler) Description() string { return "requests, jobs and batches" }

// idGenerator uses the ID that obs.StartRoot asked for, which makes batch_id the trace ID.
type idGenerator struct{}

func (g idGenerator) NewIDs(ctx context.Context) (trace.TraceID, trace.SpanID) {
	id, _ := obs.RootRequest(ctx)
	if !id.IsValid() {
		_, _ = rand.Read(id[:]) // crypto/rand never returns an error
	}
	return id, g.NewSpanID(ctx, id)
}

func (idGenerator) NewSpanID(context.Context, trace.TraceID) trace.SpanID {
	var id trace.SpanID
	_, _ = rand.Read(id[:])
	return id
}

// spanFields copies the shared fields of the context to every span, library spans included.
type spanFields struct{}

func (spanFields) OnStart(ctx context.Context, s sdktrace.ReadWriteSpan) {
	s.SetAttributes(obs.Fields(ctx)...)
}
func (spanFields) OnEnd(sdktrace.ReadOnlySpan)      {}
func (spanFields) Shutdown(context.Context) error   { return nil }
func (spanFields) ForceFlush(context.Context) error { return nil }

// logFields does the same for exported logs.
type logFields struct{}

func (logFields) OnEmit(ctx context.Context, r *sdklog.Record) error {
	r.AddAttributes(obs.Fields(ctx)...)
	return nil
}
func (logFields) Enabled(context.Context, sdklog.EnabledParameters) bool { return true }
func (logFields) Shutdown(context.Context) error                         { return nil }
func (logFields) ForceFlush(context.Context) error                       { return nil }

func consoleCore(w io.Writer) zapcore.Core {
	encoder := zapcore.NewJSONEncoder(zapcore.EncoderConfig{
		TimeKey: "time", LevelKey: "level", MessageKey: "msg", StacktraceKey: "stack",
		EncodeTime: zapcore.RFC3339NanoTimeEncoder, EncodeLevel: zapcore.LowercaseLevelEncoder,
		EncodeDuration: zapcore.StringDurationEncoder,
	})
	return zapcore.NewCore(encoder, zapcore.Lock(zapcore.AddSync(w)), zapcore.InfoLevel)
}

// stdoutCore writes the trace and the shared fields of the context field, which the exporter gets
// from its own processor.
type stdoutCore struct{ zapcore.Core }

func (c stdoutCore) With(fields []zap.Field) zapcore.Core {
	return stdoutCore{c.Core.With(expand(fields))}
}

func (c stdoutCore) Write(e zapcore.Entry, fields []zap.Field) error {
	return c.Core.Write(e, expand(fields))
}

func (c stdoutCore) Check(e zapcore.Entry, checked *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(e.Level) {
		return checked.AddCore(e, c)
	}
	return checked
}

func expand(fields []zap.Field) []zap.Field {
	const extra = 6
	out := make([]zap.Field, 0, len(fields)+extra)
	for _, field := range fields {
		ctx, ok := field.Interface.(context.Context)
		if !ok {
			out = append(out, field)
			continue
		}
		if sc := trace.SpanContextFromContext(ctx); sc.IsSampled() {
			out = append(out, zap.Stringer("trace_id", sc.TraceID()), zap.Stringer("span_id", sc.SpanID()))
		}
		for _, attr := range obs.Fields(ctx) {
			out = append(out, zap.Any(string(attr.Key), attr.Value.AsInterface()))
		}
	}
	return out
}

// levelCore limits a core that would otherwise accept every level.
type levelCore struct {
	zapcore.Core
	level zapcore.Level
}

func (c *levelCore) Enabled(level zapcore.Level) bool {
	return level >= c.level && c.Core.Enabled(level)
}

func (c *levelCore) With(fields []zap.Field) zapcore.Core {
	return &levelCore{Core: c.Core.With(fields), level: c.level}
}

func (c *levelCore) Check(e zapcore.Entry, checked *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(e.Level) {
		return checked.AddCore(e, c)
	}
	return checked
}
