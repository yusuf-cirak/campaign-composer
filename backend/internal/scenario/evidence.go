package scenario

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// evidence is everything the judgement is made of. It stays in memory: the run's file keeps the verdicts.
type evidence struct {
	status   domain.CampaignStatus
	stats    []channelNumbers // from campaign_stats, when the api was asked
	tallies  map[tally]int64  // the same counters, one by one
	counted  map[tally]int64  // counted from the deliveries
	shown    []channelNumbers // what the api shows
	people   []person
	records  []record            // the witness: what the provider accepted, the oldest first
	refused  []domain.DeliveryID // whom the provider refused by plan
	consents []consentChange
	// consentGap is the longest time in which nobody read the consents.
	consentGap time.Duration

	faults      []Fault
	facts       map[string]faultFacts // what the provider says about its faults
	zero        time.Time
	lastEnd     time.Time // of all faults
	requests    []arrival // to the provider, in their order
	questions   []question
	waits       []waitSeen
	blocked     []domain.DeliveryID // whose address the campaign closed
	firstChecks []firstCheck
	closings    []closing
	approvals   []approval
	speeds      []speed
	deaths      []death
	catches     []caught
	unclear     []domain.BatchID // half batches that were unclear for a while
	cancelledAt time.Time        // by a fault that cancels

	// Of a run whose faults are the AI's.
	calls     []aiCall
	isWritten bool        // the texts are there
	failedAt  time.Time   // the first error that a person sees
	retriedAt []time.Time // by the runner, as a person would
}

// waitSeen is a channel that stood still and told why.
type waitSeen struct {
	Channel domain.Channel
	Reason  string
	At      time.Time
}

// firstCheck is when the application planned to ask about messages without a result, before the run brought
// the question forward.
type firstCheck struct {
	Channel    domain.Channel `json:"channel"`
	People     int64          `json:"people"`
	ShortestMS int64          `json:"shortest_ms"`
	LongestMS  int64          `json:"longest_ms"`
}

// closing is a consent that the run closed itself.
type closing struct {
	Fault    string            `json:"fault"`
	Delivery domain.DeliveryID `json:"delivery"`
	At       time.Time         `json:"at"`
}

type tally struct {
	channel domain.Channel
	status  domain.DeliveryStatus
	reason  string
}

type person struct {
	ID      domain.DeliveryID
	Channel domain.Channel
	Status  domain.DeliveryStatus
	Reason  string
	// Attempts is how many acceptances we counted.
	Attempts int
}

// record is one acceptance by the provider.
type record struct {
	Channel     domain.Channel      `json:"channel"`
	Delivery    domain.DeliveryID   `json:"delivery_id"`
	Batch       domain.BatchID      `json:"batch_id"`
	AddressHash string              `json:"address_hash"`
	Status      domain.ResultStatus `json:"status"`
	ErrorCode   string              `json:"error_code"`
	AcceptedAt  time.Time           `json:"accepted_at"`
}

// consentChange is a consent that somebody gave or closed during the run.
type consentChange struct {
	Delivery domain.DeliveryID `json:"delivery"`
	Allowed  bool              `json:"allowed"`
	At       time.Time         `json:"at"`
}

