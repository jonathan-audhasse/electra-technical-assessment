package bootstrap

import (
	"loadmanagement/internal/application"
	"loadmanagement/internal/application/station"
	"loadmanagement/internal/domain/services"
)

// NewApplications instantiates the applications.
func NewApplications(infra *Infrastructure) *application.Applications {
	return &application.Applications{
		StationService: station.NewStationService(infra.UoW, infra.Repos.StationRepo, services.NewMaxMinAllocator()),
	}
}
