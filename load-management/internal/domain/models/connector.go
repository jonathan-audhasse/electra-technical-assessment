package models

import "fmt"

// Connector is a physical plug. It holds at most one session.
type Connector struct {
	ID         string   `json:"id"`
	MaxPowerKW int      `json:"max_power_kw"`
	Available  bool     `json:"available"`
	Session    *Session `json:"session,omitempty"`
}

// Validate checks the connector's id and power.
// Uniqueness of ids across the station is checked by Station.Validate.
func (c Connector) Validate() error {
	if c.ID == "" {
		return ErrInvalidID
	}
	if !ValidPower(c.MaxPowerKW) {
		return fmt.Errorf("%w: got %d kW", ErrNegativePower, c.MaxPowerKW)
	}
	return nil
}

// clone returns a deep copy of the connector and its session.
func (c Connector) clone() Connector {
	out := c
	if c.Session != nil {
		out.Session = c.Session.clone()
	}
	return out
}