// collect reads all evidence.
func (r *run) collect(ctx context.Context) (*evidence, error) {
	e, err := r.database.evidence(ctx, r.start.Campaign)
	if err != nil {
		return nil, err
	}
	if err := r.compareWithScreen(ctx, e); err != nil {
		return nil, err
	}
	err = r.mock.call(ctx, http.MethodGet, "/admin/campaign/"+r.start.Campaign.String(), nil, nil, &e.records)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(e.records, func(a, b record) int { return a.AcceptedAt.Compare(b.AcceptedAt) })
	// The last look is up to a second old, and many questions may have been asked since then.
	var provider providerStatus
	if err := r.mock.call(ctx, http.MethodGet, "/admin/plan", nil, nil, &provider); err != nil {
		return nil, err
	}
	r.tellFaults(ctx, &provider)
	if err := r.updateConsents(ctx); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if provider.Plan != nil {
		for _, f := range provider.Plan.Faults {
			e.facts[f.ID] = f
			if f.Kind == refusedPeople {
				e.refused = append(e.refused, f.People...)
			}
		}
		e.requests, e.questions = provider.Plan.Requests, provider.Plan.Questions
	}
	e.consents, e.consentGap = slices.Clone(r.consents), r.consentGap
	e.faults, e.zero, e.lastEnd = r.start.Faults, r.zero, r.overAt()
	e.deaths, e.catches, e.unclear = slices.Clone(r.deaths), slices.Clone(r.catches), slices.Clone(r.unclear)
	e.firstChecks, e.closings = slices.Clone(r.firstChecks), slices.Clone(r.closings)
	e.approvals, e.speeds = slices.Clone(r.approvals), speedsOf(e.requests)
	for _, event := range r.events {
		switch event.Kind {
		case eventWaits:
			e.waits = append(e.waits, waitSeen{Channel: event.Channel, Reason: event.Reason, At: event.At})
		case eventCancelled:
			e.cancelledAt = event.At
		}
	}
	return e, nil
}

// compareWithScreen reads what the api shows. The api and the database cannot be asked at the same moment,
// so the numbers of a campaign that moves in between are left out: they would prove nothing.
func (r *run) compareWithScreen(ctx context.Context, e *evidence) error {
	const mostTries = 10
	for range mostTries {
		before, err := r.database.read(ctx, r.start.Campaign)
		if err != nil {
			return err
		}
		var screen struct {
			Channels []struct {
				Channel  domain.Channel `json:"channel"`
				Delivery *struct {
					Target int64  `json:"target"`
					Counts counts `json:"counts"`
				} `json:"delivery"`
			} `json:"channels"`
		}
		err = r.api.call(ctx, http.MethodGet, "/api/campaigns/"+r.start.Campaign.String(), asVisitor(r.visitor(), ""), nil, &screen)
		if err != nil {
			return err
		}
		after, err := r.database.read(ctx, r.start.Campaign)
		if err != nil {
			return err
		}
		if slices.EqualFunc(before.channels, after.channels, sameNumbers) {
			e.stats = after.channels
			for _, c := range screen.Channels {
				if c.Delivery != nil {
					e.shown = append(e.shown, channelNumbers{Channel: c.Channel, Target: c.Delivery.Target, Counts: c.Delivery.Counts})
				}
			}
			return nil
		}
		if err := pause(ctx, readEvery); err != nil {
			return err
		}
	}
	return nil
}

func sameNumbers(a, b channelNumbers) bool {
	return a.Channel == b.Channel && a.Target == b.Target && a.Counts == b.Counts
}

func (r *run) lookAtConsents(ctx context.Context) {
	if err := r.updateConsents(ctx); err != nil {
		r.log.Debug("consents not readable", obs.Ctx(ctx), zap.Error(err))
	}
}

// updateConsents keeps the history that the application does not: customer_consents holds the newest value
// only. The people are read again and again, so nothing is read before they exist.
func (r *run) updateConsents(ctx context.Context) error {
	r.mu.Lock()
	since, last := r.consentsAt, r.consentsKept
	r.mu.Unlock()
	if since.IsZero() || r.isOver() {
		return nil // not launched yet
	}
	// A change becomes visible at its commit, a little after the time that it carries.
	const overlap = 30 * time.Second
	next, err := r.database.consents(ctx, r.start.Campaign, since.Add(-overlap))
	if err != nil {
		return err
	}
	r.mu.Lock()
	next.Changes = slices.DeleteFunc(next.Changes, func(c consentChange) bool { return slices.Contains(r.consents, c) })
	r.mu.Unlock()
	// A reading without news is written down now and then, so that a new process knows how long nobody read.
	if len(next.Changes) == 0 && next.Through.Sub(last) < overlap {
		r.mu.Lock()
		r.readConsents(next)
		r.mu.Unlock()
		return nil
	}
	if err := r.write(entry{Consents: next}); err != nil {
		return fmt.Errorf("storing the consents: %w", err)
	}
	return nil
}

