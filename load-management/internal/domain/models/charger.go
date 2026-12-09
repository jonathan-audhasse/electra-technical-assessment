package models

import "fmt"

// Charger is an EVSE. Its MaxPowerKW is shared by all its connectors.
type Charger struct {
	ID         string      `json:"id"`
	MaxPowerKW int         `json:"max_power_kw"`
	Available  bool        `json:"available"`
	Connectors []Connector `json:"connectors"`
}

// Validate checks the charger's id and power, then each of its connectors.
// Uniqueness of ids across the station is checked by Station.Validate.
func (ch Charger) Validate() error {
	if ch.ID == "" {
		return ErrInvalidID
	}
	if !ValidPower(ch.MaxPowerKW) {
		return fmt.Errorf("%w: got %d kW", ErrNegativePower, ch.MaxPowerKW)
	}
	for j, c := range ch.Connectors {
		if err := c.Validate(); err != nil {
			return fmt.Errorf("connector %s: %w", label(j, c.ID), err)
		}
	}
	return nil
}

// clone returns a deep copy of the charger and its connectors.
func (ch Charger) clone() Charger {
	out := ch
	out.Connectors = make([]Connector, len(ch.Connectors))
	for i, c := range ch.Connectors {
		out.Connectors[i] = c.clone()
	}
	return out
}
