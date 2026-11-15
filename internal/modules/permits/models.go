package permits

import "time"

type PermitStatus string

const (
	PermitStatusActive   PermitStatus = "active"
	PermitStatusReleased PermitStatus = "released"
	PermitStatusExpired  PermitStatus = "expired"
)

type Permit struct {
	ID        string       `json:"id"` /* UUID: unique across instances, not guessable */
	ProductID string       `json:"product_id"`
	TenantID  string       `json:"tenant_id"`
	Resource  string       `json:"resource"`
	RequestID string       `json:"request_id,omitempty"`
	Status    PermitStatus `json:"status"`

	CreatedAt     time.Time  `json:"created_at"` /* Renewals can't extend past CreatedAt + MaxPermitTTL */
	ExpiresAt     time.Time  `json:"expires_at"`
	RenewalCount  int        `json:"renewal_count"`
	LastRenewedAt *time.Time `json:"last_renewed_at,omitempty"` /* nil = never renewed */
}

/*
UsageKey identifies one capacity counter. Limits are hierarchical, so one acquire checks three:

	{Resource}                      -> GlobalLimit
	{Resource, ProductID}           -> product limit
	{Resource, ProductID, TenantID} -> tenant limit
*/
type UsageKey struct {
	Resource  string
	ProductID string
	TenantID  string
}

type ResourceUsage struct {
	ActivePermits int
	Waiters       int /* Checked against MaxWaiters when waiting is enabled */
}

type AcquisitionOutcome string

const (
	AcquisitionGranted     AcquisitionOutcome = "granted"
	AcquisitionRejected    AcquisitionOutcome = "rejected"
	AcquisitionWaitTimeout AcquisitionOutcome = "wait_timeout"
)

/*
AcquisitionRecord describes one acquire decision. It is meant for logs/metrics, so it is
deliberately not stored on memoryRepository: an in-memory list would grow without bound.
*/
type AcquisitionRecord struct {
	ProductID    string
	TenantID     string
	Resource     string
	RequestID    string
	PermitID     string /* Set only when granted */
	Outcome      AcquisitionOutcome
	ReasonCode   string /* Set only when rejected, e.g. "tenant_limit_reached" */
	WaitDuration time.Duration
	OccurredAt   time.Time
}
