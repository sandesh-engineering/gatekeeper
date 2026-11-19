package permits

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/sandesh-engineering/gatekeeper.git/internal/middleware"
	"github.com/sandesh-engineering/gatekeeper.git/internal/shared/apperror"
	"github.com/sandesh-engineering/gatekeeper.git/internal/shared/validation"
)

type PermitHandler struct {
	permitService PermitService
	logger        *slog.Logger
}

func NewPermitHandler(s PermitService, l *slog.Logger) *PermitHandler {
	return &PermitHandler{
		permitService: s,
		logger:        l,
	}
}

func (h *PermitHandler) getAllPermits(ctx *gin.Context) {
}

func (h *PermitHandler) getPermit(ctx *gin.Context) {
}

func (h *PermitHandler) acquirePermit(ctx *gin.Context) {
	log := h.logger.With("request_id", ctx.GetString(middleware.RequestIdKey))

	var req AcquireRequest

	/* Early returns for validation errors*/
	if err := ctx.ShouldBindJSON(&req); err != nil {
		log.Warn("Request validation failed", "error", err)
		ctx.JSON(http.StatusBadRequest, errorResponse("VALIDATION_FAILED", "Request validation failed", validation.FormatValidationErrors(err)))

		return
	}

	permit, err := h.permitService.Acquire(ctx.Request.Context(), req)
	if err != nil {
		/* Expected errors (not found, capacity, ...) carry their own status and safe message */
		var appErr *apperror.AppError
		if errors.As(err, &appErr) {
			log.Warn("Acquire permit rejected", "error", err)
			ctx.JSON(appErr.Status, errorResponse(appErr.Code, appErr.Message, nil))

			return
		}

		log.Error("Acquire permit failed", "error", err)
		ctx.JSON(http.StatusInternalServerError, errorResponse("INTERNAL_SERVER_ERROR", "Internal server error", nil))

		return
	}

	ctx.JSON(http.StatusCreated, permit)
}

func (h *PermitHandler) releasePermit(ctx *gin.Context) {
	log := h.logger.With("request_id", ctx.GetString(middleware.RequestIdKey))

	var param ReleaseRequest

	if err := ctx.ShouldBindUri(&param); err != nil {
		log.Warn("Request param validation failed", "error", err)
		ctx.JSON(http.StatusBadRequest, errorResponse("VALIDATION_FAILED", "Request param validation failed", validation.FormatValidationErrors(err)))

		return
	}

	if _, err := h.permitService.Release(ctx.Request.Context(), param.PermitId.String()); err != nil {
		/* Expected errors (not found, capacity, ...) carry their own status and safe message */
		var appErr *apperror.AppError
		if errors.As(err, &appErr) {
			log.Warn("Release permit rejected", "error", err)
			ctx.JSON(appErr.Status, errorResponse(appErr.Code, appErr.Message, nil))

			return
		}

		log.Error("Release permit failed", "error", err)
		ctx.JSON(http.StatusInternalServerError, errorResponse("INTERNAL_SERVER_ERROR", "Internal server error", nil))

		return
	}

	ctx.JSON(http.StatusOK, "Permit released successfully")
}

func (h *PermitHandler) renewPermit(ctx *gin.Context) {
}

/* Same {"error": {...}} shape as the recovery middleware, so every error response looks alike */
func errorResponse(code, message string, details map[string]string) gin.H {
	body := gin.H{"code": code, "message": message}
	if details != nil {
		body["details"] = details
	}

	return gin.H{"error": body}
}
