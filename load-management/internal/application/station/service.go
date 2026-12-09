package station

import (
	"context"
	"fmt"
	"log"
	"time"

	"loadmanagement/internal/application/transaction"
	"loadmanagement/internal/domain/models"
	"loadmanagement/internal/domain/repository"
	"loadmanagement/internal/domain/services"
)

// StationService holds the load management use cases.
//
// Every event is applied inside a unit of work: read the station, apply the
// change, recompute every allocation, save. The allocation runs synchronously
// in the request (microseconds for a few dozen connectors), so the reaction to
// any event is immediate and needs no queue or background worker.
type StationService struct {
	uow       transaction.UnitOfWork
	repo      repository.StationRepository
	allocator services.Allocator
}

// NewStationService creates the station service.
func NewStationService(uow transaction.UnitOfWork, repo repository.StationRepository, allocator services.Allocator) *StationService {
	return &StationService{uow: uow, repo: repo, allocator: allocator}
}

// Configure validates the station hardware and saves it in its initial state
// (see models.Station.InitialState).
func (s *StationService) Configure(ctx context.Context, st models.Station) (StationResponse, error) {
	log.Printf("configuring station %q ...", st.ID)

	if err := st.Validate(); err != nil {
		log.Printf("failed to configure station %q: error=%s", st.ID, err)
		return StationResponse{}, err
	}
	st = st.InitialState()

	err := s.uow.Do(ctx, func(ctx context.Context) error {
		return s.repo.Save(ctx, st)
	})
	if err != nil {
		log.Printf("failed to save station %q: error=%s", st.ID, err)
		return StationResponse{}, err
	}

	logLayout(st)
	return FromModelToStationResponse(st), nil
}

// logLayout logs the configured station: grid, chargers and their connectors.
func logLayout(st models.Station) {
	log.Printf("station %q configured: grid=%d kW, %d charger(s)", st.ID, st.GridCapacityKW, len(st.Chargers))
	for _, ch := range st.Chargers {
		connectors := make([]string, 0, len(ch.Connectors))
		for _, c := range ch.Connectors {
			connectors = append(connectors, fmt.Sprintf("%s(%d kW)", c.ID, c.MaxPowerKW))
		}
		log.Printf("  charger %s: max=%d kW, connectors=%v", ch.ID, ch.MaxPowerKW, connectors)
	}
}

// StartSession registers a vehicle plugged into a connector.
func (s *StationService) StartSession(ctx context.Context, connectorID string, req StartSessionRequest) (ConnectorResponse, error) {
	log.Printf("[connect] connector=%s session=%s requested=%d kW", connectorID, req.SessionID, req.RequestedPowerKW)

	if err := req.Validate(); err != nil {
		log.Printf("[connect] rejected: connector=%s: error=%s", connectorID, err)
		return ConnectorResponse{}, err
	}
	return s.update(ctx, "connect", connectorID, func(ch *models.Charger, c *models.Connector) error {
		switch {
		case !ch.Available || !c.Available:
			return fmt.Errorf("%w: %q", models.ErrConnectorUnavailable, connectorID)
		case c.Session != nil && c.Session.ID != req.SessionID:
			return fmt.Errorf("%w: %q", models.ErrConnectorOccupied, connectorID)
		case c.Session != nil: // same session sent twice (charger retry): just refresh the demand
			log.Printf("[connect] session %s already on connector %s: treated as a retry", req.SessionID, connectorID)
			c.Session.RequestedPowerKW = req.RequestedPowerKW
			return nil
		}

		c.Session = &models.Session{ID: req.SessionID, RequestedPowerKW: req.RequestedPowerKW}
		return nil
	})
}

// UpdateDemand changes the power a vehicle asks for (charging curve, taper).
func (s *StationService) UpdateDemand(ctx context.Context, connectorID string, req UpdateDemandRequest) (ConnectorResponse, error) {
	log.Printf("[demand] connector=%s requested=%d kW", connectorID, req.RequestedPowerKW)

	if err := req.Validate(); err != nil {
		log.Printf("[demand] rejected: connector=%s: error=%s", connectorID, err)
		return ConnectorResponse{}, err
	}
	return s.update(ctx, "demand", connectorID, func(ch *models.Charger, c *models.Connector) error {
		if c.Session == nil {
			return fmt.Errorf("%w: %q", models.ErrNoActiveSession, connectorID)
		}
		log.Printf("[demand] session %s: requested %d -> %d kW", c.Session.ID, c.Session.RequestedPowerKW, req.RequestedPowerKW)
		c.Session.RequestedPowerKW = req.RequestedPowerKW
		return nil
	})
}

