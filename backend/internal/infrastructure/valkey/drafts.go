package valkey

import (
	"context"
	"fmt"
	"time"

	"github.com/valkey-io/valkey-go"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
)

const (
	draftLife  = time.Hour
	fieldField = "field"
	deltaField = "delta"
	doneField  = "done"
)

// Drafts keeps the text of every AI run in its own stream, one entry per piece. A screen that lost its
// connection continues after the last entry it has seen.
type Drafts struct{ client valkey.Client }

func NewDrafts(client valkey.Client) *Drafts { return &Drafts{client: client} }

func draftKey(id domain.GenerationID, run int) string { return fmt.Sprintf("gen:{%s}:%d", id, run) }

func (d *Drafts) Append(ctx context.Context, id domain.GenerationID, run int, parts []composer.DraftPart) error {
	key := draftKey(id, run)
	commands := make(valkey.Commands, 0, len(parts)+1)
	for _, part := range parts {
		commands = append(commands, d.client.B().Xadd().Key(key).Id("*").
			FieldValue().FieldValue(fieldField, part.Field).FieldValue(deltaField, part.Delta).Build())
	}
	return d.write(ctx, key, commands)
}

func (d *Drafts) Complete(ctx context.Context, id domain.GenerationID, run int, answer string) error {
	key := draftKey(id, run)
	return d.write(ctx, key, valkey.Commands{
		d.client.B().Xadd().Key(key).Id("*").FieldValue().FieldValue(doneField, answer).Build(),
	})
}

func (d *Drafts) write(ctx context.Context, key string, commands valkey.Commands) error {
	commands = append(commands, d.client.B().Expire().Key(key).Seconds(int64(draftLife/time.Second)).Build())
	for _, result := range d.client.DoMulti(ctx, commands...) {
		if err := result.Error(); err != nil {
			return failed(ctx, "writing draft", err)
		}
	}
	return nil
}

// Completed looks at the runs after+1 to last, newest first.
func (d *Drafts) Completed(
	ctx context.Context, id domain.GenerationID, after, last int,
) (answer string, isFound bool, err error) {
	commands := make(valkey.Commands, 0, max(last-after, 0))
	for run := last; run > after; run-- {
		commands = append(commands, d.client.B().Xrevrange().Key(draftKey(id, run)).End("+").Start("-").Count(1).Build())
	}
	for _, result := range d.client.DoMulti(ctx, commands...) {
		entries, err := result.AsXRange()
		if err != nil && !valkey.IsValkeyNil(err) {
			return "", false, failed(ctx, "reading draft", err)
		}
		if len(entries) == 1 {
			if answer, isFound = entries[0].FieldValues[doneField]; isFound {
				return answer, true, nil
			}
		}
	}
	return "", false, nil
}

func (d *Drafts) Has(ctx context.Context, id domain.GenerationID, run int, entry string) (bool, error) {
	entries, err := d.client.Do(ctx,
		d.client.B().Xrange().Key(draftKey(id, run)).Start(entry).End(entry).Build()).AsXRange()
	if err != nil && !valkey.IsValkeyNil(err) {
		return false, failed(ctx, "finding draft entry", err)
	}
	return len(entries) == 1, nil
}

func (d *Drafts) Read(
	ctx context.Context, id domain.GenerationID, run int, after string, wait time.Duration,
) ([]composer.DraftEntry, error) {
	if after == "" {
		after = "0"
	}
	key := draftKey(id, run)
	command := d.client.B().Xread().Streams().Key(key).Id(after).Build()
	if wait > 0 {
		command = d.client.B().Xread().Block(wait.Milliseconds()).Streams().Key(key).Id(after).Build()
	}
	streams, err := d.client.Do(ctx, command).AsXRead()
	if valkey.IsValkeyNil(err) {
		return nil, nil // nothing new
	}
	if err != nil {
		return nil, failed(ctx, "reading draft", err)
	}
	entries := make([]composer.DraftEntry, 0, len(streams[key]))
	for _, e := range streams[key] {
		_, isDone := e.FieldValues[doneField]
		entries = append(entries, composer.DraftEntry{
			ID: e.ID, IsDone: isDone,
			Part: composer.DraftPart{Field: e.FieldValues[fieldField], Delta: e.FieldValues[deltaField]},
		})
	}
	return entries, nil
}
