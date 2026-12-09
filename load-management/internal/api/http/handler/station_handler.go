package handler

import (
	"fmt"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"loadmanagement/internal/application/station"
	"loadmanagement/internal/domain/models"
)

type stationHandler struct {
	service *station.StationService
}

func NewStationHandler(service *station.StationService) *stationHandler {
	return &stationHandler{service: service}
}

// RegisterStationRoutes declares the routes. They follow the Station aggregate:
// the station is a single resource (one per process), its connectors are under
// it, and a connector holds at most one session, a single sub-resource.
//
//	OPS
//	  GET    /station                            live state of the station: every connector + totals
//	  GET    /station/connectors                 live state of every connector
//	  GET    /station/connectors/:id             live state of one connector
//
//	Charger events
//	  PUT    /station/connectors/:id/session     vehicle connects (idempotent: a retry refreshes the demand)
//	  PATCH  /station/connectors/:id/session     vehicle demand changes (charging curve)
//	  DELETE /station/connectors/:id/session     vehicle disconnects (idempotent)
//	  PATCH  /station/connectors/:id             connector fault / recovery
func (h *stationHandler) RegisterStationRoutes(r *gin.Engine) {
	st := r.Group("/station")
	st.GET("", h.GetStation)
	st.GET("/connectors", h.ListConnectors)

	c := st.Group("/connectors/:id")
	c.GET("", h.GetConnector)
	c.PATCH("", h.SetAvailability)
	c.PUT("/session", h.StartSession)
	c.PATCH("/session", h.UpdateDemand)
	c.DELETE("/session", h.StopSession)
}

// GetStation godoc
//
//	@Summary		Live state of the station
//	@Description	Every connector (status, requested and allocated power), the total allocated power
//	@Description	and the power still available on the grid. Used by Electra OPS.
//	@Tags			OPS
//	@Produce		json
//	@Success		200	{object}	station.StationResponse
//	@Failure		404	{object}	HTTPError	"station not configured"
//	@Router			/station [get]
func (h *stationHandler) GetStation(ctx *gin.Context) {
	res, err := h.service.GetStation(ctx.Request.Context())
	if err != nil {
		HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

// ListConnectors godoc
//
//	@Summary		Live state of every connector
//	@Description	Every connector of the station, in station order (chargers, then connectors):
//	@Description	status, requested and allocated power.
//	@Tags			OPS
//	@Produce		json
//	@Success		200	{array}		station.ConnectorResponse
//	@Failure		404	{object}	HTTPError	"station not configured"
//	@Router			/station/connectors [get]
func (h *stationHandler) ListConnectors(ctx *gin.Context) {
	res, err := h.service.ListConnectors(ctx.Request.Context())
	if err != nil {
		HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

// GetConnector godoc
//
//	@Summary		Live state of one connector
//	@Description	The connector's status and the power its session may deliver right now. A charger
//	@Description	can poll it to learn that its allocation changed because of another session.
//	@Tags			OPS
//	@Produce		json
//	@Param			id	path		string	true	"connector id"	example(c1)
//	@Success		200	{object}	station.ConnectorResponse
//	@Failure		404	{object}	HTTPError	"unknown connector"
//	@Router			/station/connectors/{id} [get]
func (h *stationHandler) GetConnector(ctx *gin.Context) {
	res, err := h.service.GetConnector(ctx.Request.Context(), ctx.Param("id"))
	if err != nil {
		HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

// StartSession godoc
//
//	@Summary		Vehicle connects
//	@Description	Puts the session on the connector and re-allocates every session at once.
//	@Description	The answer carries the power this connector may deliver. Idempotent: sending the
//	@Description	same session_id again is a retry that only refreshes the demand (200).
//	@Tags			Charger events
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"connector id"	example(c1)
//	@Param			body	body		station.StartSessionRequest	true	"session id and demand"
//	@Success		201		{object}	station.ConnectorResponse	"session created"
//	@Success		200		{object}	station.ConnectorResponse	"same session sent again: demand refreshed"
//	@Failure		400		{object}	HTTPError					"invalid body: missing field, negative power, unknown field"
//	@Failure		404		{object}	HTTPError					"unknown connector"
//	@Failure		409		{object}	HTTPError					"connector unavailable or used by another session"
//	@Router			/station/connectors/{id}/session [put]
func (h *stationHandler) StartSession(ctx *gin.Context) {
	var req station.StartSessionRequest
	if !bind(ctx, &req) {
		return
	}
	res, created, err := h.service.StartSession(ctx.Request.Context(), ctx.Param("id"), req)
	if err != nil {
		HandleError(ctx, err)
		return
	}
	if !created {
		ctx.JSON(http.StatusOK, res)
		return
	}
	ctx.JSON(http.StatusCreated, res)
}

// UpdateDemand godoc
//
//	@Summary		Vehicle demand changes
//	@Description	The vehicle asks for a different power (charging curve, taper near full SoC).
//	@Description	Every session is re-allocated at once: power freed here goes to the others.
//	@Tags			Charger events
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"connector id"	example(c1)
//	@Param			body	body		station.UpdateDemandRequest	true	"new demand"
//	@Success		200		{object}	station.ConnectorResponse
//	@Failure		400		{object}	HTTPError	"invalid body: missing field, negative power, unknown field"
//	@Failure		404		{object}	HTTPError	"unknown connector or no active session"
//	@Router			/station/connectors/{id}/session [patch]
func (h *stationHandler) UpdateDemand(ctx *gin.Context) {
	var req station.UpdateDemandRequest
	if !bind(ctx, &req) {
		return
	}
	res, err := h.service.UpdateDemand(ctx.Request.Context(), ctx.Param("id"), req)
	if err != nil {
		HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

// StopSession godoc
//
//	@Summary		Vehicle disconnects
//	@Description	Ends the session; its power goes to the other sessions at once.
//	@Description	Idempotent: disconnecting an idle connector is not an error.
//	@Tags			Charger events
//	@Param			id	path	string	true	"connector id"	example(c1)
//	@Success		204	"session ended"
//	@Failure		404	{object}	HTTPError	"unknown connector"
//	@Router			/station/connectors/{id}/session [delete]
func (h *stationHandler) StopSession(ctx *gin.Context) {
	if err := h.service.StopSession(ctx.Request.Context(), ctx.Param("id")); err != nil {
		HandleError(ctx, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

// SetAvailability godoc
//
//	@Summary		Connector fault or recovery
//	@Description	available=false reports a fault: the connector's session is dropped so it cannot
//	@Description	hold phantom power, and new sessions are refused (409) until available=true.
//	@Tags			Charger events
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"connector id"	example(c1)
//	@Param			body	body		station.AvailabilityRequest	true	"new availability"
//	@Success		200		{object}	station.ConnectorResponse
//	@Failure		400		{object}	HTTPError	"invalid body"
//	@Failure		404		{object}	HTTPError	"unknown connector"
//	@Router			/station/connectors/{id} [patch]
func (h *stationHandler) SetAvailability(ctx *gin.Context) {
	var req station.AvailabilityRequest
	if !bind(ctx, &req) {
		return
	}
	res, err := h.service.SetConnectorAvailability(ctx.Request.Context(), ctx.Param("id"), req)
	if err != nil {
		HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

// bind checks the request format; business validation is done by the service.
func bind(ctx *gin.Context, req any) bool {
	if err := ctx.ShouldBindJSON(req); err != nil {
		log.Printf("validation failure: error=%v", err)
		HandleError(ctx, fmt.Errorf("%w: %v", models.ErrInvalidRequest, err))
		return false
	}
	return true
}
