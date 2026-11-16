package permits

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"uuid"

	"github.com/sandesh-engineering/gatekeeper.git/internal/shared/apperror"
)

func requestBuilder(tenantId uuid.UUID, productId uuid.UUID, resource string, idempotencyKey string) AcquireRequest {
	return AcquireRequest{TenantId: tenantId, ProductId: productId, Resource: resource, IdempotencyKey: idempotencyKey}
}

func assertStatus(t *testing.T, err error, want int) {
	t.Helper()

	var appErr *apperror.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("want AppError with status %d, got %v", want, err)
	}
	if appErr.Status != want {
		t.Fatalf("want status %d, got %d", want, appErr.Status)
	}
}

func TestAcquire_ResourceNotFound(t *testing.T) {
	/* Arrange */
	svc := NewPermitService(NewMemoryRepository())
	req := requestBuilder(uuid.New(), uuid.New(), "pdf-parsing", "idemp-req")
	req.Resource = "doesn't exists"

	/* Act */
	_, err := svc.Acquire(context.Background(), req)

	/* Assert */
	assertStatus(t, err, http.StatusNotFound)
}

func TestAcquire_TenantLimit(t *testing.T) {
	/* Arrange */
	svc := NewPermitService(NewMemoryRepository())
	req := requestBuilder(uuid.New(), uuid.New(), "pdf-parsing", "idemp-req")
	ctx := context.Background()
	tenant, product := uuid.New(), uuid.New()

	/* Act */
	for i := range 3 {
		if _, err := svc.Acquire(ctx, requestBuilder(tenant, product, req.Resource, fmt.Sprint("req-", i))); err != nil {
			t.Fatalf("acquire %d: unexpected error %v", i, err)
		}
	}
	_, err := svc.Acquire(ctx, requestBuilder(tenant, product, req.Resource, "req-4"))

	/* Assert */
	assertStatus(t, err, http.StatusTooManyRequests)
}

/* Gives `tenants` new tenants of the product 3 permits each (the pdf-parsing tenant limit) */
func fillTenants(t *testing.T, svc PermitService, product uuid.UUID, tenants int) {
	t.Helper()

	for range tenants {
		tenant := uuid.New()
		for i := range 3 {
			if _, err := svc.Acquire(context.Background(), requestBuilder(tenant, product, "pdf-parsing", fmt.Sprint(tenant, "-", i))); err != nil {
				t.Fatalf("filling tenant %s, acquire %d: unexpected error %v", tenant, i, err)
			}
		}
	}
}

func TestAcquire_ProductLimit(t *testing.T) {
	/* Arrange: product limit is 15, so 5 tenants x 3 permits fills the product */
	svc := NewPermitService(NewMemoryRepository())
	product := uuid.New()
	fillTenants(t, svc, product, 5)

	/* Act: a brand-new tenant has room of its own, but the product doesn't */
	_, err := svc.Acquire(context.Background(), requestBuilder(uuid.New(), product, "pdf-parsing", "req-new"))

	/* Assert */
	assertStatus(t, err, http.StatusTooManyRequests)
}

func TestAcquire_GlobalLimit(t *testing.T) {
	/* Arrange: global limit is 30, so 2 full products (15 each) fill the resource */
	svc := NewPermitService(NewMemoryRepository())
	fillTenants(t, svc, uuid.New(), 5)
	fillTenants(t, svc, uuid.New(), 5)

	/* Act: a brand-new product and tenant both have room, but the resource doesn't */
	_, err := svc.Acquire(context.Background(), requestBuilder(uuid.New(), uuid.New(), "pdf-parsing", "req-new"))

	/* Assert */
	assertStatus(t, err, http.StatusTooManyRequests)
}

func TestAcquire_IdempotentRetry(t *testing.T) {
	repo := NewMemoryRepository()
	svc := NewPermitService(repo)
	ctx := context.Background()
	tenant, product := uuid.New(), uuid.New()
	req := requestBuilder(uuid.New(), uuid.New(), "pdf-parsing", "idemp-req")

	first, err := svc.Acquire(ctx, requestBuilder(tenant, product, req.Resource, "same-id"))
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	second, err := svc.Acquire(ctx, requestBuilder(tenant, product, req.Resource, "same-id"))
	if err != nil {
		t.Fatalf("retry: %v", err)
	}

	if second.ID != first.ID {
		t.Errorf("retry returned a new permit: first %s, second %s", first.ID, second.ID)
	}
	key := UsageKey{Resource: "pdf-parsing", ProductID: product.String(), TenantID: tenant.String()}
	if got := repo.getCurrentResourceUsage(ctx, key); got != 1 {
		t.Errorf("tenant usage: want 1, got %d", got)
	}
}

func TestAcquire_Concurrent(t *testing.T) {
	/* Arrange */
	repo := NewMemoryRepository()
	svc := NewPermitService(repo)
	ctx := context.Background()
	tenant, product := uuid.New(), uuid.New()

	const requests = 50
	var granted atomic.Int32 /* Plain int++ from many goroutines would itself be a race */
	var wg sync.WaitGroup

	/* Act: same tenant, different request IDs, all fired at once like the HTTP server would */
	for i := range requests {
		/* wg.Go starts the func in a new goroutine and tracks it (Add + Done handled for us) */
		wg.Go(func() {
			if _, err := svc.Acquire(ctx, requestBuilder(tenant, product, "pdf-parsing", fmt.Sprint("req-", i))); err == nil {
				granted.Add(1)
			}
		})
	}
	wg.Wait() /* Block until every goroutine has finished */

	/* Assert: the tenant limit for pdf-parsing is 3, no matter how many arrive together */
	if got := granted.Load(); got != 3 {
		t.Errorf("granted permits: want 3, got %d", got)
	}
	key := UsageKey{Resource: "pdf-parsing", ProductID: product.String(), TenantID: tenant.String()}
	if got := repo.getCurrentResourceUsage(ctx, key); got != 3 {
		t.Errorf("tenant usage: want 3, got %d", got)
	}
}
