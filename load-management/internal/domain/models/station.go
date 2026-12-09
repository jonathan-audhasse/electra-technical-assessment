package models

import "fmt"

// Station is the aggregate root: one charging site, its hardware and its live sessions.
type Station struct {
	ID             string    `json:"id"`
	GridCapacityKW int       `json:"grid_capacity_kw"`
	Chargers       []Charger `json:"chargers"`
}

// Validate checks the station configuration: its own id and grid capacity,
// each charger (see Charger.Validate), then that charger and connector ids are
// unique across the station.
func (s Station) Validate() error {
	if s.ID == "" {
		return fmt.Errorf("station: %w", ErrInvalidID)
	}
	if !ValidPower(s.GridCapacityKW) {
		return fmt.Errorf("station grid capacity: %w: got %d kW", ErrNegativePower, s.GridCapacityKW)
	}

	chargerIDs, connectorIDs := map[string]bool{}, map[string]bool{}
	for i, ch := range s.Chargers {
		if err := ch.Validate(); err != nil {
			return fmt.Errorf("charger %s: %w", label(i, ch.ID), err)
		}
		if chargerIDs[ch.ID] {
			return fmt.Errorf("%w: %q", ErrDuplicateCharger, ch.ID)
		}
		chargerIDs[ch.ID] = true

		for _, c := range ch.Connectors {
			if connectorIDs[c.ID] {
				return fmt.Errorf("%w: %q", ErrDuplicateConnector, c.ID)
			}
			connectorIDs[c.ID] = true
		}
	}
	return nil
}

// FindConnector returns a connector and its charger, or ErrConnectorNotFound.
func (s *Station) FindConnector(id string) (*Charger, *Connector, error) {
	for i := range s.Chargers {
		for j := range s.Chargers[i].Connectors {
			if s.Chargers[i].Connectors[j].ID == id {
				return &s.Chargers[i], &s.Chargers[i].Connectors[j], nil
			}
		}
	}
	return nil, nil, fmt.Errorf("%w: %q", ErrConnectorNotFound, id)
}

// Clone returns a deep copy, so a stored station is never shared with callers.
func (s Station) Clone() Station {
	out := s
	out.Chargers = make([]Charger, len(s.Chargers))
	for i, ch := range s.Chargers {
		out.Chargers[i] = ch.clone()
	}
	return out
}

// InitialState returns a copy of the station as it starts operating: every
// charger and connector available, no session, and a connector without a
// limit of its own (0 kW) limited by its charger.
func (s Station) InitialState() Station {
	out := s.Clone()
	for i := range out.Chargers {
		ch := &out.Chargers[i]
		ch.Available = true
		for j := range ch.Connectors {
			c := &ch.Connectors[j]
			c.Available, c.Session = true, nil
			if c.MaxPowerKW == 0 {
				c.MaxPowerKW = ch.MaxPowerKW
			}
		}
	}
	return out
}

// label names an item in an error message: its id, or its position (from 1)
// in the configuration when the id is missing.
func label(index int, id string) string {
	if id == "" {
		return fmt.Sprintf("#%d", index+1)
	}
	return fmt.Sprintf("%q", id)
}

// ValidPower is true for a non-negative power in kW.
func ValidPower(kw int) bool {
	return kw >= 0
}
