package campaign

import (
	"context"
	"reflect"
	"sync"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// LiveTimings are the values tests change.
type LiveTimings struct {
	Every  time.Duration // one shared read per campaign
	GiveUp time.Duration // unreadable for this long ends the streams, so the screens notice
}

var DefaultLiveTimings = LiveTimings{Every: time.Second, GiveUp: 10 * time.Second}

const maxStreamsPerOwner = 20

// Live reads every watched campaign once per second, no matter how many screens show it. Campaigns
// that nobody watches are not read.
type Live struct {
	store   SnapshotStore
	log     *zap.Logger
	timings LiveTimings

	mu       sync.Mutex
	watched  map[domain.CampaignID]*watched
	perOwner map[domain.OwnerID]int
}

func NewLive(store SnapshotStore, log *zap.Logger, timings LiveTimings) *Live {
	return &Live{
		store: store, log: log, timings: timings,
		watched: map[domain.CampaignID]*watched{}, perOwner: map[domain.OwnerID]int{},
	}
}

type watched struct {
	stop     context.CancelFunc
	watchers map[*Watcher]struct{} // guarded by Live.mu
	latest   Snapshot              // guarded by Live.mu
	readAt   time.Time             // our clock; guarded by Live.mu
}

// Watcher is one open screen.
type Watcher struct {
	live    *Live
	shared  *watched
	owner   domain.OwnerID
	id      domain.CampaignID
	latest  Snapshot
	changed chan struct{}
	lost    chan struct{}
	close   sync.Once
}

// Watch starts watching a campaign of this owner. The caller must call Close.
func (l *Live) Watch(ctx context.Context, owner domain.OwnerID, id domain.CampaignID) (_ *Watcher, err error) {
	ctx, span := obs.Start(ctx, "campaign.watch", obs.Campaign(id))
	defer func() { obs.End(span, err) }()

	first, isFresh := l.recent(id)
	if !isFresh {
		readCtx, cancel := context.WithTimeout(ctx, l.timings.GiveUp)
		first, err = l.store.Snapshot(readCtx, id)
		cancel()
		if err != nil {
			return nil, err
		}
	}
	if first.Campaign.OwnerID() != owner {
		return nil, domain.ErrNotFound
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.perOwner[owner] >= maxStreamsPerOwner {
		return nil, domain.ErrTooManyStreams
	}
	l.perOwner[owner]++
	shared := l.watched[id]
	if shared == nil {
		pollCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
		shared = &watched{stop: stop, watchers: map[*Watcher]struct{}{}, latest: first, readAt: time.Now()}
		l.watched[id] = shared
		go l.poll(obs.Untraced(pollCtx), id, shared)
	}
	if shared.latest.ReadAt.After(first.ReadAt) {
		first = shared.latest
	}
	w := &Watcher{
		live: l, shared: shared, owner: owner, id: id, latest: first,
		changed: make(chan struct{}, 1), lost: make(chan struct{}),
	}
	shared.watchers[w] = struct{}{}
	return w, nil
}

func (l *Live) recent(id domain.CampaignID) (Snapshot, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	shared := l.watched[id]
	if shared == nil || time.Since(shared.readAt) > l.timings.Every {
		return Snapshot{}, false
	}
	return shared.latest, true
}

func (l *Live) poll(ctx context.Context, id domain.CampaignID, shared *watched) {
	ticker := time.NewTicker(l.timings.Every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		readCtx, cancel := context.WithTimeout(ctx, l.timings.GiveUp)
		snapshot, err := l.store.Snapshot(readCtx, id)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if l.publish(id, shared, snapshot, err) {
			l.log.Warn("campaign not readable, streams closed", obs.Ctx(ctx), zap.Error(err))
			return
		}
	}
}

// publish hands a read to all watchers without waiting for any of them. It reports that the campaign
// has been unreadable for too long.
func (l *Live) publish(id domain.CampaignID, shared *watched, snapshot Snapshot, err error) (isLost bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err != nil {
		if time.Since(shared.readAt) < l.timings.GiveUp {
			return false
		}
		for w := range shared.watchers {
			close(w.lost)
		}
		if l.watched[id] == shared {
			delete(l.watched, id)
		}
		return true
	}
	isChanged := !isSame(shared.latest, snapshot)
	shared.latest, shared.readAt = snapshot, time.Now()
	if !isChanged {
		return false
	}
	for w := range shared.watchers {
		w.latest = snapshot
		select {
		case w.changed <- struct{}{}:
		default: // it has not taken the previous change yet and will find the newest one
		}
	}
	return false
}

// isSame ignores the time of the read, which is different every time.
func isSame(a, b Snapshot) bool {
	a.ReadAt = b.ReadAt
	return reflect.DeepEqual(a, b)
}

// Latest is the newest known state.
func (w *Watcher) Latest() Snapshot {
	w.live.mu.Lock()
	defer w.live.mu.Unlock()
	return w.latest
}

// Changed delivers after Latest has changed. Several changes may arrive as one.
func (w *Watcher) Changed() <-chan struct{} { return w.changed }

// Lost closes when the campaign has been unreadable for too long.
func (w *Watcher) Lost() <-chan struct{} { return w.lost }

// Close stops watching. The last watcher also stops the reads.
func (w *Watcher) Close() {
	w.close.Do(func() {
		l := w.live
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.perOwner[w.owner]--; l.perOwner[w.owner] == 0 {
			delete(l.perOwner, w.owner)
		}
		delete(w.shared.watchers, w)
		if len(w.shared.watchers) > 0 {
			return
		}
		w.shared.stop()
		if l.watched[w.id] == w.shared {
			delete(l.watched, w.id)
		}
	})
}
