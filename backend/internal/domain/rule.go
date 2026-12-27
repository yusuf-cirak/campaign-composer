package domain

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

const (
	MaxGroups     = 10
	MaxConditions = 10
	MaxWithinDays = 365
	maxListValues = 50
	maxTextValue  = 100
)

const (
	KindProfile  = "profile"
	KindBehavior = "behavior"
	MetricCount  = "count"
	MetricSum    = "sum"
)

// Operator is one of the fixed comparison names the AI may use.
type Operator string

const (
	OpEq  Operator = "eq"
	OpNeq Operator = "neq"
	OpGt  Operator = "gt"
	OpGte Operator = "gte"
	OpLt  Operator = "lt"
	OpLte Operator = "lte"
	OpIn  Operator = "in"
)

// Operators lists every operator for the prompt and the output schema.
var Operators = []Operator{OpEq, OpNeq, OpGt, OpGte, OpLt, OpLte, OpIn}

// Value is a text, a number or a list of texts. Exactly one is set.
type Value struct {
	Text   *string
	Number *float64
	List   []string
}

func Text(s string) Value        { return Value{Text: &s} }
func Number(n float64) Value     { return Value{Number: &n} }
func List(items ...string) Value { return Value{List: items} }

func (v Value) MarshalJSONTo(enc *jsontext.Encoder) error {
	switch {
	case v.Text != nil:
		return json.MarshalEncode(enc, *v.Text)
	case v.Number != nil:
		return json.MarshalEncode(enc, *v.Number)
	default:
		return json.MarshalEncode(enc, v.List)
	}
}

func (v *Value) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	*v = Value{}
	switch dec.PeekKind() {
	case '"':
		return json.UnmarshalDecode(dec, &v.Text)
	case '0':
		return json.UnmarshalDecode(dec, &v.Number)
	case '[':
		return json.UnmarshalDecode(dec, &v.List)
	default:
		return errors.New("value must be a text, a number or a list of texts")
	}
}

// Filter restricts which events a behavior condition looks at.
type Filter struct {
	Property string   `json:"property"`
	Op       Operator `json:"op"`
	Value    Value    `json:"value"`
}

// Condition is one test about a customer's profile or behavior.
type Condition struct {
	Kind       string   `json:"kind"`
	Field      string   `json:"field,omitzero"`
	Type       string   `json:"type,omitzero"`
	WithinDays int      `json:"within_days,omitzero"`
	Where      []Filter `json:"where,omitzero"`
	Metric     string   `json:"metric,omitzero"`
	Property   string   `json:"property,omitzero"`
	Op         Operator `json:"op"`
	Value      Value    `json:"value"`
	Negate     bool     `json:"negate"`
}

// Group matches when any of its conditions matches.
type Group struct {
	Any []Condition `json:"any"`
}

// Rule selects customers. All groups must match. Everyone is the only way to write a rule without
// conditions, so an empty answer from the AI can never reach every customer by accident.
type Rule struct {
	Everyone bool    `json:"everyone,omitzero"`
	All      []Group `json:"all"`
}

// Validate checks the rule against the catalog. The messages go back to the AI in the single
// correction call, so they name positions and catalog terms, never the offending value.
func (r Rule) Validate() error {
	if r.Everyone {
		if len(r.All) > 0 {
			return errors.New("everyone cannot be combined with conditions")
		}
		return nil
	}
	if len(r.All) == 0 {
		return errors.New("the rule has no conditions")
	}
	if len(r.All) > MaxGroups {
		return fmt.Errorf("the rule has more than %d groups", MaxGroups)
	}
	for g, group := range r.All {
		if len(group.Any) == 0 || len(group.Any) > MaxConditions {
			return fmt.Errorf("all[%d]: a group needs 1 to %d conditions", g, MaxConditions)
		}
		for c, condition := range group.Any {
			if err := condition.validate(); err != nil {
				return fmt.Errorf("all[%d].any[%d]: %w", g, c, err)
			}
		}
	}
	return nil
}

func (c Condition) validate() error {
	switch c.Kind {
	case KindProfile:
		if c.Type != "" || c.Metric != "" || c.Property != "" || c.WithinDays != 0 || len(c.Where) > 0 {
			return errors.New("a profile condition takes only field, op, value and negate")
		}
		property, ok := findProperty(ProfileFields, c.Field)
		if !ok {
			return errors.New("unknown profile field")
		}
		return checkComparison(property, c.Op, c.Value)
	case KindBehavior:
		return c.validateBehavior()
	default:
		return errors.New("kind must be profile or behavior")
	}
}