// readConsents takes a reading over. The caller holds the lock.
func (r *run) readConsents(c *consentReading) {
	r.consentGap = max(r.consentGap, c.Through.Sub(r.consentsAt))
	r.consentsAt = c.Through
	r.consents = append(r.consents, c.Changes...)
}

// consentReading is what changed until Through, by the clock of Postgres.
type consentReading struct {
	Through time.Time       `json:"through"`
	Changes []consentChange `json:"changes,omitzero"`
}

func (d *database) consents(ctx context.Context, id domain.CampaignID, since time.Time) (*consentReading, error) {
	ctx, cancel := context.WithTimeout(ctx, databasePatience)
	defer cancel()
	next := &consentReading{}
	batch := &pgx.Batch{}
	batch.Queue("SELECT clock_timestamp()").QueryRow(func(row pgx.Row) error { return row.Scan(&next.Through) })
	batch.Queue(`SELECT d.id, k.allowed, k.updated_at FROM customer_consents k
			JOIN deliveries d ON d.customer_id = k.customer_id AND d.channel = k.channel
		WHERE k.updated_at > $2 AND d.campaign_id = $1 ORDER BY k.updated_at`, id.String(), since).
		Query(func(rows pgx.Rows) error {
			var c consentChange
			_, err := pgx.ForEachRow(rows, []any{&c.Delivery, &c.Allowed, &c.At}, func() error {
				next.Changes = append(next.Changes, c)
				return nil
			})
			return err
		})
	if err := d.pool.SendBatch(ctx, batch).Close(); err != nil {
		return nil, fmt.Errorf("reading the consents: %w", err)
	}
	return next, nil
}

// evidence reads the people and the counters as they were at one moment.
func (d *database) evidence(ctx context.Context, id domain.CampaignID) (*evidence, error) {
	const patience = 15 * time.Second // thousands of rows, once
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	e := &evidence{tallies: map[tally]int64{}, counted: map[tally]int64{}, facts: map[string]faultFacts{}}
	count := func(into map[tally]int64) func(pgx.Rows) error {
		return func(rows pgx.Rows) error {
			var key tally
			var n int64
			_, err := pgx.ForEachRow(rows, []any{&key.channel, &key.status, &key.reason, &n}, func() error {
				into[key] = n
				return nil
			})
			return err
		}
	}
	batch := &pgx.Batch{}
	batch.Queue("SELECT status FROM campaigns WHERE id = $1", id.String()).
		QueryRow(func(row pgx.Row) error { return row.Scan(&e.status) })
	batch.Queue("SELECT channel, status, reason, count FROM campaign_stats WHERE campaign_id = $1", id.String()).Query(count(e.tallies))
	batch.Queue(`SELECT channel, status, reason, count(*) FROM deliveries WHERE campaign_id = $1
		GROUP BY 1, 2, 3`, id.String()).Query(count(e.counted))
	batch.Queue("SELECT id, channel, status, reason, attempts FROM deliveries WHERE campaign_id = $1", id.String()).
		Query(func(rows pgx.Rows) error {
			var p person
			_, err := pgx.ForEachRow(rows, []any{&p.ID, &p.Channel, &p.Status, &p.Reason, &p.Attempts}, func() error {
				e.people = append(e.people, p)
				return nil
			})
			return err
		})
	batch.Queue(`SELECT d.id FROM address_blocks b JOIN deliveries d USING (campaign_id, customer_id, channel)
		WHERE b.campaign_id = $1 AND b.blocked_at IS NOT NULL`, id.String()).
		Query(func(rows pgx.Rows) (err error) {
			e.blocked, err = pgx.CollectRows(rows, pgx.RowTo[domain.DeliveryID])
			return err
		})
	err := pgx.BeginTxFunc(ctx, d.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		return tx.SendBatch(ctx, batch).Close()
	})
	if err != nil {
		return nil, fmt.Errorf("reading the evidence: %w", err)
	}
	return e, nil
}
