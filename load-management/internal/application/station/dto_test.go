package station_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"loadmanagement/internal/application/station"
	"loadmanagement/internal/domain/models"
)

func TestStartSessionRequest_Validate(t *testing.T) {
	testCases := []struct {
		name   string
		req    station.StartSessionRequest
		expMsg string // empty: valid
	}{
		{name: "valid", req: station.StartSessionRequest{SessionID: "s1", RequestedPowerKW: new(300)}},
		{name: "valid: zero power (battery full)", req: station.StartSessionRequest{SessionID: "s1", RequestedPowerKW: new(0)}},
		{name: "valid: values are checked by the domain", req: station.StartSessionRequest{RequestedPowerKW: new(-1)}},
		{
			name:   "missing requested power",
			req:    station.StartSessionRequest{SessionID: "s1"},
			expMsg: "invalid request: requested_power_kw is required",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.req.Validate()
			if tc.expMsg == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, models.ErrInvalidRequest)
			assert.Equal(t, tc.expMsg, err.Error())
		})
	}
}

func TestStartSessionRequest_ToSessionModel(t *testing.T) {
	req := station.StartSessionRequest{SessionID: "s1", RequestedPowerKW: new(120)}
	assert.Equal(t, models.Session{ID: "s1", RequestedPowerKW: 120}, req.ToSessionModel())
}

func TestUpdateDemandRequest_Validate(t *testing.T) {
	testCases := []struct {
		name   string
		req    station.UpdateDemandRequest
		expMsg string // empty: valid
	}{
		{name: "valid", req: station.UpdateDemandRequest{RequestedPowerKW: new(40)}},
		{name: "valid: zero power (battery full)", req: station.UpdateDemandRequest{RequestedPowerKW: new(0)}},
		{
			name:   "missing requested power (it would silently become 0 kW)",
			req:    station.UpdateDemandRequest{},
			expMsg: "invalid request: requested_power_kw is required",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.req.Validate()
			if tc.expMsg == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, models.ErrInvalidRequest)
			assert.Equal(t, tc.expMsg, err.Error())
		})
	}
}

func TestAvailabilityRequest_Validate(t *testing.T) {
	testCases := []struct {
		name   string
		req    station.AvailabilityRequest
		expMsg string // empty: valid
	}{
		{name: "valid: recovery", req: station.AvailabilityRequest{Available: new(true)}},
		{name: "valid: fault (false is a value, not a missing field)", req: station.AvailabilityRequest{Available: new(false)}},
		{
			name:   "missing availability",
			req:    station.AvailabilityRequest{},
			expMsg: "invalid request: available is required",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.req.Validate()
			if tc.expMsg == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, models.ErrInvalidRequest)
			assert.Equal(t, tc.expMsg, err.Error())
		})
	}
}

