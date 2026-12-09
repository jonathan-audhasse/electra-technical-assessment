package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"loadmanagement/internal/domain/models"
)

// newStation returns a valid station: 400 kW grid, ch1 (c1, c2) and ch2 (c3).
func newStation() models.Station {
	return models.Station{
		ID:             "st",
		GridCapacityKW: 400,
		Chargers: []models.Charger{
			{ID: "ch1", MaxPowerKW: 300, Available: true, Connectors: []models.Connector{
				{ID: "c1", MaxPowerKW: 300, Available: true},
				{ID: "c2", MaxPowerKW: 300, Available: true},
			}},
			{ID: "ch2", MaxPowerKW: 150, Available: true, Connectors: []models.Connector{
				{ID: "c3", MaxPowerKW: 150, Available: true},
			}},
		},
	}
}

func TestStation_Validate(t *testing.T) {
	// every validation error; each failing case must match exactly one of them
	validationErrors := []error{
		models.ErrInvalidID,
		models.ErrNegativePower,
		models.ErrDuplicateCharger,
		models.ErrDuplicateConnector,
	}

	testCases := []struct {
		name   string
		change func(st *models.Station)
		expErr error
		expMsg string // the error message names the faulty item
	}{
		// valid
		{name: "valid station", change: func(st *models.Station) {}},
		{name: "valid: no charger at all", change: func(st *models.Station) { st.Chargers = nil }},
		{name: "valid: zero grid capacity", change: func(st *models.Station) { st.GridCapacityKW = 0 }},
		{name: "valid: zero charger power", change: func(st *models.Station) { st.Chargers[0].MaxPowerKW = 0 }},
		{name: "valid: charger without connector", change: func(st *models.Station) { st.Chargers[1].Connectors = nil }},

		// invalid id
		{
			name:   "missing station id",
			change: func(st *models.Station) { st.ID = "" },
			expErr: models.ErrInvalidID,
			expMsg: "station: id is required",
		},
		{
			name:   "missing charger id",
			change: func(st *models.Station) { st.Chargers[1].ID = "" },
			expErr: models.ErrInvalidID,
			expMsg: "charger #2: id is required",
		},
		{
			name:   "missing connector id",
			change: func(st *models.Station) { st.Chargers[0].Connectors[1].ID = "" },
			expErr: models.ErrInvalidID,
			expMsg: `charger "ch1": connector #2: id is required`,
		},

		// negative power
		{
			name:   "negative grid capacity",
			change: func(st *models.Station) { st.GridCapacityKW = -1 },
			expErr: models.ErrNegativePower,
			expMsg: "station grid capacity: power must be >= 0 kW: got -1 kW",
		},
		{
			name:   "negative charger power",
			change: func(st *models.Station) { st.Chargers[0].MaxPowerKW = -300 },
			expErr: models.ErrNegativePower,
			expMsg: `charger "ch1": power must be >= 0 kW: got -300 kW`,
		},
		{
			name:   "negative connector power",
			change: func(st *models.Station) { st.Chargers[1].Connectors[0].MaxPowerKW = -1 },
			expErr: models.ErrNegativePower,
			expMsg: `charger "ch2": connector "c3": power must be >= 0 kW: got -1 kW`,
		},

		// duplicates
		{
			name:   "duplicate charger id",
			change: func(st *models.Station) { st.Chargers[1].ID = "ch1" },
			expErr: models.ErrDuplicateCharger,
			expMsg: `"ch1"`,
		},
		{
			name:   "duplicate connector id on the same charger",
			change: func(st *models.Station) { st.Chargers[0].Connectors[1].ID = "c1" },
			expErr: models.ErrDuplicateConnector,
			expMsg: `"c1"`,
		},
		{
			name:   "duplicate connector id across chargers",
			change: func(st *models.Station) { st.Chargers[1].Connectors[0].ID = "c1" },
			expErr: models.ErrDuplicateConnector,
			expMsg: `"c1"`,
		},

		// check order: id, then power, then uniqueness
		{
			name: "missing id is reported before negative power",
			change: func(st *models.Station) {
				st.Chargers[0].ID = ""
				st.Chargers[0].MaxPowerKW = -1
			},
			expErr: models.ErrInvalidID,
			expMsg: "charger #1: id is required",
		},
		{
			name: "negative power is reported before duplicate id",
			change: func(st *models.Station) {
				st.Chargers[1].ID = "ch1"
				st.Chargers[1].MaxPowerKW = -1
			},
			expErr: models.ErrNegativePower,
			expMsg: `charger "ch1": power must be >= 0 kW: got -1 kW`,
		},
		{
			name: "an invalid connector is reported before its charger's duplicate id",
			change: func(st *models.Station) {
				st.Chargers[1].ID = "ch1"
				st.Chargers[1].Connectors[0].ID = ""
			},
			expErr: models.ErrInvalidID,
			expMsg: `charger "ch1": connector #1: id is required`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			st := newStation()
			tc.change(&st)

			err := st.Validate()
			if tc.expErr == nil {
				require.NoError(t, err)
				return
			}

			require.ErrorIs(t, err, tc.expErr)
			assert.Contains(t, err.Error(), tc.expMsg)
			for _, other := range validationErrors {
				if other != tc.expErr {
					assert.NotErrorIs(t, err, other)
				}
			}
		})
	}
}

