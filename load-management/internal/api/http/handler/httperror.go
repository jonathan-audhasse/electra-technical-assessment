package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"loadmanagement/internal/domain/models"
)

// HTTPError is the body of every error response.
type HTTPError struct {
	// INVALID_REQUEST (400), NOT_FOUND (404), CONFLICT_ERROR (409), INTERNAL_ERROR (500)
	Code    string `json:"code" example:"CONFLICT_ERROR"`
	Message string `json:"message" example:"connector already has an active session: \"c1\""`
}

// HandleError formats an application error into the appropriate client error.
func HandleError(ctx *gin.Context, err error) {
	if err == nil {
		return
	}

	switch {
	case errors.Is(err, models.ErrInvalidRequest),
		errors.Is(err, models.ErrInvalidID),
		errors.Is(err, models.ErrNegativePower),
		errors.Is(err, models.ErrDuplicateCharger),
		errors.Is(err, models.ErrDuplicateConnector):
		ctx.JSON(http.StatusBadRequest, HTTPError{Code: "INVALID_REQUEST", Message: err.Error()})
		return
	case errors.Is(err, models.ErrConnectorNotFound),
		errors.Is(err, models.ErrNoActiveSession),
		errors.Is(err, models.ErrStationNotConfigured):
		ctx.JSON(http.StatusNotFound, HTTPError{Code: "NOT_FOUND", Message: err.Error()})
		return
	case errors.Is(err, models.ErrConnectorOccupied),
		errors.Is(err, models.ErrConnectorUnavailable):
		ctx.JSON(http.StatusConflict, HTTPError{Code: "CONFLICT_ERROR", Message: err.Error()})
		return
	}

	log.Printf("internal error: %v", err)
	ctx.JSON(http.StatusInternalServerError, HTTPError{Code: "INTERNAL_ERROR", Message: "internal server error"})
}
