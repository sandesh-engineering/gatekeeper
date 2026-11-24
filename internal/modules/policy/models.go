package policy

import "time"

type Policy struct {
    ID                  string    `json:"id" gorm:"type:uuid;primaryKey"`
    Name                string    `json:"name" gorm:"type:varchar(255);not null;uniqueIndex:idx_policy_name"`
    Description         string    `json:"description,omitempty" gorm:"type:text"`
    GlobalLimit         int       `json:"global_limit" gorm:"not null"`
    DefaultProductLimit int       `json:"default_product_limit" gorm:"not null"`
    DefaultTenantLimit  int       `json:"default_tenant_limit" gorm:"not null"`
    PermitTTL           int64     `json:"permit_ttl" gorm:"not null"`
    AllowRenewal        bool      `json:"allow_renewal" gorm:"not null;default:false"`
    MaxPermitTTL        int64     `json:"max_permit_ttl" gorm:"not null"`
    WaitingEnabled      bool      `json:"waiting_enabled" gorm:"not null;default:false"`
    MaxWaitDuration     int64     `json:"max_wait_duration" gorm:"not null;default:0"`
    MaxWaiters          int       `json:"max_waiters" gorm:"not null;default:0"`
    CreatedAt           time.Time `json:"created_at" gorm:"not null;autoCreateTime"`
    UpdatedAt           time.Time `json:"updated_at" gorm:"not null;autoUpdateTime"`
}

func (Policy) TableName() string {
    return "policies"
}
