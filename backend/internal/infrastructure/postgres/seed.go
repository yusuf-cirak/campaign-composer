package postgres

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/domain"
)

const (
	seedCustomers = 10_000
	seedKey       = 42
	day           = 24 * time.Hour
)

// consentClass is which channels a customer allows.
type consentClass int

const (
	bothChannels consentClass = iota
	smsOnly
	emailOnly
	noChannel
	classCount
)

// How many customers of each class exist and how many belong to each ready-made audience. The example
// requests select exactly these people (D25), for example 400 SMS and 600 email for the first one.
var (
	classSizes = [classCount]int{3600, 1900, 3700, 800}
	abandoned  = [classCount]int{250, 150, 350, 50}     // İstanbul, cart but no purchase in 30 days
	fullCart   = [classCount]int{2000, 1000, 1500, 300} // cart of 1000 TL or more in 60 days
	appVisitor = [classCount]int{2500, 900, 2500, 300}  // mobile visit in 30 days
	purchaser  = [classCount]int{1800, 1200, 3200, 400} // purchase in 90 days
)

// ageRange is how many days ago an event happened. Every range stays at least 7 days away from the
// 30, 60 and 90 day borders, so the audiences do not change in the week after setup.
type ageRange struct{ from, to int }

var (
	recent    = ageRange{1, 22}
	lastMonth = ageRange{38, 52}
	twoMonths = ageRange{68, 82}
	longAgo   = ageRange{98, 340}
)

type seededCustomer struct {
	domain.Customer

	class       consentClass
	isAbandoned bool
	hasFullCart bool
	usesApp     bool
	isPurchaser bool
}

type seeder struct {
	rnd       *rand.Rand
	now       time.Time
	behaviors []domain.Behavior
}

// consents are given or refused when the customer registers.
func (c seededCustomer) consents() []domain.Consent {
	return []domain.Consent{
		{CustomerID: c.ID, Channel: domain.SMS, IsAllowed: c.class == bothChannels || c.class == smsOnly, UpdatedAt: c.RegisteredAt},
		{CustomerID: c.ID, Channel: domain.Email, IsAllowed: c.class == bothChannels || c.class == emailOnly, UpdatedAt: c.RegisteredAt},
	}
}

// Seed writes the demo customers. The same key gives the same people on every machine; only the dates
// move with the day of setup.
func Seed(ctx context.Context, tx pgx.Tx) error {
	s := &seeder{
		rnd: rand.New(rand.NewPCG(seedKey, seedKey)), //nolint:gosec // repeatable on purpose
		now: time.Now().Truncate(time.Second),
	}
	customers := s.assign()
	if err := s.writeCustomers(ctx, tx, customers); err != nil {
		return err
	}
	for _, c := range customers {
		s.addBehaviors(c)
	}
	return s.writeBehaviors(ctx, tx)
}

func pick[T any](rnd *rand.Rand, items []T) T { return items[rnd.IntN(len(items))] }

// assign decides who belongs to which audience.
func (s *seeder) assign() []seededCustomer {
	customers := make([]seededCustomer, seedCustomers)
	order := s.rnd.Perm(seedCustomers)
	var members [classCount][]int
	next := 0
	for class, size := range classSizes {
		members[class] = order[next : next+size]
		next += size
	}
	for i := range customers {
		customers[i].ID = domain.CustomerID(i + 1)
		customers[i].City = pick(s.rnd, domain.Cities)
	}
	mark := func(sizes [classCount]int, set func(*seededCustomer)) {
		for class, size := range sizes {
			chosen := slices.Clone(members[class])
			s.rnd.Shuffle(len(chosen), func(i, j int) { chosen[i], chosen[j] = chosen[j], chosen[i] })
			for _, i := range chosen[:size] {
				set(&customers[i])
			}
		}
	}
	for class := range classCount {
		for _, i := range members[class] {
			customers[i].class = class
		}
	}
	mark(abandoned, func(c *seededCustomer) { c.isAbandoned, c.City = true, domain.Cities[0] })
	mark(fullCart, func(c *seededCustomer) { c.hasFullCart = true })
	mark(appVisitor, func(c *seededCustomer) { c.usesApp = true })
	mark(purchaser, func(c *seededCustomer) { c.isPurchaser = true })
	return customers
}

func (s *seeder) addBehaviors(c seededCustomer) {
	hasRecentPurchase := c.isPurchaser && !c.isAbandoned && s.rnd.IntN(2) == 0
	if c.isPurchaser {
		when := pick(s.rnd, []ageRange{lastMonth, twoMonths})
		if hasRecentPurchase {
			when = recent
		}
		s.addProduct(c.ID, "purchase", when, s.price(100, 3000))
	}

	// In İstanbul a recent cart without a recent purchase would join the abandoned audience.
	cartAge := lastMonth
	if c.isAbandoned || hasRecentPurchase || c.City != domain.Cities[0] {
		cartAge = recent
	}
	switch {
	case c.hasFullCart:
		s.addProduct(c.ID, "cart_add", cartAge, s.price(600, 2000))
		s.addProduct(c.ID, "cart_add", cartAge, s.price(400, 1500))
	case c.isAbandoned || s.rnd.IntN(3) == 0:
		s.addProduct(c.ID, "cart_add", cartAge, s.price(50, 900))
	}

	if c.usesApp {
		s.add(c.ID, "visit", recent, map[string]any{"platform": pick(s.rnd, []string{"ios", "android"})})
	} else if s.rnd.IntN(2) == 0 {
		s.add(c.ID, "visit", recent, map[string]any{"platform": "web"})
	}

	for range 1 + s.rnd.IntN(3) {
		s.addProduct(c.ID, pick(s.rnd, []string{"cart_add", "purchase"}), longAgo, s.price(50, 3000))
	}
	s.add(c.ID, "visit", longAgo, map[string]any{"platform": pick(s.rnd, domain.Platforms)})
}

