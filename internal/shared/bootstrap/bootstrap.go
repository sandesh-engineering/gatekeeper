package bootstrap

import (
	"log/slog"

	"github.com/sandesh-engineering/gatekeeper.git/internal/modules/permits"
)

/* Handlers holds every module's ready-to-use handler for the router to register */
type Handlers struct {
	Permits *permits.PermitHandler
}

/* NewHandlers wires each module: repository -> service -> handler */
func NewHandlers(log *slog.Logger) *Handlers {
	permitRepo := permits.NewMemoryRepository()
	permitService := permits.NewPermitService(permitRepo)

	return &Handlers{
		Permits: permits.NewPermitHandler(permitService, log),
	}
}
