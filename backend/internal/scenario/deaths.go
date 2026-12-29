package scenario

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// Moments at which the worker that serves a channel dies.
const (
	momentChosen     = "chosen"     // the people are chosen, the request has not left
	momentRequested  = "requested"  // the provider has the request and has not accepted it
	momentAccepted   = "accepted"   // it is accepted, and the worker does not know
	momentAnswered   = "answered"   // the worker knows, and the database does not
	momentCancelling = "cancelling" // the people who still wait are being skipped
)

var moments = []string{momentChosen, momentRequested, momentAccepted, momentAnswered, momentCancelling}

// holdKinds are the provider's faults that keep a request waiting, so that the worker can be met there.
var holdKinds = map[string]string{
	momentRequested: "hold_before_accept", momentAccepted: "hold_after_accept", momentAnswered: "hold_after_accept",
}

// The provider's states of a held request.
const (
	holdUnused  = ""
	holdWaiting = "waiting"
)

const (
	// catchTime is how long a moment is waited for.
	catchTime = time.Minute
	// lookEvery is short: a held request waits less than ten seconds.
	lookEvery = 100 * time.Millisecond
)

// death is a container that the gate killed for the run.
type death struct {
	Fault     string    `json:"fault"`
	Service   string    `json:"service"`
	Container string    `json:"container"`
	At        time.Time `json:"at"`
	ReopenAt  time.Time `json:"reopen_at"`
	IsLeader  bool      `json:"is_leader,omitzero"` // of River
}

// caught is the proof that a worker died at the chosen moment, or the reason why it did not.
type caught struct {
	Fault  string    `json:"fault"`
	At     time.Time `json:"at"`
	Missed string    `json:"missed,omitzero"`
	Job    int64     `json:"job,omitzero"`
	// Batch and People are the half batch. At the first moment there is none yet.
	Batch  *domain.BatchID     `json:"batch,omitzero"`
	People []domain.DeliveryID `json:"people,omitzero"`
}

// Reasons why a moment was missed.
const (
	missedMoment     = "moment_missed"
	missedNotRunning = "not_enough_running"
)

// errNotYet: the worker is somewhere else at the moment.
var errNotYet = errors.New("scenario: the moment has not come")

// makeDeath kills the containers of a fault, at a moment of the work if one was chosen.
func (r *run) makeDeath(ctx context.Context, f Fault) (err error) {
	step := faultStep(f)
	var found *caught
	if isBegun, _ := r.has(step); f.Moment == "" || isBegun {
		// A runner that died in the middle does not know any more whether it met the moment.
		err = r.strike(ctx, f, "")
	} else {
		found, err = r.catch(ctx, f)
		if isBegun, isDone := r.has(step); isBegun && !isDone {
			err = errors.Join(err, r.strike(ctx, f, "")) // the lock was cut off in the middle
		}
	}
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	var early *endError
	switch {
	case found != nil:
	case errors.As(err, &early):
		found = &caught{Missed: early.reason}
	case f.Moment != "":
		found = &caught{Missed: missedMoment}
	default:
		return err
	}
	if found.Missed != "" {
		r.log.Warn("nobody died as planned", obs.Ctx(ctx), zap.String("fault", f.ID), zap.String("reason", found.Missed), zap.Error(err))
	}
	found.Fault, found.At = f.ID, time.Now()
	if err := r.write(entry{Caught: found}); err != nil {
		return err
	}
	if isBegun, isDone := r.has(step); isBegun && !isDone {
		return r.write(entry{Done: step}) // it will not work later either
	}
	return nil
}

// catch waits for the moment and kills the worker in it. It returns nil when the moment did not come.
func (r *run) catch(ctx context.Context, f Fault) (found *caught, err error) {
	ctx, cancel := context.WithDeadline(ctx, f.starts(r.zeroAt()).Add(catchTime))
	defer cancel()
	try := map[string]func(context.Context, Fault) (*caught, error){
		momentChosen: r.catchChosen, momentRequested: r.catchHeld, momentAccepted: r.catchHeld,
		momentAnswered: r.catchHeld, momentCancelling: r.catchCancelling,
	}[f.Moment]
	for {
		found, err = try(ctx, f)
		if isBegun, _ := r.has(faultStep(f)); err == nil || isBegun {
			return found, err
		}
		if pause(ctx, lookEvery) != nil {
			return nil, err
		}
	}
}

