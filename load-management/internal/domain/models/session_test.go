package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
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
