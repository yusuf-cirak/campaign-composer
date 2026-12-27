package postgres_test

import (
	"fmt"
	"testing"
	"time"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/postgres"
	"smart-campaign-composer/internal/test/testkit"
)

// The audiences are counted with hand-written SQL, independent of the code that builds rule SQL.
const (
	abandonedSQL = `c.city = 'İstanbul'
		AND EXISTS (SELECT FROM customer_behaviors b WHERE b.customer_id = c.id AND behavior_type = 'cart_add'
			AND occurred_at >= $1::timestamptz - interval '30 days')
		AND NOT EXISTS (SELECT FROM customer_behaviors b WHERE b.customer_id = c.id AND behavior_type = 'purchase'
			AND occurred_at >= $1::timestamptz - interval '30 days')`
	fullCartSQL = `(SELECT sum((properties->>'price')::numeric) FROM customer_behaviors b
		WHERE b.customer_id = c.id AND behavior_type = 'cart_add'
			AND occurred_at >= $1::timestamptz - interval '60 days') >= 1000`
	appVisitorSQL = `EXISTS (SELECT FROM customer_behaviors b WHERE b.customer_id = c.id AND behavior_type = 'visit'
		AND properties->>'platform' IN ('ios', 'android') AND occurred_at >= $1::timestamptz - interval '30 days')`
	purchaserSQL = `EXISTS (SELECT FROM customer_behaviors b WHERE b.customer_id = c.id AND behavior_type = 'purchase'
		AND occurred_at >= $1::timestamptz - interval '90 days')`
	nobodySQL = `c.city = 'Trabzon' AND (SELECT sum((properties->>'price')::numeric) FROM customer_behaviors b
		WHERE b.customer_id = c.id AND behavior_type = 'purchase'
			AND occurred_at >= $1::timestamptz - interval '30 days') >= 50000`
)

func TestSeed_AudienceSizes(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Seeded)
	for _, tt := range []struct {
		name, where        string
		sms, email, unique int
	}{
		{"abandoned cart in istanbul", abandonedSQL, 400, 600, 750},
		{"full cart", fullCartSQL, 3000, 3500, 4500},
		{"app visitors", appVisitorSQL, 3400, 5000, 5900},
		{"purchasers", purchaserSQL, 3000, 5000, 6200},
		{"nobody", nobodySQL, 0, 0, 0},
	} {
		for _, at := range []time.Time{time.Now(), time.Now().Add(7 * 24 * time.Hour)} {
			var sms, email, unique int
			err := db.QueryRow(t.Context(), `
				SELECT count(*) FILTER (WHERE s.allowed), count(*) FILTER (WHERE e.allowed),
				       count(*) FILTER (WHERE s.allowed OR e.allowed)
				FROM customers c
				JOIN customer_consents s ON s.customer_id = c.id AND s.channel = 'sms'
				JOIN customer_consents e ON e.customer_id = c.id AND e.channel = 'email'
				WHERE `+tt.where, at).Scan(&sms, &email, &unique)
			if err != nil {
				t.Fatal(err)
			}
			if sms != tt.sms || email != tt.email || unique != tt.unique {
				t.Errorf("%s at %s: %d sms, %d email, %d people; want %d, %d, %d",
					tt.name, at.Format(time.DateOnly), sms, email, unique, tt.sms, tt.email, tt.unique)
			}
		}
	}
}

func TestSeed_SamePeopleOnEverySetup(t *testing.T) {
	t.Parallel()
	const fingerprint = `SELECT md5(string_agg(concat_ws('|', c.id, first_name, last_name, email, phone, city, gender,
		(SELECT string_agg(channel || allowed, ',' ORDER BY channel) FROM customer_consents WHERE customer_id = c.id),
		(SELECT string_agg(behavior_type || properties::text, ',' ORDER BY b.id) FROM customer_behaviors b
		 WHERE b.customer_id = c.id)), ';' ORDER BY c.id)) FROM customers c`
	first, second := testkit.NewDB(t, testkit.Seeded), testkit.BlankDB(t)
	if err := postgres.Migrate(t.Context(), second.Pool, postgres.Seed); err != nil {
		t.Fatal(err)
	}
	if testkit.Query[string](t, first, fingerprint) != testkit.Query[string](t, second, fingerprint) {
		t.Error("two setups produced different customers")
	}
}

func TestSeed_CoversSpecialCustomers(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Seeded)
	const perConsents = `SELECT count(*) FROM (SELECT customer_id FROM customer_consents
		GROUP BY customer_id HAVING count(*) FILTER (WHERE allowed) = %d) x`
	if n := testkit.Query[int](t, db, "SELECT count(*) FROM customers WHERE first_name = ''"); n == 0 {
		t.Error("nobody has an empty first name")
	}
	if n := testkit.Query[int](t, db, fmt.Sprintf(perConsents, 1)); n == 0 {
		t.Error("nobody allows exactly one channel")
	}
	if n := testkit.Query[int](t, db, fmt.Sprintf(perConsents, 0)); n == 0 {
		t.Error("nobody refuses both channels")
	}
	if n := testkit.Query[int](t, db, "SELECT count(*) FROM customer_consents"); n != 20_000 {
		t.Errorf("%d consent rows, want one per customer and channel", n)
	}
}

func TestBehavior_CheckGuardsWrites(t *testing.T) {
	t.Parallel()
	good := map[string]any{"category": "çanta", "brand": "Lale", "price": 10.0}
	if err := (domain.Behavior{Type: "purchase", Properties: good}).Check(); err != nil {
		t.Errorf("a valid behavior was refused: %v", err)
	}
	for name, bad := range map[string]map[string]any{
		"unknown property": {"category": "çanta", "brand": "Lale", "color": "red"},
		"extra property":   {"category": "çanta", "brand": "Lale", "price": 10.0, "color": "red"},
		"missing property": {"category": "çanta", "brand": "Lale"},
		"wrong type":       {"category": "çanta", "brand": "Lale", "price": "10"},
		"unknown value":    {"category": "uçak", "brand": "Lale", "price": 10.0},
	} {
		if err := (domain.Behavior{Type: "purchase", Properties: bad}).Check(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := (domain.Behavior{Type: "refund", Properties: good}).Check(); err == nil {
		t.Error("an unknown behavior was accepted")
	}
}
