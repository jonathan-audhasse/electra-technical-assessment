package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCharger_clone(t *testing.T) {
	newCharger := func() Charger {
		return Charger{
			ID: "ch1", MaxPowerKW: 300, Available: true,
			Connectors: []Connector{
				{ID: "c1", MaxPowerKW: 300, Available: true, Session: &Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200}},
				{ID: "c2", MaxPowerKW: 300, Available: true},
			},
		}
	}

	t.Run("the copy is equal to the original", func(t *testing.T) {
		ch := newCharger()
		assert.Equal(t, ch, ch.clone())
	})

	t.Run("charger without connector", func(t *testing.T) {
		ch := Charger{ID: "ch1", MaxPowerKW: 300, Available: true}

		clone := ch.clone()
		assert.Equal(t, ch.ID, clone.ID)
		assert.Empty(t, clone.Connectors)
	})

	t.Run("the connectors are copied, not shared", func(t *testing.T) {
		ch := newCharger()

		clone := ch.clone()
		assert.NotSame(t, &ch.Connectors[0], &clone.Connectors[0])
		assert.NotSame(t, ch.Connectors[0].Session, clone.Connectors[0].Session)
	})

	t.Run("changing the copy leaves the original untouched", func(t *testing.T) {
		ch := newCharger()

		clone := ch.clone()
		clone.ID = "changed"
		clone.MaxPowerKW = 1
		clone.Available = false
		clone.Connectors[0].Available = false            // shared slice would leak here
		clone.Connectors[0].Session.AllocatedPowerKW = 0 // shared session would leak here
		clone.Connectors[1].Session = &Session{ID: "s2"} // new session on the copy only
		clone.Connectors = append(clone.Connectors, Connector{ID: "c3"})

		assert.Equal(t, newCharger(), ch)
	})

	t.Run("changing the original leaves the copy untouched", func(t *testing.T) {
		ch := newCharger()

		clone := ch.clone()
		ch.Available = false
		ch.Connectors[0].Session.RequestedPowerKW = 10
		ch.Connectors[0].Session = nil
		ch.Connectors[1].Available = false

		assert.Equal(t, newCharger(), clone)
	})
}

func TestCharger_Validate(t *testing.T) {
	newCharger := func() Charger {
		return Charger{ID: "ch1", MaxPowerKW: 300, Connectors: []Connector{
			{ID: "c1", MaxPowerKW: 300},
			{ID: "c2", MaxPowerKW: 300},
		}}
	}

	testCases := []struct {
		name   string
		change func(ch *Charger)
		expErr error
		expMsg string
	}{
		{name: "valid", change: func(ch *Charger) {}},
		{name: "valid: zero power", change: func(ch *Charger) { ch.MaxPowerKW = 0 }},
		{name: "valid: no connector", change: func(ch *Charger) { ch.Connectors = nil }},
		{
			name:   "valid: duplicate connector ids are the station's concern",
			change: func(ch *Charger) { ch.Connectors[1].ID = "c1" },
		},
		{
			name:   "missing id",
			change: func(ch *Charger) { ch.ID = "" },
			expErr: ErrInvalidID,
			expMsg: "id is required",
		},
		{
			name:   "negative power",
			change: func(ch *Charger) { ch.MaxPowerKW = -300 },
			expErr: ErrNegativePower,
			expMsg: "power must be >= 0 kW: got -300 kW",
		},
		{
			name:   "invalid connector: missing id, named by its position",
			change: func(ch *Charger) { ch.Connectors[1].ID = "" },
			expErr: ErrInvalidID,
			expMsg: "connector #2: id is required",
		},
		{
			name:   "invalid connector: negative power, named by its id",
			change: func(ch *Charger) { ch.Connectors[0].MaxPowerKW = -1 },
			expErr: ErrNegativePower,
			expMsg: `connector "c1": power must be >= 0 kW: got -1 kW`,
		},
		{
			name: "the charger is checked before its connectors",
			change: func(ch *Charger) {
				ch.MaxPowerKW = -300
				ch.Connectors[0].ID = ""
			},
			expErr: ErrNegativePower,
			expMsg: "power must be >= 0 kW: got -300 kW",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ch := newCharger()
			tc.change(&ch)

			err := ch.Validate()
			if tc.expErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.expErr)
			assert.Equal(t, tc.expMsg, err.Error())
		})
	}
}
