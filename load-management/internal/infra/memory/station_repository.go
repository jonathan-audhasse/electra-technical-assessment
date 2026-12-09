package memory

import (
	"context"
	"log"
	"sync"

	"loadmanagement/internal/domain/models"
	"loadmanagement/internal/domain/repository"
)

// stationRepository keeps the station in process memory. It stores and
// returns deep copies, so no caller can change the stored state by accident.
// State is lost on restart: the configuration is reloaded from file and
// chargers re-send their sessions.
type stationRepository struct {
	mu      sync.RWMutex
	station *models.Station
}

// NewStationRepository instantiates an empty station repository.
func NewStationRepository() repository.StationRepository {
	return &stationRepository{}
}

func (r *stationRepository) Get(_ context.Context) (models.Station, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.station == nil {
		log.Println("station repository: no station stored yet")
		return models.Station{}, models.ErrStationNotConfigured
	}
	return r.station.Clone(), nil
}

func (r *stationRepository) Save(_ context.Context, st models.Station) error {
	clone := st.Clone()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.station == nil {
		log.Printf("station repository: station %q stored", st.ID)
	}
	r.station = &clone
	return nil
}
