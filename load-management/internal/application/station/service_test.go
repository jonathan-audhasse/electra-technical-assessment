package station_test

import (
	"context"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	mocks_repo "loadmanagement/internal/application/mocks/domain/repository"
	mocks_services "loadmanagement/internal/application/mocks/domain/services"
	mocks_uow "loadmanagement/internal/application/mocks/transaction"
	"loadmanagement/internal/application/station"
	"loadmanagement/internal/domain/models"
)

// newStation returns a 400 kW station with one 300 kW charger (c1, c2).
// sessions maps a connector id to the requested power of its vehicle.
func newStation(sessions map[string]int) models.Station {
	st := models.Station{
		ID:             "st",
		GridCapacityKW: 400,
		Chargers: []models.Charger{{
			ID: "ch1", MaxPowerKW: 300, Available: true,
			Connectors: []models.Connector{
				{ID: "c1", MaxPowerKW: 300, Available: true},
				{ID: "c2", MaxPowerKW: 300, Available: true},
			},
		}},
	}
	for id, kw := range sessions {
		_, c, _ := st.FindConnector(id)
		c.Session = &models.Session{ID: "s-" + id, RequestedPowerKW: kw}
	}
	return st
}

// passThroughUoW runs the transaction function directly.
func passThroughUoW(t *testing.T) *mocks_uow.MockUnitOfWork {
	uow := mocks_uow.NewMockUnitOfWork(t)
	uow.EXPECT().
		Do(mock.Anything, mock.Anything).
		RunAndReturn(func(ctx context.Context, fn func(ctx context.Context) error) error {
			return fn(ctx)
		}).
		Maybe()
	return uow
}

// mocks groups the service dependencies of one test case.
type mocks struct {
	repo      *mocks_repo.MockStationRepository
	allocator *mocks_services.MockAllocator
}

func newService(t *testing.T) (*station.StationService, mocks) {
	m := mocks{
		repo:      mocks_repo.NewMockStationRepository(t),
		allocator: mocks_services.NewMockAllocator(t),
	}
	return station.NewStationService(passThroughUoW(t), m.repo, m.allocator), m
}

// connector returns a connector of a saved station.
func connector(st models.Station, id string) models.Connector {
	_, c, _ := st.FindConnector(id)
	return *c
}

func TestStationService_Configure(t *testing.T) {
	ctx := context.Background()
	mockErr := gofakeit.Error()

	// connector without limit, nothing marked available: as read from the config file
	config := models.Station{
		ID:             "st",
		GridCapacityKW: 400,
		Chargers: []models.Charger{{
			ID: "ch1", MaxPowerKW: 300,
			Connectors: []models.Connector{{ID: "c1"}},
		}},
	}

	testCases := []struct {
		name   string
		config models.Station
		save   func(context.Context, models.Station) error
		expErr error
	}{
		{
			name:   "invalid configuration",
			config: models.Station{ID: "", GridCapacityKW: 100},
			expErr: models.ErrInvalidID,
		},
		{
			name:   "failed to save the station",
			config: config,
			save:   func(context.Context, models.Station) error { return mockErr },
			expErr: mockErr,
		},
		{
			name:   "succeed: everything available, connector limit defaults to the charger's",
			config: config,
			save: func(_ context.Context, st models.Station) error {
				assert.True(t, st.Chargers[0].Available)
				assert.True(t, st.Chargers[0].Connectors[0].Available)
				assert.Equal(t, 300, st.Chargers[0].Connectors[0].MaxPowerKW)
				return nil
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			srv, m := newService(t)
			if tc.save != nil {
				m.repo.EXPECT().Save(ctx, mock.AnythingOfType("models.Station")).RunAndReturn(tc.save)
			}

			res, err := srv.Configure(ctx, tc.config)
			require.ErrorIs(t, err, tc.expErr)
			if tc.expErr == nil {
				assert.Equal(t, "st", res.StationID)
				assert.Len(t, res.Connectors, 1)
			}
		})
	}
}

