package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Sessions used by the step tests (the station fixtures newStation and plug are in allocator_test.go): s1 and s2 share charger ch1, s3 is on ch2.
var (
	s1 = session{connectorID: "c1", chargerID: "ch1", limitKW: 100}
	s2 = session{connectorID: "c2", chargerID: "ch1", limitKW: 300}
	s3 = session{connectorID: "c3", chargerID: "ch2", limitKW: 300}
)

// newTestAllocation returns an allocation where every session starts at 0 kW.
func newTestAllocation(gridLeftKW int, chargerLeftKW map[string]int, sessions ...session) *allocation {
	a := &allocation{sessions: sessions, connectorAllocatedKW: map[string]int{}, chargerLeftKW: chargerLeftKW, gridLeftKW: gridLeftKW}
	for _, s := range sessions {
		a.connectorAllocatedKW[s.connectorID] = 0
	}
	return a
}

func TestNewMaxMinAllocator(t *testing.T) {
	var allocator Allocator = NewMaxMinAllocator()
	assert.NotNil(t, allocator)
}

func TestNewAllocation(t *testing.T) {
	t.Run("empty station: no session, the whole grid and every charger left", func(t *testing.T) {
		a := newAllocation(newStation())

		assert.Empty(t, a.sessions)
		assert.Empty(t, a.connectorAllocatedKW)
		assert.Equal(t, map[string]int{"ch1": 300, "ch2": 300}, a.chargerLeftKW)
		assert.Equal(t, 400, a.gridLeftKW)
	})

	t.Run("sessions in station order, limited by request, connector and charger", func(t *testing.T) {
		st := newStation()
		st.Chargers[1].MaxPowerKW = 120 // ch2 is the lowest limit for c4
		st.Chargers[0].Connectors[1].MaxPowerKW = 150
		plug(&st, "c4", 300) // charger limit: 120
		plug(&st, "c2", 300) // connector limit: 150
		plug(&st, "c1", 50)  // request: 50

		a := newAllocation(st)

		assert.Equal(t, []session{
			{connectorID: "c1", chargerID: "ch1", limitKW: 50},
			{connectorID: "c2", chargerID: "ch1", limitKW: 150},
			{connectorID: "c4", chargerID: "ch2", limitKW: 120},
		}, a.sessions)
		assert.Equal(t, map[string]int{"c1": 0, "c2": 0, "c4": 0}, a.connectorAllocatedKW)
	})

	t.Run("a session on an unavailable connector or charger stays at 0 and cannot grow", func(t *testing.T) {
		st := newStation()
		plug(&st, "c1", 100)
		plug(&st, "c3", 100)
		st.Chargers[0].Connectors[0].Available = false // c1 faulted
		st.Chargers[1].Available = false               // ch2 (c3) faulted

		a := newAllocation(st)

		assert.Empty(t, a.sessions)
		assert.Equal(t, map[string]int{"c1": 0, "c3": 0}, a.connectorAllocatedKW)
	})
}

func TestAllocation_canGrow(t *testing.T) {
	testCases := []struct {
		name          string
		allocatedKW   int
		chargerLeftKW int
		exp           bool
	}{
		{name: "below its limit, charger has power left", allocatedKW: 50, chargerLeftKW: 10, exp: true},
		{name: "at its limit", allocatedKW: 100, chargerLeftKW: 10, exp: false},
		{name: "charger exhausted", allocatedKW: 50, chargerLeftKW: 0, exp: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestAllocation(400, map[string]int{"ch1": tc.chargerLeftKW}, s1)
			a.connectorAllocatedKW["c1"] = tc.allocatedKW

			assert.Equal(t, tc.exp, a.canGrow(s1))
		})
	}
}

