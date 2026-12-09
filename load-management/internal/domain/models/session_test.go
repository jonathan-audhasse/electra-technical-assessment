package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSession_clone(t *testing.T) {
	t.Run("the copy is equal to the original", func(t *testing.T) {
		s := Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200}
		assert.Equal(t, &s, s.clone())
	})

	t.Run("the copy is a new session, not the original", func(t *testing.T) {
		s := &Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200}
		assert.NotSame(t, s, s.clone())
	})

	t.Run("changing the copy leaves the original untouched", func(t *testing.T) {
		s := Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200}

		clone := s.clone()
		clone.ID = "changed"
		clone.RequestedPowerKW = 10
		clone.AllocatedPowerKW = 10

		assert.Equal(t, Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200}, s)
	})

	t.Run("changing the original leaves the copy untouched", func(t *testing.T) {
		s := Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200}

		clone := s.clone()
		s.RequestedPowerKW = 10
		s.AllocatedPowerKW = 10

		assert.Equal(t, &Session{ID: "s1", RequestedPowerKW: 300, AllocatedPowerKW: 200}, clone)
	})
}

func TestSession_Validate(t *testing.T) {
	testCases := []struct {
		name    string
		session Session
		expErr  error
		expMsg  string
	}{
		{name: "valid", session: Session{ID: "s1", RequestedPowerKW: 120}},
		{name: "valid: zero power (battery full)", session: Session{ID: "s1"}},
		{
			name:    "missing id",
			session: Session{RequestedPowerKW: 120},
			expErr:  ErrInvalidID,
			expMsg:  "session: id is required",
		},
		{
			name:    "negative requested power",
			session: Session{ID: "s1", RequestedPowerKW: -1},
			expErr:  ErrNegativePower,
			expMsg:  "session requested power: power must be >= 0 kW: got -1 kW",
		},
		{
			name:    "id is checked before power",
			session: Session{RequestedPowerKW: -1},
			expErr:  ErrInvalidID,
			expMsg:  "session: id is required",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.session.Validate()
			if tc.expErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.expErr)
			assert.Equal(t, tc.expMsg, err.Error())
		})
	}
}
