package station

import (
	"fmt"

	"loadmanagement/internal/domain/models"
)

const (
	StatusAvailable   = "available"
	StatusCharging    = "charging"
	StatusUnavailable = "unavailable"
)

// StartSessionRequest is the session a charger puts on a connector when a
// vehicle connects.
type StartSessionRequest struct {
	// SessionID is given by the charger; sending it again is a retry.
	SessionID string `json:"session_id" example:"session-42"`
	// RequestedPowerKW is the effective demand: vehicle limit and charging curve already applied.
	RequestedPowerKW *int `json:"requested_power_kw" example:"300" minimum:"0"`
}

// Validate checks that every field is present. The values (session id, power)
// are checked by the domain (see models.Session.Validate).
func (r StartSessionRequest) Validate() error {
	if r.RequestedPowerKW == nil {
		return fmt.Errorf("%w: requested_power_kw is required", models.ErrInvalidRequest)
	}
	return nil
}

// ToSessionModel parses the request to a new session. Call Validate first.
func (r StartSessionRequest) ToSessionModel() models.Session {
	return models.Session{ID: r.SessionID, RequestedPowerKW: *r.RequestedPowerKW}
}

// UpdateDemandRequest changes the power the vehicle of a session asks for.
type UpdateDemandRequest struct {
	RequestedPowerKW *int `json:"requested_power_kw" example:"40" minimum:"0"`
}

// Validate checks that the requested power is present. Its value is checked by
// the domain (see models.Station.UpdateDemand).
func (r UpdateDemandRequest) Validate() error {
	if r.RequestedPowerKW == nil {
		return fmt.Errorf("%w: requested_power_kw is required", models.ErrInvalidRequest)
	}
	return nil
}

// AvailabilityRequest reports a connector fault (false) or recovery (true).
type AvailabilityRequest struct {
	Available *bool `json:"available" example:"false"`
}

// Validate checks that the availability is present: false is a value, not a
// missing field.
func (r AvailabilityRequest) Validate() error {
	if r.Available == nil {
		return fmt.Errorf("%w: available is required", models.ErrInvalidRequest)
	}
	return nil
}

// ConnectorResponse is the live state of one connector.
type ConnectorResponse struct {
	ChargerID   string `json:"charger_id" example:"charger-1"`
	ConnectorID string `json:"connector_id" example:"c1"`
	Status      string `json:"status" enums:"available,charging,unavailable" example:"charging"`
	// MaxPowerKW is the hardware limit: min(connector, charger).
	MaxPowerKW       int    `json:"max_power_kw" example:"300"`
	SessionID        string `json:"session_id,omitempty" example:"session-42"`
	RequestedPowerKW int    `json:"requested_power_kw" example:"300"`
	// AllocatedPowerKW is the power the session may deliver right now.
	AllocatedPowerKW int `json:"allocated_power_kw" example:"200"`
}

// StationResponse is the live state of the station, for OPS.
type StationResponse struct {
	StationID      string `json:"station_id" example:"electra-demo"`
	GridCapacityKW int    `json:"grid_capacity_kw" example:"400"`
	// TotalAllocatedKW is the overall station load.
	TotalAllocatedKW int `json:"total_allocated_kw" example:"400"`
	// AvailablePowerKW is the grid capacity not allocated yet.
	AvailablePowerKW int                 `json:"available_power_kw" example:"0"`
	Connectors       []ConnectorResponse `json:"connectors"`
}

// FromModelToConnectorResponse maps one connector to its response.
func FromModelToConnectorResponse(ch models.Charger, c models.Connector) ConnectorResponse {
	res := ConnectorResponse{
		ChargerID:   ch.ID,
		ConnectorID: c.ID,
		Status:      StatusAvailable,
		MaxPowerKW:  min(c.MaxPowerKW, ch.MaxPowerKW),
	}
	if c.Session != nil {
		res.Status = StatusCharging
		res.SessionID = c.Session.ID
		res.RequestedPowerKW = c.Session.RequestedPowerKW
		res.AllocatedPowerKW = c.Session.AllocatedPowerKW
	}
	if !ch.Available || !c.Available {
		res.Status = StatusUnavailable
	}
	return res
}

// FromModelToStationResponse maps the station to the OPS view.
func FromModelToStationResponse(st models.Station) StationResponse {
	res := StationResponse{StationID: st.ID, GridCapacityKW: st.GridCapacityKW, Connectors: []ConnectorResponse{}}
	for _, ch := range st.Chargers {
		for _, c := range ch.Connectors {
			cr := FromModelToConnectorResponse(ch, c)
			res.TotalAllocatedKW += cr.AllocatedPowerKW
			res.Connectors = append(res.Connectors, cr)
		}
	}
	res.AvailablePowerKW = max(st.GridCapacityKW-res.TotalAllocatedKW, 0)
	return res
}