func TestAllocation_growingSessions(t *testing.T) {
	t.Run("only the sessions that can grow, in station order", func(t *testing.T) {
		a := newTestAllocation(400, map[string]int{"ch1": 300, "ch2": 300}, s1, s2, s3)
		a.connectorAllocatedKW["c1"] = 100 // s1 reached its limit

		assert.Equal(t, []session{s2, s3}, a.growingSessions())
	})

	t.Run("none when every session is at its limit", func(t *testing.T) {
		a := newTestAllocation(400, map[string]int{"ch1": 300}, s1)
		a.connectorAllocatedKW["c1"] = 100

		assert.Empty(t, a.growingSessions())
	})
}

func TestAllocation_equalStep(t *testing.T) {
	testCases := []struct {
		name          string
		gridLeftKW    int
		chargerLeftKW map[string]int
		growing       []session
		exp           int
	}{
		{
			name:          "the grid is the limit: shared equally",
			gridLeftKW:    400,
			chargerLeftKW: map[string]int{"ch1": 300, "ch2": 300},
			growing:       []session{s2, s3},
			exp:           200,
		},
		{
			name:          "a charger is the limit: shared between its sessions",
			gridLeftKW:    1000,
			chargerLeftKW: map[string]int{"ch1": 300, "ch2": 300},
			growing:       []session{s2, {connectorID: "c4", chargerID: "ch1", limitKW: 300}, s3},
			exp:           150,
		},
		{
			name:          "a session limit is the lowest: nobody gets more than it can take",
			gridLeftKW:    400,
			chargerLeftKW: map[string]int{"ch1": 300, "ch2": 300},
			growing:       []session{s1, s3},
			exp:           100,
		},
		{
			name:          "fewer kW than sessions: 0, the leftover is handed out separately",
			gridLeftKW:    2,
			chargerLeftKW: map[string]int{"ch1": 300, "ch2": 300},
			growing:       []session{s1, s2, s3},
			exp:           0,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestAllocation(tc.gridLeftKW, tc.chargerLeftKW, tc.growing...)
			assert.Equal(t, tc.exp, a.equalStep(tc.growing))
		})
	}
}

func TestAllocation_giveEach(t *testing.T) {
	a := newTestAllocation(400, map[string]int{"ch1": 300, "ch2": 300}, s1, s2, s3)

	a.giveEach([]session{s2, s3}, 50)

	assert.Equal(t, map[string]int{"c1": 0, "c2": 50, "c3": 50}, a.connectorAllocatedKW)
	assert.Equal(t, map[string]int{"ch1": 250, "ch2": 250}, a.chargerLeftKW)
	assert.Equal(t, 300, a.gridLeftKW)
}

func TestAllocation_handOutLeftover(t *testing.T) {
	t.Run("one kW each in station order until the grid is empty", func(t *testing.T) {
		a := newTestAllocation(2, map[string]int{"ch1": 300, "ch2": 300}, s1, s2, s3)

		a.handOutLeftover([]session{s1, s2, s3})

		assert.Equal(t, map[string]int{"c1": 1, "c2": 1, "c3": 0}, a.connectorAllocatedKW)
		assert.Equal(t, 0, a.gridLeftKW)
	})

	t.Run("a session that cannot grow is skipped", func(t *testing.T) {
		a := newTestAllocation(2, map[string]int{"ch1": 300, "ch2": 300}, s1, s2, s3)
		a.connectorAllocatedKW["c1"] = 100 // s1 at its limit

		a.handOutLeftover([]session{s1, s2, s3})

		assert.Equal(t, map[string]int{"c1": 100, "c2": 1, "c3": 1}, a.connectorAllocatedKW)
	})
}

func TestAllocation_give(t *testing.T) {
	a := newTestAllocation(400, map[string]int{"ch1": 300}, s1)

	a.give(s1, 30)

	assert.Equal(t, 30, a.connectorAllocatedKW["c1"])
	assert.Equal(t, 270, a.chargerLeftKW["ch1"])
	assert.Equal(t, 370, a.gridLeftKW)
}