func TestStationService_StartSession(t *testing.T) {
	ctx := context.Background()
	mockErr := gofakeit.Error()
	validReq := station.StartSessionRequest{SessionID: "s-new", RequestedPowerKW: new(120)}

	testCases := []struct {
		name        string
		connectorID string
		req         station.StartSessionRequest
		stored      *models.Station // nil: no repository call expected
		getErr      error
		allocation  map[string]int // nil: no allocation and no save expected
		saveErr     error
		expErr      error
		expCreated  bool
		expRes      station.ConnectorResponse
	}{
		{
			name:        "missing requested power",
			connectorID: "c1",
			req:         station.StartSessionRequest{SessionID: "s"},
			expErr:      models.ErrInvalidRequest,
		},
		{
			name:        "failed to get the station",
			connectorID: "c1",
			req:         validReq,
			stored:      &models.Station{},
			getErr:      mockErr,
			expErr:      mockErr,
		},
		{
			name:        "the domain refuses the session: nothing is allocated nor saved",
			connectorID: "c1",
			req:         validReq,
			stored:      new(newStation(map[string]int{"c1": 50})),
			expErr:      models.ErrConnectorOccupied,
		},
		{
			name:        "failed to save the station",
			connectorID: "c1",
			req:         validReq,
			stored:      new(newStation(nil)),
			allocation:  map[string]int{"c1": 120},
			saveErr:     mockErr,
			expErr:      mockErr,
		},
		{
			name:        "succeed: new session, the allocator's result is applied and returned",
			connectorID: "c1",
			req:         validReq,
			stored:      new(newStation(nil)),
			allocation:  map[string]int{"c1": 120},
			expCreated:  true,
			expRes: station.ConnectorResponse{
				ChargerID: "ch1", ConnectorID: "c1", Status: station.StatusCharging, MaxPowerKW: 300,
				SessionID: "s-new", RequestedPowerKW: 120, AllocatedPowerKW: 120,
			},
		},
		{
			name:        "succeed: same session sent again is a retry, not created",
			connectorID: "c1",
			req:         station.StartSessionRequest{SessionID: "s-c1", RequestedPowerKW: new(80)},
			stored:      new(newStation(map[string]int{"c1": 50})),
			allocation:  map[string]int{"c1": 80},
			expCreated:  false,
			expRes: station.ConnectorResponse{
				ChargerID: "ch1", ConnectorID: "c1", Status: station.StatusCharging, MaxPowerKW: 300,
				SessionID: "s-c1", RequestedPowerKW: 80, AllocatedPowerKW: 80,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			srv, m := newService(t)
			if tc.stored != nil {
				m.repo.EXPECT().Get(ctx).Return(*tc.stored, tc.getErr)
			}
			if tc.allocation != nil {
				m.allocator.EXPECT().Allocate(mock.AnythingOfType("models.Station")).Return(tc.allocation)
				m.repo.EXPECT().
					Save(ctx, mock.AnythingOfType("models.Station")).
					RunAndReturn(func(_ context.Context, st models.Station) error {
						// the saved station holds the allocation
						assert.Equal(t, tc.allocation, st.Allocations())
						return tc.saveErr
					})
			}

			res, created, err := srv.StartSession(ctx, tc.connectorID, tc.req)
			require.ErrorIs(t, err, tc.expErr)
			assert.Equal(t, tc.expCreated, created)
			if tc.expErr == nil {
				assert.Equal(t, tc.expRes, res)
			}
		})
	}
}

func TestStationService_UpdateDemand(t *testing.T) {
	ctx := context.Background()

	t.Run("missing requested power", func(t *testing.T) {
		srv, _ := newService(t)
		_, err := srv.UpdateDemand(ctx, "c1", station.UpdateDemandRequest{})
		require.ErrorIs(t, err, models.ErrInvalidRequest)
	})

	t.Run("the domain refuses the demand: nothing is allocated nor saved", func(t *testing.T) {
		srv, m := newService(t)
		m.repo.EXPECT().Get(ctx).Return(newStation(nil), nil)

		_, err := srv.UpdateDemand(ctx, "c1", station.UpdateDemandRequest{RequestedPowerKW: new(10)})
		require.ErrorIs(t, err, models.ErrNoActiveSession)
	})

	t.Run("succeed: the new demand is allocated to every session and saved", func(t *testing.T) {
		srv, m := newService(t)
		m.repo.EXPECT().Get(ctx).Return(newStation(map[string]int{"c1": 300, "c2": 300}), nil)
		m.allocator.EXPECT().
			Allocate(mock.AnythingOfType("models.Station")).
			RunAndReturn(func(st models.Station) map[string]int {
				// the allocator sees the new demand
				assert.Equal(t, 40, connector(st, "c1").Session.RequestedPowerKW)
				return map[string]int{"c1": 40, "c2": 260}
			})
		m.repo.EXPECT().
			Save(ctx, mock.AnythingOfType("models.Station")).
			RunAndReturn(func(_ context.Context, st models.Station) error {
				// the other session is reallocated too
				assert.Equal(t, map[string]int{"c1": 40, "c2": 260}, st.Allocations())
				return nil
			})

		res, err := srv.UpdateDemand(ctx, "c1", station.UpdateDemandRequest{RequestedPowerKW: new(40)})
		require.NoError(t, err)
		assert.Equal(t, 40, res.AllocatedPowerKW)
	})
}

func TestStationService_StopSession(t *testing.T) {
	ctx := context.Background()

	t.Run("unknown connector: nothing is allocated nor saved", func(t *testing.T) {
		srv, m := newService(t)
		m.repo.EXPECT().Get(ctx).Return(newStation(nil), nil)

		require.ErrorIs(t, srv.StopSession(ctx, "nope"), models.ErrConnectorNotFound)
	})

	testCases := []struct {
		name   string
		stored models.Station
	}{
		{"succeed: the session is removed", newStation(map[string]int{"c1": 300})},
		{"succeed: idempotent when there is no session", newStation(nil)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			srv, m := newService(t)
			m.repo.EXPECT().Get(ctx).Return(tc.stored, nil)
			m.allocator.EXPECT().Allocate(mock.AnythingOfType("models.Station")).Return(map[string]int{})
			m.repo.EXPECT().
				Save(ctx, mock.AnythingOfType("models.Station")).
				RunAndReturn(func(_ context.Context, st models.Station) error {
					assert.Nil(t, connector(st, "c1").Session)
					return nil
				})

			require.NoError(t, srv.StopSession(ctx, "c1"))
		})
	}
}

