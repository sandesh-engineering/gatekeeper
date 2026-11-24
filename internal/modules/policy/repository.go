package policy

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)



type PolicyRepository interface {
	GetPolicyById(ctx context.Context, id string) (*Policy, error)
	GetPolicyByName(ctx context.Context, name string) (*Policy, error)
	GetAllPolicies(ctx context.Context) ([]*Policy, error)
	CreatePolicy(ctx context.Context, policy *Policy) (*Policy, error)
	UpdatePolicy(ctx context.Context, id string, policy *Policy) (*Policy, error)
	DeletePolicy(ctx context.Context, id string) error
}
type policyRepository struct {
	db *gorm.DB
}

func NewPolicyRepository(db *gorm.DB) *policyRepository {
	return &policyRepository{
		db: db,
	}
}

func (r *policyRepository) GetPolicyById(ctx context.Context, id string) (*Policy, error) {
	var policy Policy
	
	err := r.db.WithContext(ctx).Select("id", "name", "description", "global_limit").First(&policy, id).Error
	if err != nil {
		return nil, err
	}

	return &policy, nil
}

func (r *policyRepository) GetAllPolicies(ctx context.Context) ([]*Policy, error) {
	var policies []*Policy

	err := r.db.WithContext(ctx).Select("id", "name", "description").Find(&policies).Error
	if err != nil {
		return nil, err
	}

	return policies, nil
}

func (r *policyRepository) GetPolicyByName(ctx context.Context, name string) (*Policy, error) {
	var policy Policy

	err:= r.db.WithContext(ctx).Select("id", "name", "description", "global_limit").Where("name = ?", name).First(&policy).Error
	if err != nil {
		return nil, err
	}

	return &policy, nil
}

func (r *policyRepository) CreatePolicy(ctx context.Context, policy *Policy) (*Policy, error) {
	createErr := r.db.WithContext(ctx).Create(policy).Error

	if createErr != nil {
		return nil, createErr
	}

	rec, _ := r.GetPolicyByName(ctx, policy.Name)
	
	return rec, nil
}

var ErrPolicyNotFound = errors.New("policy not found")

func (r *policyRepository) UpdatePolicy(ctx context.Context, id string, policy map[string]interface{}) (*Policy, error) {
	var updated Policy
	result := r.db.WithContext(ctx).
		Model(&updated).
		Clauses(clause.Returning{
			Columns: []clause.Column{
				{Name: "id"},
				{Name: "name"},
				{Name: "updated_at"},},
		}). 
		Where("id = ?", id).
		Updates(policy)

	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrPolicyNotFound 
	}
	return &updated, nil
}

func (r *policyRepository) DeletePolicy(ctx context.Context, id string) error {
	result := r.db.WithContext(ctx).
		Where("id = ?", id).
		Delete(&Policy{})

	if result.Error != nil {
		return result.Error
	}

	return nil
}