package domain

import (
	"fmt"
	"slices"
)

// ValueType is the type a catalog property holds.
type ValueType string

const (
	TextValue   ValueType = "text"
	NumberValue ValueType = "number"
)

// Property describes one field a rule may use. Values is empty when any value is accepted.
type Property struct {
	Name   string
	Type   ValueType
	Values []string
}

// Behavior describes one kind of event and the properties it always carries.
type Behavior struct {
	Type       string
	Properties []Property
}

// Known values. The seed writes only these, so an unknown one can never match anybody.
var (
	Cities = []string{
		"İstanbul", "Ankara", "İzmir", "Bursa", "Antalya", "Adana", "Konya", "Gaziantep", "Kayseri", "Trabzon",
	}
	Genders    = []string{"female", "male"}
	Categories = []string{"ayakkabı", "elbise", "çanta", "elektronik", "kozmetik", "spor", "ev", "kitap"}
	Brands     = []string{"Adım", "Lale", "Volta", "Doruk", "Mercan"}
	Platforms  = []string{"web", "ios", "android"}
)

// ProfileFields and Behaviors are the whole catalog. Prompt, validation and seed all read it.
var (
	ProfileFields = []Property{
		{Name: "city", Type: TextValue, Values: Cities},
		{Name: "age", Type: NumberValue},
		{Name: "gender", Type: TextValue, Values: Genders},
		{Name: "registered_days_ago", Type: NumberValue},
	}
	productProperties = []Property{
		{Name: "category", Type: TextValue, Values: Categories},
		{Name: "brand", Type: TextValue},
		{Name: "price", Type: NumberValue},
	}
	Behaviors = []Behavior{
		{Type: "cart_add", Properties: productProperties},
		{Type: "purchase", Properties: productProperties},
		{Type: "visit", Properties: []Property{{Name: "platform", Type: TextValue, Values: Platforms}}},
	}
)

func findProperty(properties []Property, name string) (Property, bool) {
	i := slices.IndexFunc(properties, func(p Property) bool { return p.Name == name })
	if i < 0 {
		return Property{}, false
	}
	return properties[i], true
}

func findBehavior(name string) (Behavior, bool) {
	i := slices.IndexFunc(Behaviors, func(b Behavior) bool { return b.Type == name })
	if i < 0 {
		return Behavior{}, false
	}
	return Behaviors[i], true
}

// CheckBehavior guards writes: the database stores properties as JSON and cannot check their types.
func CheckBehavior(behaviorType string, properties map[string]any) error {
	behavior, ok := findBehavior(behaviorType)
	if !ok {
		return fmt.Errorf("unknown behavior %q", behaviorType)
	}
	if len(properties) != len(behavior.Properties) {
		return fmt.Errorf("behavior %q needs exactly %d properties", behaviorType, len(behavior.Properties))
	}
	for _, p := range behavior.Properties {
		value, ok := properties[p.Name]
		if !ok {
			return fmt.Errorf("behavior %q lacks property %q", behaviorType, p.Name)
		}
		switch v := value.(type) {
		case string:
			if p.Type != TextValue || (len(p.Values) > 0 && !slices.Contains(p.Values, v)) {
				return fmt.Errorf("behavior %q: wrong value for %q", behaviorType, p.Name)
			}
		case float64:
			if p.Type != NumberValue {
				return fmt.Errorf("behavior %q: %q must be text", behaviorType, p.Name)
			}
		default:
			return fmt.Errorf("behavior %q: unsupported type for %q", behaviorType, p.Name)
		}
	}
	return nil
}
