package river

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
	"github.com/riverqueue/rivercontrib/otelriver"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/exp/zapslog"
	"go.uber.org/zap/zapcore"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
	"smart-campaign-composer/internal/retry"
)

// Client runs jobs.
type Client = river.Client[pgx.Tx]

// ClientOptions are the values tests change. The zero value of a duration keeps the real one.
type ClientOptions struct {
	Workers      *river.Workers
	Periodic     []*river.PeriodicJob
	RescueAfter  time.Duration
	PollInterval time.Duration
}

func NewClient(pool *pgxpool.Pool, log *zap.Logger, o ClientOptions) (*Client, error) {
	if o.RescueAfter == 0 {
		o.RescueAfter = SendRescueAfter
	}
	const defaultWorkers, aiWorkers = 8, 8
	queues := map[string]river.QueueConfig{
		QueueDefault: {MaxWorkers: defaultWorkers},
		QueueAI:      {MaxWorkers: aiWorkers},
	}
	for _, channel := range domain.Channels {
		queues[SendQueue(channel)] = river.QueueConfig{MaxWorkers: 1}
	}
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Schema:               Schema,
		Workers:              o.Workers,
		Queues:               queues,
		PeriodicJobs:         o.Periodic,
		JobTimeout:           defaultTimeout,
		RescueStuckJobsAfter: o.RescueAfter,
		FetchPollInterval:    o.PollInterval,
		RetryPolicy:          retryPolicy{},
		// Order matters: the parent must be set before otelriver opens its span, and the error is
		// logged inside that span.
		Middleware: append([]rivertype.Middleware{&parentFromJob{}}, append(tracing(), &errorLog{log: log})...),
		Logger:     Logger(log),
	})
	if err != nil {
		return nil, fmt.Errorf("creating river client: %w", err)
	}
	return client, nil
}

// Run works jobs until ctx ends, then lets the running ones finish.
func Run(ctx context.Context, client *Client, drain time.Duration) error {
	if err := client.Start(context.WithoutCancel(ctx)); err != nil {
		return fmt.Errorf("starting river: %w", err)
	}
	select {
	case <-ctx.Done():
	case <-client.Stopped():
		return fmt.Errorf("river stopped on its own")
	}
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), drain)
	defer cancel()
	if err := client.Stop(stopCtx); err == nil {
		return nil
	}
	const forced = 5 * time.Second
	killCtx, cancelKill := context.WithTimeout(context.WithoutCancel(ctx), forced)
	defer cancelKill()
	if err := client.StopAndCancel(killCtx); err != nil {
		return fmt.Errorf("stopping river: %w", err)
	}
	return nil
}

// retryPolicy waits 2, 4, 8… and at most 30 seconds, plus jitter.
type retryPolicy struct{}

func (retryPolicy) NextRetry(job *rivertype.JobRow) time.Time {
	const first, longest = 2 * time.Second, 30 * time.Second
	return time.Now().Add(retry.WithJitter(retry.Backoff(first, longest, len(job.Errors)+1)))
}

func tracing() []rivertype.Middleware {
	return []rivertype.Middleware{otelriver.NewMiddleware(&otelriver.MiddlewareConfig{
		EnableTracePropagation: true, EnableWorkSpanJobKindSuffix: true,
	})}
}

// parentFromJob puts a job into the trace of the request that inserted it. Send jobs follow each
// other for hours, so each of them keeps its own trace.
type parentFromJob struct{ river.MiddlewareDefaults }

func (*parentFromJob) Work(ctx context.Context, job *rivertype.JobRow, next func(context.Context) error) error {
	ctx = obs.With(ctx, obs.Job(job.ID))
	if job.Kind == (SendArgs{}).Kind() || job.Kind == (ProcessWebhooksArgs{}).Kind() {
		return next(ctx)
	}
	var metadata struct {
		Traceparent string `json:"traceparent"`
	}
	if err := json.Unmarshal(job.Metadata, &metadata); err != nil {
		return next(ctx)
	}
	parent := propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{"traceparent": metadata.Traceparent})
	if trace.SpanContextFromContext(parent).IsSampled() {
		ctx = parent
	}
	return next(ctx)
}

// errorLog logs a failed job once, inside its trace. River's own line has no trace.
type errorLog struct {
	river.MiddlewareDefaults
	log *zap.Logger
}

func (m *errorLog) Work(ctx context.Context, job *rivertype.JobRow, next func(context.Context) error) error {
	// River writes this text into the job of a process that died.
	if n := len(job.Errors); n > 0 && job.Errors[n-1].Error == "Stuck job rescued by JobRescuer" {
		obs.Count(ctx, obs.RescuedJobs, 1, "kind", job.Kind)
	}
	err := next(ctx)
	if err == nil || errors.Is(err, &rivertype.JobSnoozeError{}) {
		return err
	}
	level := zapcore.WarnLevel
	if job.Attempt >= job.MaxAttempts {
		level = zapcore.ErrorLevel
	}
	m.log.Log(level, "job failed", obs.Ctx(ctx),
		zap.String("kind", job.Kind), zap.Int("attempt", job.Attempt), zap.Error(err))
	return err
}

// Logger gives River a warn-level logger that keeps the context.
func Logger(log *zap.Logger) *slog.Logger {
	return slog.New(ctxHandler{zapslog.NewHandler(log.WithOptions(zap.IncreaseLevel(zap.WarnLevel)).Core())})
}

type ctxHandler struct{ slog.Handler }

func (h ctxHandler) Handle(ctx context.Context, r slog.Record) error {
	r = r.Clone()
	r.AddAttrs(slog.Any("ctx", ctx))
	return h.Handler.Handle(ctx, r)
}
func (h ctxHandler) WithAttrs(a []slog.Attr) slog.Handler { return ctxHandler{h.Handler.WithAttrs(a)} }
func (h ctxHandler) WithGroup(g string) slog.Handler      { return ctxHandler{h.Handler.WithGroup(g)} }
