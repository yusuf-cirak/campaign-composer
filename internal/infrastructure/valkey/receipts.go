package valkey

import (
	"context"
	"fmt"
	"time"

	"github.com/valkey-io/valkey-go"

	"smart-campaign-composer/internal/domain"
)

const receiptLife = 24 * time.Hour

// Receipts keeps the provider's operation id of every accepted batch. A record proves the acceptance,
// a missing one proves nothing.
type Receipts struct{ client valkey.Client }

func NewReceipts(client valkey.Client) *Receipts { return &Receipts{client: client} }

func receiptKey(batch domain.BatchID) string { return fmt.Sprintf("send:{%s}", batch) }

func (r *Receipts) Note(ctx context.Context, batch domain.BatchID, operationID string) error {
	err := r.client.Do(ctx, r.client.B().Set().Key(receiptKey(batch)).Value(operationID).Ex(receiptLife).Build()).Error()
	if err != nil {
		return fmt.Errorf("writing receipt: %w", err)
	}
	return nil
}

func (r *Receipts) Find(ctx context.Context, batch domain.BatchID) (operationID string, isFound bool, err error) {
	operationID, err = r.client.Do(ctx, r.client.B().Get().Key(receiptKey(batch)).Build()).ToString()
	if valkey.IsValkeyNil(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("reading receipt: %w", err)
	}
	return operationID, true, nil
}
