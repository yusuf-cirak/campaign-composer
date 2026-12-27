package domain

import "fmt"

// Channel is the way a message travels.
type Channel string

const (
	SMS   Channel = "sms"
	Email Channel = "email"
)

// Channels lists every channel in the order used for locks and screens.
var Channels = [...]Channel{SMS, Email}

func ParseChannel(s string) (Channel, error) {
	switch c := Channel(s); c {
	case SMS, Email:
		return c, nil
	default:
		return "", fmt.Errorf("unknown channel: %w", ErrInvalidRequest)
	}
}
