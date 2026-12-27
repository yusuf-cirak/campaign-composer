package httpapi

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/sse"

	"smart-campaign-composer/internal/application/campaign"
	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

const (
	pingEvery    = 15 * time.Second
	probeEvery   = 2 * time.Second
	writeTimeout = 10 * time.Second
)

type draftResponse struct {
	Run    int    `json:"run"`
	Field  string `json:"field"`
	Delta  string `json:"delta"`
	Replay bool   `json:"replay"`
}

type draftResetResponse struct {
	Run       int  `json:"run"`
	Restarted bool `json:"restarted"`
}

// events is the live stream of one campaign. Errors are answered before the stream opens.
func (s *server) events(c fiber.Ctx) error {
	visitor, id, err := target(c)
	if err != nil {
		return err
	}
	watcher, err := s.Live.Watch(c.Context(), visitor, id)
	if err != nil {
		return err
	}
	return sse.New(sse.Config{
		// Only a write tells that the browser has gone. Without these comments a closed tab would keep
		// its place among the owner's streams until the next ping. The page does not see them.
		HeartbeatInterval: probeEvery,
		WriteTimeout:      writeTimeout,
		OnClose:           func(fiber.Ctx, error) { watcher.Close() },
		OnDiscard:         func(fiber.Ctx) { watcher.Close() },
		Handler: func(_ fiber.Ctx, stream *sse.Stream) error {
			ctx := obs.With(stream.Context(), obs.Campaign(id))
			return (&liveStream{server: s, stream: stream, watcher: watcher}).run(ctx)
		},
	})(c)
}

// liveStream writes everything from one goroutine, so a draft can never follow the state that ended it.
type liveStream struct {
	*server
	stream  *sse.Stream
	watcher *campaign.Watcher

	writing    domain.GenerationState // the run whose draft is being sent
	drafts     chan composer.DraftUpdate
	stopDrafts context.CancelFunc
}

func (l *liveStream) run(ctx context.Context) error {
	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	defer func() { l.stop() }()
	if err := l.sendState(ctx, true); err != nil {
		return err
	}
	for {
		var err error
		select {
		case <-ctx.Done():
			return nil
		case <-l.watcher.Lost():
			return nil
		case <-l.watcher.Changed():
			err = l.sendState(ctx, false)
		case update := <-l.drafts:
			err = l.sendDraft(update)
		case <-ping.C:
			err = l.stream.Event(sse.Event{Name: "ping", Data: "{}"})
		}
		if err != nil {
			return err
		}
	}
}

func (l *liveStream) sendState(ctx context.Context, isOpening bool) error {
	snapshot := l.watcher.Latest()
	if err := l.stream.Event(sse.Event{Name: "state", Data: l.view(snapshot)}); err != nil {
		return err
	}
	l.follow(ctx, snapshot.Generation, isOpening)
	return nil
}

// follow sends the draft of the run that is being written now, and of no other one.
func (l *liveStream) follow(ctx context.Context, g *domain.Generation, isOpening bool) {
	if g == nil || g.Status() != domain.GenerationRunning || g.Kind().WritesRule() {
		l.stop()
		return
	}
	if l.drafts != nil && l.writing.ID == g.ID() && l.writing.Runs == g.Runs() {
		return
	}
	l.stop()
	l.writing = g.State()
	position := composer.Position{Generation: g.ID(), Run: g.Runs(), IsOpening: isOpening}
	if isOpening {
		position.After, _ = strings.CutPrefix(l.stream.LastEventID(), draftID(l.writing, ""))
	}
	draftCtx, cancel := context.WithCancel(ctx)
	updates := make(chan composer.DraftUpdate)
	l.stopDrafts, l.drafts = cancel, updates
	go l.Feed.Follow(draftCtx, position, func(update composer.DraftUpdate) {
		select {
		case updates <- update:
		case <-draftCtx.Done():
		}
	})
}

func (l *liveStream) stop() {
	if l.stopDrafts != nil {
		l.stopDrafts()
	}
	l.stopDrafts, l.drafts = nil, nil
}

func draftID(g domain.GenerationState, entry string) string {
	return fmt.Sprintf("%s.%d.%s", g.ID, g.Runs, entry)
}

func (l *liveStream) sendDraft(update composer.DraftUpdate) error {
	if update.IsReset {
		return l.stream.Event(sse.Event{Name: "draft_reset", Data: draftResetResponse{
			Run: l.writing.Runs, Restarted: l.writing.Runs-l.writing.RetryBase > 1,
		}})
	}
	return l.stream.Event(sse.Event{
		Name: "draft", ID: draftID(l.writing, update.Entry),
		Data: draftResponse{
			Run: l.writing.Runs, Field: update.Part.Field, Delta: update.Part.Delta, Replay: update.IsReplay,
		},
	})
}
