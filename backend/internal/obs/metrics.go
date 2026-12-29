package obs

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Counters of the application. They grow after the commit; exact numbers are in campaign_stats.
var (
	Results            = counter("scc_delivery_results", "Results reported by the provider, by source and class")
	Webhooks           = counter("scc_webhook_requests", "Webhook requests by outcome")
	WebhookEvents      = counter("scc_webhook_events", "Webhook events: new, duplicate, broken or without a delivery")
	Expired            = counter("scc_deliveries_expired", "People not reached within a day after the launch")
	Cancellations      = counter("scc_channels_cancelled", "Channels stopped for good, by channel and reason")
	PossibleDuplicates = counter("scc_possible_duplicates", "People sent to again after an unclear answer; the first message may have arrived")
	InterruptedBatches = counter("scc_interrupted_batches", "Batches of a run that ended halfway, by receipt")
	LostReceipts       = counter("scc_receipts_lost", "Acceptance records that could not be written")
	ProviderLookups    = counter("scc_provider_lookups", "Questions to the provider about a batch, by outcome")
	Turns              = counter("scc_delivery_turns", "People of a batch, by their state after it: accepted, skipped, refused, unclear or back in the queue")
	Retries            = counter("scc_delivery_retries", "People put back into the queue, by cause")
	ClosedAddresses    = counter("scc_addresses_closed", "Addresses that get no messages any more, by reason")
	RescuedJobs        = counter("scc_jobs_rescued", "Jobs started again after the process that ran them died")
	RestartedChains    = counter("scc_chains_restarted", "Send chains the timer had to start")
	AICalls            = counter("scc_ai_calls", "AI calls by kind, model and outcome")
	AITokens           = counter("scc_ai_tokens", "Tokens by kind, model and direction")
	Recovered          = counter("scc_generations_recovered", "Generations continued after a crash: from a stored answer or with one more call")
	ValkeyErrors       = counter("scc_valkey_errors", "Failed Valkey operations")

	AICost = must(otel.Meter(scope).Float64Counter("scc_ai_cost_usd", metric.WithDescription("Price of the AI calls in dollars")))

	WebhookDelay     = histogram("scc_webhook_delay_seconds", "Time from the provider's event to its arrival", 0.1, 0.5, 1, 5, 15, 60, 300, 1800, 3600)
	ProviderDuration = histogram("scc_provider_duration_seconds", "Duration of provider requests by outcome", 0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10)

	OpenDeliveries = must(otel.Meter(scope).Int64Gauge("scc_deliveries_open", metric.WithDescription("People without a final result, read from the database")))
	OldestJob      = must(otel.Meter(scope).Float64Gauge("scc_oldest_job_seconds", metric.WithDescription("Age of the oldest job that could run, read from the database")))
	// A moment instead of the time left, so that a dashboard counts down between two measurements.
	PausedUntil     = must(otel.Meter(scope).Float64Gauge("scc_channel_paused_until_seconds", metric.WithDescription("Unix time at which the last pause of a channel ends, zero before the first one")))
	ChannelFailures = must(otel.Meter(scope).Int64Gauge("scc_channel_failures", metric.WithDescription("Provider failures in a row on a channel")))
)

// ObserveServices measures how many containers of each service are up, whenever the metrics are read. A
// service without an entry is not measured.
func ObserveServices(read func(context.Context) map[string]int) error {
	_, err := otel.Meter(scope).Int64ObservableGauge("scc_service_up",
		metric.WithDescription("Containers of a service that are up"),
		metric.WithInt64Callback(func(ctx context.Context, o metric.Int64Observer) error {
			for service, n := range read(ctx) {
				o.Observe(int64(n), metric.WithAttributes(attribute.String("service", service)))
			}
			return nil
		}))
	return err
}

var counters []metric.Int64Counter

func counter(name, description string) metric.Int64Counter {
	c := must(otel.Meter(scope).Int64Counter(name, metric.WithDescription(description)))
	counters = append(counters, c)
	return c
}

// Announce makes every counter visible with zero, so that "never happened" differs from "not measured".
func Announce(ctx context.Context) {
	for _, c := range counters {
		c.Add(ctx, 0)
	}
	AICost.Add(ctx, 0)
}

func histogram(name, description string, bounds ...float64) metric.Float64Histogram {
	return must(otel.Meter(scope).Float64Histogram(name,
		metric.WithDescription(description), metric.WithExplicitBucketBoundaries(bounds...)))
}

// must reports a wrong name, the only possible error. The instrument still works as a no-op.
func must[T any](instrument T, err error) T {
	if err != nil {
		otel.Handle(err)
	}
	return instrument
}

// Count adds n with labels given as name and value pairs. Labels must have few possible values.
func Count(ctx context.Context, c metric.Int64Counter, n int, labels ...string) {
	if n == 0 {
		return
	}
	c.Add(ctx, int64(n), Labels(labels...))
}

// Labels turns name and value pairs into the labels of a measurement.
func Labels(pairs ...string) metric.MeasurementOption {
	attributes := make([]attribute.KeyValue, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		attributes = append(attributes, attribute.String(pairs[i], pairs[i+1]))
	}
	return metric.WithAttributes(attributes...)
}