// catchChosen stops the turn at its last check, which needs the row that is locked here. A turn that waits
// there and has nobody on the way has chosen its people and sent nothing. With somebody on the way it is
// the saving of an earlier turn.
func (r *run) catchChosen(ctx context.Context, f Fault) (found *caught, err error) {
	const turn = 1500 * time.Millisecond // a turn waits up to a second for its slot
	err = r.database.hold(ctx, r.start.Campaign, f.Channel, func(ctx context.Context) error {
		if err := r.untilBlocked(ctx, 1, turn); err != nil {
			return err
		}
		if _, people, err := r.database.onTheWay(ctx, r.start.Campaign, f.Channel); err != nil || len(people) > 0 {
			return errors.Join(errNotYet, err)
		}
		found, err = r.killAtWork(ctx, f, nil)
		return err
	})
	return found, err
}

// catchHeld meets the worker while the provider keeps its request.
func (r *run) catchHeld(ctx context.Context, f Fault) (found *caught, err error) {
	facts, err := r.heldRequest(ctx, f)
	switch {
	case err != nil:
		return nil, err
	case facts.Hold == holdUnused:
		return nil, errNotYet
	case facts.Hold != holdWaiting:
		return nil, &endError{missedMoment} // the provider holds one request only
	}
	batch := new(domain.BatchID)
	if err := batch.UnmarshalText([]byte(facts.Batch)); err != nil {
		return nil, fmt.Errorf("reading the held batch: %w", err)
	}
	if f.Moment != momentAnswered {
		return r.killAtWork(ctx, f, batch)
	}
	// The answer is let through only when the row is locked, so the worker gets stuck while it saves.
	err = r.database.hold(ctx, r.start.Campaign, f.Channel, func(ctx context.Context) error {
		if err := r.mock.call(ctx, http.MethodPost, "/admin/plan/release", nil, map[string]string{"fault": f.ID}, nil); err != nil {
			return err
		}
		if err := r.untilBlocked(ctx, 1, time.Second); err != nil {
			return err
		}
		const receipt = 200 * time.Millisecond // the worker gives up writing it after 100
		if err := pause(ctx, receipt); err != nil {
			return err
		}
		found, err = r.killAtWork(ctx, f, batch)
		return err
	})
	return found, err
}

func (r *run) heldRequest(ctx context.Context, f Fault) (faultFacts, error) {
	var now providerStatus
	if err := r.mock.call(ctx, http.MethodGet, "/admin/plan", nil, nil, &now); err != nil {
		return faultFacts{}, err
	}
	if now.Plan != nil {
		for _, facts := range now.Plan.Faults {
			if facts.ID == f.ID {
				return facts, nil
			}
		}
	}
	return faultFacts{}, errNotYet
}

// catchCancelling cancels the channel and meets the worker that skips the people who wait. That job starts
// within milliseconds, so the row must be locked again before it: whoever waits for a row gets it in the
// order of asking. The first lock lets the cancellation and then the second lock line up.
func (r *run) catchCancelling(ctx context.Context, f Fault) (found *caught, err error) {
	if len(r.eventsOf(eventCancelled)) == 0 {
		cancelled := make(chan error, 1)
		second := make(chan error, 1)
		err = r.database.hold(ctx, r.start.Campaign, f.Channel, func(ctx context.Context) error {
			go func() { cancelled <- r.cancelChannel(context.WithoutCancel(ctx), f) }()
			_ = r.untilBlocked(ctx, 1, time.Second)
			go func() { //nolint:gosec // outlives this lock on purpose, and ends with its own
				second <- r.database.hold(context.WithoutCancel(ctx), r.start.Campaign, f.Channel, func(ctx context.Context) (err error) {
					found, err = r.killCancelling(ctx, f)
					return err
				})
			}()
			_ = r.untilBlocked(ctx, 2, time.Second)
			return nil
		})
		if err != nil {
			select { // the first lock may have failed before anything started
			case err := <-cancelled:
				return nil, err
			case <-time.After(lookEvery):
				return nil, err
			}
		}
		return found, errors.Join(<-cancelled, <-second)
	}
	err = r.database.hold(ctx, r.start.Campaign, f.Channel, func(ctx context.Context) (err error) {
		found, err = r.killCancelling(ctx, f)
		return err
	})
	return found, err
}

