package composer

import (
	"context"
	"regexp"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// DraftEntry is one stored piece of a run, or its end.
type DraftEntry struct {
	ID     string
	Part   DraftPart
	IsDone bool
}

// DraftLog reads what Drafts has written.
type DraftLog interface {
	// Read returns the entries after the given one, or all of them. It waits a while for the first.
	Read(ctx context.Context, id domain.GenerationID, run int, after string, wait time.Duration) ([]DraftEntry, error)
	Has(ctx context.Context, id domain.GenerationID, run int, entry string) (bool, error)
}

// DraftUpdate is either a piece of text or the order to drop the shown draft.
type DraftUpdate struct {
	IsReset  bool
	Entry    string
	Part     DraftPart
	IsReplay bool // written before the screen connected
}

// Feed brings the text of a running generation to one screen.
type Feed struct {
	drafts DraftLog
	log    *zap.Logger
}

func NewFeed(drafts DraftLog, log *zap.Logger) *Feed { return &Feed{drafts: drafts, log: log} }

// Position is where a screen stands in a run.
type Position struct {
	Generation domain.GenerationID
	Run        int
	After      string // the last entry the screen has, or ""
	IsOpening  bool   // the screen has just connected
}

var entryID = regexp.MustCompile(`^\d{1,20}-\d{1,20}$`)

// Follow sends the draft until the run ends or ctx does. It starts with a reset unless the screen's
// last entry is still known. Without Valkey the screen simply waits for the result.
func (f *Feed) Follow(ctx context.Context, p Position, send func(DraftUpdate)) {
	const retryWait = time.Second
	for !f.resume(ctx, &p) {
		if !sleep(ctx, retryWait) {
			return
		}
	}
	if p.After == "" {
		send(DraftUpdate{IsReset: true})
	}
	isReplay := p.IsOpening
	for ctx.Err() == nil {
		// The first read must not wait: what is there at the start is the replay.
		wait := 5 * time.Second
		if isReplay {
			wait = 0
		}
		entries, err := f.drafts.Read(ctx, p.Generation, p.Run, p.After, wait)
		if err != nil {
			f.unreadable(ctx, err)
			sleep(ctx, retryWait)
			continue
		}
		for _, entry := range entries {
			if entry.IsDone {
				return
			}
			send(DraftUpdate{Entry: entry.ID, Part: entry.Part, IsReplay: isReplay})
			p.After = entry.ID
		}
		isReplay = false
	}
}

// resume clears a last entry that this run does not know. It reports false when it could not find out.
func (f *Feed) resume(ctx context.Context, p *Position) bool {
	if p.After == "" {
		return true
	}
	isKnown := entryID.MatchString(p.After)
	if isKnown {
		var err error
		if isKnown, err = f.drafts.Has(ctx, p.Generation, p.Run, p.After); err != nil {
			f.unreadable(ctx, err)
			return false
		}
	}
	if !isKnown {
		p.After = ""
	}
	return true
}

func (f *Feed) unreadable(ctx context.Context, err error) {
	if ctx.Err() == nil {
		f.log.Warn("draft not readable", obs.Ctx(ctx), zap.Error(err))
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
