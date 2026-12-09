package models

import "fmt"

// Session is a vehicle plugged into a connector. Powers are whole kW.
//
// RequestedPowerKW is the effective demand reported by the charger: it already
// includes the vehicle limit and follows its charging curve (taper).
// AllocatedPowerKW is the target computed by the load management.
type Session struct {
	ID               string `json:"id"`
	RequestedPowerKW int    `json:"requested_power_kw"`
	AllocatedPowerKW int    `json:"allocated_power_kw"`
}

// Validate checks the session as a charger reports it: an id and a
// non-negative requested power.
func (s Session) Validate() error {
	if s.ID == "" {
		return fmt.Errorf("session: %w", ErrInvalidID)
	}
	if !ValidPower(s.RequestedPowerKW) {
		return fmt.Errorf("session requested power: %w: got %d kW", ErrNegativePower, s.RequestedPowerKW)
	}
	return nil
}

// clone returns a copy of the session. Session has no reference field, so a
// value copy is a deep copy; the method keeps every model cloning itself.
func (s Session) clone() *Session {
	return &s
}
