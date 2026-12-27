package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/domain"
)

// currentAddress is the hash that a block of customer c on the channel is bound to.
// shortcut: an address changed between the sending and its result gets the block, keep the hash of the
// used address with the delivery once customers can be edited.
const currentAddress = `sha256(convert_to(CASE $2::text WHEN 'sms' THEN c.phone ELSE c.email END, 'UTF8'))`

// OpenAddresses implements delivery.Tx.
func (tx *transaction) OpenAddresses(ctx context.Context, channel domain.Channel, customers []domain.CustomerID) error {
	if err := tx.enter(atAddresses); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `WITH locked AS (SELECT id FROM address_blocks WHERE customer_id = ANY($1) AND channel = $2
			AND lifted_at IS NULL ORDER BY id FOR NO KEY UPDATE)
		UPDATE address_blocks a SET lifted_at = now() FROM locked WHERE a.id = locked.id`, customers, channel); err != nil {
		return fmt.Errorf("opening addresses: %w", err)
	}
	return nil
}

// NoteAddressFault implements delivery.Tx.
// shortcut: two campaigns that fail with 30005 at the very same moment do not see each other, the next
// failure closes the address then.
func (tx *transaction) NoteAddressFault(ctx context.Context, f domain.AddressBlock) (domain.AddressBlock, error) {
	if err := tx.enter(atAddresses); err != nil {
		return f, err
	}
	err := tx.QueryRow(ctx, `INSERT INTO address_blocks (customer_id, channel, address_hash, reason, provider_code, campaign_id, blocked_at)
		SELECT c.id, $2, `+currentAddress+`, $3, $4, $5, CASE WHEN NOT $6 OR EXISTS (SELECT 1 FROM address_blocks a
			WHERE a.customer_id = c.id AND a.channel = $2 AND a.campaign_id <> $5 AND a.reason = $3
				AND a.address_hash = `+currentAddress+` AND a.lifted_at IS NULL) THEN now() END
		FROM customers c WHERE c.id = $1 ON CONFLICT DO NOTHING RETURNING blocked_at`,
		f.CustomerID, f.Channel, f.Reason, f.ProviderCode, f.CampaignID, f.NeedsSecondCampaign()).Scan(&f.BlockedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return f, fmt.Errorf("closing address: %w", err)
	}
	return f, nil
}