func (r *run) cancelChannel(ctx context.Context, f Fault) error {
	path := fmt.Sprintf("/api/campaigns/%s/channels/%s/cancel", r.start.Campaign, f.Channel)
	err := r.api.call(ctx, http.MethodPost, path, asVisitor(r.visitor(), ""), struct{}{}, nil)
	if err != nil && !isRefused(err, domain.ErrChannelStateChanged.Code) {
		return err
	}
	r.happened(ctx, Event{Source: sourceRunner, Kind: eventCancelled, Channel: f.Channel, Fault: f.ID})
	return nil
}

// killCancelling is called with the row locked, so the job cannot end while people wait.
func (r *run) killCancelling(ctx context.Context, f Fault) (*caught, error) {
	const fetching = 2 * time.Second
	for end := time.Now().Add(fetching); ; {
		if _, _, err := r.database.jobOf(ctx, r.start.Campaign, f); err == nil {
			break
		} else if time.Now().After(end) {
			return nil, err
		}
		if err := pause(ctx, lookEvery/10); err != nil {
			return nil, err
		}
	}
	isLeft, err := r.database.isWaiting(ctx, r.start.Campaign, f.Channel)
	if err != nil {
		return nil, err
	}
	if !isLeft {
		return nil, &endError{missedMoment}
	}
	return r.killAtWork(ctx, f, nil)
}

// killAtWork kills the worker whose job stands still, and proves afterwards that it did not get any further.
func (r *run) killAtWork(ctx context.Context, f Fault, batch *domain.BatchID) (*caught, error) {
	job, worker, err := r.database.jobOf(ctx, r.start.Campaign, f)
	if err != nil {
		return nil, err
	}
	if err := r.strike(ctx, f, worker); err != nil {
		return nil, err
	}
	after, last, err := r.database.jobOf(ctx, r.start.Campaign, f)
	if err != nil {
		return nil, err
	}
	sending, people, err := r.database.onTheWay(ctx, r.start.Campaign, f.Channel)
	if err != nil {
		return nil, err
	}
	isSameBatch := batch == nil && len(people) == 0 || batch != nil && len(people) > 0 && sending == *batch
	if after != job || last != worker || f.Moment != momentCancelling && !isSameBatch {
		return nil, errNotYet
	}
	return &caught{Job: job, Batch: batch, People: people}, nil
}

// untilBlocked waits until so many connections stand in line for the row of a channel.
func (r *run) untilBlocked(ctx context.Context, want int, longest time.Duration) error {
	for end := time.Now().Add(longest); ; {
		n, err := r.database.blocked(ctx)
		if err != nil || n >= want {
			return err
		}
		if time.Now().After(end) {
			return errNotYet
		}
		if err := pause(ctx, lookEvery/5); err != nil {
			return err
		}
	}
}

type killRequest struct {
	Service string `json:"service"`
	Count   int    `json:"count,omitzero"`
	Worker  string `json:"worker,omitzero"`
	Seconds int    `json:"seconds"`
}