func (c Condition) validateBehavior() error {
	if c.Field != "" {
		return errors.New("a behavior condition has no field")
	}
	behavior, ok := findBehaviorType(c.Type)
	if !ok {
		return errors.New("unknown behavior type")
	}
	if c.WithinDays < 1 || c.WithinDays > MaxWithinDays {
		return fmt.Errorf("within_days must be between 1 and %d", MaxWithinDays)
	}
	if len(c.Where) > MaxConditions {
		return fmt.Errorf("where has more than %d filters", MaxConditions)
	}
	for i, filter := range c.Where {
		property, ok := findProperty(behavior.Properties, filter.Property)
		if !ok {
			return fmt.Errorf("where[%d]: unknown property", i)
		}
		if err := checkComparison(property, filter.Op, filter.Value); err != nil {
			return fmt.Errorf("where[%d]: %w", i, err)
		}
	}
	switch c.Metric {
	case MetricCount:
		if c.Property != "" {
			return errors.New("count takes no property")
		}
	case MetricSum:
		property, ok := findProperty(behavior.Properties, c.Property)
		if !ok || property.Type != NumberValue {
			return errors.New("sum needs a numeric property")
		}
	default:
		return errors.New("metric must be count or sum")
	}
	return checkComparison(Property{Type: NumberValue}, c.Op, c.Value)
}

func checkComparison(p Property, op Operator, v Value) error {
	if p.Type == NumberValue {
		if v.Number == nil {
			return errors.New("value must be a number")
		}
		const limit = 1e12
		// No catalog number can be negative, and "count >= -1" would quietly select everybody.
		if math.IsNaN(*v.Number) || *v.Number < 0 || *v.Number > limit {
			return errors.New("value is out of range")
		}
		if op == OpIn || !slices.Contains(Operators, op) {
			return errors.New("operator does not fit a number")
		}
		return nil
	}
	switch op {
	case OpEq, OpNeq:
		if v.Text == nil || !fitsText(*v.Text) {
			return errors.New("value must be a short text")
		}
	case OpIn:
		if len(v.List) == 0 || len(v.List) > maxListValues || !allFit(v.List) {
			return fmt.Errorf("value must be a list of 1 to %d short texts", maxListValues)
		}
	default:
		return errors.New("operator does not fit a text")
	}
	return nil
}

func fitsText(s string) bool {
	return strings.TrimSpace(s) != "" && len(s) <= maxTextValue && !strings.ContainsRune(s, 0)
}

func allFit(items []string) bool {
	return !slices.ContainsFunc(items, func(s string) bool { return !fitsText(s) })
}

// WithoutUnknownValues removes conditions that name a value outside the known lists, such as a city
// we have no customers in, and returns them as unsupported conditions for the marketer to approve.
func (r Rule) WithoutUnknownValues() (Rule, []string) {
	var unsupported []string
	cleaned := Rule{Everyone: r.Everyone, All: make([]Group, 0, len(r.All))}
	for _, group := range r.All {
		kept := make([]Condition, 0, len(group.Any))
		for _, condition := range group.Any {
			if condition.hasUnknownValue() {
				unsupported = append(unsupported, condition.describe())
				continue
			}
			kept = append(kept, condition)
		}
		if len(kept) > 0 {
			cleaned.All = append(cleaned.All, Group{Any: kept})
		}
	}
	return cleaned, unsupported
}

func (c Condition) hasUnknownValue() bool {
	if c.Kind == KindProfile {
		property, _ := findProperty(ProfileFields, c.Field)
		return isUnknown(property, c.Value)
	}
	behavior, _ := findBehaviorType(c.Type)
	return slices.ContainsFunc(c.Where, func(f Filter) bool {
		property, _ := findProperty(behavior.Properties, f.Property)
		return isUnknown(property, f.Value)
	})
}

func isUnknown(p Property, v Value) bool {
	if len(p.Values) == 0 {
		return false
	}
	if v.Text != nil {
		return !slices.Contains(p.Values, *v.Text)
	}
	return slices.ContainsFunc(v.List, func(s string) bool { return !slices.Contains(p.Values, s) })
}

// Describe writes the rule as one Turkish sentence. The AI never writes this text.
func (r Rule) Describe() string {
	if r.Everyone {
		return "Bütün müşteriler."
	}
	groups := make([]string, 0, len(r.All))
	for _, group := range r.All {
		parts := make([]string, 0, len(group.Any))
		for _, condition := range group.Any {
			parts = append(parts, condition.describe())
		}
		text := joinTurkish(parts, "veya")
		if len(parts) > 1 && len(r.All) > 1 {
			text = "(" + text + ")"
		}
		groups = append(groups, text)
	}
	return upperFirst(joinTurkish(groups, "ve")) + " müşteriler."
}

