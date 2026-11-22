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
	Release(ctx context.Context, id string) (*Permit, error)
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

	/* Every level must have room */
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

	/* One context that ends when the wait time is up OR the client goes away */
	wait := waitDuration(policy, req.WaitTimeoutMs)
	waitCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	waiting := false
	for {
		/* On a retry this is the original permit, not the one built above */
		stored, err := s.repo.acquirePermit(ctx, permit, checks)
		if err == nil {
			return &stored, nil
		}

		/* Only "full" is worth waiting for, and only if this request may wait */
		if !isCapacityExceeded(err) || wait == 0 {
			return nil, err
		}

		/* First time full: take a waiter slot, or reject now if the waiting line is full */
		if !waiting {
			if !s.repo.tryAddWaiter(ctx, req.Resource, policy.MaxWaiters) {
				return nil, err
			}
			/* Runs once (guarded by waiting) when Acquire returns: success, timeout or cancel */
			defer s.repo.removeWaiter(ctx, req.Resource)
			waiting = true
		}

		/* Sleep until the next try, unless the wait ends first */
		select {
		case <-waitCtx.Done():
			if ctx.Err() != nil {
				/* The client cancelled or left: nobody is waiting for the answer */
				return nil, ctx.Err()
			}

			cause := fmt.Errorf("waited %s for %s: %w", wait, req.Resource, err)

			return nil, apperror.New(http.StatusTooManyRequests, apperror.CodeWaitTimeout, "Timed out waiting for capacity, retry later", cause, true)
		case <-time.After(waitPollInterval):
		}
	}
}

/* How often a waiting request tries again. Polling is simple; a release could notify waiters later */
const waitPollInterval = 50 * time.Millisecond

/* The client's requested wait, capped by the policy. 0 when the resource doesn't allow waiting */
func waitDuration(policy constants.ResourcePolicy, requestedMs int) time.Duration {
	if !policy.WaitingEnabled {
		return 0
	}

	return min(time.Duration(requestedMs)*time.Millisecond, policy.MaxWaitDuration)
}

func isCapacityExceeded(err error) bool {
	var appErr *apperror.AppError

	return errors.As(err, &appErr) && appErr.Code == apperror.CodeCapacityExceeded
}

func (s *permitService) Get(ctx context.Context, id string) (*Permit, error) {
	return nil, errNotImplemented
}

func (s *permitService) Release(ctx context.Context, id string) (*Permit, error) {
	released, err := s.repo.removePermit(ctx, id)
	if err != nil {
		return nil, err
	}

	return &released, nil
}

func (s *permitService) Renew(ctx context.Context, id string) (*Permit, error) {
	return nil, errNotImplemented
}
