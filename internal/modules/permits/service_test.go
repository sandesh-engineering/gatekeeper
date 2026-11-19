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

/* Every test uses this policy: tenant limit 3, product limit 15, global limit 30 */
const testResource = "pdf-parsing"

/* ---------- helpers ---------- */

func requestBuilder(tenantId uuid.UUID, productId uuid.UUID, resource string, idempotencyKey string) AcquireRequest {
	return AcquireRequest{TenantId: tenantId, ProductId: productId, Resource: resource, IdempotencyKey: idempotencyKey}
}

/* A fresh repository + service, so no test sees another test's permits */
func newService() (PermitRepository, PermitService) {
	repo := NewMemoryRepository()

	return repo, NewPermitService(repo)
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

/*
must* helpers are for setup steps (Arrange). They aren't what the test is about, but if one
breaks the test must stop right there with a clear message instead of passing for the wrong
reason or panicking on a nil permit.
*/
func mustAcquire(t *testing.T, svc PermitService, tenant, product uuid.UUID, key string) *Permit {
	t.Helper()

	permit, err := svc.Acquire(context.Background(), requestBuilder(tenant, product, testResource, key))
	if err != nil {
		t.Fatalf("setup: acquire %q: %v", key, err)
	}

	return permit
}

func mustRelease(t *testing.T, svc PermitService, id string) {
	t.Helper()

	if _, err := svc.Release(context.Background(), id); err != nil {
		t.Fatalf("setup: release %s: %v", id, err)
	}
}

/* Gives `tenants` new tenants of the product 3 permits each (the tenant limit) */
func fillTenants(t *testing.T, svc PermitService, product uuid.UUID, tenants int) {
	t.Helper()

	for range tenants {
		tenant := uuid.New()
		for i := range 3 {
			mustAcquire(t, svc, tenant, product, fmt.Sprint(tenant, "-", i))
		}
	}
}

func tenantUsage(repo PermitRepository, tenant, product uuid.UUID) int {
	key := UsageKey{Resource: testResource, ProductID: product.String(), TenantID: tenant.String()}

	return repo.getCurrentResourceUsage(context.Background(), key)
}

/* ---------- Acquire ---------- */

func TestAcquire(t *testing.T) {
	ctx := context.Background()

	t.Run("unknown resource is not found", func(t *testing.T) {
		_, svc := newService()

		_, err := svc.Acquire(ctx, requestBuilder(uuid.New(), uuid.New(), "does-not-exist", "req-1"))

		assertStatus(t, err, http.StatusNotFound)
	})

	t.Run("tenant limit rejects the 4th permit", func(t *testing.T) {
		/* Arrange: fill the tenant up to its limit */
		_, svc := newService()
		tenant, product := uuid.New(), uuid.New()
		for i := range 3 {
			mustAcquire(t, svc, tenant, product, fmt.Sprint("req-", i))
		}

		/* Act */
		_, err := svc.Acquire(ctx, requestBuilder(tenant, product, testResource, "req-4"))

		/* Assert */
		assertStatus(t, err, http.StatusTooManyRequests)
	})

	t.Run("product limit rejects a new tenant of a full product", func(t *testing.T) {
		/* Arrange: 5 tenants x 3 permits = 15 fills the product */
		_, svc := newService()
		product := uuid.New()
		fillTenants(t, svc, product, 5)

		/* Act: a brand-new tenant has room of its own, but the product doesn't */
		_, err := svc.Acquire(ctx, requestBuilder(uuid.New(), product, testResource, "req-new"))

		/* Assert */
		assertStatus(t, err, http.StatusTooManyRequests)
	})

	t.Run("global limit rejects a new product when the resource is full", func(t *testing.T) {
		/* Arrange: 2 full products (15 each) = 30 fills the resource */
		_, svc := newService()
		fillTenants(t, svc, uuid.New(), 5)
		fillTenants(t, svc, uuid.New(), 5)

		/* Act: a brand-new product and tenant both have room, but the resource doesn't */
		_, err := svc.Acquire(ctx, requestBuilder(uuid.New(), uuid.New(), testResource, "req-new"))

		/* Assert */
		assertStatus(t, err, http.StatusTooManyRequests)
	})

	t.Run("retry with the same idempotency key returns the original permit", func(t *testing.T) {
		/* Arrange */
		repo, svc := newService()
		tenant, product := uuid.New(), uuid.New()
		first := mustAcquire(t, svc, tenant, product, "same-key")

		/* Act */
		second, err := svc.Acquire(ctx, requestBuilder(tenant, product, testResource, "same-key"))

		/* Assert */
		if err != nil {
			t.Fatalf("retry: unexpected error %v", err)
		}
		if second.ID != first.ID {
			t.Errorf("retry returned a new permit: first %s, second %s", first.ID, second.ID)
		}
		if got := tenantUsage(repo, tenant, product); got != 1 {
			t.Errorf("tenant usage: want 1, got %d", got)
		}
	})

	t.Run("concurrent requests never exceed the tenant limit", func(t *testing.T) {
		/* Arrange */
		repo, svc := newService()
		tenant, product := uuid.New(), uuid.New()

		const requests = 50
		var granted atomic.Int32 /* Plain int++ from many goroutines would itself be a race */
		var wg sync.WaitGroup

		/* Act: same tenant, different idempotency keys, all fired at once like the HTTP server would */
		for i := range requests {
			/* wg.Go starts the func in a new goroutine and tracks it (Add + Done handled for us) */
			wg.Go(func() {
				if _, err := svc.Acquire(ctx, requestBuilder(tenant, product, testResource, fmt.Sprint("req-", i))); err == nil {
					granted.Add(1)
				}
			})
		}
		wg.Wait() /* Block until every goroutine has finished */

		/* Assert */
		if got := granted.Load(); got != 3 {
			t.Errorf("granted permits: want 3, got %d", got)
		}
		if got := tenantUsage(repo, tenant, product); got != 3 {
			t.Errorf("tenant usage: want 3, got %d", got)
		}
	})
}

/* ---------- Release ---------- */

func TestRelease(t *testing.T) {
	ctx := context.Background()

	t.Run("unknown permit is not found", func(t *testing.T) {
		_, svc := newService()

		_, err := svc.Release(ctx, uuid.New().String())

		assertStatus(t, err, http.StatusNotFound)
	})

	t.Run("frees capacity for a new permit", func(t *testing.T) {
		/* Arrange: fill the tenant, so a new acquire would be rejected */
		repo, svc := newService()
		tenant, product := uuid.New(), uuid.New()
		first := mustAcquire(t, svc, tenant, product, "req-0")
		mustAcquire(t, svc, tenant, product, "req-1")
		mustAcquire(t, svc, tenant, product, "req-2")

		/* Act */
		_, err := svc.Release(ctx, first.ID)

		/* Assert: the release worked, and its slot can be used again */
		if err != nil {
			t.Fatalf("release: unexpected error %v", err)
		}
		if got := tenantUsage(repo, tenant, product); got != 2 {
			t.Errorf("tenant usage after release: want 2, got %d", got)
		}
		if _, err := svc.Acquire(ctx, requestBuilder(tenant, product, testResource, "req-3")); err != nil {
			t.Errorf("acquire after release: want success, got %v", err)
		}
	})

	t.Run("releasing twice frees capacity only once", func(t *testing.T) {
		/* Arrange: one permit, released once for real */
		repo, svc := newService()
		tenant, product := uuid.New(), uuid.New()
		permit := mustAcquire(t, svc, tenant, product, "req-0")
		mustRelease(t, svc, permit.ID)

		if got := tenantUsage(repo, tenant, product); got != 0 {
			t.Fatalf("setup: tenant usage after first release: want 0, got %d", got)
		}

		/* Act: the same release again, e.g. a client retry */
		_, err := svc.Release(ctx, permit.ID)

		/* Assert: still a success, and the counter didn't drop a second time */
		if err != nil {
			t.Fatalf("second release: want success, got %v", err)
		}
		if got := tenantUsage(repo, tenant, product); got != 0 {
			t.Errorf("tenant usage after second release: want 0, got %d", got)
		}
	})

	t.Run("concurrent releases of one permit never make usage negative", func(t *testing.T) {
		/* Arrange: one permit, acquired here in the test goroutine (must* helpers call Fatalf) */
		repo, svc := newService()
		tenant, product := uuid.New(), uuid.New()
		permit := mustAcquire(t, svc, tenant, product, "req-0")

		const requests = 50
		var failed atomic.Int32
		var wg sync.WaitGroup

		/* Act: the same permit released 50 times at once, e.g. a client retrying aggressively */
		for range requests {
			wg.Go(func() {
				if _, err := svc.Release(ctx, permit.ID); err != nil {
					failed.Add(1)
				}
			})
		}
		wg.Wait()

		/* Assert: every release is a success, but the slot was freed exactly once */
		if got := failed.Load(); got != 0 {
			t.Errorf("failed releases: want 0, got %d", got)
		}
		if got := tenantUsage(repo, tenant, product); got != 0 {
			t.Errorf("tenant usage: want 0, got %d", got)
		}
	})
}
