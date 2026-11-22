package policy

import (
	"context"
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
	return s.repo.GetPolicy(ctx, id)
}

func (s *policyService) CreatePolicy(ctx context.Context, policy *Policy) (*Policy, error) {
	return s.repo.CreatePolicy(ctx, policy)
}

func (s *policyService) UpdatePolicy(ctx context.Context, id string, policy *Policy) (*Policy, error) {
	return s.repo.UpdatePolicy(ctx, id, policy)
}

func (s *policyService) DeletePolicy(ctx context.Context, id string) error {
	return s.repo.DeletePolicy(ctx, id)
}