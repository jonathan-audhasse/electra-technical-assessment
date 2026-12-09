// Package services holds the domain services: stateless business logic that
// works on the models but belongs to none of them.
package services

import (
	"loadmanagement/internal/domain/models"
)

// Allocator decides how much power each connector may deliver. It is the
// allocation policy: the application recomputes the whole station with it on
// every event.
type Allocator interface {
	// Allocate returns the power in kW of every connector that holds a session,
	// keyed by connector id. Connectors without a session are not in the result.
	// Each session gets at most its request and its connector's limit, the
	// sessions of a charger together at most the charger's limit, and all of
	// them together at most the grid capacity. The station is read, never
	// modified.
	Allocate(station models.Station) map[string]int
}

// MaxMinAllocator implements max-min fairness by "progressive filling", in
// whole kW: every session rises at the same rate until it hits its own limit
// (request or connector limit), its charger's limit, or the grid limit. Power a
// session cannot use goes to the others.
//
// When fewer kW are left than sessions can share equally (e.g. 400 kW for 3
// sessions), the leftover kW are handed out one at a time in station order
// (chargers, then connectors, as configured): 134 / 133 / 133. Shares never
// differ by more than 1 kW and no power is wasted.
type MaxMinAllocator struct{}

// NewMaxMinAllocator returns the max-min fairness allocator. It holds no state,
// so one instance can serve every station and every event.
func NewMaxMinAllocator() *MaxMinAllocator { return &MaxMinAllocator{} }

// Allocate implements Allocator with progressive filling:
//
//  1. every session starts at 0 kW (newAllocation);
//  2. while grid power is left, the sessions that can still grow
//     (growingSessions) all receive the same step, as large as the grid, their
//     chargers and their own limits allow (equalStep, giveEach);
//  3. when that step is 0 kW (fewer kW left than sessions), the leftover kW are
//     handed out one at a time in station order (handOutLeftover).
//
// It stops when the grid is exhausted or no session can grow. It always stops:
// every round gives at least 1 kW and the grid is finite. A session on an
// unavailable charger or connector gets 0 kW.
func (MaxMinAllocator) Allocate(st models.Station) map[string]int {
	a := newAllocation(st)
	for a.gridLeftKW > 0 {
		growing := a.growingSessions()
		if len(growing) == 0 {
			break
		}
		if step := a.equalStep(growing); step > 0 {
			a.giveEach(growing, step)
		} else {
			a.handOutLeftover(growing)
		}
	}
	return a.connectorAllocatedKW
}

// session is an active session the allocator can give power to, reduced to
// what the allocation needs.
type session struct {
	// connectorID identifies the session: one connector holds at most one session.
	connectorID string
	// chargerID is the charger whose power the session shares with the other
	// connectors of that charger.
	chargerID string
	// limitKW is the most the session may receive:
	// min(requested power, connector limit, charger limit).
	limitKW int
}

// allocation is the working state of one Allocate call. It is created by
// newAllocation and changed only by give, so the three budgets always stay
// consistent: every kW given is added to one session and taken from its
// charger and from the grid.
type allocation struct {
	// sessions are the sessions that may receive power, in station order
	// (chargers, then connectors, as configured). The order breaks ties when
	// the leftover kW are handed out.
	sessions []session
	// connectorAllocatedKW is the power given so far, by connector id. It also holds the
	// sessions that cannot receive power (unavailable hardware) at 0 kW, and is
	// the result of Allocate.
	connectorAllocatedKW map[string]int
	// chargerLeftKW is the power each charger can still deliver, by charger id.
	chargerLeftKW map[string]int
	// gridLeftKW is the grid power not given yet.
	gridLeftKW int
}

// newAllocation prepares the allocation of a station: every session at 0 kW,
// every charger and the grid at their full capacity.
//
// A connector without a session is ignored. A session on an unavailable charger
// or connector is put in allocatedKW at 0 kW but not in sessions, so it never
// grows.
func newAllocation(st models.Station) *allocation {
	a := &allocation{connectorAllocatedKW: map[string]int{}, chargerLeftKW: map[string]int{}, gridLeftKW: st.GridCapacityKW}
	for _, ch := range st.Chargers {
		a.chargerLeftKW[ch.ID] = ch.MaxPowerKW
		for _, c := range ch.Connectors {
			if c.Session == nil {
				continue
			}
			a.connectorAllocatedKW[c.ID] = 0
			if ch.Available && c.Available {
				limit := min(c.Session.RequestedPowerKW, c.MaxPowerKW, ch.MaxPowerKW)
				a.sessions = append(a.sessions, session{c.ID, ch.ID, limit})
			}
		}
	}
	return a
}

// canGrow reports whether the session can take at least 1 kW more: it is below
// its own limit and its charger still has power left. The grid is checked by
// the callers.
func (a *allocation) canGrow(s session) bool {
	return a.connectorAllocatedKW[s.connectorID] < s.limitKW && a.chargerLeftKW[s.chargerID] > 0
}

// growingSessions returns the sessions that can still take more power (see
// canGrow), in station order. It returns nil when none can.
func (a *allocation) growingSessions() []session {
	var growing []session
	for _, s := range a.sessions {
		if a.canGrow(s) {
			growing = append(growing, s)
		}
	}
	return growing
}

// equalStep returns the largest number of whole kW that every growing session
// can receive at once without exceeding:
//   - the grid: gridLeftKW shared by all growing sessions;
//   - each charger: its power left shared by its growing sessions;
//   - each session: the room left below its own limit.
//
// It returns 0 when fewer kW are left than sessions to share them (e.g. 2 kW
// for 3 sessions). growing must not be empty.
func (a *allocation) equalStep(growing []session) int {
	sessionsPerCharger := map[string]int{}
	for _, s := range growing {
		sessionsPerCharger[s.chargerID]++
	}

	step := a.gridLeftKW / len(growing)
	for chargerID, n := range sessionsPerCharger {
		step = min(step, a.chargerLeftKW[chargerID]/n)
	}
	for _, s := range growing {
		step = min(step, s.limitKW-a.connectorAllocatedKW[s.connectorID])
	}
	return step
}

// giveEach gives kw to every session of growing. kw must come from equalStep,
// so that no limit is exceeded.
func (a *allocation) giveEach(growing []session, kw int) {
	for _, s := range growing {
		a.give(s, kw)
	}
}

// handOutLeftover gives the last kW one at a time, in station order, to the
// sessions of growing that can still take it, until the grid is empty or every
// session got one (e.g. 400 kW for 3 sessions: 134 / 133 / 133). Sessions
// held back by the same limit therefore differ by at most 1 kW.
func (a *allocation) handOutLeftover(growing []session) {
	for _, s := range growing {
		if a.gridLeftKW > 0 && a.canGrow(s) {
			a.give(s, 1)
		}
	}
}

// give moves kw from the grid and from the session's charger to the session.
// It checks no limit: the callers (giveEach, handOutLeftover) do.
func (a *allocation) give(s session, kw int) {
	a.connectorAllocatedKW[s.connectorID] += kw
	a.chargerLeftKW[s.chargerID] -= kw
	a.gridLeftKW -= kw
}
