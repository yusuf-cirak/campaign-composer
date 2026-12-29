package scenario

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// mark is what a run draws over the charts of Grafana: a fault as a span of time, the moment when the
// sending went on as a point.
type mark struct {
	key      string // the same after every restart
	from, to time.Time
	text     string
}

func (m mark) isLike(other mark) bool {
	return m.from.UnixMilli() == other.from.UnixMilli() && m.to.UnixMilli() == other.to.UnixMilli()
}

// annotation is a mark as Grafana's API knows it.
type annotation struct {
	ID      int64    `json:"id,omitzero"`
	Time    int64    `json:"time"`
	TimeEnd int64    `json:"timeEnd"`
	Tags    []string `json:"tags"`
	Text    string   `json:"text"`
}

const (
	markTag    = "scenario" // the dashboards show everything with this tag
	markPrefix = "mark:"
)

type drawn struct {
	mark
	id int64
}

// drawing is what the runner knows about its marks. Only one goroutine at a time uses it.
type drawing struct {
	known    map[string]drawn // nil until Grafana was asked
	resumeAt time.Time
}

// marks are what the record of the run says now.
func (r *run) marks() (list []mark) {
	r.mu.Lock()
	defer r.mu.Unlock()
	happened := func(kind, fault string) (at time.Time, isFound bool) {
		i := slices.IndexFunc(r.events, func(e Event) bool { return e.Kind == kind && e.Fault == fault })
		if i < 0 {
			return time.Time{}, false
		}
		return r.events[i].At, true
	}
	for _, f := range r.start.Faults {
		m := mark{key: "fault_" + f.ID, text: f.title()}
		isStarted := false
		if f.spec().service == "" {
			m.from, isStarted = happened(eventFaultStarted, f.ID)
			m.to, _ = happened(eventFaultEnded, f.ID)
		} else if dead := r.deathsOf(f); len(dead) > 0 {
			m.from, isStarted = dead[0].At, true
			for _, d := range dead {
				at, isBack := r.returned(d)
				if !isBack {
					m.to = time.Time{}
					break
				}
				if at.After(m.to) {
					m.to = at
				}
			}
		}
		if !isStarted {
			continue
		}
		if m.to.IsZero() {
			m.to = m.from // a point until the end is known
			if f.Seconds > 0 && r.end != nil {
				m.to = r.endedAt
			}
		}
		list = append(list, m)
	}
	for _, e := range r.events {
		// Several faults may end with the same message.
		key := fmt.Sprintf("resumed_%s_%d", e.Channel, e.At.UnixMilli())
		if e.Kind == eventResumed && !slices.ContainsFunc(list, func(m mark) bool { return m.key == key }) {
			list = append(list, mark{key: key, from: e.At, to: e.At, text: onChannel(e.Channel, "gönderim yeniden başladı")})
		}
	}
	return list
}

// draw brings Grafana up to date. It is a help for the reader and no proof: when Grafana does not answer
// the run goes on without it.
func (r *run) draw(ctx context.Context) {
	const rest = 10 * time.Second
	d := &r.drawing
	wanted := r.marks()
	if len(wanted) == 0 || time.Now().Before(d.resumeAt) {
		return
	}
	if err := r.drawAll(ctx, wanted); err != nil && ctx.Err() == nil {
		// The API draws a repeated mark twice, and a mark without an answer may exist.
		d.known, d.resumeAt = nil, time.Now().Add(rest)
		r.log.Warn("marks of the run not written to Grafana", obs.Ctx(ctx), zap.Error(err))
	}
}

func (r *run) drawAll(ctx context.Context, wanted []mark) error {
	d := &r.drawing
	if d.known == nil {
		known, err := r.findMarks(ctx)
		if err != nil {
			return err
		}
		d.known = known
	}
	for _, m := range wanted {
		old, isKnown := d.known[m.key]
		if isKnown && old.isLike(m) {
			continue
		}
		body := annotation{Time: m.from.UnixMilli(), TimeEnd: m.to.UnixMilli(), Tags: r.markTags(m), Text: m.text}
		method, path := http.MethodPost, "/api/annotations"
		if isKnown {
			method, path = http.MethodPatch, fmt.Sprintf("%s/%d", path, old.id)
		}
		var made struct {
			ID int64 `json:"id"`
		}
		if err := r.grafana.call(ctx, method, path, jsonHeader(), body, &made); err != nil {
			return err
		}
		d.known[m.key] = drawn{mark: m, id: cmp.Or(old.id, made.ID)}
	}
	return nil
}

func (r *run) markTags(m mark) []string {
	return []string{markTag, "run:" + r.start.Run.String(), "campaign:" + r.start.Campaign.String(), markPrefix + m.key}
}

// findMarks reads what an earlier process, or a request without an answer, has drawn.
func (r *run) findMarks(ctx context.Context) (map[string]drawn, error) {
	const most = "200" // more than the faults of a run can make
	query := url.Values{"tags": {markTag, "run:" + r.start.Run.String()}, "limit": {most}}
	var found []annotation
	if err := r.grafana.call(ctx, http.MethodGet, "/api/annotations?"+query.Encode(), nil, nil, &found); err != nil {
		return nil, err
	}
	known := make(map[string]drawn, len(found))
	for _, a := range found {
		for _, tag := range a.Tags {
			if key, isMark := strings.CutPrefix(tag, markPrefix); isMark {
				known[key] = drawn{id: a.ID, mark: mark{key: key, from: time.UnixMilli(a.Time), to: time.UnixMilli(max(a.TimeEnd, a.Time))}}
			}
		}
	}
	return known, nil
}

// drawLast adds what the last moments brought. The run is over by then.
func (r *run) drawLast(ctx context.Context) {
	const patience = 5 * time.Second
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	r.draw(ctx)
}

func jsonHeader() http.Header { return http.Header{"Content-Type": {"application/json"}} }

// title names the fault for a reader of Grafana and of the screen.
func (f Fault) title() string { return onChannel(f.Channel, f.spec().title) }

func onChannel(channel domain.Channel, text string) string {
	switch channel {
	case domain.SMS:
		return "SMS: " + text
	case domain.Email:
		return "Email: " + text
	default:
		return text
	}
}

// services counts the containers of each service that are up. Without Docker nobody knows.
func (r *Runner) services(ctx context.Context) map[string]int {
	var now gateStatus
	if err := r.gate.call(ctx, http.MethodGet, "/status", nil, nil, &now); err != nil || !now.IsDockerAvailable {
		return nil
	}
	up := map[string]int{}
	for _, c := range now.Containers {
		if c.IsRunning {
			up[c.Service]++
		} else {
			up[c.Service] += 0 // a dead service is a zero, not a gap
		}
	}
	return up
}
