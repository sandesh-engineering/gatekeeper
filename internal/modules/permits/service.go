package permits

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"github.com/sandesh-engineering/gatekeeper.git/internal/modules/policy"
	"github.com/sandesh-engineering/gatekeeper.git/internal/shared/apperror"
)

type PermitService interface {
	List(ctx context.Context) ([]Permit, error)
	Acquire(ctx context.Context, req AcquireRequest) (*Permit, error)
	Get(ctx context.Context, id string) (*Permit, error)
	Release(ctx context.Context, id string) (*Permit, error)
	Renew(ctx context.Context, id string) (*Permit, error)
}

/* What permits needs from the policy module: the policy for a resource (policy name = resource) */
type PolicyReader interface {
	GetPolicyByName(ctx context.Context, name string) (*policy.Policy, error)
}

type permitService struct {
	repo     PermitRepository
	policies PolicyReader
}

func NewPermitService(repo PermitRepository, policies PolicyReader) PermitService {
	return &permitService{
		repo:     repo,
		policies: policies,
	}
}

var errNotImplemented = errors.New("not implemented")

func (s *permitService) List(ctx context.Context) ([]Permit, error) {
	return nil, errNotImplemented
}

func (s *permitService) Acquire(ctx context.Context, req AcquireRequest) (*Permit, error) {
	/* Getting the relevant policy for given resource */
	resPolicy, err := s.policies.GetPolicyByName(ctx, req.Resource)
	if errors.Is(err, policy.ErrPolicyNotFound) {
		return nil, apperror.New(http.StatusNotFound, apperror.CodeNotFound, "Unknown resource", err, true)
	}
	if err != nil {
		return nil, err
	}

	productID := req.ProductId.String()
	tenantID := req.TenantId.String()

	/* Every level must have room */
	checks := []limitCheck{
		{"global", UsageKey{Resource: req.Resource}, resPolicy.GlobalLimit},
		{"product", UsageKey{Resource: req.Resource, ProductID: productID}, resPolicy.DefaultProductLimit},
		{"tenant", UsageKey{Resource: req.Resource, ProductID: productID, TenantID: tenantID}, resPolicy.DefaultTenantLimit},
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
		ExpiresAt:      now.Add(resPolicy.PermitTTLDuration()),
	}

	/* One context that ends when the wait time is up OR the client goes away */
	wait := waitDuration(resPolicy, req.WaitTimeoutMs)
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
			if !s.repo.tryAddWaiter(ctx, req.Resource, resPolicy.MaxWaiters) {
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
func waitDuration(p *policy.Policy, requestedMs int) time.Duration {
	if !p.WaitingEnabled {
		return 0
	}

	return min(time.Duration(requestedMs)*time.Millisecond, p.MaxWaitDurationValue())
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