// StopSession ends the session of a connector. It is idempotent: a second
// disconnect is not an error.
func (s *StationService) StopSession(ctx context.Context, connectorID string) error {
	log.Printf("[disconnect] connector=%s", connectorID)

	_, err := s.update(ctx, "disconnect", connectorID, func(ch *models.Charger, c *models.Connector) error {
		if c.Session == nil {
			log.Printf("[disconnect] connector %s has no session: nothing to do (idempotent)", connectorID)
			return nil
		}
		log.Printf("[disconnect] session %s ended, it had %d kW", c.Session.ID, c.Session.AllocatedPowerKW)
		c.Session = nil
		return nil
	})
	return err
}

// SetConnectorAvailability reports a fault (false) or a recovery (true).
// A faulted connector loses its session, so it cannot hold phantom power.
func (s *StationService) SetConnectorAvailability(ctx context.Context, connectorID string, req AvailabilityRequest) (ConnectorResponse, error) {
	if err := req.Validate(); err != nil {
		log.Printf("[availability] rejected: connector=%s: error=%s", connectorID, err)
		return ConnectorResponse{}, err
	}
	log.Printf("[availability] connector=%s available=%t", connectorID, *req.Available)

	return s.update(ctx, "availability", connectorID, func(ch *models.Charger, c *models.Connector) error {
		c.Available = *req.Available
		if !c.Available && c.Session != nil {
			log.Printf("[availability] connector %s faulted: session %s dropped, it had %d kW", connectorID, c.Session.ID, c.Session.AllocatedPowerKW)
			c.Session = nil
		}
		return nil
	})
}

// GetStation returns the live station state for OPS.
func (s *StationService) GetStation(ctx context.Context) (StationResponse, error) {
	st, err := s.repo.Get(ctx)
	if err != nil {
		log.Printf("failed to get station: error=%s", err)
		return StationResponse{}, err
	}
	return FromModelToStationResponse(st), nil
}

// GetConnector returns the live state of one connector (its allocation).
func (s *StationService) GetConnector(ctx context.Context, connectorID string) (ConnectorResponse, error) {
	st, err := s.repo.Get(ctx)
	if err != nil {
		log.Printf("failed to get connector %s: error=%s", connectorID, err)
		return ConnectorResponse{}, err
	}
	ch, c, err := st.FindConnector(connectorID)
	if err != nil {
		log.Printf("failed to get connector %s: error=%s", connectorID, err)
		return ConnectorResponse{}, err
	}
	return FromModelToConnectorResponse(*ch, *c), nil
}

// update applies a change to one connector, reallocates the whole station and
// saves it, in a single unit of work. Nothing is saved if the change fails.
//
// event only labels the logs (connect, demand, disconnect, availability).
func (s *StationService) update(
	ctx context.Context,
	event string,
	connectorID string,
	change func(ch *models.Charger, c *models.Connector) error,
) (ConnectorResponse, error) {
	start := time.Now()
	var res ConnectorResponse
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		st, err := s.repo.Get(ctx)
		if err != nil {
			return err
		}
		ch, c, err := st.FindConnector(connectorID)
		if err != nil {
			return err
		}
		if err := change(ch, c); err != nil {
			return err
		}
		s.allocate(&st)
		res = FromModelToConnectorResponse(*ch, *c)
		return s.repo.Save(ctx, st)
	})
	if err != nil {
		log.Printf("[%s] failed: connector=%s: error=%s", event, connectorID, err)
		return res, err
	}

	log.Printf("[%s] done in %s: connector=%s status=%s allocated=%d kW",
		event, time.Since(start), connectorID, res.Status, res.AllocatedPowerKW)
	return res, nil
}

// allocate writes the allocator's result into every session, and logs every
// session whose power changed (the rebalancing) and the resulting station load.
func (s *StationService) allocate(st *models.Station) {
	allocation := s.allocator.Allocate(*st)

	total, sessions := 0, 0
	for i := range st.Chargers {
		for j := range st.Chargers[i].Connectors {
			c := &st.Chargers[i].Connectors[j]
			if c.Session == nil {
				continue
			}
			before, after := c.Session.AllocatedPowerKW, allocation[c.ID]
			if before != after {
				log.Printf("  allocation changed: connector=%s session=%s %d -> %d kW (requested %d kW)",
					c.ID, c.Session.ID, before, after, c.Session.RequestedPowerKW)
			}
			c.Session.AllocatedPowerKW = after
			total += after
			sessions++
		}
	}
	log.Printf("  station load: %d / %d kW allocated to %d session(s), %d kW available",
		total, st.GridCapacityKW, sessions, max(st.GridCapacityKW-total, 0))
}
