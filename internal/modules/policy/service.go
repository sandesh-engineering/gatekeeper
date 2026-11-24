package policy

import (
	"context"

	"github.com/sandesh-engineering/gatekeeper.git/internal/shared/apperror"
)

type PolicyService interface {
	GetPolicy(ctx context.Context, id string) (*Policy, error)
	CreatePolicy(ctx context.Context, policy *Policy) (*Policy, error)
	UpdatePolicy(ctx context.Context, id string, policy *Policy) (*Policy, error)
	DeletePolicy(ctx context.Context, id string) error
}

type policyService struct {
	repo PolicyRepository
}

func NewPolicyService(repo PolicyRepository) PolicyService {
	return &policyService{
		repo: repo,
	}
}

func (s *policyService) GetPolicy(ctx context.Context, id string) (*Policy, error) {
	return s.repo.GetPolicyById(ctx, id)
}

func (s *policyService) CreatePolicy(ctx context.Context, policy *Policy) (*Policy, error) {
	newPolicy := Policy {
		Name: policy.Name,
		Description: policy.Description,
		GlobalLimit: policy.GlobalLimit,
		DefaultProductLimit: policy.DefaultProductLimit,
		DefaultTenantLimit: policy.DefaultTenantLimit,
		PermitTTL: policy.PermitTTL,
		AllowRenewal: policy.AllowRenewal,
		MaxPermitTTL: policy.MaxPermitTTL,
		WaitingEnabled: policy.WaitingEnabled,
		MaxWaitDuration: policy.MaxWaitDuration,
		MaxWaiters: policy.MaxWaiters,
	}

	created, err := s.repo.CreatePolicy(ctx, &newPolicy)

	if err != nil && apperror.IsPolicyNameConflict(err) {
		return nil, err
	}

	return created, nil
}

func (s *policyService) UpdatePolicy(ctx context.Context, id string, policy *Policy) (*Policy, error) {
	return s.repo.UpdatePolicy(ctx, id, policy)
}

func (s *policyService) DeletePolicy(ctx context.Context, id string) error {
	return s.repo.DeletePolicy(ctx, id)
}