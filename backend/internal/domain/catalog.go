package domain

import "slices"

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

// BehaviorType describes one kind of behavior and the properties it always carries.
type BehaviorType struct {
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

// ProfileFields and BehaviorTypes are the whole catalog. Prompt, validation and seed all read it.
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
	BehaviorTypes = []BehaviorType{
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

func findBehaviorType(name string) (BehaviorType, bool) {
	i := slices.IndexFunc(BehaviorTypes, func(b BehaviorType) bool { return b.Type == name })
	if i < 0 {
		return BehaviorType{}, false
	}
	return BehaviorTypes[i], true
}
