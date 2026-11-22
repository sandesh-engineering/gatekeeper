package policy

import (
	"context"

	"gorm.io/gorm"
)

type PolicyRepository struct {
	db *gorm.DB
}

func NewPolicyRepository(db *gorm.DB) *PolicyRepository {
	return &PolicyRepository{
		db: db,
	}
}

func (r *PolicyRepository) GetPolicyById(ctx context.Context, id string) (*Policy, error) {
	var policy Policy
	
	err := r.db.WithContext(ctx).Select("id", "name", "description", "global_limit").First(&policy, id).Error
	if err != nil {
		return nil, err
	}

	return &policy, nil
}

func (r *PolicyRepository) GetAllPolicies(ctx context.Context) ([]*Policy, error) {
	var policies []*Policy

	err := r.db.WithContext(ctx).Select("id", "name", "description").Find(&policies).Error
	if err != nil {
		return nil, err
	}

	return policies, nil
}

func (r *PolicyRepository) CreatePolicy(ctx context.Context, policy *Policy) (*Policy, error) {
	// Implement the logic to create a new policy in the data source
	return nil, nil
}

func (r *PolicyRepository) UpdatePolicy(ctx context.Context, id string, policy *Policy) (*Policy, error) {
	// Implement the logic to update a policy in the data source
	return nil, nil
}

func (r *PolicyRepository) DeletePolicy(ctx context.Context, id string) error {
	// Implement the logic to delete a policy from the data source
	return nil
}