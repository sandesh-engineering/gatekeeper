// Package permits
package permits

import (
	"context"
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

// acquirePermit godoc
//
//	@Summary		Acquire a permit
//	@Description	Asks for admission to run one operation on a shared resource. A permit is granted only if the global, product and tenant limits all have room.
//	@Description	Send a new idempotency_key per operation and reuse it on retries: a retry returns the original permit instead of taking another slot.
//	@Description	With wait_timeout_ms > 0 (and waiting enabled for the resource) the request waits up to that long, capped by the resource policy, for a slot to free up.
//	@Description	Release the permit when the operation finishes; otherwise it expires at expires_at.
//	@Tags			Permits
//	@Accept			json
//	@Produce		json
//	@Param			request	body		AcquireRequest	true	"Who is asking, for which resource, and how long they are willing to wait"
//	@Success		201		{object}	Permit			"Permit granted, or the original permit on a retry with the same idempotency_key"
//	@Failure		400		{object}	ErrorResponse	"VALIDATION_FAILED: the body is missing fields or has invalid values (see details)"
//	@Failure		404		{object}	ErrorResponse	"NOT_FOUND: unknown resource"
//	@Failure		429		{object}	ErrorResponse	"CAPACITY_EXCEEDED: a limit is full and the request did not wait (or the waiting line is full). WAIT_TIMEOUT: no slot freed up within the wait"
//	@Failure		500		{object}	ErrorResponse	"INTERNAL_SERVER_ERROR"
//	@Header			all		{string}	X-Request-ID	"Server-generated ID of this request, for support and logs"
//	@Router			/permits/acquire [post]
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
		/* The client left while waiting: not a server error, and there's nobody to respond to */
		if errors.Is(err, context.Canceled) {
			log.Info("Client cancelled while waiting for a permit")

			return
		}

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

// releasePermit godoc
//
//	@Summary		Release a permit
//	@Description	Gives the permit's slot back so another operation can use it. Call it when the operation finishes, including when it fails (e.g. in a finally/defer).
//	@Description	Idempotent: releasing an already released permit succeeds again without freeing a second slot, so retries are safe.
//	@Tags			Permits
//	@Produce		json
//	@Param			id	path		string			true	"Permit ID returned by acquire"	Format(uuid)
//	@Success		200	{object}	Permit			"The permit, now with status released (also on a repeated release)"
//	@Failure		400	{object}	ErrorResponse	"VALIDATION_FAILED: the ID is not a valid UUID"
//	@Failure		404	{object}	ErrorResponse	"NOT_FOUND: no permit with this ID"
//	@Failure		500	{object}	ErrorResponse	"INTERNAL_SERVER_ERROR"
//	@Header			all	{string}	X-Request-ID	"Server-generated ID of this request, for support and logs"
//	@Router			/permits/{id}/release [post]
func (h *PermitHandler) releasePermit(ctx *gin.Context) {
	log := h.logger.With("request_id", ctx.GetString(middleware.RequestIdKey))

	var param ReleaseRequest

	if err := ctx.ShouldBindUri(&param); err != nil {
		log.Warn("Request param validation failed", "error", err)
		ctx.JSON(http.StatusBadRequest, errorResponse("VALIDATION_FAILED", "Request param validation failed", validation.FormatValidationErrors(err)))

		return
	}

	permit, err := h.permitService.Release(ctx.Request.Context(), param.PermitId.String())
	if err != nil {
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

	ctx.JSON(http.StatusOK, permit)
}

func (h *PermitHandler) renewPermit(ctx *gin.Context) {
}

/*
Same {"error": {...}} shape as the recovery middleware, so every error response looks alike.
Typed structs instead of gin.H so the API docs can show the shape; the JSON is unchanged.
*/
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code    string            `json:"code" example:"CAPACITY_EXCEEDED"` // Stable, machine-readable: branch on this, not on message
	Message string            `json:"message" example:"No capacity available, retry later"`
	Details map[string]string `json:"details,omitempty"` // Only for VALIDATION_FAILED: field name => failed rule
}

func errorResponse(code, message string, details map[string]string) ErrorResponse {
	return ErrorResponse{Error: ErrorBody{Code: code, Message: message, Details: details}}
}
