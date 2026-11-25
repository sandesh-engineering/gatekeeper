package policy

/* Path param shared by get, update and delete */
type PolicyIdParam struct {
	ID string `uri:"id" binding:"required,uuid"`
}

/*
Body for create and update (PUT replaces the whole policy).

Bools are plain (not required): `required` rejects false, and false is a valid value here.
When waiting is enabled, the wait limits must be set; when it isn't, they may stay 0.
*/
type CreatePolicyRequest struct {
	Name                string `json:"name" binding:"required,min=3,max=64" example:"pdf-parsing"`
	Description         string `json:"description" binding:"omitempty,max=255" example:"This policy allows parsing of PDF files"`
	GlobalLimit         int    `json:"global_limit" binding:"required,min=1" minimum:"1" example:"10"`
	DefaultProductLimit int    `json:"default_product_limit" binding:"required,min=1,ltefield=GlobalLimit" minimum:"1" example:"5"`
	DefaultTenantLimit  int    `json:"default_tenant_limit" binding:"required,min=1,ltefield=GlobalLimit" minimum:"1" example:"5"`
	PermitTTL           int64  `json:"permit_ttl" binding:"required,min=1" minimum:"1" example:"30"`
	AllowRenewal        bool   `json:"allow_renewal" example:"true"`
	MaxPermitTTL        int64  `json:"max_permit_ttl" binding:"required,gtefield=PermitTTL" example:"300"`
	WaitingEnabled      bool   `json:"waiting_enabled" example:"true"`
	MaxWaitDuration     int64  `json:"max_wait_duration" binding:"min=0,required_if=WaitingEnabled true" minimum:"0" example:"5000"`
	MaxWaiters          int    `json:"max_waiters" binding:"min=0,required_if=WaitingEnabled true" minimum:"0" example:"20"`
}

type UpdatePolicyRequest CreatePolicyRequest

func (r CreatePolicyRequest) toModel() *Policy {
	return &Policy{
		Name:                r.Name,
		Description:         r.Description,
		GlobalLimit:         r.GlobalLimit,
		DefaultProductLimit: r.DefaultProductLimit,
		DefaultTenantLimit:  r.DefaultTenantLimit,
		PermitTTL:           r.PermitTTL,
		AllowRenewal:        r.AllowRenewal,
		MaxPermitTTL:        r.MaxPermitTTL,
		WaitingEnabled:      r.WaitingEnabled,
		MaxWaitDuration:     r.MaxWaitDuration,
		MaxWaiters:          r.MaxWaiters,
	}
}

func (r UpdatePolicyRequest) toModel() *Policy {
	return CreatePolicyRequest(r).toModel()
}