func TestFromModelToConnectorResponse(t *testing.T) {
	charger := func() models.Charger { return models.Charger{ID: "ch1", MaxPowerKW: 300, Available: true} }
	connector := func() models.Connector { return models.Connector{ID: "c1", MaxPowerKW: 300, Available: true} }
	session := &models.Session{ID: "s1", RequestedPowerKW: 250, AllocatedPowerKW: 200}

	testCases := []struct {
		name      string
		change    func(ch *models.Charger, c *models.Connector)
		expResult station.ConnectorResponse
	}{
		{
			name:   "free connector: available, no session",
			change: func(ch *models.Charger, c *models.Connector) {},
			expResult: station.ConnectorResponse{
				ChargerID: "ch1", ConnectorID: "c1", Status: station.StatusAvailable, MaxPowerKW: 300,
			},
		},
		{
			name:   "connector with a session: charging, session mapped",
			change: func(ch *models.Charger, c *models.Connector) { c.Session = session },
			expResult: station.ConnectorResponse{
				ChargerID: "ch1", ConnectorID: "c1", Status: station.StatusCharging, MaxPowerKW: 300,
				SessionID: "s1", RequestedPowerKW: 250, AllocatedPowerKW: 200,
			},
		},
		{
			name:   "max power: the connector is the lower limit",
			change: func(ch *models.Charger, c *models.Connector) { c.MaxPowerKW = 150 },
			expResult: station.ConnectorResponse{
				ChargerID: "ch1", ConnectorID: "c1", Status: station.StatusAvailable, MaxPowerKW: 150,
			},
		},
		{
			name:   "max power: the charger is the lower limit",
			change: func(ch *models.Charger, c *models.Connector) { ch.MaxPowerKW = 100 },
			expResult: station.ConnectorResponse{
				ChargerID: "ch1", ConnectorID: "c1", Status: station.StatusAvailable, MaxPowerKW: 100,
			},
		},
		{
			name:   "faulted connector: unavailable",
			change: func(ch *models.Charger, c *models.Connector) { c.Available = false },
			expResult: station.ConnectorResponse{
				ChargerID: "ch1", ConnectorID: "c1", Status: station.StatusUnavailable, MaxPowerKW: 300,
			},
		},
		{
			name:   "faulted charger: its connector is unavailable",
			change: func(ch *models.Charger, c *models.Connector) { ch.Available = false },
			expResult: station.ConnectorResponse{
				ChargerID: "ch1", ConnectorID: "c1", Status: station.StatusUnavailable, MaxPowerKW: 300,
			},
		},
		{
			name: "unavailable wins over charging, the session is still shown",
			change: func(ch *models.Charger, c *models.Connector) {
				ch.Available = false
				c.Session = session
			},
			expResult: station.ConnectorResponse{
				ChargerID: "ch1", ConnectorID: "c1", Status: station.StatusUnavailable, MaxPowerKW: 300,
				SessionID: "s1", RequestedPowerKW: 250, AllocatedPowerKW: 200,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ch, c := charger(), connector()
			tc.change(&ch, &c)
			assert.Equal(t, tc.expResult, station.FromModelToConnectorResponse(ch, c))
		})
	}
}

func TestFromModelToStationResponse(t *testing.T) {
	t.Run("empty station: no connectors (an empty list, not null), all the grid available", func(t *testing.T) {
		res := station.FromModelToStationResponse(models.Station{ID: "st", GridCapacityKW: 400})

		assert.Equal(t, station.StationResponse{
			StationID: "st", GridCapacityKW: 400, AvailablePowerKW: 400, Connectors: []station.ConnectorResponse{},
		}, res)
		assert.NotNil(t, res.Connectors)
	})

	t.Run("every connector in station order, total load and available power", func(t *testing.T) {
		st := models.Station{
			ID:             "st",
			GridCapacityKW: 400,
			Chargers: []models.Charger{
				{ID: "ch1", MaxPowerKW: 300, Available: true, Connectors: []models.Connector{
					{ID: "c1", MaxPowerKW: 300, Available: true, Session: &models.Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200}},
					{ID: "c2", MaxPowerKW: 300, Available: true},
				}},
				{ID: "ch2", MaxPowerKW: 300, Available: true, Connectors: []models.Connector{
					{ID: "c3", MaxPowerKW: 300, Available: true, Session: &models.Session{ID: "s3", RequestedPowerKW: 150, AllocatedPowerKW: 150}},
				}},
			},
		}

		assert.Equal(t, station.StationResponse{
			StationID:        "st",
			GridCapacityKW:   400,
			TotalAllocatedKW: 350,
			AvailablePowerKW: 50,
			Connectors: []station.ConnectorResponse{
				{ChargerID: "ch1", ConnectorID: "c1", Status: station.StatusCharging, MaxPowerKW: 300, SessionID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200},
				{ChargerID: "ch1", ConnectorID: "c2", Status: station.StatusAvailable, MaxPowerKW: 300},
				{ChargerID: "ch2", ConnectorID: "c3", Status: station.StatusCharging, MaxPowerKW: 300, SessionID: "s3", RequestedPowerKW: 150, AllocatedPowerKW: 150},
			},
		}, station.FromModelToStationResponse(st))
	})

	t.Run("available power never goes below 0", func(t *testing.T) {
		// cannot happen with the allocator; the view must still not report a negative power
		st := models.Station{
			ID:             "st",
			GridCapacityKW: 100,
			Chargers: []models.Charger{{ID: "ch1", MaxPowerKW: 300, Available: true, Connectors: []models.Connector{
				{ID: "c1", MaxPowerKW: 300, Available: true, Session: &models.Session{ID: "s1", AllocatedPowerKW: 150}},
			}}},
		}

		res := station.FromModelToStationResponse(st)
		assert.Equal(t, 150, res.TotalAllocatedKW)
		assert.Equal(t, 0, res.AvailablePowerKW)
	})
}
