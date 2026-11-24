package policy

type CreatePolicyRequest struct {
	Name                string `json:"name" binding:"required" minlength:"3" maxLength:"64" example:"pdf-parsing"`
    Description         string `json:"description" binding:"required" minlength:"3" maxLength:"64" example:"This policy allows parsing of PDF files"`
    GlobalLimit         int    `json:"global_limit" binding:"required" minlength:"3" maxLength:"64" example:"5"`
    DefaultProductLimit int    `json:"default_product_limit" binding:"required" minlength:"3" maxLength:"64" example:"5"`
    DefaultTenantLimit  int    `json:"default_tenant_limit" binding:"required" minlength:"3" maxLength:"64" example:"5"`
    PermitTTL           int64  `json:"permit_ttl" binding:"required" minlength:"3" maxLength:"64" example:"5"`
    AllowRenewal        bool   `json:"allow_renewal" binding:"required" minlength:"3" maxLength:"64" example:"5"`
    MaxPermitTTL        int64  `json:"max_permit_ttl" binding:"required" minlength:"3" maxLength:"64" example:"5"`
    WaitingEnabled      bool   `json:"waiting_enabled" binding:"required" minlength:"3" maxLength:"64" example:"5"`
    MaxWaitDuration     int64  `json:"max_wait_duration" binding:"required" minlength:"3" maxLength:"64" example:"5"`
    MaxWaiters          int    `json:"max_waiters" binding:"required" minlength:"3" maxLength:"64" example:"5"`
}