func TestStation_FindConnector(t *testing.T) {
	testCases := []struct {
		name         string
		connectorID  string
		expChargerID string
		expErr       error
	}{
		{name: "first connector of the first charger", connectorID: "c1", expChargerID: "ch1"},
		{name: "second connector of a charger", connectorID: "c2", expChargerID: "ch1"},
		{name: "connector of another charger", connectorID: "c3", expChargerID: "ch2"},
		{name: "unknown connector", connectorID: "nope", expErr: models.ErrConnectorNotFound},
		{name: "empty id", connectorID: "", expErr: models.ErrConnectorNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			st := newStation()

			ch, c, err := st.FindConnector(tc.connectorID)
			if tc.expErr != nil {
				require.ErrorIs(t, err, tc.expErr)
				assert.Nil(t, ch)
				assert.Nil(t, c)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.expChargerID, ch.ID)
			assert.Equal(t, tc.connectorID, c.ID)
		})
	}

	t.Run("returns pointers into the station, so changes stick", func(t *testing.T) {
		st := newStation()

		ch, c, err := st.FindConnector("c3")
		require.NoError(t, err)
		c.Session = &models.Session{ID: "s1", RequestedPowerKW: 50}
		ch.Available = false

		assert.Equal(t, "s1", st.Chargers[1].Connectors[0].Session.ID)
		assert.False(t, st.Chargers[1].Available)
	})

	t.Run("empty station", func(t *testing.T) {
		st := models.Station{ID: "empty"}
		_, _, err := st.FindConnector("c1")
		require.ErrorIs(t, err, models.ErrConnectorNotFound)
	})
}

func TestStation_Clone(t *testing.T) {
	t.Run("the copy is equal to the original", func(t *testing.T) {
		st := newStation()
		st.Chargers[0].Connectors[0].Session = &models.Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200}

		assert.Equal(t, st, st.Clone())
	})

	t.Run("changing the copy leaves the original untouched", func(t *testing.T) {
		st := newStation()
		st.Chargers[0].Connectors[0].Session = &models.Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200}

		clone := st.Clone()
		clone.GridCapacityKW = 1
		clone.Chargers[0].ID = "changed"
		clone.Chargers[0].Connectors[0].Available = false
		clone.Chargers[0].Connectors[0].Session.AllocatedPowerKW = 0 // shared pointer would leak here
		clone.Chargers[1].Connectors[0].Session = &models.Session{ID: "s2"}
		clone.Chargers = append(clone.Chargers, models.Charger{ID: "ch3"})

		assert.Equal(t, 400, st.GridCapacityKW)
		assert.Equal(t, "ch1", st.Chargers[0].ID)
		assert.True(t, st.Chargers[0].Connectors[0].Available)
		assert.Equal(t, 200, st.Chargers[0].Connectors[0].Session.AllocatedPowerKW)
		assert.Nil(t, st.Chargers[1].Connectors[0].Session)
		assert.Len(t, st.Chargers, 2)
	})

	t.Run("changing the original leaves the copy untouched", func(t *testing.T) {
		st := newStation()
		st.Chargers[0].Connectors[0].Session = &models.Session{ID: "s1", RequestedPowerKW: 300}

		clone := st.Clone()
		st.Chargers[0].Connectors[0].Session.RequestedPowerKW = 10
		st.Chargers[0].Connectors[0].Session = nil

		require.NotNil(t, clone.Chargers[0].Connectors[0].Session)
		assert.Equal(t, 300, clone.Chargers[0].Connectors[0].Session.RequestedPowerKW)
	})

	t.Run("empty station", func(t *testing.T) {
		clone := models.Station{ID: "empty"}.Clone()
		assert.Equal(t, "empty", clone.ID)
		assert.Empty(t, clone.Chargers)
	})
}

func TestValidPower(t *testing.T) {
	testCases := []struct {
		kw  int
		exp bool
	}{
		{kw: 0, exp: true},
		{kw: 1, exp: true},
		{kw: 300, exp: true},
		{kw: -1, exp: false},
		{kw: -300, exp: false},
	}

	for _, tc := range testCases {
		assert.Equal(t, tc.exp, models.ValidPower(tc.kw), "ValidPower(%d)", tc.kw)
	}
}

func TestStation_InitialState(t *testing.T) {
	newStation := func() models.Station {
		return models.Station{
			ID:             "st",
			GridCapacityKW: 400,
			Chargers: []models.Charger{
				{ID: "ch1", MaxPowerKW: 300, Available: false, Connectors: []models.Connector{
					{ID: "c1", MaxPowerKW: 150, Available: false, Session: &models.Session{ID: "s1", RequestedPowerKW: 100, AllocatedPowerKW: 100}},
					{ID: "c2"}, // no limit of its own
				}},
				{ID: "ch2", MaxPowerKW: 50},
			},
		}
	}

	t.Run("everything available, no session, connectors without a limit get the charger's", func(t *testing.T) {
		assert.Equal(t, models.Station{
			ID:             "st",
			GridCapacityKW: 400,
			Chargers: []models.Charger{
				{ID: "ch1", MaxPowerKW: 300, Available: true, Connectors: []models.Connector{
					{ID: "c1", MaxPowerKW: 150, Available: true},
					{ID: "c2", MaxPowerKW: 300, Available: true},
				}},
				{ID: "ch2", MaxPowerKW: 50, Available: true, Connectors: []models.Connector{}},
			},
		}, newStation().InitialState())
	})

	t.Run("the original station is left untouched", func(t *testing.T) {
		st := newStation()
		st.InitialState()
		assert.Equal(t, newStation(), st)
	})
}