func TestStationService_SetConnectorAvailability(t *testing.T) {
	ctx := context.Background()

	t.Run("missing availability", func(t *testing.T) {
		srv, _ := newService(t)
		_, err := srv.SetConnectorAvailability(ctx, "c1", station.AvailabilityRequest{})
		require.ErrorIs(t, err, models.ErrInvalidRequest)
	})

	t.Run("unknown connector: nothing is allocated nor saved", func(t *testing.T) {
		srv, m := newService(t)
		m.repo.EXPECT().Get(ctx).Return(newStation(nil), nil)

		_, err := srv.SetConnectorAvailability(ctx, "nope", station.AvailabilityRequest{Available: new(false)})
		require.ErrorIs(t, err, models.ErrConnectorNotFound)
	})

	testCases := []struct {
		name      string
		available bool
		expStatus string
	}{
		{"succeed: a fault drops the session so it holds no phantom power", false, station.StatusUnavailable},
		{"succeed: a recovery keeps the session", true, station.StatusCharging},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			srv, m := newService(t)
			m.repo.EXPECT().Get(ctx).Return(newStation(map[string]int{"c1": 300}), nil)
			m.allocator.EXPECT().Allocate(mock.AnythingOfType("models.Station")).Return(map[string]int{})
			m.repo.EXPECT().
				Save(ctx, mock.AnythingOfType("models.Station")).
				RunAndReturn(func(_ context.Context, st models.Station) error {
					c := connector(st, "c1")
					assert.Equal(t, tc.available, c.Available)
					assert.Equal(t, tc.available, c.Session != nil)
					return nil
				})

			res, err := srv.SetConnectorAvailability(ctx, "c1", station.AvailabilityRequest{Available: new(tc.available)})
			require.NoError(t, err)
			assert.Equal(t, tc.expStatus, res.Status)
		})
	}
}

func TestStationService_ListConnectors(t *testing.T) {
	ctx := context.Background()

	t.Run("station not configured", func(t *testing.T) {
		srv, m := newService(t)
		m.repo.EXPECT().Get(ctx).Return(models.Station{}, models.ErrStationNotConfigured)

		_, err := srv.ListConnectors(ctx)
		require.ErrorIs(t, err, models.ErrStationNotConfigured)
	})

	t.Run("succeed: every connector in station order", func(t *testing.T) {
		srv, m := newService(t)
		m.repo.EXPECT().Get(ctx).Return(newStation(map[string]int{"c2": 100}), nil)

		res, err := srv.ListConnectors(ctx)
		require.NoError(t, err)
		assert.Equal(t, []station.ConnectorResponse{
			{ChargerID: "ch1", ConnectorID: "c1", Status: station.StatusAvailable, MaxPowerKW: 300},
			{ChargerID: "ch1", ConnectorID: "c2", Status: station.StatusCharging, MaxPowerKW: 300, SessionID: "s-c2", RequestedPowerKW: 100},
		}, res)
	})
}

func TestStationService_GetStation(t *testing.T) {
	ctx := context.Background()

	t.Run("station not configured", func(t *testing.T) {
		srv, m := newService(t)
		m.repo.EXPECT().Get(ctx).Return(models.Station{}, models.ErrStationNotConfigured)

		_, err := srv.GetStation(ctx)
		require.ErrorIs(t, err, models.ErrStationNotConfigured)
	})

	t.Run("succeed: totals for OPS", func(t *testing.T) {
		st := newStation(map[string]int{"c1": 300})
		_, c, _ := st.FindConnector("c1")
		c.Session.AllocatedPowerKW = 300

		srv, m := newService(t)
		m.repo.EXPECT().Get(ctx).Return(st, nil)

		res, err := srv.GetStation(ctx)
		require.NoError(t, err)
		assert.Equal(t, 300, res.TotalAllocatedKW)
		assert.Equal(t, 100, res.AvailablePowerKW)
		assert.Equal(t, station.StatusCharging, res.Connectors[0].Status)
		assert.Equal(t, station.StatusAvailable, res.Connectors[1].Status)
	})
}

func TestStationService_GetConnector(t *testing.T) {
	ctx := context.Background()

	t.Run("unknown connector", func(t *testing.T) {
		srv, m := newService(t)
		m.repo.EXPECT().Get(ctx).Return(newStation(nil), nil)

		_, err := srv.GetConnector(ctx, "nope")
		require.ErrorIs(t, err, models.ErrConnectorNotFound)
	})

	t.Run("succeed", func(t *testing.T) {
		srv, m := newService(t)
		m.repo.EXPECT().Get(ctx).Return(newStation(nil), nil)

		res, err := srv.GetConnector(ctx, "c2")
		require.NoError(t, err)
		assert.Equal(t, station.ConnectorResponse{
			ChargerID: "ch1", ConnectorID: "c2", Status: station.StatusAvailable, MaxPowerKW: 300,
		}, res)
	})
}
