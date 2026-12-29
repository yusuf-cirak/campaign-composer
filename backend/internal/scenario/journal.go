package scenario

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"time"

	"smart-campaign-composer/internal/domain"
)

// journal keeps every run in a file of its own, one JSON line for each thing that happened. Postgres and
// Valkey die during runs, so nothing about a run is kept there. The files hold no phone, email, name or
// cookie: a person is only a delivery id.
type journal struct{ dir *os.Root }

const fileEnd = ".jsonl"

func openJournal(path string) (*journal, error) {
	dir, err := os.OpenRoot(path)
	if err != nil {
		return nil, fmt.Errorf("opening the folder of the runs: %w", err)
	}
	return &journal{dir: dir}, nil
}

// entry is one line. Only the parts that it tells about are set.
type entry struct {
	At    time.Time `json:"at"`
	Start *start    `json:"start,omitzero"`
	// Todo is written before a step and Done after it. A step without Done is finished after a restart.
	Todo string `json:"todo,omitzero"`
	Done string `json:"done,omitzero"`
	// Zero is the moment the times of the faults count from, and Boot the provider process of the run.
	Zero    *time.Time `json:"zero,omitzero"`
	Boot    string     `json:"boot,omitzero"`
	Event   *Event     `json:"event,omitzero"`
	Numbers *numbers   `json:"numbers,omitzero"`
	// Consents are the changes since the last reading.
	Consents *consentReading `json:"consents,omitzero"`
	// Checks are times that the application planned and the run brought forward.
	Checks   *checkReading `json:"checks,omitzero"`
	Closings []closing     `json:"closings,omitzero"`
	// Approvals are the answers to the launch when a fault repeats it.
	Approvals []approval `json:"approvals,omitzero"`
	Deaths    []death    `json:"deaths,omitzero"`
	Caught    *caught    `json:"caught,omitzero"`
	// Unclear is a half batch that the application had to ask about.
	Unclear *domain.BatchID `json:"unclear,omitzero"`
	Call    *aiCall         `json:"call,omitzero"`
	Audit   *audit          `json:"audit,omitzero"`
	End     *ending         `json:"end,omitzero"`
}

type start struct {
	Run      RunID             `json:"run"`
	Campaign domain.CampaignID `json:"campaign"`
	Preset   string            `json:"preset"`
	Faults   []Fault           `json:"faults,omitzero"`
	// Series is the one the run belongs to.
	Series RunID `json:"series,omitzero"`
}

// audit is written before the cleaning up, which destroys the evidence.
type audit struct {
	Reason   string    `json:"reason,omitzero"` // why the run ended early
	Verdicts []verdict `json:"verdicts"`
	// Received is missing when nothing was sent or the evidence is gone.
	Received []received `json:"received,omitzero"`
}

type ending struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitzero"`
}

// load reads all runs, the newest first. A process that died while writing leaves half a line, which is
// cut off: the next line would otherwise be glued to it and lost too.
func (j *journal) load() ([][]entry, error) {
	files, err := fs.Glob(j.dir.FS(), "*"+fileEnd)
	if err != nil {
		return nil, fmt.Errorf("listing the runs: %w", err)
	}
	var runs [][]entry
	for _, name := range files {
		raw, err := j.dir.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("reading a run: %w", err)
		}
		if whole := bytes.LastIndexByte(raw, '\n') + 1; whole < len(raw) {
			raw = raw[:whole]
			if err := j.truncate(name, int64(whole)); err != nil {
				return nil, err
			}
		}
		var entries []entry
		for line := range bytes.Lines(raw) {
			var e entry
			if json.Unmarshal(line, &e) == nil {
				entries = append(entries, e)
			}
		}
		if len(entries) == 0 || entries[0].Start == nil || entries[0].Start.Run.String()+fileEnd != name {
			continue // it died before the run began
		}
		runs = append(runs, entries)
	}
	slices.SortFunc(runs, func(a, b []entry) int { return b[0].At.Compare(a[0].At) })
	return runs, nil
}

func (j *journal) truncate(name string, size int64) error {
	file, err := j.dir.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("repairing a run: %w", err)
	}
	defer func() { _ = file.Close() }()
	if err := file.Truncate(size); err != nil {
		return fmt.Errorf("repairing a run: %w", err)
	}
	return nil
}

// add writes one line and returns once the disk has it.
func (j *journal) add(run RunID, e entry) error {
	line, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("writing a run: %w", err)
	}
	const onlyOurs = 0o600
	file, err := j.dir.OpenFile(run.String()+fileEnd, os.O_APPEND|os.O_CREATE|os.O_WRONLY, onlyOurs)
	if err != nil {
		return fmt.Errorf("writing a run: %w", err)
	}
	defer func() { _ = file.Close() }()
	if _, err := file.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("writing a run: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("writing a run: %w", err)
	}
	return nil
}

func (j *journal) remove(run RunID) error {
	if err := j.dir.Remove(run.String() + fileEnd); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing an old run: %w", err)
	}
	return nil
}
