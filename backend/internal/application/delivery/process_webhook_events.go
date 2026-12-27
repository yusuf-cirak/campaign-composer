package delivery

import (
	"context"
	"time"

	"smart-campaign-composer/internal/obs"
)

// ProcessWebhookEvents works until no stored event is left.
func (r *Results) ProcessWebhookEvents(ctx context.Context) (err error) {
	ctx, span := obs.Start(ctx, "webhook.process")
	defer func() { obs.End(span, err) }()
	const step = 1000
	for {
		if taken, err := r.ProcessSome(ctx, step); err != nil || taken < step {
			return err
		}
	}
}

// ProcessSome applies at most limit stored events in one transaction.
func (r *Results) ProcessSome(ctx context.Context, limit int) (taken int, err error) {
	j := r.judge(time.Now())
	var applied appliedResults
	err = r.store.Transact(ctx, func(tx Tx) (err error) {
		taken, applied, err = processEvents(ctx, tx, limit, j)
		return err
	})
	if err != nil {
		return 0, err
	}
	applied.report(ctx, r.log, "webhook")
	return taken, nil
}
