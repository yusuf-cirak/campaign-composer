package obs

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Counters of the application. They grow after the commit; exact numbers are in campaign_stats.
var (
	Results         = counter("scc_delivery_results", "Results reported by the provider, by source and class")
	Webhooks        = counter("scc_webhook_requests", "Webhook requests by outcome")
	WebhookEvents   = counter("scc_webhook_events", "Webhook events: new, duplicate, broken or without a delivery")
	Expired         = counter("scc_deliveries_expired", "People not reached within a day after the launch")
	ProviderLookups = counter("scc_provider_lookups", "Questions to the provider about a batch, by outcome")
)

func counter(name, description string) metric.Int64Counter {
	c, err := otel.Meter(scope).Int64Counter(name, metric.WithDescription(description))
	if err != nil {
		otel.Handle(err) // only a wrong name fails, and the counter still works as a no-op
	}
	return c
}

// Count adds n with labels given as name and value pairs. Labels must have few possible values.
func Count(ctx context.Context, c metric.Int64Counter, n int, labels ...string) {
	if n == 0 {
		return
	}
	attributes := make([]attribute.KeyValue, 0, len(labels)/2)
	for i := 0; i+1 < len(labels); i += 2 {
		attributes = append(attributes, attribute.String(labels[i], labels[i+1]))
	}
	c.Add(ctx, int64(n), metric.WithAttributes(attributes...))
}
