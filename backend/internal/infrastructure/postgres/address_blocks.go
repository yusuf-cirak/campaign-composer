package postgres

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
)

// OpenAddresses implements delivery.Tx.
func (tx *transaction) OpenAddresses(ctx context.Context, reached []delivery.AddressRef) error {
	if err := tx.enter(atAddresses); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `WITH locked AS (SELECT id FROM address_blocks
			WHERE (customer_id, channel) IN (SELECT * FROM unnest($1::bigint[], $2::text[]))
				AND lifted_at IS NULL ORDER BY id FOR NO KEY UPDATE)
		UPDATE address_blocks a SET lifted_at = now() FROM locked WHERE a.id = locked.id`,
		column(reached, func(a delivery.AddressRef) domain.CustomerID { return a.Customer }),
		column(reached, func(a delivery.AddressRef) domain.Channel { return a.Channel })); err != nil {
		return fmt.Errorf("opening addresses: %w", err)
	}
	return nil
}

// NoteAddressFaults implements delivery.Tx. A block is bound to the hash of the current address. The second
// of two campaigns may come in the same call as the first, so the faults also look at each other.
// shortcut: an address changed between the sending and its result gets the block, keep the hash of the
// used address with the delivery once customers can be edited.
// shortcut: two campaigns that fail with 30005 at the very same moment do not see each other, the next
// failure closes the address then.
func (tx *transaction) NoteAddressFaults(ctx context.Context, faults []domain.AddressBlock) ([]domain.AddressBlock, error) {
	if err := tx.enter(atAddresses); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `WITH faults AS (
			SELECT f.*, sha256(convert_to(CASE f.channel WHEN 'sms' THEN c.phone ELSE c.email END, 'UTF8')) AS address_hash,
				dense_rank() OVER (PARTITION BY f.customer_id, f.channel, f.reason ORDER BY f.campaign_id) > 1 AS is_second
			FROM unnest($1::bigint[], $2::text[], $3::uuid[], $4::text[], $5::text[], $6::boolean[])
				AS f(customer_id, channel, campaign_id, reason, code, needs_second)
			JOIN customers c ON c.id = f.customer_id
			WHERE NOT EXISTS (SELECT 1 FROM address_blocks a WHERE a.campaign_id = f.campaign_id
				AND a.customer_id = f.customer_id AND a.channel = f.channel))
		INSERT INTO address_blocks (customer_id, channel, address_hash, reason, provider_code, campaign_id, blocked_at)
		SELECT customer_id, channel, address_hash, reason, code, campaign_id,
			CASE WHEN NOT needs_second OR is_second OR EXISTS (SELECT 1 FROM address_blocks a
				WHERE a.customer_id = f.customer_id AND a.channel = f.channel AND a.campaign_id <> f.campaign_id
					AND a.reason = f.reason AND a.address_hash = f.address_hash AND a.lifted_at IS NULL) THEN now() END
		FROM faults f ORDER BY customer_id, channel, campaign_id ON CONFLICT DO NOTHING
		RETURNING customer_id, channel, reason, provider_code, campaign_id, blocked_at, lifted_at`,
		column(faults, func(f domain.AddressBlock) domain.CustomerID { return f.CustomerID }),
		column(faults, func(f domain.AddressBlock) domain.Channel { return f.Channel }),
		column(faults, func(f domain.AddressBlock) domain.CampaignID { return f.CampaignID }),
		column(faults, func(f domain.AddressBlock) domain.FailReason { return f.Reason }),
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
