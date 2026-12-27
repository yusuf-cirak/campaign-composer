package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/domain"
)

// Names and operators of a rule become SQL only through these constants. Values are always parameters.
var (
	profileColumns = map[string]string{
		"city":                "c.city",
		"gender":              "c.gender",
		"age":                 "extract(year FROM age(%s::date, c.birth_date))",
		"registered_days_ago": "floor(extract(epoch FROM %s - c.registered_at) / 86400)",
	}
	eventColumns = map[string]string{
		"category": "b.properties->>'category'",
		"brand":    "b.properties->>'brand'",
		"platform": "b.properties->>'platform'",
		"price":    "(b.properties->>'price')::numeric",
	}
	operators = map[domain.Operator]string{
		domain.OpEq: "=", domain.OpNeq: "<>", domain.OpGt: ">", domain.OpGte: ">=", domain.OpLt: "<", domain.OpLte: "<=",
	}
)

type sqlArgs []any

func (a *sqlArgs) add(value any) string {
	*a = append(*a, value)
	return "$" + strconv.Itoa(len(*a))
}

// segment is the only translation of a rule into SQL. Counting, preparing and the check before each
// send use it, so they cannot disagree. The result continues "SELECT … FROM customers c". Events are
// read once and counted per condition. at fixes where the time windows begin; their end stays open.
// ids limits the search to some customers and is nil for everybody.
func segment(rule domain.Rule, at time.Time, ids []domain.CustomerID, args *sqlArgs) (string, error) {
	if err := rule.Validate(); err != nil {
		return "", fmt.Errorf("stored rule: %w", err)
	}
	b := segmentBuilder{args: args, at: at, start: at}
	groups := make([]string, 0, len(rule.All))
	for _, group := range rule.All {
		parts := make([]string, 0, len(group.Any))
		for _, condition := range group.Any {
			part, err := b.condition(condition)
			if err != nil {
				return "", err
			}
			parts = append(parts, part)
		}
		groups = append(groups, "("+strings.Join(parts, " OR ")+")")
	}
	where := groups
	limit := ""
	if ids != nil {
		list := args.add(ids)
		where = append(where, "c.id = ANY("+list+")")
		limit = " AND b.customer_id = ANY(" + list + ")"
	}
	if len(where) == 0 {
		where = []string{"true"} // everyone
	}
	join := ""
	if len(b.metrics) > 0 {
		join = "\nLEFT JOIN (SELECT b.customer_id, " + strings.Join(b.metrics, ", ") +
			"\n FROM customer_behaviors b WHERE b.behavior_type = ANY(" + args.add(b.types) + ")" +
			" AND b.occurred_at >= " + args.add(b.start) + limit + " GROUP BY b.customer_id) m ON m.customer_id = c.id"
	}
	return join + "\nWHERE " + strings.Join(where, " AND "), nil
}

type segmentBuilder struct {
	args    *sqlArgs
	at      time.Time
	start   time.Time // the earliest event any condition looks at
	types   []string
	metrics []string
}

func (b *segmentBuilder) condition(c domain.Condition) (string, error) {
	var test string
	var err error
	if c.Kind == domain.KindProfile {
		column, ok := profileColumns[c.Field]
		if !ok {
			return "", errors.New("profile field without a column")
		}
		if strings.Contains(column, "%s") {
			column = fmt.Sprintf(column, b.args.add(b.at)+"::timestamptz")
		}
		test, err = b.compare(column, c.Op, c.Value)
	} else {
		test, err = b.behavior(c)
	}
	if err != nil {
		return "", err
	}
	if c.Negate {
		return "NOT (" + test + ")", nil
	}
	return test, nil
}

// behavior adds one counted column. All filters look at the same row, that is at the same event.
func (b *segmentBuilder) behavior(c domain.Condition) (string, error) {
	const day = 24 * time.Hour
	start := b.at.Add(-time.Duration(c.WithinDays) * day)
	if start.Before(b.start) {
		b.start = start
	}
	filter := "b.behavior_type = " + b.args.add(c.Type) + " AND b.occurred_at >= " + b.args.add(start)
	for _, f := range c.Where {
		column, ok := eventColumns[f.Property]
		if !ok {
			return "", errors.New("property without a column")
		}
		test, err := b.compare(column, f.Op, f.Value)
		if err != nil {
			return "", err
		}
		filter += " AND " + test
	}
	measure := "count(*)"
	if c.Metric == domain.MetricSum {
		column, ok := eventColumns[c.Property]
		if !ok {
			return "", errors.New("property without a column")
		}
		measure = "sum(" + column + ")"
	}
	name := "m" + strconv.Itoa(len(b.metrics))
	b.metrics = append(b.metrics, measure+" FILTER (WHERE "+filter+") AS "+name)
	b.types = append(b.types, c.Type)
	return b.compare("coalesce(m."+name+", 0)", c.Op, c.Value)
}

