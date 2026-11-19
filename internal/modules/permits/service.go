package permits

import (
	"context"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/sandesh-engineering/gatekeeper.git/internal/shared/apperror"
	"github.com/sandesh-engineering/gatekeeper.git/internal/shared/constants"
)

type PermitService interface {
	List(ctx context.Context) ([]Permit, error)
	Acquire(ctx context.Context, req AcquireRequest) (*Permit, error)
	Get(ctx context.Context, id string) (*Permit, error)
	Release(ctx context.Context, id string) (string, error)
	Renew(ctx context.Context, id string) (*Permit, error)
}

type permitService struct {
	repo PermitRepository
}

func NewPermitService(repo PermitRepository) PermitService {
	return &permitService{
		repo: repo,
	}
}

var errNotImplemented = errors.New("not implemented")

func (s *permitService) List(ctx context.Context) ([]Permit, error) {
	return nil, errNotImplemented
}

func (s *permitService) Acquire(ctx context.Context, req AcquireRequest) (*Permit, error) {
	/* Getting the relevant policy for given resource */
	policy, exists := constants.GetPolicy(req.Resource)
	if !exists {
		return nil, apperror.New(http.StatusNotFound, apperror.CodeNotFound, "Unknown resource", nil, true)
	}

	productID := req.ProductId.String()
	tenantID := req.TenantId.String()

	/* Per-product / per-tenant overrides win, otherwise the defaults apply */
	productLimit := policy.DefaultProductLimit
	if limit, ok := policy.ProductLimits[productID]; ok {
		productLimit = limit
	}

	tenantLimit := policy.DefaultTenantLimit
	if limit, ok := policy.TenantLimits[constants.TenantKey{ProductID: productID, TenantID: tenantID}]; ok {
		tenantLimit = limit
	}

	/* Every level must have room. Bounded waiting isn't implemented yet, so a full level always rejects */
	checks := []limitCheck{
		{"global", UsageKey{Resource: req.Resource}, policy.GlobalLimit},
		{"product", UsageKey{Resource: req.Resource, ProductID: productID}, productLimit},
		{"tenant", UsageKey{Resource: req.Resource, ProductID: productID, TenantID: tenantID}, tenantLimit},
	}

	/* Build the permit; the repository decides atomically whether it gets stored */
	now := time.Now()

	permit := Permit{
		ID:             uuid.NewV4().String(),
		ProductID:      req.ProductId.String(),
		TenantID:       req.TenantId.String(),
		Resource:       req.Resource,
		IdempotencyKey: req.IdempotencyKey,
		Status:         PermitStatusActive,
		CreatedAt:      now,
		ExpiresAt:      now.Add(policy.PermitTTL),
	}

	/* On a retry this is the original permit, not the one built above */
	stored, err := s.repo.acquirePermit(ctx, permit, checks)
	if err != nil {
		return nil, err
	}

	return &stored, nil
}

func (s *permitService) Get(ctx context.Context, id string) (*Permit, error) {
	return nil, errNotImplemented
}

func (s *permitService) Release(ctx context.Context, id string) (string, error) {
	released_id, err := s.repo.removePermit(ctx, id)

	return released_id, err
}

func (s *permitService) Renew(ctx context.Context, id string) (*Permit, error) {
	return nil, errNotImplemented
}
