package repository

import (
	"context"

	"loadmanagement/internal/domain/models"
)

// Repositories groups every repository port, implemented in infra.
type Repositories struct {
	StationRepo StationRepository
}

// StationRepository stores the single station managed by this process.
type StationRepository interface {
	// Get returns a copy of the station, or models.ErrStationNotConfigured.
	Get(context.Context) (models.Station, error)
	// Save replaces the station.
	Save(context.Context, models.Station) error
}
