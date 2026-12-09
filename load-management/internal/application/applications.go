package application

import "loadmanagement/internal/application/station"

// Applications holds the use cases the driving adapters (HTTP) call.
type Applications struct {
	StationService *station.StationService
}
