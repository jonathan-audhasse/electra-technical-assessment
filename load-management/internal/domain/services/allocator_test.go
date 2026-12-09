package services

import (
	"testing"

	"loadmanagement/internal/domain/models"
)

// station from the brief: 400 kW grid, 2 chargers of 300 kW, 2 connectors each.
// c1, c2 on ch1 and c3, c4 on ch2.
func newStation() models.Station {
	conn := func(id string) models.Connector { return models.Connector{ID: id, MaxPowerKW: 300, Available: true} }
	return models.Station{
		ID:             "st",
		GridCapacityKW: 400,
		Chargers: []models.Charger{
			{ID: "ch1", MaxPowerKW: 300, Available: true, Connectors: []models.Connector{conn("c1"), conn("c2")}},
			{ID: "ch2", MaxPowerKW: 300, Available: true, Connectors: []models.Connector{conn("c3"), conn("c4")}},
		},
	}
}

func plug(st *models.Station, connectorID string, requestedKW int) {
	_, c, _ := st.FindConnector(connectorID)
	c.Session = &models.Session{ID: "s-" + connectorID, RequestedPowerKW: requestedKW}
}

func TestMaxMinAllocator_Allocate(t *testing.T) {
	tests := []struct {
		name  string
		setup func(st *models.Station)
		want  map[string]int
	}{
		{"no session", func(st *models.Station) {}, map[string]int{}},
		{"single vehicle takes all it can (connector limit)",
			func(st *models.Station) { plug(st, "c1", 350) },
			map[string]int{"c1": 300}},
		{"single vehicle asking less gets its request",
			func(st *models.Station) { plug(st, "c1", 120) },
			map[string]int{"c1": 120}},
		{"two vehicles share the grid equally",
			func(st *models.Station) { plug(st, "c1", 300); plug(st, "c3", 300) },
			map[string]int{"c1": 200, "c3": 200}},
		{"slow vehicle frees its share for the other",
			func(st *models.Station) { plug(st, "c1", 50); plug(st, "c3", 400) },
			map[string]int{"c1": 50, "c3": 300}},
		{"two vehicles on one charger share its limit",
			func(st *models.Station) { plug(st, "c1", 300); plug(st, "c2", 300); plug(st, "c3", 100) },
			map[string]int{"c1": 150, "c2": 150, "c3": 100}},
		{"four vehicles, grid is the bottleneck",
			func(st *models.Station) {
				for _, id := range []string{"c1", "c2", "c3", "c4"} {
					plug(st, id, 300)
				}
			},
			map[string]int{"c1": 100, "c2": 100, "c3": 100, "c4": 100}},
		{"unavailable connector gets nothing",
			func(st *models.Station) {
				plug(st, "c1", 300)
				plug(st, "c3", 300)
				st.Chargers[0].Connectors[0].Available = false
			},
			map[string]int{"c1": 0, "c3": 300}},
		{"zero request gets zero",
			func(st *models.Station) { plug(st, "c1", 0); plug(st, "c3", 300) },
			map[string]int{"c1": 0, "c3": 300}},
		{"leftover kW go one at a time in station order: 400 / 3",
			func(st *models.Station) { plug(st, "c1", 300); plug(st, "c3", 300); plug(st, "c4", 300) },
			map[string]int{"c1": 134, "c3": 133, "c4": 133}},
		{"leftover kW respect the charger limit: 2 sessions on a 301 kW charger",
			func(st *models.Station) {
				st.Chargers[0].MaxPowerKW = 301
				plug(st, "c1", 300)
				plug(st, "c2", 300)
			},
			map[string]int{"c1": 151, "c2": 150}},
		{"leftover kW skip a session already at its request",
			func(st *models.Station) {
				st.GridCapacityKW = 101
				plug(st, "c1", 20)
				plug(st, "c3", 300)
				plug(st, "c4", 300)
			},
			// c1 capped at 20; 81 left for c3/c4 (same charger): 41 / 40
			map[string]int{"c1": 20, "c3": 41, "c4": 40}},
		{"one charger only: its two vehicles share its limit",
			func(st *models.Station) {
				st.Chargers = st.Chargers[:1]
				plug(st, "c1", 300)
				plug(st, "c2", 300)
			},
			map[string]int{"c1": 150, "c2": 150}},
		{"zero grid gives nothing",
			func(st *models.Station) { st.GridCapacityKW = 0; plug(st, "c1", 100) },
			map[string]int{"c1": 0}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := newStation()
			tc.setup(&st)
			got := NewMaxMinAllocator().Allocate(st)

			total := 0
			for _, kw := range got {
				total += kw
			}
			if total > st.GridCapacityKW {
				t.Fatalf("total %d exceeds grid %d", total, st.GridCapacityKW)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for id, want := range tc.want {
				if got[id] != want {
					t.Errorf("%s: got %d kW, want %d kW", id, got[id], want)
				}
			}
		})
	}
}

func TestMaxMinAllocatorEmptyStation(t *testing.T) {
	if got := NewMaxMinAllocator().Allocate(models.Station{ID: "empty", GridCapacityKW: 100}); len(got) != 0 {
		t.Fatalf("got %v, want nothing", got)
	}
}