// strike kills as many containers as the fault wants: first the worker at work, then the leader of River,
// then any other one. Whoever died since the step was noted counts, so a runner that comes back after its
// own death kills nobody twice.
func (r *run) strike(ctx context.Context, f Fault, worker string) error {
	step := faultStep(f)
	return r.step(ctx, step, func(ctx context.Context) error {
		r.mu.Lock()
		since, leader := r.begunAt[step], r.leader
		r.mu.Unlock()
		service, want := f.spec().service, max(f.Count, 1)
		next := []string{worker}
		if want > 1 {
			next = append(next, leader)
		}
		dead, err := r.deadSince(ctx, service, since)
		for ; err == nil && len(dead) < want; dead, err = r.deadSince(ctx, service, since) {
			request := killRequest{Service: service, Count: want - len(dead), Seconds: cmp.Or(f.Seconds, minute)}
			for len(next) > 0 {
				name := next[0]
				next = next[1:]
				if name != "" && !slices.ContainsFunc(dead, func(c container) bool { return c.ID == hostOf(name) }) {
					request.Count, request.Worker = 0, name
					break
				}
			}
			err := r.gate.call(ctx, http.MethodPost, "/kill", nil, request, nil)
			var refused *refusal
			switch {
			case err == nil:
			case errors.As(err, &refused) && refused.status != http.StatusServiceUnavailable:
				if request.Worker != "" {
					continue // it is gone, so anybody else will do
				}
				return &endError{missedNotRunning}
			default:
				return err
			}
		}
		if err != nil {
			return err
		}
		list := make([]death, 0, len(dead))
		for _, c := range dead {
			list = append(list, death{
				Fault: f.ID, Service: service, Container: c.ID, At: *c.DiedAt,
				ReopenAt: c.DiedAt.Add(time.Duration(cmp.Or(f.Seconds, minute)) * time.Second),
				IsLeader: service == "worker" && leader != "" && hostOf(leader) == c.ID,
			})
		}
		return r.write(entry{Deaths: list})
	})
}

// hostOf is the container of a worker: River calls it "<host>_<start time>".
func hostOf(worker string) string {
	host, _, _ := strings.Cut(worker, "_")
	return host
}

func (r *run) deadSince(ctx context.Context, service string, since time.Time) (dead []container, err error) {
	var now gateStatus
	if err := r.gate.call(ctx, http.MethodGet, "/status", nil, nil, &now); err != nil {
		return nil, err
	}
	for _, c := range now.Containers {
		if c.Service == service && c.DiedAt != nil && c.DiedAt.After(since) {
			dead = append(dead, c)
		}
	}
	return dead, nil
}

// hold locks the row of one channel of the run's campaign. Postgres itself ends the transaction, so a runner
// that dies or hangs never stops the application for longer.
func (d *database) hold(
	ctx context.Context, id domain.CampaignID, channel domain.Channel, do func(context.Context) error,
) error {
	const longest = 5 * time.Second
	ctx, cancel := context.WithTimeout(ctx, longest)
	defer cancel()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("locking a channel: %w", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), databasePatience)
		defer cancel()
		_ = tx.Rollback(ctx) // it only locked
	}()
	if _, err := tx.Exec(ctx, "SET LOCAL transaction_timeout = '5s'"); err != nil {
		return fmt.Errorf("locking a channel: %w", err)
	}
	if _, err := tx.Exec(ctx, "SELECT 1 FROM campaign_channels WHERE campaign_id = $1 AND channel = $2 FOR NO KEY UPDATE",
		id.String(), channel); err != nil {
		return fmt.Errorf("locking a channel: %w", err)
	}
	return do(ctx)
}