func (s *seeder) price(low, high int) float64 { return float64(low + s.rnd.IntN(high-low)) }

func (s *seeder) addProduct(customer domain.CustomerID, kind string, age ageRange, price float64) {
	s.add(customer, kind, age, map[string]any{
		"category": pick(s.rnd, domain.Categories), "brand": pick(s.rnd, domain.Brands), "price": price,
	})
}

func (s *seeder) add(customer domain.CustomerID, kind string, age ageRange, properties map[string]any) {
	daysAgo := age.from + s.rnd.IntN(age.to-age.from+1)
	at := s.now.Add(-time.Duration(daysAgo)*day + time.Duration(s.rnd.IntN(int(day/time.Second)))*time.Second)
	s.behaviors = append(s.behaviors, domain.Behavior{
		ID: int64(len(s.behaviors) + 1), CustomerID: customer, Type: kind, OccurredAt: at, Properties: properties,
	})
}

var (
	femaleNames = []string{"Ayşe", "Fatma", "Elif", "Zeynep", "Merve", "Büşra", "Esra", "İrem", "Şule", "Gökçe"}
	maleNames   = []string{"Mehmet", "Mustafa", "Ahmet", "Emre", "Can", "Burak", "Ömer", "Kerem", "Çağrı", "Uğur"}
	lastNames   = []string{
		"Yılmaz", "Kaya", "Demir", "Şahin", "Çelik", "Yıldız", "Öztürk", "Aydın", "Arslan", "Doğan", "Kılıç", "Işık",
	}
)

func (s *seeder) writeCustomers(ctx context.Context, tx pgx.Tx, customers []seededCustomer) error {
	rows := make([][]any, 0, len(customers))
	consents := make([][]any, 0, len(customers)*len(domain.Channels))
	for _, c := range customers {
		var names []string
		c.Gender, names = domain.Genders[0], femaleNames
		if s.rnd.IntN(2) == 0 {
			c.Gender, names = domain.Genders[1], maleNames
		}
		c.FirstName = pick(s.rnd, names)
		const nameless = 50 // one in fifty has no first name
		if c.ID%nameless == 0 {
			c.FirstName = ""
		}
		const youngest, ageSpread = 18, 52
		c.BirthDate = s.now.AddDate(-youngest-s.rnd.IntN(ageSpread), 0, -s.rnd.IntN(365))
		const oldestDays, newestDays = 2000, 400
		c.RegisteredAt = s.now.Add(-time.Duration(newestDays+s.rnd.IntN(oldestDays-newestDays)) * day)
		c.LastName = pick(s.rnd, lastNames)
		c.Email, c.Phone = fmt.Sprintf("musteri%d@example.com", c.ID), fmt.Sprintf("+90555%07d", c.ID)
		rows = append(rows, []any{
			c.ID, c.FirstName, c.LastName, c.Email, c.Phone, c.City, c.BirthDate, c.Gender, c.RegisteredAt,
		})
		for _, consent := range c.consents() {
			consents = append(consents, []any{consent.CustomerID, consent.Channel, consent.IsAllowed, consent.UpdatedAt})
		}
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"customers"}, []string{
		"id", "first_name", "last_name", "email", "phone", "city", "birth_date", "gender", "registered_at",
	}, pgx.CopyFromRows(rows)); err != nil {
		return fmt.Errorf("writing customers: %w", err)
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"customer_consents"},
		[]string{"customer_id", "channel", "allowed", "updated_at"}, pgx.CopyFromRows(consents)); err != nil {
		return fmt.Errorf("writing consents: %w", err)
	}
	return nil
}

func (s *seeder) writeBehaviors(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"customer_behaviors"},
		[]string{"id", "customer_id", "behavior_type", "occurred_at", "properties"},
		pgx.CopyFromSlice(len(s.behaviors), func(i int) ([]any, error) { return behaviorRow(s.behaviors[i]) }))
	if err != nil {
		return fmt.Errorf("writing behaviors: %w", err)
	}
	return nil
}

// behaviorRow is the only way to a behavior row: the catalog checks the properties first.
func behaviorRow(b domain.Behavior) ([]any, error) {
	if err := b.Check(); err != nil {
		return nil, err
	}
	properties, err := json.Marshal(b.Properties, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("encoding properties: %w", err)
	}
	return []any{b.ID, b.CustomerID, b.Type, b.OccurredAt, properties}, nil
}
