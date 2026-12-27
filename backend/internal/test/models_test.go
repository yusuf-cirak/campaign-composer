package test

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/test/testkit"
)

// models names the domain type of every table the application writes (D54).
var models = map[string]any{
	"campaigns":          domain.Campaign{},
	"ai_calls":           domain.Generation{},
	"campaign_channels":  domain.CampaignChannel{},
	"campaign_stats":     domain.CampaignChannel{},
	"deliveries":         domain.Delivery{},
	"channel_state":      domain.SendChain{},
	"address_blocks":     domain.AddressBlock{},
	"customer_consents":  domain.Consent{},
	"ai_budget":          domain.AIBudget{},
	"webhook_events":     domain.WebhookEvent{},
	"customers":          domain.Customer{},
	"customer_behaviors": domain.Behavior{},
}

func TestModels_EveryTableHasOne(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Empty)
	tables := testkit.Query[[]string](t, db, `SELECT array_agg(table_name::text) FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name <> 'goose_db_version'`)
	slices.Sort(tables)
	if known := slices.Sorted(maps.Keys(models)); !slices.Equal(tables, known) {
		t.Errorf("the tables are %v, the domain has models for %v", tables, known)
	}
}

// Counting, preparing and the last check before a send each read consent, address and rule on their own.
func TestAudience_EveryStepSelectsTheSamePeople(t *testing.T) {
	t.Parallel()
	const city, elsewhere = "Trabzon", "Adana"
	rule := domain.Rule{All: []domain.Group{{Any: []domain.Condition{
		{Kind: domain.KindProfile, Field: "city", Op: domain.OpEq, Value: domain.Text(city)},
	}}}}
	type kind struct {
		consent, address string
		isMatching       bool
	}
	var kinds []kind // the customer with ID n+1 is of kind n
	for _, consent := range []string{"allowed", "refused", "missing"} {
		for _, address := range []string{"never failed", "failed once", "closed", "works again", "old one closed"} {
			kinds = append(kinds, kind{consent, address, true}, kind{consent, address, false})
		}
	}
	for _, includeBlocked := range []bool{false, true} {
		t.Run(fmt.Sprintf("include blocked %v", includeBlocked), func(t *testing.T) {
			t.Parallel()
			s := sendStack(t)
			earlier := s.addCampaign(people{})
			testkit.Exec(t, s.db, "UPDATE customers SET city = $1", elsewhere)
			testkit.Exec(t, s.db, "DELETE FROM address_blocks")
			var want []int64
			for n, k := range kinds {
				id := int64(n + 1)
				if k.isMatching {
					testkit.Exec(t, s.db, "UPDATE customers SET city = $2 WHERE id = $1", id, city)
				}
				if k.consent == "missing" {
					testkit.Exec(t, s.db, "DELETE FROM customer_consents WHERE customer_id = $1", id)
				} else {
					testkit.Exec(t, s.db, "UPDATE customer_consents SET allowed = $2 WHERE customer_id = $1", id, k.consent == "allowed")
				}
				if k.address != "never failed" {
					testkit.Exec(t, s.db, `INSERT INTO address_blocks (customer_id, channel, address_hash, reason, provider_code, campaign_id, blocked_at, lifted_at)
						SELECT id, channel, sha256(convert_to(CASE WHEN $3 = 'old one closed' THEN 'old' WHEN channel = 'sms' THEN phone ELSE email END, 'UTF8')),
							'unknown_number', '30005', $2, CASE WHEN $3 <> 'failed once' THEN now() END, CASE WHEN $3 = 'works again' THEN now() END
						FROM customers, unnest(ARRAY['sms', 'email']) channel WHERE id = $1`, id, earlier, k.address)
				}
				if k.consent == "allowed" && k.isMatching && (k.address != "closed" || includeBlocked) {
					want = append(want, id)
				}
			}

			counts, err := s.store().CountAudience(t.Context(), rule, domain.Channels[:], includeBlocked)
			if err != nil {
				t.Fatal(err)
			}
			prepared, checked := s.addCampaign(people{}), s.addCampaign(people{})
			testkit.Exec(t, s.db, "UPDATE campaigns SET rule = $1, include_blocked = $2", rule, includeBlocked)
			testkit.Exec(t, s.db, "UPDATE campaigns SET status = 'queued', expanded_at = NULL, unique_recipient_count = NULL WHERE id = $1", prepared)
			if err := delivery.NewPreparer(s.store(), s.log).PrepareRecipients(t.Context(), campaignID(t, prepared)); err != nil {
				t.Fatal(err)
			}
			testkit.Exec(t, s.db, "INSERT INTO campaign_channels (campaign_id, channel, status, target_count) SELECT $1, unnest(ARRAY['sms', 'email']), 'sending', $2",
				checked, len(kinds))
			testkit.Exec(t, s.db, `INSERT INTO deliveries (campaign_id, customer_id, channel, status)
				SELECT $1, id, unnest(ARRAY['sms', 'email']), 'pending' FROM customers WHERE id <= $2`, checked, len(kinds))
			testkit.Exec(t, s.db, "INSERT INTO campaign_stats (campaign_id, channel, status, count) SELECT $1, unnest(ARRAY['sms', 'email']), 'pending', $2",
				checked, len(kinds))
			s.work()
			testkit.Eventually(t, 2*testWait, "everybody to be checked", func() bool { return s.count("status IN ('pending', 'sending')") == 0 })

			for _, channel := range domain.Channels {
				if n := counts.Channels[channel].Recipients; n != int64(len(want)) {
					t.Errorf("%s: counted %d people, want %d", channel, n, len(want))
				}
				for step, condition := range map[string]string{
					"prepared": "campaign_id = $1", "sent": "campaign_id = $1 AND status <> 'skipped'",
				} {
					id := map[string]string{"prepared": prepared, "sent": checked}[step]
					got := testkit.Query[[]int64](t, s.db, "SELECT array_agg(customer_id ORDER BY customer_id) FROM deliveries WHERE channel = $2 AND "+condition, id, channel)
					if !slices.Equal(got, want) {
						t.Errorf("%s: %s %v, want %v", channel, step, got, want)
					}
				}
			}
			if counts.Unique != int64(len(want)) {
				t.Errorf("counted %d different people, want %d", counts.Unique, len(want))
			}
		})
	}
}
