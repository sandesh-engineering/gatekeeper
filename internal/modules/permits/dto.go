package permits

import "uuid"

type AcquireRequest struct {
	TenantId  uuid.UUID `json:"tenant_id" binding:"required,uuid"`
	ProductId uuid.UUID `json:"product_id" binding:"required,uuid"`
	Resource  string    `json:"resource" binding:"required,max=64"`
}
