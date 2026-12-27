package valkey

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/valkey-io/valkey-go"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
)

const (
	draftLife  = time.Hour
	partsField = "parts"
	doneField  = "done"
)

// Drafts keeps the text of every AI run in its own stream.
type Drafts struct{ client valkey.Client }

func NewDrafts(client valkey.Client) *Drafts { return &Drafts{client: client} }

func draftKey(id domain.GenerationID, run int) string { return fmt.Sprintf("gen:{%s}:%d", id, run) }

func (d *Drafts) Append(ctx context.Context, id domain.GenerationID, run int, parts []composer.DraftPart) error {
	body, err := json.Marshal(parts)
	if err != nil {
		return errors.New("encoding draft") // the cause may repeat the text
	}
	return d.add(ctx, draftKey(id, run), partsField, string(body))
}

func (d *Drafts) Complete(ctx context.Context, id domain.GenerationID, run int, answer string) error {
	return d.add(ctx, draftKey(id, run), doneField, answer)
}

func (d *Drafts) add(ctx context.Context, key, field, value string) error {
	for _, result := range d.client.DoMulti(ctx,
		d.client.B().Xadd().Key(key).Id("*").FieldValue().FieldValue(field, value).Build(),
		d.client.B().Expire().Key(key).Seconds(int64(draftLife/time.Second)).Build(),
	) {
		if err := result.Error(); err != nil {
			return fmt.Errorf("writing draft: %w", err)
		}
	}
	return nil
}

// Completed looks at the runs after+1 to last, newest first.
func (d *Drafts) Completed(
	ctx context.Context, id domain.GenerationID, after, last int,
) (answer string, isFound bool, err error) {
	for run := last; run > after; run-- {
		entries, err := d.client.Do(ctx,
			d.client.B().Xrevrange().Key(draftKey(id, run)).End("+").Start("-").Count(1).Build()).AsXRange()
		if err != nil && !valkey.IsValkeyNil(err) {
			return "", false, fmt.Errorf("reading draft: %w", err)
		}
		if len(entries) == 1 {
			if answer, isFound = entries[0].FieldValues[doneField]; isFound {
				return answer, true, nil
			}
		}
	}
	return "", false, nil
}
