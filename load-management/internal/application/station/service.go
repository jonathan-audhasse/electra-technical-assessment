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

// StartSession registers a vehicle plugged into a connector (PUT on its
// session). created is false when the charger sent the same session again: a
// retry that only refreshes the demand.
func (s *StationService) StartSession(ctx context.Context, connectorID string, req StartSessionRequest) (res ConnectorResponse, created bool, err error) {
	if err := req.Validate(); err != nil {
		log.Printf("[connect] rejected: connector=%s: error=%s", connectorID, err)
		return ConnectorResponse{}, false, err
	}
	session := req.ToSessionModel()
	log.Printf("[connect] connector=%s session=%s requested=%d kW", connectorID, session.ID, session.RequestedPowerKW)

	res, err = s.update(ctx, "connect", connectorID, func(st *models.Station) error {
		created, err = st.StartSession(connectorID, session)
		if err == nil && !created {
			log.Printf("[connect] session %s already on connector %s: treated as a retry", session.ID, connectorID)
		}
		return err
	})
	if err != nil {
		return res, false, err // nothing was saved, so nothing was created
	}
	return res, created, nil
}

// UpdateDemand changes the power a vehicle asks for (charging curve, taper).
func (s *StationService) UpdateDemand(ctx context.Context, connectorID string, req UpdateDemandRequest) (ConnectorResponse, error) {
	if err := req.Validate(); err != nil {
		log.Printf("[demand] rejected: connector=%s: error=%s", connectorID, err)
		return ConnectorResponse{}, err
	}
	log.Printf("[demand] connector=%s requested=%d kW", connectorID, *req.RequestedPowerKW)

	return s.update(ctx, "demand", connectorID, func(st *models.Station) error {
		return st.UpdateDemand(connectorID, *req.RequestedPowerKW)
	})
}

// StopSession ends the session of a connector. It is idempotent: a second
// disconnect is not an error.
func (s *StationService) StopSession(ctx context.Context, connectorID string) error {
	log.Printf("[disconnect] connector=%s", connectorID)

	_, err := s.update(ctx, "disconnect", connectorID, func(st *models.Station) error {
		allocated, hadSession := st.Allocations()[connectorID]
		if err := st.StopSession(connectorID); err != nil {
			return err
		}
		if !hadSession {
			log.Printf("[disconnect] connector %s has no session: nothing to do (idempotent)", connectorID)
			return nil
		}
		log.Printf("[disconnect] session on connector %s ended, it had %d kW", connectorID, allocated)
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

	return s.update(ctx, "availability", connectorID, func(st *models.Station) error {
		allocated, hadSession := st.Allocations()[connectorID]
		if err := st.SetConnectorAvailability(connectorID, *req.Available); err != nil {
			return err
		}
		if !*req.Available && hadSession {
			log.Printf("[availability] connector %s faulted: its session is dropped, it had %d kW", connectorID, allocated)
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

// ListConnectors returns the live state of every connector, in station order.
func (s *StationService) ListConnectors(ctx context.Context) ([]ConnectorResponse, error) {
	st, err := s.repo.Get(ctx)
	if err != nil {
		log.Printf("failed to list connectors: error=%s", err)
		return nil, err
	}
	return FromModelToStationResponse(st).Connectors, nil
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

// update applies an event to the station, reallocates every session and saves
// the station, in a single unit of work. Nothing is saved if the event fails.
// It returns the new state of the event's connector.
//
// event only labels the logs (connect, demand, disconnect, availability).
func (s *StationService) update(
	ctx context.Context,
	event string,
	connectorID string,
	apply func(st *models.Station) error,
) (ConnectorResponse, error) {
	start := time.Now()
	var res ConnectorResponse
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		st, err := s.repo.Get(ctx)
		if err != nil {
			return err
		}
		if err := apply(&st); err != nil {
			return err
		}
		s.reallocate(&st)
		ch, c, _ := st.FindConnector(connectorID) // found by apply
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

// reallocate runs the allocator over the whole station, writes the result into
// every session, and logs the sessions whose power changed and the station load.
func (s *StationService) reallocate(st *models.Station) {
	before := st.Allocations()
	st.ApplyAllocation(s.allocator.Allocate(*st))
	logAllocation(*st, before)
}

// logAllocation logs every session whose power changed since before, then the
// resulting station load.
func logAllocation(st models.Station, before map[string]int) {
	total, sessions := 0, 0
	for _, ch := range st.Chargers {
		for _, c := range ch.Connectors {
			if c.Session == nil {
				continue
			}
			if after := c.Session.AllocatedPowerKW; after != before[c.ID] {
				log.Printf("  allocation changed: connector=%s session=%s %d -> %d kW (requested %d kW)",
					c.ID, c.Session.ID, before[c.ID], after, c.Session.RequestedPowerKW)
			}
			total += c.Session.AllocatedPowerKW
			sessions++
		}
	}
	log.Printf("  station load: %d / %d kW allocated to %d session(s), %d kW available",
		total, st.GridCapacityKW, sessions, max(st.GridCapacityKW-total, 0))
}
