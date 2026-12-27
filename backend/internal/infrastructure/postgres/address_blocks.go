package postgres

import (
	"context"
	"fmt"
	"slices"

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

// NoteAddressFaults implements delivery.Tx. The order of the customers is the same for everybody.
// shortcut: two campaigns that fail with 30005 at the very same moment do not see each other, the next
// failure closes the address then.
func (tx *transaction) NoteAddressFaults(ctx context.Context, faults []domain.AddressBlock) ([]domain.AddressBlock, error) {
	if err := tx.enter(atAddresses); err != nil || len(faults) == 0 {
		return nil, err
	}
	rows, err := tx.Query(ctx, `INSERT INTO address_blocks (customer_id, channel, address_hash, reason, provider_code, campaign_id, blocked_at)
		SELECT c.id, $2, `+currentAddress+`, f.reason, f.code, $3, CASE WHEN NOT f.needs_second OR EXISTS (SELECT 1 FROM address_blocks a
			WHERE a.customer_id = c.id AND a.channel = $2 AND a.campaign_id <> $3 AND a.reason = f.reason
				AND a.address_hash = `+currentAddress+` AND a.lifted_at IS NULL) THEN now() END
		FROM unnest($1::bigint[], $4::text[], $5::text[], $6::boolean[]) AS f(customer_id, reason, code, needs_second)
		JOIN customers c ON c.id = f.customer_id
		ORDER BY c.id ON CONFLICT DO NOTHING
		RETURNING customer_id, channel, reason, provider_code, campaign_id, blocked_at, lifted_at`,
		column(faults, func(f domain.AddressBlock) domain.CustomerID { return f.CustomerID }),
		faults[0].Channel, faults[0].CampaignID,
		column(faults, func(f domain.AddressBlock) string { return string(f.Reason) }),
		column(faults, func(f domain.AddressBlock) string { return f.ProviderCode }),
		column(faults, domain.AddressBlock.NeedsSecondCampaign))
	if err != nil {
		return nil, fmt.Errorf("closing addresses: %w", err)
	}
	noted, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.AddressBlock])
	if err != nil {
		return nil, fmt.Errorf("closing addresses: %w", err)
	}
	return slices.DeleteFunc(noted, func(b domain.AddressBlock) bool { return !b.IsClosed() }), nil
}
