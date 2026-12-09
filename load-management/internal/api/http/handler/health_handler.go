package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type healthHandler struct{}

func NewHealthHandler() *healthHandler {
	return &healthHandler{}
}

func (h *healthHandler) RegisterHealthRoutes(r *gin.Engine) {
	r.GET("/health", h.Health)
}

// HealthResponse is the body of GET /health.
type HealthResponse struct {
	Status string `json:"status" example:"ok"`
}

// Health godoc
//
//	@Summary		Health check
//	@Description	Tells that the service is up and able to answer (used by the Docker healthcheck).
//	@Tags			Health
//	@Produce		json
//	@Success		200	{object}	HealthResponse
//	@Router			/health [get]
func (h *healthHandler) Health(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, HealthResponse{Status: "ok"})
}
