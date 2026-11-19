package constants

import "time"

type TenantKey struct {
	ProductID string
	TenantID  string
}

type ResourcePolicy struct {
	GlobalLimit         int
	DefaultProductLimit int /* Company's product using shared resource */
	DefaultTenantLimit  int

	/* Overrides */
	ProductLimits map[string]int
	TenantLimits  map[TenantKey]int

	PermitTTL    time.Duration
	AllowRenewal bool
	MaxPermitTTL time.Duration

	WaitingEnabled  bool
	MaxWaitDuration time.Duration
	MaxWaiters      int
}

var resourcePolicies = map[string]ResourcePolicy{
	"pdf-parsing": {
		GlobalLimit:         30,
		DefaultProductLimit: 15,
		DefaultTenantLimit:  3,

		PermitTTL:    2 * time.Minute,
		AllowRenewal: true,
		MaxPermitTTL: 10 * time.Minute,

		WaitingEnabled:  true,
		MaxWaitDuration: 5 * time.Second,
		MaxWaiters:      100,
	},

	"embedding-generation": {
		GlobalLimit:         20,
		DefaultProductLimit: 10,
		DefaultTenantLimit:  2,

		PermitTTL:    3 * time.Minute,
		AllowRenewal: true,
		MaxPermitTTL: 15 * time.Minute,

		WaitingEnabled:  true,
		MaxWaitDuration: 5 * time.Second,
		MaxWaiters:      50,
	},

	"database-export": {
		GlobalLimit:         20,
		DefaultProductLimit: 5,
		DefaultTenantLimit:  2,

		PermitTTL:    5 * time.Minute,
		AllowRenewal: true,
		MaxPermitTTL: 30 * time.Minute,

		WaitingEnabled:  false,
		MaxWaitDuration: 10 * time.Second,
		MaxWaiters:      30,
	},
}

// Gets the policy defined in the map.
// Returns boolean value so that the client can distinguish instead of just using the value that isn't available.
func GetPolicy(key string) (ResourcePolicy, bool) {
	policy, exists := resourcePolicies[key]

	return policy, exists
}
