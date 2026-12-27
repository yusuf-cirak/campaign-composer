package domain

import (
	"strings"
	"testing"
)

func TestRule_ValidateRejectsWhatSQLCannotExpress(t *testing.T) {
	city := Condition{Kind: KindProfile, Field: "city", Op: OpEq, Value: Text("İstanbul")}
	carts := Condition{Kind: KindBehavior, Type: "cart_add", WithinDays: 30, Metric: MetricCount, Op: OpGte, Value: Number(1)}
	change := func(c Condition, edit func(*Condition)) Rule {
		edit(&c)
		return Rule{All: []Group{{Any: []Condition{c}}}}
	}
	same := func(*Condition) {}
	for name, rule := range map[string]Rule{
		"profile":  change(city, same),
		"behavior": change(carts, same),
		"sum": change(carts, func(c *Condition) {
			c.Metric, c.Property, c.Value = MetricSum, "price", Number(1000)
		}),
		"everyone": {Everyone: true},
	} {
		if err := rule.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	tooManyGroups := Rule{}
	for range MaxGroups + 1 {
		tooManyGroups.All = append(tooManyGroups.All, Group{Any: []Condition{city}})
	}
	tooManyConditions := Group{}
	for range MaxConditions + 1 {
		tooManyConditions.Any = append(tooManyConditions.Any, city)
	}
	for name, rule := range map[string]Rule{
		"empty rule":               {},
		"empty group":              {All: []Group{{}}},
		"everyone with conditions": {Everyone: true, All: []Group{{Any: []Condition{city}}}},
		"too many groups":          tooManyGroups,
		"too many conditions":      {All: []Group{tooManyConditions}},
		"unknown kind":             change(city, func(c *Condition) { c.Kind = "sql" }),
		"unknown field":            change(city, func(c *Condition) { c.Field = "phone" }),
		"unknown behavior":         change(carts, func(c *Condition) { c.Type = "login" }),
		"unknown property": change(carts, func(c *Condition) {
			c.Where = []Filter{{Property: "size", Op: OpEq, Value: Text("M")}}
		}),
		"unknown metric":        change(carts, func(c *Condition) { c.Metric = "avg" }),
		"sum of a text":         change(carts, func(c *Condition) { c.Metric, c.Property = MetricSum, "category" }),
		"number for a text":     change(city, func(c *Condition) { c.Value = Number(34) }),
		"text for a number":     change(carts, func(c *Condition) { c.Value = Text("1") }),
		"missing value":         change(city, func(c *Condition) { c.Value = Value{} }),
		"greater than a city":   change(city, func(c *Condition) { c.Op = OpGt }),
		"unknown operator":      change(city, func(c *Condition) { c.Op = "like" }),
		"no window":             change(carts, func(c *Condition) { c.WithinDays = 0 }),
		"window too long":       change(carts, func(c *Condition) { c.WithinDays = MaxWithinDays + 1 }),
		"negative count":        change(carts, func(c *Condition) { c.Value = Number(-1) }),
		"very long text":        change(city, func(c *Condition) { c.Value = Text(strings.Repeat("x", 10_000)) }),
		"profile with a window": change(city, func(c *Condition) { c.WithinDays = 30 }),
		"behavior with a field": change(carts, func(c *Condition) { c.Field = "city" }),
	} {
		if err := rule.Validate(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestRule_UnknownValuesBecomeUnsupported(t *testing.T) {
	city := func(name string) Group {
		return Group{Any: []Condition{{Kind: KindProfile, Field: "city", Op: OpEq, Value: Text(name)}}}
	}
	rule, unknown := Rule{All: []Group{city("İstanbul"), city("Atlantis")}}.WithoutUnknownValues()
	if len(rule.All) != 1 || len(unknown) != 1 || !strings.Contains(unknown[0], "Atlantis") {
		t.Errorf("rule %+v, unknown %v", rule, unknown)
	}
}
