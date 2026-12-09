package memory

import (
	"context"
	"errors"
	"testing"

	"loadmanagement/internal/domain/models"
)

func TestStationRepository(t *testing.T) {
	ctx := context.Background()
	repo := NewStationRepository()

	if _, err := repo.Get(ctx); !errors.Is(err, models.ErrStationNotConfigured) {
		t.Fatalf("empty repo: want ErrStationNotConfigured, got %v", err)
	}

	st := models.Station{ID: "s", Chargers: []models.Charger{{ID: "ch", Connectors: []models.Connector{{ID: "c"}}}}}
	if err := repo.Save(ctx, st); err != nil {
		t.Fatal(err)
	}

	// mutating what we saved or got must not change the stored station
	got, _ := repo.Get(ctx)
	got.Chargers[0].Connectors[0].Session = &models.Session{ID: "x"}
	st.Chargers[0].ID = "mutated"

	again, _ := repo.Get(ctx)
	if again.Chargers[0].Connectors[0].Session != nil || again.Chargers[0].ID != "ch" {
		t.Fatalf("stored state leaked through a shared reference: %+v", again)
	}
}
