package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"loadmanagement/internal/domain/models"
)

// newOperatingStation returns a 400 kW station in its initial state: charger
// ch1 (c1, c2) and charger ch2 (c3), every limit 300 kW.
func newOperatingStation() models.Station {
	return models.Station{
		ID:             "st",
		GridCapacityKW: 400,
		Chargers: []models.Charger{
			{ID: "ch1", MaxPowerKW: 300, Connectors: []models.Connector{{ID: "c1", MaxPowerKW: 300}, {ID: "c2", MaxPowerKW: 300}}},
			{ID: "ch2", MaxPowerKW: 300, Connectors: []models.Connector{{ID: "c3", MaxPowerKW: 300}}},
		},
	}.InitialState()
}

// session returns the session of a connector, nil when there is none.
func session(t *testing.T, st models.Station, connectorID string) *models.Session {
	t.Helper()
	_, c, err := st.FindConnector(connectorID)
	require.NoError(t, err)
	return c.Session
}

func TestStation_StartSession(t *testing.T) {
	testCases := []struct {
		name        string
		setup       func(st *models.Station)
		connectorID string
		session     models.Session
		expErr      error
		expCreated  bool
		expSession  *models.Session
	}{
		{
			name:        "succeed: a new session starts at 0 kW, whatever it was given",
			connectorID: "c1",
			session:     models.Session{ID: "s1", RequestedPowerKW: 120, AllocatedPowerKW: 999},
			expCreated:  true,
			expSession:  &models.Session{ID: "s1", RequestedPowerKW: 120},
		},
		{
			name: "succeed: the same session again is a retry that only refreshes the demand",
			setup: func(st *models.Station) {
				_, c, _ := st.FindConnector("c1")
				c.Session = &models.Session{ID: "s1", RequestedPowerKW: 50, AllocatedPowerKW: 50}
			},
			connectorID: "c1",
			session:     models.Session{ID: "s1", RequestedPowerKW: 80},
			expCreated:  false,
			expSession:  &models.Session{ID: "s1", RequestedPowerKW: 80, AllocatedPowerKW: 50},
		},
		{
			name:        "missing session id",
			connectorID: "c1",
			session:     models.Session{RequestedPowerKW: 10},
			expErr:      models.ErrInvalidID,
		},
		{
			name:        "negative requested power",
			connectorID: "c1",
			session:     models.Session{ID: "s1", RequestedPowerKW: -1},
			expErr:      models.ErrNegativePower,
		},
		{
			name:        "the session is checked before the connector",
			connectorID: "nope",
			session:     models.Session{RequestedPowerKW: 10},
			expErr:      models.ErrInvalidID,
		},
		{
			name:        "unknown connector",
			connectorID: "nope",
			session:     models.Session{ID: "s1", RequestedPowerKW: 10},
			expErr:      models.ErrConnectorNotFound,
		},
		{
			name:        "faulted connector",
			setup:       func(st *models.Station) { st.Chargers[0].Connectors[0].Available = false },
			connectorID: "c1",
			session:     models.Session{ID: "s1", RequestedPowerKW: 10},
			expErr:      models.ErrConnectorUnavailable,
		},
		{
			name:        "faulted charger",
			setup:       func(st *models.Station) { st.Chargers[0].Available = false },
			connectorID: "c1",
			session:     models.Session{ID: "s1", RequestedPowerKW: 10},
			expErr:      models.ErrConnectorUnavailable,
		},
		{
			name: "connector used by another session",
			setup: func(st *models.Station) {
				_, c, _ := st.FindConnector("c1")
				c.Session = &models.Session{ID: "other", RequestedPowerKW: 50}
			},
			connectorID: "c1",
			session:     models.Session{ID: "s1", RequestedPowerKW: 10},
			expErr:      models.ErrConnectorOccupied,
			expSession:  &models.Session{ID: "other", RequestedPowerKW: 50},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			st := newOperatingStation()
			if tc.setup != nil {
				tc.setup(&st)
			}

			created, err := st.StartSession(tc.connectorID, tc.session)
			require.ErrorIs(t, err, tc.expErr)
			assert.Equal(t, tc.expCreated, created)
			if tc.connectorID != "nope" {
				assert.Equal(t, tc.expSession, session(t, st, tc.connectorID))
			}
		})
	}
}

