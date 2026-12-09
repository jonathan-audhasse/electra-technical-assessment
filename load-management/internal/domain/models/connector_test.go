package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConnector_clone(t *testing.T) {
	newConnector := func() Connector {
		return Connector{
			ID: "c1", MaxPowerKW: 300, Available: true,
			Session: &Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200},
		}
	}

	t.Run("the copy is equal to the original", func(t *testing.T) {
		c := newConnector()
		assert.Equal(t, c, c.clone())
	})

	t.Run("connector without session", func(t *testing.T) {
		c := Connector{ID: "c1", MaxPowerKW: 300, Available: true}

		clone := c.clone()
		assert.Equal(t, c, clone)
		assert.Nil(t, clone.Session)
	})

	t.Run("the session is copied, not shared", func(t *testing.T) {
		c := newConnector()
		assert.NotSame(t, c.Session, c.clone().Session)
	})

	t.Run("changing the copy leaves the original untouched", func(t *testing.T) {
		c := newConnector()

		clone := c.clone()
		clone.ID = "changed"
		clone.MaxPowerKW = 1
		clone.Available = false
		clone.Session.AllocatedPowerKW = 0

		assert.Equal(t, newConnector(), c)
	})

	t.Run("removing the copy's session leaves the original's", func(t *testing.T) {
		c := newConnector()

		clone := c.clone()
		clone.Session = nil

		require.NotNil(t, c.Session)
		assert.Equal(t, "s1", c.Session.ID)
	})

	t.Run("changing the original leaves the copy untouched", func(t *testing.T) {
		c := newConnector()

		clone := c.clone()
		c.Available = false
		c.Session.RequestedPowerKW = 10
		c.Session = nil

		assert.Equal(t, newConnector(), clone)
	})
}

func TestConnector_Validate(t *testing.T) {
	testCases := []struct {
		name      string
		connector Connector
		expErr    error
		expMsg    string
	}{
		{name: "valid", connector: Connector{ID: "c1", MaxPowerKW: 300}},
		{name: "valid: zero power", connector: Connector{ID: "c1", MaxPowerKW: 0}},
		{name: "valid: unavailable with a session", connector: Connector{ID: "c1", MaxPowerKW: 300, Session: &Session{ID: "s1"}}},
		{
			name:      "missing id",
			connector: Connector{MaxPowerKW: 300},
			expErr:    ErrInvalidID,
			expMsg:    "id is required",
		},
		{
			name:      "negative power",
			connector: Connector{ID: "c1", MaxPowerKW: -1},
			expErr:    ErrNegativePower,
			expMsg:    "power must be >= 0 kW: got -1 kW",
		},
		{
			name:      "missing id is reported before negative power",
			connector: Connector{MaxPowerKW: -1},
			expErr:    ErrInvalidID,
			expMsg:    "id is required",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.connector.Validate()
			if tc.expErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.expErr)
			assert.Equal(t, tc.expMsg, err.Error())
		})
	}
}
