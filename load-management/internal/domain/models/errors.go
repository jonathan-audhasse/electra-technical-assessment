package models

import "errors"

// Configuration errors: the station description is invalid (see Station.Validate).
var (
	ErrInvalidID          = errors.New("id is required")
	ErrNegativePower      = errors.New("power must be >= 0 kW")
	ErrDuplicateCharger   = errors.New("duplicate charger id")
	ErrDuplicateConnector = errors.New("duplicate connector id")
)

// Event errors: a charger event cannot be applied to the current state.
var (
	ErrInvalidRequest       = errors.New("invalid request")
	ErrStationNotConfigured = errors.New("station is not configured")
	ErrConnectorNotFound    = errors.New("connector not found")
	ErrConnectorUnavailable = errors.New("connector unavailable")
	ErrConnectorOccupied    = errors.New("connector already has an active session")
	ErrNoActiveSession      = errors.New("connector has no active session")
)
