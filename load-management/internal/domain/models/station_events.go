package models

import "fmt"

// The methods below apply the charger events to the station. They hold the
// business rules of a connector and its session; the allocation itself is done
// by the services.Allocator, then written back with ApplyAllocation.

// StartSession plugs a session into a connector. It returns created = false when
// the connector already holds this very session: the charger sent the event
// twice (a retry), so only the requested power is refreshed.
//
// The session is checked first (see Session.Validate), then the connector: it
// must exist (ErrConnectorNotFound), be available with its charger
// (ErrConnectorUnavailable) and hold no other session (ErrConnectorOccupied).
// A new session starts at 0 kW until the next allocation.
func (s *Station) StartSession(connectorID string, session Session) (created bool, err error) {
	if err := session.Validate(); err != nil {
		return false, err
	}
	ch, c, err := s.FindConnector(connectorID)
	if err != nil {
		return false, err
	}

	switch {
	case !ch.Available || !c.Available:
		return false, fmt.Errorf("%w: %q", ErrConnectorUnavailable, connectorID)
	case c.Session != nil && c.Session.ID != session.ID:
		return false, fmt.Errorf("%w: %q", ErrConnectorOccupied, connectorID)
	case c.Session != nil:
		c.Session.RequestedPowerKW = session.RequestedPowerKW
		return false, nil
	}

	session.AllocatedPowerKW = 0
	c.Session = &session
	return true, nil
}

// UpdateDemand changes the power the session of a connector asks for (its
// charging curve, e.g. a taper near full battery). It fails with
// ErrNegativePower, ErrConnectorNotFound or ErrNoActiveSession.
func (s *Station) UpdateDemand(connectorID string, requestedKW int) error {
	if !ValidPower(requestedKW) {
		return fmt.Errorf("requested power: %w: got %d kW", ErrNegativePower, requestedKW)
	}
	_, c, err := s.FindConnector(connectorID)
	if err != nil {
		return err
	}
	if c.Session == nil {
		return fmt.Errorf("%w: %q", ErrNoActiveSession, connectorID)
	}

	c.Session.RequestedPowerKW = requestedKW
	return nil
}

// StopSession removes the session of a connector. It is idempotent: a
// connector without a session is not an error. It fails only with
// ErrConnectorNotFound.
func (s *Station) StopSession(connectorID string) error {
	_, c, err := s.FindConnector(connectorID)
	if err != nil {
		return err
	}

	c.Session = nil
	return nil
}

// SetConnectorAvailability records a fault (false) or a recovery (true). A
// faulted connector loses its session, so it can never hold phantom power. It
// fails only with ErrConnectorNotFound.
func (s *Station) SetConnectorAvailability(connectorID string, available bool) error {
	_, c, err := s.FindConnector(connectorID)
	if err != nil {
		return err
	}

	c.Available = available
	if !available {
		c.Session = nil
	}
	return nil
}

// Allocations returns the allocated power of every session, by connector id.
func (s Station) Allocations() map[string]int {
	allocations := map[string]int{}
	for _, ch := range s.Chargers {
		for _, c := range ch.Connectors {
			if c.Session != nil {
				allocations[c.ID] = c.Session.AllocatedPowerKW
			}
		}
	}
	return allocations
}

// ApplyAllocation sets the allocated power of every session from allocation
// (connector id -> kW), as computed by the services.Allocator. A session
// missing from allocation gets 0 kW; an entry without a session is ignored.
func (s *Station) ApplyAllocation(allocation map[string]int) {
	for i := range s.Chargers {
		for j := range s.Chargers[i].Connectors {
			if session := s.Chargers[i].Connectors[j].Session; session != nil {
				session.AllocatedPowerKW = allocation[s.Chargers[i].Connectors[j].ID]
			}
		}
	}
}
