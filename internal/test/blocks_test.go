package test

import (
	"maps"
	"testing"
	"time"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/test/testkit"
)

// addresses lists the addresses of a campaign's people in the order of the customers.
func (s *stack) addresses(id string, channel domain.Channel) []string {
	s.Helper()
	return testkit.Query[[]string](s, s.db, `SELECT array_agg(CASE d.channel WHEN 'sms' THEN c.phone ELSE c.email END ORDER BY c.id)
		FROM deliveries d JOIN customers c ON c.id = d.customer_id WHERE d.campaign_id = $1 AND d.channel = $2`, id, channel)
}

// fails gives each address, in order, one of the codes. "" is a delivery.
func fails(addresses []string, codes ...string) fields {
	var outcomes []fields
	for i, code := range codes {
		outcome := fields{"address": addresses[i], "status": "failed", "error_code": code}
		if code == "" {
			outcome = fields{"address": addresses[i], "status": "delivered"}
		}
		outcomes = append(outcomes, outcome)
	}
	return fields{"outcomes": outcomes}
}

// everybody is what the preparation screen shows for a campaign to everyone.
func (s *stack) everybody(includeBlocked bool) domain.RecipientCounts {
	s.Helper()
	counts, err := s.store().CountAudience(s.Context(), domain.Rule{Everyone: true}, domain.Channels[:], includeBlocked)
	if err != nil {
		s.Fatal(err)
	}
	return counts
}

func blocked(c domain.ChannelCount) map[string]int64 {
	list := map[string]int64{}
	for _, b := range c.Blocked {
		list[string(b.Reason)] = b.Count
	}
	return list
}

func (s *stack) finishes(id string) {
	s.Helper()
	testkit.Eventually(s, testWait, "the campaign and its results to end", func() bool {
		return s.visitorStatus(id) == "completed" && s.count("campaign_id = $1 AND status = 'provider_sent'", id) == 0
	})
}

func TestBlocks_OnlyPermanentFaultsCloseAnAddress(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.pause(domain.Channels[:]...)
	before := s.everybody(false)
	first := s.addCampaign(people{domain.SMS: 6, domain.Email: 4})
	phones, emails := s.addresses(first, domain.SMS), s.addresses(first, domain.Email)
	s.provider.scenario(domain.SMS, fails(phones, "30006", "21211", "30005", "30003", "30007", ""))
	s.provider.scenario(domain.Email, fails(emails, "5.1.1", "5.2.2", "5.7.1", ""))
	s.options.retryWaits = []time.Duration{}
	s.begin()
	s.work()
	s.finishes(first)

	after := s.everybody(false)
	if got := blocked(after.Channels[domain.SMS]); !maps.Equal(got, map[string]int64{"landline": 1, "invalid_format": 1}) {
		t.Errorf("closed for sms: %v", got)
	}
	if got := blocked(after.Channels[domain.Email]); !maps.Equal(got, map[string]int64{"mailbox_not_found": 1}) {
		t.Errorf("closed for email: %v", got)
	}
	for channel, closed := range map[domain.Channel]int64{domain.SMS: 2, domain.Email: 1} {
		if lost := before.Channels[channel].Recipients - after.Channels[channel].Recipients; lost != closed {
			t.Errorf("%s lost %d people, want %d", channel, lost, closed)
		}
		if all := s.everybody(true).Channels[channel].Recipients; all != before.Channels[channel].Recipients {
			t.Errorf("%s reaches %d people with closed addresses", channel, all)
		}
	}
	row := testkit.Query[string](t, s.db, `SELECT concat_ws(' ', reason, provider_code, campaign_id = $1, now() - blocked_at < interval '1 minute', octet_length(address_hash))
		FROM address_blocks WHERE reason = 'landline'`, first)
	if row != "landline 30006 t t 32" {
		t.Errorf("the note says %q", row)
	}
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM address_blocks a WHERE EXISTS (SELECT 1 FROM unnest($1::text[]) v WHERE strpos(a::text, v) > 0)", append(phones, emails...)); n != 0 {
		t.Errorf("%d notes contain the address", n)
	}

	// 30005 needs a second campaign.
	second := s.sending(people{domain.SMS: 3})
	s.finishes(second)
	if got := blocked(s.everybody(false).Channels[domain.SMS]); got["unknown_number"] != 1 {
		t.Errorf("after the second campaign: %v", got)
	}
}

func TestBlocks_TryingAgainOpensWhatWorks(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.pause(domain.SMS)
	first := s.addCampaign(people{domain.SMS: 4})
	phones := s.addresses(first, domain.SMS)
	s.provider.scenario(domain.SMS, fails(phones, "30006", "30006", "30006", "30006"))
	s.begin()
	s.work()
	s.finishes(first)
	if got := blocked(s.everybody(false).Channels[domain.SMS]); got["landline"] != 4 {
		t.Fatalf("closed: %v", got)
	}

	s.pause(domain.SMS)
	again := s.addCampaign(people{domain.SMS: 4})
	testkit.Exec(t, s.db, "UPDATE campaigns SET include_blocked = true WHERE id = $1", again)
	testkit.Exec(t, s.db, "UPDATE customer_consents SET allowed = false, updated_at = now() WHERE channel = 'sms' AND customer_id = (SELECT id FROM customers WHERE phone = $1)", phones[2])
	s.provider.scenario(domain.SMS, fails(phones, "", "30006", "", ""))
	sent := len(s.provider.messages())
	s.begin()
	s.finishes(again)
	if n := len(s.provider.messages()) - sent; n != 3 {
		t.Errorf("%d messages, want 3: one person has no consent", n)
	}
	if n := s.count("campaign_id = $1 AND status = 'skipped' AND reason = 'consent_revoked'", again); n != 1 {
		t.Errorf("%d people without consent", n)
	}
	open := testkit.Query[[]string](t, s.db, `SELECT array_agg(phone ORDER BY id) FROM customers c WHERE phone = ANY($1) AND NOT EXISTS (
		SELECT 1 FROM address_blocks WHERE customer_id = c.id AND blocked_at IS NOT NULL AND lifted_at IS NULL)`, phones)
	if len(open) != 2 || open[0] != phones[0] || open[1] != phones[3] {
		t.Errorf("open again: %d addresses", len(open))
	}

	// A new number of a person whose old one is closed.
	was := blocked(s.everybody(false).Channels[domain.SMS])["landline"]
	testkit.Exec(t, s.db, "UPDATE customers SET phone = '+905559998877' WHERE phone = $1", phones[1])
	if now := blocked(s.everybody(false).Channels[domain.SMS])["landline"]; now != was-1 {
		t.Errorf("%d closed after a new number, before %d", now, was)
	}
	last := s.sending(people{domain.SMS: 2})
	s.finishes(last)
	if n := s.count("campaign_id = $1 AND status = 'delivered'", last); n != 2 {
		t.Errorf("%d of 2 people reached", n)
	}
}
