package permits

type MemoryRepository interface {
	getAllPermits()
	getPermitById()
	createPermit(permit Permit)
	removePermit()
	renewPermit()

	getCurrentResourceUsage(key UsageKey) int
}

type memoryRepository struct {
	permits        map[string]Permit     /* Permit.ID ==> permit */
	requestPermits map[requestKey]string /* idempotency: (product, request) ==> Permit.ID */
	usage          map[UsageKey]ResourceUsage
}

/* Request IDs are only unique within a product, so the product is part of the key */
type requestKey struct {
	ProductID string
	RequestID string
}

/* Maps must be created with make before writing to them, otherwise Go panics */
func NewMemoryRepository() MemoryRepository {
	return &memoryRepository{
		permits:        make(map[string]Permit),
		requestPermits: make(map[requestKey]string),
		usage:          make(map[UsageKey]ResourceUsage),
	}
}

func (mem *memoryRepository) getAllPermits() {}

/* Stores the permit and adds it to the global, product and tenant usage counters */
func (mem *memoryRepository) createPermit(permit Permit) {
	mem.permits[permit.ID] = permit

	if permit.RequestID != "" {
		mem.requestPermits[requestKey{ProductID: permit.ProductID, RequestID: permit.RequestID}] = permit.ID
	}

	for _, key := range []UsageKey{
		{Resource: permit.Resource},
		{Resource: permit.Resource, ProductID: permit.ProductID},
		{Resource: permit.Resource, ProductID: permit.ProductID, TenantID: permit.TenantID},
	} {
		usage := mem.usage[key]
		usage.ActivePermits++
		mem.usage[key] = usage
	}
}

func (mem *memoryRepository) getPermitById() {}

func (mem *memoryRepository) removePermit() {}
func (mem *memoryRepository) renewPermit()  {}

func (mem *memoryRepository) getCurrentResourceUsage(key UsageKey) int {
	return mem.usage[key].ActivePermits
}
