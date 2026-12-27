package domain

import (
	"fmt"
	"slices"
	"time"
)

// Customer is somebody a campaign may reach. Only the seed writes customers.
type Customer struct {
	ID           CustomerID
	FirstName    string // may be empty
	LastName     string
	Email        string
	Phone        string
	City         string
	BirthDate    time.Time
	Gender       string
	RegisteredAt time.Time
}

// Behavior is one thing a customer did. Only the seed writes behaviors.
type Behavior struct {
	ID         int64
	CustomerID CustomerID
	Type       string
	OccurredAt time.Time
	Properties map[string]any
}

// Check guards writes: the database stores properties as JSON and cannot check their types.
func (b Behavior) Check() error {
	known, ok := findBehaviorType(b.Type)
	if !ok {
		return fmt.Errorf("unknown behavior %q", b.Type)
	}
	if len(b.Properties) != len(known.Properties) {
		return fmt.Errorf("behavior %q needs exactly %d properties", b.Type, len(known.Properties))
	}
	for _, p := range known.Properties {
		value, ok := b.Properties[p.Name]
		if !ok {
			return fmt.Errorf("behavior %q lacks property %q", b.Type, p.Name)
		}
		switch v := value.(type) {
		case string:
			if p.Type != TextValue || (len(p.Values) > 0 && !slices.Contains(p.Values, v)) {
				return fmt.Errorf("behavior %q: wrong value for %q", b.Type, p.Name)
			}
		case float64:
			if p.Type != NumberValue {
				return fmt.Errorf("behavior %q: %q must be text", b.Type, p.Name)
			}
		default:
			return fmt.Errorf("behavior %q: unsupported type for %q", b.Type, p.Name)
		}
	}
	return nil
}