func TestStation_UpdateDemand(t *testing.T) {
	withSession := func() models.Station {
		st := newOperatingStation()
		_, c, _ := st.FindConnector("c1")
		c.Session = &models.Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200}
		return st
	}

	t.Run("succeed: only the demand changes, the allocation waits for the allocator", func(t *testing.T) {
		st := withSession()
		require.NoError(t, st.UpdateDemand("c1", 40))
		assert.Equal(t, &models.Session{ID: "s1", RequestedPowerKW: 40, AllocatedPowerKW: 200}, session(t, st, "c1"))
	})

	t.Run("succeed: 0 kW (battery full)", func(t *testing.T) {
		st := withSession()
		require.NoError(t, st.UpdateDemand("c1", 0))
		assert.Equal(t, 0, session(t, st, "c1").RequestedPowerKW)
	})

	t.Run("negative power", func(t *testing.T) {
		st := withSession()
		err := st.UpdateDemand("c1", -5)
		require.ErrorIs(t, err, models.ErrNegativePower)
		assert.Equal(t, "requested power: power must be >= 0 kW: got -5 kW", err.Error())
		assert.Equal(t, 300, session(t, st, "c1").RequestedPowerKW)
	})

	t.Run("unknown connector", func(t *testing.T) {
		st := withSession()
		require.ErrorIs(t, st.UpdateDemand("nope", 40), models.ErrConnectorNotFound)
	})

	t.Run("no active session", func(t *testing.T) {
		st := withSession()
		require.ErrorIs(t, st.UpdateDemand("c2", 40), models.ErrNoActiveSession)
	})
}

func TestStation_StopSession(t *testing.T) {
	t.Run("succeed: the session is removed", func(t *testing.T) {
		st := newOperatingStation()
		_, c, _ := st.FindConnector("c1")
		c.Session = &models.Session{ID: "s1", RequestedPowerKW: 300}

		require.NoError(t, st.StopSession("c1"))
		assert.Nil(t, session(t, st, "c1"))
	})

	t.Run("succeed: idempotent when there is no session", func(t *testing.T) {
		st := newOperatingStation()
		require.NoError(t, st.StopSession("c1"))
		assert.Nil(t, session(t, st, "c1"))
	})

	t.Run("unknown connector", func(t *testing.T) {
		st := newOperatingStation()
		require.ErrorIs(t, st.StopSession("nope"), models.ErrConnectorNotFound)
	})
}

func TestStation_SetConnectorAvailability(t *testing.T) {
	withSession := func() models.Station {
		st := newOperatingStation()
		_, c, _ := st.FindConnector("c1")
		c.Session = &models.Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 300}
		return st
	}

	t.Run("succeed: a fault drops the session so it holds no phantom power", func(t *testing.T) {
		st := withSession()
		require.NoError(t, st.SetConnectorAvailability("c1", false))

		_, c, _ := st.FindConnector("c1")
		assert.False(t, c.Available)
		assert.Nil(t, c.Session)
	})

	t.Run("succeed: a recovery keeps the session", func(t *testing.T) {
		st := withSession()
		require.NoError(t, st.SetConnectorAvailability("c1", true))

		_, c, _ := st.FindConnector("c1")
		assert.True(t, c.Available)
		assert.NotNil(t, c.Session)
	})

	t.Run("unknown connector", func(t *testing.T) {
		st := newOperatingStation()
		require.ErrorIs(t, st.SetConnectorAvailability("nope", false), models.ErrConnectorNotFound)
	})
}

func TestStation_Allocations(t *testing.T) {
	t.Run("no session: empty", func(t *testing.T) {
		assert.Empty(t, newOperatingStation().Allocations())
	})

	t.Run("the allocated power of every session, by connector", func(t *testing.T) {
		st := newOperatingStation()
		_, c1, _ := st.FindConnector("c1")
		c1.Session = &models.Session{ID: "s1", AllocatedPowerKW: 200}
		_, c3, _ := st.FindConnector("c3")
		c3.Session = &models.Session{ID: "s3"}

		assert.Equal(t, map[string]int{"c1": 200, "c3": 0}, st.Allocations())
	})
}

func TestStation_ApplyAllocation(t *testing.T) {
	st := newOperatingStation()
	_, c1, _ := st.FindConnector("c1")
	c1.Session = &models.Session{ID: "s1", AllocatedPowerKW: 400}
	_, c3, _ := st.FindConnector("c3")
	c3.Session = &models.Session{ID: "s3", AllocatedPowerKW: 50}

	st.ApplyAllocation(map[string]int{"c1": 200, "c2": 999}) // c3 missing, c2 has no session

	assert.Equal(t, map[string]int{"c1": 200, "c3": 0}, st.Allocations())
	assert.Nil(t, session(t, st, "c2"), "a connector without a session gets none")
}