func (b *segmentBuilder) compare(column string, op domain.Operator, v domain.Value) (string, error) {
	if op == domain.OpIn {
		return column + " = ANY(" + b.args.add(v.List) + "::text[])", nil
	}
	symbol, ok := operators[op]
	if !ok {
		return "", errors.New("operator without a symbol")
	}
	if v.Number != nil {
		return column + " " + symbol + " " + b.args.add(*v.Number) + "::float8::numeric", nil
	}
	return column + " " + symbol + " " + b.args.add(*v.Text) + "::text", nil
}

// openBlock finds the reason why the current address of customer c is closed for channel k.channel.
// An address that has changed since is open again.
const openBlock = `LEFT JOIN LATERAL (
	SELECT a.reason FROM address_blocks a
	WHERE a.customer_id = c.id AND a.channel = k.channel AND a.blocked_at IS NOT NULL AND a.lifted_at IS NULL
	  AND a.address_hash = sha256(convert_to(CASE k.channel WHEN 'sms' THEN c.phone ELSE c.email END, 'UTF8'))
	ORDER BY a.blocked_at DESC LIMIT 1) blocked ON true`

// audience lists the matching people once per channel they allow, with the reason of a closed address.
// The statement that uses it continues from there.
func audience(matching string) string {
	return `WITH c AS (SELECT c.id, c.phone, c.email FROM customers c` + matching + `),
people AS (
	SELECT c.id, k.channel, coalesce(blocked.reason, '') AS reason
	FROM c JOIN customer_consents k ON k.customer_id = c.id AND k.allowed ` + openBlock + `)`
}

// isReached picks the rows of people that get a message.
func isReached(selected []domain.Channel, includeBlocked bool, args *sqlArgs) string {
	return "channel = ANY(" + args.add(selected) + "::text[]) AND (reason = '' OR " + args.add(includeBlocked) + "::boolean)"
}

// CountAudience counts the people each channel would reach now.
func (db *DB) CountAudience(
	ctx context.Context, rule domain.Rule, selected []domain.Channel, includeBlocked bool,
) (domain.RecipientCounts, error) {
	return countAudience(ctx, db.pool, rule, selected, includeBlocked, time.Now())
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func countAudience(
	ctx context.Context, q querier, rule domain.Rule, selected []domain.Channel, includeBlocked bool, at time.Time,
) (domain.RecipientCounts, error) {
	var args sqlArgs
	matching, err := segment(rule, at, nil, &args)
	if err != nil {
		return domain.RecipientCounts{}, err
	}
	sql := audience(matching) + `
SELECT coalesce(channel, ''), coalesce(reason, ''), count(*),
	count(DISTINCT id) FILTER (WHERE ` + isReached(selected, includeBlocked, &args) + `)
FROM people GROUP BY GROUPING SETS ((channel, reason), ()) ORDER BY 1, 2`
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return domain.RecipientCounts{}, fmt.Errorf("counting audience: %w", err)
	}
	counts := domain.RecipientCounts{Channels: map[domain.Channel]domain.ChannelCount{}}
	for _, channel := range domain.Channels {
		counts.Channels[channel] = domain.ChannelCount{Blocked: []domain.BlockedCount{}}
	}
	var (
		channel        domain.Channel
		reason         domain.BlockReason
		people, unique int64
	)
	_, err = pgx.ForEachRow(rows, []any{&channel, &reason, &people, &unique}, func() error {
		if channel == "" { // the total row
			counts.Unique = unique
			return nil
		}
		count := counts.Channels[channel]
		if reason != "" {
			count.Blocked = append(count.Blocked, domain.BlockedCount{Reason: reason, Count: people})
		}
		if reason == "" || includeBlocked {
			count.Recipients += people
		}
		counts.Channels[channel] = count
		return nil
	})
	if err != nil {
		return domain.RecipientCounts{}, fmt.Errorf("counting audience: %w", err)
	}
	return counts, nil
}
