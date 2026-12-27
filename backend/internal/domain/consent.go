package domain

import "time"

// Consent tells whether a customer accepts messages on a channel. Without a row there is no consent.
type Consent struct {
	CustomerID CustomerID
	Channel    Channel
	IsAllowed  bool
	UpdatedAt  time.Time
}

// ConsentChange is a consent the toggler turned around. UpdatedAt tells whether somebody else, such as
// a STOP message, has written the consent since.
type ConsentChange struct {
	CustomerID CustomerID `json:"customer_id"`
	Channel    Channel    `json:"channel"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// Change is what a later job needs to turn the consent back.
func (c Consent) Change() ConsentChange {
	return ConsentChange{CustomerID: c.CustomerID, Channel: c.Channel, UpdatedAt: c.UpdatedAt}
}
