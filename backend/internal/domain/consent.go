package domain

import "time"

// ConsentChange is a consent the toggler turned around. UpdatedAt tells whether somebody else, such as
// a STOP message, has written the consent since.
type ConsentChange struct {
	CustomerID CustomerID `json:"customer_id"`
	Channel    Channel    `json:"channel"`
	UpdatedAt  time.Time  `json:"updated_at"`
}
