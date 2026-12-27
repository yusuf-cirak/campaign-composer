package postgres_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/postgres"
	"smart-campaign-composer/internal/test/testkit"
)

func store(t testing.TB, db testkit.DB) *postgres.DB {
	t.Helper()
	return postgres.New(db.Pool, nil, zap.NewNop())
}

type event struct {
	kind       string
	daysAgo    int
	properties string
}

type person struct {
	id     int64
	city   string
	gender string
	years  int
	events []event
}

const day = 24 * time.Hour

func addPeople(t testing.TB, db testkit.DB, people ...person) {
	t.Helper()
	eventID := 0
	for _, p := range people {
		testkit.Exec(t, db, `INSERT INTO customers VALUES ($1, 'Ad', 'Soyad', $2, $3, $4, now() - make_interval(years => $5, days => 1), $6, now() - interval '10 days 1 hour')`,
			p.id, fmt.Sprintf("p%d@example.com", p.id), fmt.Sprintf("+90555%07d", p.id), p.city, p.years, p.gender)
		testkit.Exec(t, db, `INSERT INTO customer_consents SELECT $1, unnest(ARRAY['sms', 'email']), true, now()`, p.id)
		for _, e := range p.events {
			eventID++
			testkit.Exec(t, db, `INSERT INTO customer_behaviors VALUES ($1, $2, $3, $4, $5::text::jsonb)`,
				eventID, p.id, e.kind, time.Now().Add(-time.Duration(e.daysAgo)*day), e.properties)
		}
	}
}

func profile(field string, op domain.Operator, value domain.Value) domain.Condition {
	return domain.Condition{Kind: domain.KindProfile, Field: field, Op: op, Value: value}
}

func count(kind string, days int, op domain.Operator, n float64, where ...domain.Filter) domain.Condition {
	return domain.Condition{
		Kind: domain.KindBehavior, Type: kind, WithinDays: days, Where: where, Metric: domain.MetricCount,
		Op: op, Value: domain.Number(n),
	}
}

func not(c domain.Condition) domain.Condition { c.Negate = true; return c }

func all(groups ...[]domain.Condition) domain.Rule {
	rule := domain.Rule{}
	for _, g := range groups {
		rule.All = append(rule.All, domain.Group{Any: g})
	}
	return rule
}

func one(conditions ...domain.Condition) []domain.Condition { return conditions }

func TestAudience_RuleSelectsTheRightPeople(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Empty)
	const shoe, dress = `{"category": "ayakkabı", "brand": "Adım", "price": 100}`, `{"category": "elbise", "brand": "Lale", "price": 900}`
	addPeople(
		t, db,
		person{1, "İstanbul", "female", 30, []event{{"cart_add", 5, shoe}, {"cart_add", 6, dress}}},
		person{2, "İstanbul", "male", 40, []event{{"cart_add", 5, `{"category": "ayakkabı", "brand": "Lale", "price": 900}`}, {"purchase", 3, shoe}}},
		person{3, "Ankara", "female", 50, []event{{"cart_add", 45, shoe}}},
		person{4, "Ankara", "male", 20, nil},
	)
	category := domain.Filter{Property: "category", Op: domain.OpEq, Value: domain.Text("ayakkabı")}
	expensive := domain.Filter{Property: "price", Op: domain.OpGte, Value: domain.Number(500)}
	spent := count("cart_add", 30, domain.OpEq, 1000)
	spent.Metric, spent.Property = domain.MetricSum, "price"
	istanbul := profile("city", domain.OpEq, domain.Text("İstanbul"))

	for name, tt := range map[string]struct {
		rule domain.Rule
		want []int64
	}{
		"and":                              {all(one(istanbul), one(profile("gender", domain.OpEq, domain.Text("female")))), []int64{1}},
		"or":                               {all(one(istanbul, profile("age", domain.OpLt, domain.Number(25)))), []int64{1, 2, 4}},
		"negated profile":                  {all(one(not(istanbul))), []int64{3, 4}},
		"not equal":                        {all(one(profile("city", domain.OpNeq, domain.Text("Ankara")))), []int64{1, 2}},
		"in":                               {all(one(profile("city", domain.OpIn, domain.List("Ankara", "İzmir")))), []int64{3, 4}},
		"age borders":                      {all(one(profile("age", domain.OpGte, domain.Number(40))), one(profile("age", domain.OpLte, domain.Number(50)))), []int64{2, 3}},
		"registered":                       {all(one(profile("registered_days_ago", domain.OpEq, domain.Number(10)))), []int64{1, 2, 3, 4}},
		"within days":                      {all(one(count("cart_add", 30, domain.OpGte, 1))), []int64{1, 2}},
		"a longer window":                  {all(one(count("cart_add", 60, domain.OpGte, 1))), []int64{1, 2, 3}},
		"two windows":                      {all(one(count("cart_add", 60, domain.OpGte, 1)), one(count("cart_add", 30, domain.OpEq, 0))), []int64{3}},
		"count":                            {all(one(count("cart_add", 30, domain.OpGte, 2))), []int64{1}},
		"sum":                              {all(one(spent)), []int64{1}},
		"where":                            {all(one(count("cart_add", 30, domain.OpGte, 1, category))), []int64{1, 2}},
		"two filters need one event":       {all(one(count("cart_add", 30, domain.OpGte, 1, category, expensive))), []int64{2}},
		"nobody did it, count is zero":     {all(one(count("purchase", 30, domain.OpEq, 0))), []int64{1, 3, 4}},
		"nobody did it, negated condition": {all(one(not(count("purchase", 30, domain.OpGte, 1)))), []int64{1, 3, 4}},
		"everyone":                         {domain.Rule{Everyone: true}, []int64{1, 2, 3, 4}},
		"sql in a value":                   {all(one(count("cart_add", 30, domain.OpGte, 1, domain.Filter{Property: "brand", Op: domain.OpEq, Value: domain.Text("x' OR 1=1; DROP TABLE customers; --")}))), nil},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := store(t, db).CustomerIDs(t.Context(), tt.rule)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("selected %v, want %v", got, tt.want)
			}
		})
	}
	if n := testkit.Query[int](t, db, "SELECT count(*) FROM customers"); n != 4 {
		t.Errorf("%d customers left", n)
	}
}

