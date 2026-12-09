package memory

import "loadmanagement/internal/domain/repository"

// NewRepositories instantiates the in-memory repositories.
func NewRepositories() *repository.Repositories {
	return &repository.Repositories{
		StationRepo: NewStationRepository(),
	}
}