func upperFirst(s string) string {
	first, size := []rune(s)[0], len(string([]rune(s)[0]))
	if first == 'i' {
		return "İ" + s[size:]
	}
	return strings.ToUpper(string(first)) + s[size:]
}

func joinTurkish(parts []string, last string) string {
	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " " + last + " " + parts[len(parts)-1]
}

var opposite = map[Operator]Operator{
	OpEq: OpNeq, OpNeq: OpEq, OpGt: OpLte, OpLte: OpGt, OpGte: OpLt, OpLt: OpGte,
}

var valueNames = map[string]string{"female": "kadın", "male": "erkek", "ios": "iOS", "android": "Android"}

func nameOf(value string) string {
	if name, ok := valueNames[value]; ok {
		return name
	}
	return value
}

func (c Condition) describe() string {
	op, isNegated := c.Op, c.Negate
	if reversed, ok := opposite[op]; ok && isNegated {
		op, isNegated = reversed, false
	}
	if c.Kind == KindProfile {
		return describeProfile(c.Field, op, c.Value, isNegated)
	}
	return c.describeBehavior(op)
}

func describeProfile(field string, op Operator, v Value, isNegated bool) string {
	subject := map[string]string{
		"city": "şehri", "gender": "cinsiyeti", "age": "yaşı", "registered_days_ago": "kayıt süresi",
	}[field]
	unit := ""
	if field == "registered_days_ago" {
		unit = " gün"
	}
	ending := "olan"
	if op == OpNeq || isNegated {
		ending = "olmayan"
	}
	return subject + " " + describeValue(op, v, unit) + " " + ending
}

func describeValue(op Operator, v Value, unit string) string {
	switch {
	case v.Text != nil:
		return nameOf(*v.Text)
	case v.Number != nil:
		return comparison(op, formatNumber(*v.Number)+unit)
	default:
		names := make([]string, 0, len(v.List))
		for _, item := range v.List {
			names = append(names, nameOf(item))
		}
		return joinTurkish(names, "veya")
	}
}

func comparison(op Operator, amount string) string {
	switch op {
	case OpGt:
		return amount + " üzerinde"
	case OpGte:
		return "en az " + amount
	case OpLt:
		return amount + " altında"
	case OpLte:
		return "en fazla " + amount
	default:
		return amount
	}
}

func formatNumber(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

func (c Condition) describeBehavior(op Operator) string {
	verbs := map[string][2]string{
		"cart_add": {"sepetine ürün ekleyen", "sepetine ürün eklemeyen"},
		"purchase": {"satın alma yapan", "satın alma yapmayan"},
		"visit":    {"ziyaret eden", "ziyaret etmeyen"},
	}[c.Type]
	window := fmt.Sprintf("son %d günde ", c.WithinDays)
	filters := c.describeFilters()
	if c.Metric == MetricSum {
		what := map[string]string{"cart_add": "sepete eklediği", "purchase": "satın aldığı"}[c.Type]
		ending := "olan"
		if op == OpNeq {
			ending = "olmayan"
		}
		return window + filters + what + " ürünlerin toplamı " + comparison(op, formatNumber(*c.Value.Number)+" TL") + " " + ending
	}
	count := *c.Value.Number
	isNever := (count == 0 && (op == OpEq || op == OpLte)) || (count == 1 && op == OpLt)
	isAny := (count == 0 && (op == OpNeq || op == OpGt)) || (count == 1 && op == OpGte)
	switch {
	case isNever:
		return window + filters + "hiç " + verbs[1]
	case isAny:
		return window + filters + "en az 1 kez " + verbs[0]
	case op == OpNeq:
		return window + filters + verbs[0] + " ama sayısı " + formatNumber(count) + " olmayan"
	default:
		return window + filters + comparison(op, formatNumber(count)+" kez") + " " + verbs[0]
	}
}

func (c Condition) describeFilters() string {
	if len(c.Where) == 0 {
		return ""
	}
	names := map[string]string{"category": "kategori", "brand": "marka", "price": "fiyat", "platform": "platform"}
	parts := make([]string, 0, len(c.Where))
	for _, filter := range c.Where {
		unit, exclusion := "", ""
		if filter.Property == "price" {
			unit = " TL"
		}
		if filter.Op == OpNeq {
			exclusion = " dışında"
		}
		parts = append(parts, names[filter.Property]+" "+describeValue(filter.Op, filter.Value, unit)+exclusion)
	}
	return "(" + strings.Join(parts, ", ") + ") "
}