// blocked counts who waits for the row of one channel. A second connection asks: within the transaction that
// holds the lock Postgres would show the same old picture again and again.
func (d *database) blocked(ctx context.Context) (n int, err error) {
	err = d.pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()
		AND wait_event_type = 'Lock' AND query LIKE '%FROM campaign_channels%channel = $2 FOR NO KEY UPDATE%'`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("looking for blocked connections: %w", err)
	}
	return n, nil
}

// jobOf finds the running job that serves or cancels the channel or writes the texts, and the worker that has it.
func (d *database) jobOf(ctx context.Context, id domain.CampaignID, f Fault) (job int64, worker string, err error) {
	work := f.Moment
	if f.Kind == aiWorkerDeath {
		work = "writing"
	}
	err = d.pool.QueryRow(ctx, `SELECT id, attempted_by[cardinality(attempted_by)] FROM river.river_job
		WHERE state = 'running' AND CASE $2
			WHEN 'cancelling' THEN kind = 'channel.cancel' AND args->>'channel' = $1 AND args->>'campaign_id' = $3
			WHEN 'writing' THEN kind = 'ai.generate' AND args->>'generation_id' IN (SELECT id::text FROM ai_calls WHERE campaign_id = $3::uuid)
			ELSE kind = 'delivery.send' AND args->>'channel' = $1 END ORDER BY id DESC LIMIT 1`,
		string(f.Channel), work, id.String()).Scan(&job, &worker)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", errNotYet
	}
	if err != nil {
		return 0, "", fmt.Errorf("looking for the job of a channel: %w", err)
	}
	return job, worker, nil
}

// onTheWay lists the people of the channel whose request has no known answer yet.
func (d *database) onTheWay(
	ctx context.Context, id domain.CampaignID, channel domain.Channel,
) (batch domain.BatchID, people []domain.DeliveryID, err error) {
	rows, err := d.pool.Query(ctx, `SELECT batch_id, id FROM deliveries
		WHERE campaign_id = $1 AND channel = $2 AND status = 'sending'`, id.String(), channel)
	if err != nil {
		return batch, nil, fmt.Errorf("reading the half batch: %w", err)
	}
	var one domain.DeliveryID
	if _, err := pgx.ForEachRow(rows, []any{&batch, &one}, func() error {
		people = append(people, one)
		return nil
	}); err != nil {
		return batch, nil, fmt.Errorf("reading the half batch: %w", err)
	}
	return batch, people, nil
}

func (d *database) isWaiting(ctx context.Context, id domain.CampaignID, channel domain.Channel) (isWaiting bool, err error) {
	err = d.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM deliveries WHERE campaign_id = $1 AND channel = $2 AND status = 'pending')",
		id.String(), channel).Scan(&isWaiting)
	if err != nil {
		return false, fmt.Errorf("looking for people who wait: %w", err)
	}
	return isWaiting, nil
}

// work is what River and the half batches look like at one moment.
type work struct {
	leader string
	stuck  []int64 // running jobs of dead workers
	// unclear are half batches whose fate the application had to ask about.
	unclear []domain.BatchID
}

func (d *database) work(ctx context.Context, dead []death, batches []domain.BatchID) (w work, err error) {
	ctx, cancel := context.WithTimeout(ctx, databasePatience)
	defer cancel()
	hosts, times, ids := make([]string, len(dead)), make([]time.Time, len(dead)), make([]string, len(batches))
	for i, one := range dead {
		hosts[i], times[i] = one.Container, one.At
	}
	for i, id := range batches {
		ids[i] = id.String()
	}
	batch := &pgx.Batch{}
	batch.Queue("SELECT coalesce((SELECT leader_id FROM river.river_leader), '')").
		QueryRow(func(row pgx.Row) error { return row.Scan(&w.leader) })
	// A container that came back works under its old host name, so only jobs from before its death count.
	batch.Queue(`SELECT j.id FROM river.river_job j JOIN unnest($1::text[], $2::timestamptz[]) d(host, died_at)
			ON split_part(j.attempted_by[cardinality(j.attempted_by)], '_', 1) = d.host AND j.attempted_at <= d.died_at
		WHERE j.state = 'running' AND j.kind NOT LIKE 'periodic.%'`, hosts, times).
		Query(func(rows pgx.Rows) (err error) {
			w.stuck, err = pgx.CollectRows(rows, pgx.RowTo[int64])
			return err
		})
	batch.Queue("SELECT DISTINCT batch_id FROM deliveries WHERE batch_id = ANY($1::uuid[]) AND status = 'unknown'", ids).
		Query(func(rows pgx.Rows) (err error) {
			w.unclear, err = pgx.CollectRows(rows, pgx.RowTo[domain.BatchID])
			return err
		})
	if err := d.pool.SendBatch(ctx, batch).Close(); err != nil {
		return work{}, fmt.Errorf("reading the jobs: %w", err)
	}
	return w, nil
}

// lookAtWork notes what the deaths did to the jobs.
func (r *run) lookAtWork(ctx context.Context) {
	r.mu.Lock()
	isIdle := r.zero.IsZero() || r.audit != nil
	dead, before := slices.Clone(r.deaths), r.leader
	var batches []domain.BatchID
	for _, c := range r.catches {
		if c.Batch != nil && !slices.Contains(r.unclear, *c.Batch) {
			batches = append(batches, *c.Batch)
		}
	}
	r.mu.Unlock()
	if isIdle {
		return
	}
	now, err := r.database.work(ctx, dead, batches)
	if err != nil {
		r.log.Debug("jobs not readable", obs.Ctx(ctx), zap.Error(err))
		return
	}
	if now.leader != "" {
		r.mu.Lock()
		r.leader = now.leader
		r.mu.Unlock()
		if before != "" && before != now.leader {
			r.happened(ctx, Event{Source: sourcePostgres, Kind: eventLeaderChanged})
		}
	}
	for _, batch := range now.unclear {
		if err := r.write(entry{Unclear: &batch}); err != nil {
			r.log.Error("state of a batch not stored", obs.Ctx(ctx), zap.Error(err))
		}
	}
	known := r.eventsOf(eventInterrupted)
	for _, job := range now.stuck {
		if !slices.ContainsFunc(known, func(e Event) bool { return e.Job == job }) {
			r.happened(ctx, Event{Source: sourcePostgres, Kind: eventInterrupted, Job: job})
		}
	}
	rescued := r.eventsOf(eventRescued)
	for _, e := range known {
		isBack := slices.ContainsFunc(rescued, func(old Event) bool { return old.Job == e.Job })
		if !isBack && !slices.Contains(now.stuck, e.Job) {
			r.happened(ctx, Event{Source: sourcePostgres, Kind: eventRescued, Job: e.Job})
		}
	}
}

// tellServices turns what the gate reports into events, each of them once.
func (r *run) tellServices(ctx context.Context, s *gateStatus) {
	zero := r.zeroAt()
	if zero.IsZero() {
		return
	}
	for _, c := range s.Containers {
		if c.DiedAt == nil || c.DiedAt.Before(zero) {
			continue
		}
		once := func(kind string, at, since time.Time) {
			isKnown := slices.ContainsFunc(r.eventsOf(kind), func(e Event) bool { return e.Container == c.ID && !e.At.Before(since) })
			if !isKnown {
				r.happened(ctx, Event{At: at, Source: "gate", Kind: kind, Service: c.Service, Container: c.ID})
			}
		}
		once(eventDied, *c.DiedAt, *c.DiedAt)
		if c.IsRunning && c.StartedAt != nil && c.StartedAt.After(*c.DiedAt) {
			once(eventOpened, *c.StartedAt, *c.StartedAt)
			if c.IsHealthy {
				once(eventServiceReady, time.Now(), *c.StartedAt)
			}
		}
	}
}

// returned is when a dead container was ready again. The caller holds the lock.
func (r *run) returned(d death) (at time.Time, isBack bool) {
	for _, e := range r.events {
		if e.Kind == eventServiceReady && e.Container == d.Container && e.At.After(d.At) {
			return e.At, true
		}
	}
	return d.ReopenAt, false
}

// allBack tells whether every container that the run killed is ready again. The caller holds the lock.
func (r *run) allBack() bool {
	return !slices.ContainsFunc(r.deaths, func(d death) bool {
		_, isBack := r.returned(d)
		return !isBack
	})
}

// overAt is when the last fault was really over: a death comes when its moment does, or never. The caller
// holds the lock.
func (r *run) overAt() time.Time {
	last := r.zero
	for _, f := range r.start.Faults {
		end := lastEnd([]Fault{f}, r.zero)
		for i, d := range r.deathsOf(f) {
			if at, _ := r.returned(d); i == 0 || at.After(end) {
				end = at
			}
		}
		for _, c := range r.catches {
			if c.Fault == f.ID && c.Missed != "" && len(r.deathsOf(f)) == 0 {
				end = c.At
			}
		}
		if end.After(last) {
			last = end
		}
	}
	return last
}

func (r *run) deathsOf(f Fault) (list []death) {
	for _, d := range r.deaths {
		if d.Fault == f.ID {
			list = append(list, d)
		}
	}
	return list
}
