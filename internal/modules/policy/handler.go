package policy

import (
	"log/slog"

	"github.com/gin-gonic/gin"
)

type PolicyHandler struct {
	policyService PolicyService
	logger 	  *slog.Logger
}

func NewPolicyHandler(s PolicyService, l *slog.Logger) *PolicyHandler {
	return &PolicyHandler{
		policyService: s,
		logger:        l,
	}
}

func (h *PolicyHandler) getPolicy(ctx *gin.Context) {

}

func (h *PolicyHandler) createPolicy(ctx *gin.Context) {
}

func (h *PolicyHandler) updatePolicy(ctx *gin.Context) {

}

func (h *PolicyHandler) deletePolicy(ctx *gin.Context) {

}