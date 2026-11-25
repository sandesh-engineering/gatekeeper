package policy

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/sandesh-engineering/gatekeeper.git/internal/shared/httpx"
)

type PolicyHandler struct {
	policyService PolicyService
	logger        *slog.Logger
}

func NewPolicyHandler(s PolicyService, l *slog.Logger) *PolicyHandler {
	return &PolicyHandler{
		policyService: s,
		logger:        l,
	}
}

func (h *PolicyHandler) getPolicy(ctx *gin.Context) {
	log := httpx.RequestLogger(ctx, h.logger)

	var param PolicyIdParam
	if !httpx.Bind(ctx, log, ctx.ShouldBindUri, &param) {
		return
	}

	policy, err := h.policyService.GetPolicy(ctx.Request.Context(), param.ID)
	if err != nil {
		httpx.RespondError(ctx, log, "Get policy", err)
		return
	}

	ctx.JSON(http.StatusOK, policy)
}

func (h *PolicyHandler) createPolicy(ctx *gin.Context) {
	log := httpx.RequestLogger(ctx, h.logger)

	var req CreatePolicyRequest
	if !httpx.Bind(ctx, log, ctx.ShouldBindJSON, &req) {
		return
	}

	policy, err := h.policyService.CreatePolicy(ctx.Request.Context(), req.toModel())
	if err != nil {
		httpx.RespondError(ctx, log, "Create policy", err)
		return
	}

	ctx.JSON(http.StatusCreated, policy)
}

func (h *PolicyHandler) updatePolicy(ctx *gin.Context) {
	log := httpx.RequestLogger(ctx, h.logger)

	var param PolicyIdParam
	if !httpx.Bind(ctx, log, ctx.ShouldBindUri, &param) {
		return
	}

	var req UpdatePolicyRequest
	if !httpx.Bind(ctx, log, ctx.ShouldBindJSON, &req) {
		return
	}

	policy, err := h.policyService.UpdatePolicy(ctx.Request.Context(), param.ID, req.toModel())
	if err != nil {
		httpx.RespondError(ctx, log, "Update policy", err)
		return
	}

	ctx.JSON(http.StatusOK, policy)
}

func (h *PolicyHandler) deletePolicy(ctx *gin.Context) {
	log := httpx.RequestLogger(ctx, h.logger)

	var param PolicyIdParam
	if !httpx.Bind(ctx, log, ctx.ShouldBindUri, &param) {
		return
	}

	if err := h.policyService.DeletePolicy(ctx.Request.Context(), param.ID); err != nil {
		httpx.RespondError(ctx, log, "Delete policy", err)
		return
	}

	ctx.Status(http.StatusNoContent)
}
