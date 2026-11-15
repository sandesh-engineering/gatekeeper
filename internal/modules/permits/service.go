package permits

import (
	"context"
	"errors"
	"fmt"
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
	Release(ctx context.Context, id string) error
	Renew(ctx context.Context, id string) (*Permit, error)
}

type permitService struct {
	repo MemoryRepository
}

func NewPermitService(repo MemoryRepository) PermitService {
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
	checks := []struct {
		scope string
		key   UsageKey
		limit int
	}{
		{"global", UsageKey{Resource: req.Resource}, policy.GlobalLimit},
		{"product", UsageKey{Resource: req.Resource, ProductID: productID}, productLimit},
		{"tenant", UsageKey{Resource: req.Resource, ProductID: productID, TenantID: tenantID}, tenantLimit},
	}

	for _, check := range checks {
		if usage := s.repo.getCurrentResourceUsage(check.key); usage >= check.limit {
			/* The cause stays out of the response but shows up in the handler's log */
			cause := fmt.Errorf("%s limit reached for %s: usage %d, limit %d", check.scope, req.Resource, usage, check.limit)

			return nil, apperror.New(http.StatusTooManyRequests, apperror.CodeCapacityExceeded, "No capacity available, retry later", cause, true)
		}
	}

	/* Build the permit and store it along with its usage counters */
	now := time.Now()

	permit := Permit{
		ID:        uuid.NewV4().String(),
		ProductID: req.ProductId.String(),
		TenantID:  req.TenantId.String(),
		Resource:  req.Resource,
		Status:    PermitStatusActive,
		CreatedAt: now,
		ExpiresAt: now.Add(policy.PermitTTL),
	}

	s.repo.createPermit(permit)

	return &permit, nil
}

func (s *permitService) Get(ctx context.Context, id string) (*Permit, error) {
	return nil, errNotImplemented
}

func (s *permitService) Release(ctx context.Context, id string) error {
	return errNotImplemented
}

func (s *permitService) Renew(ctx context.Context, id string) (*Permit, error) {
	return nil, errNotImplemented
}