func TestAudience_CountMatchesPlainSQL(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Seeded)
	example, _ := composer.FindExample(composer.Examples[0].Prompt)
	counts, err := store(t, db).CountAudience(
		t.Context(), domain.Rule{All: example.Answer.Rule.All}, domain.Channels[:], false)
	if err != nil {
		t.Fatal(err)
	}
	const matching = ` FROM customers c JOIN customer_consents k ON k.customer_id = c.id AND k.allowed
		WHERE c.city = 'İstanbul'
		AND EXISTS (SELECT 1 FROM customer_behaviors b WHERE b.customer_id = c.id AND b.behavior_type = 'cart_add' AND b.occurred_at >= now() - interval '30 days')
		AND NOT EXISTS (SELECT 1 FROM customer_behaviors b WHERE b.customer_id = c.id AND b.behavior_type = 'purchase' AND b.occurred_at >= now() - interval '30 days')`
	for channel, count := range counts.Channels {
		if want := testkit.Query[int64](t, db, "SELECT count(*)"+matching+" AND k.channel = $1", channel); count.Recipients != want || want == 0 {
			t.Errorf("%s: %d, want %d", channel, count.Recipients, want)
		}
	}
	want := testkit.Query[int64](t, db, "SELECT count(DISTINCT c.id)"+matching)
	if counts.Unique != want || want >= counts.Channels[domain.SMS].Recipients+counts.Channels[domain.Email].Recipients {
		t.Errorf("unique %d, want %d", counts.Unique, want)
	}
}

func TestAudience_UniqueLooksOnlyAtSelectedChannels(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Empty)
	addPeople(t, db, person{1, "Ankara", "male", 30, nil}, person{2, "Ankara", "male", 30, nil})
	testkit.Exec(t, db, "UPDATE customer_consents SET allowed = false WHERE customer_id = 2 AND channel = 'sms'")
	for _, tt := range []struct {
		selected []domain.Channel
		want     int64
	}{{domain.Channels[:], 2}, {[]domain.Channel{domain.SMS}, 1}, {nil, 0}} {
		counts, err := store(t, db).CountAudience(t.Context(), domain.Rule{Everyone: true}, tt.selected, false)
		if err != nil {
			t.Fatal(err)
		}
		if counts.Unique != tt.want || counts.Channels[domain.Email].Recipients != 2 {
			t.Errorf("%v: %+v, want unique %d", tt.selected, counts, tt.want)
		}
	}
}

// biggest is the largest rule validation lets through.
func biggest() domain.Rule {
	var rule domain.Rule
	for g := range domain.MaxGroups {
		var group domain.Group
		for i := range domain.MaxConditions {
			n := g*domain.MaxConditions + i
			c := count([]string{"cart_add", "purchase"}[n%2], []int{30, 90, 365}[n%3], domain.OpGte, float64(1+n%3),
				domain.Filter{Property: "category", Op: domain.OpEq, Value: domain.Text(domain.Categories[n%5])},
				domain.Filter{Property: "price", Op: domain.OpGte, Value: domain.Number(100)})
			c.Negate = i == domain.MaxConditions-1
			group.Any = append(group.Any, c)
		}
		rule.All = append(rule.All, group)
	}
	return rule
}

func TestAudience_BiggestRuleIsFastEnough(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Seeded)
	var took []string
	for range 5 {
		begin := time.Now()
		if _, err := store(t, db).CountAudience(t.Context(), biggest(), domain.Channels[:], false); err != nil {
			t.Fatal(err)
		}
		took = append(took, time.Since(begin).Round(time.Millisecond).String())
		if elapsed := time.Since(begin); elapsed > 5*time.Second {
			t.Errorf("counting took %v", elapsed)
		}
	}
	t.Logf("10x10 rule, 10,000 customers, %d events: %s",
		testkit.Query[int](t, db, "SELECT count(*) FROM customer_behaviors"), strings.Join(took, ", "))
}
