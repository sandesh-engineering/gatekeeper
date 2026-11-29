package permits

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/sandesh-engineering/gatekeeper.git/internal/modules/policy"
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

	return repo, NewPermitService(repo, testPolicies)
}

/* Stands in for the policy module; same values as seeds/00001_seed_policies.sql */
type stubPolicies map[string]*policy.Policy

func (s stubPolicies) GetPolicyByName(_ context.Context, name string) (*policy.Policy, error) {
	if p, ok := s[name]; ok {
		return p, nil
	}

	return nil, policy.ErrPolicyNotFound
}

var testPolicies = stubPolicies{
	"pdf-parsing": {
		Name: "pdf-parsing", GlobalLimit: 30, DefaultProductLimit: 15, DefaultTenantLimit: 3,
		PermitTTL: 120, AllowRenewal: true, MaxPermitTTL: 600,
		WaitingEnabled: true, MaxWaitDuration: 5000, MaxWaiters: 100,
	},
	"embedding-generation": {
		Name: "embedding-generation", GlobalLimit: 20, DefaultProductLimit: 10, DefaultTenantLimit: 2,
		PermitTTL: 180, AllowRenewal: true, MaxPermitTTL: 900,
		WaitingEnabled: true, MaxWaitDuration: 5000, MaxWaiters: 50,
	},
	"database-export": {
		Name: "database-export", GlobalLimit: 20, DefaultProductLimit: 5, DefaultTenantLimit: 2,
		PermitTTL: 300, AllowRenewal: true, MaxPermitTTL: 1800,
		WaitingEnabled: false, MaxWaitDuration: 10000, MaxWaiters: 30,
	},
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
		released, err := svc.Release(ctx, first.ID)

		/* Assert: the release worked, and its slot can be used again */
		if err != nil {
			t.Fatalf("release: unexpected error %v", err)
		}
		if released.ID != first.ID || released.Status != PermitStatusReleased {
			t.Errorf("released permit: want %s with status %s, got %s with status %s", first.ID, PermitStatusReleased, released.ID, released.Status)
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
		again, err := svc.Release(ctx, permit.ID)

		/* Assert: still a success showing the released permit, and the counter didn't drop a second time */
		if err != nil {
			t.Fatalf("second release: want success, got %v", err)
		}
		if again.Status != PermitStatusReleased {
			t.Errorf("second release status: want %s, got %s", PermitStatusReleased, again.Status)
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

/* ---------- Bounded waiting ---------- */

func assertCode(t *testing.T, err error, want string) {
	t.Helper()

	var appErr *apperror.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("want AppError with code %s, got %v", want, err)
	}
	if appErr.Code != want {
		t.Fatalf("want code %s, got %s", want, appErr.Code)
	}
}

/* Reads the waiter count straight from the memory repository (tests are in the same package) */
func waiters(repo PermitRepository) int {
	mem := repo.(*memoryRepository)
	mem.mux.Lock()
	defer mem.mux.Unlock()

	return mem.usage[UsageKey{Resource: testResource}].Waiters
}

/* Fills a new tenant up to its limit and returns its IDs and its first permit */
func fullTenant(t *testing.T, svc PermitService) (tenant, product uuid.UUID, first *Permit) {
	t.Helper()

	tenant, product = uuid.New(), uuid.New()
	first = mustAcquire(t, svc, tenant, product, "req-0")
	mustAcquire(t, svc, tenant, product, "req-1")
	mustAcquire(t, svc, tenant, product, "req-2")

	return tenant, product, first
}

func waitingRequest(tenant, product uuid.UUID, key string, waitMs int) AcquireRequest {
	req := requestBuilder(tenant, product, testResource, key)
	req.WaitTimeoutMs = waitMs

	return req
}

func TestAcquireWaiting(t *testing.T) {
	ctx := context.Background()

	t.Run("waits and gets a slot freed during the wait", func(t *testing.T) {
		/* Arrange: a full tenant, and one of its permits released 100ms from now */
		repo, svc := newService()
		tenant, product, first := fullTenant(t, svc)

		var wg sync.WaitGroup
		wg.Go(func() {
			time.Sleep(100 * time.Millisecond)
			if _, err := svc.Release(ctx, first.ID); err != nil {
				t.Errorf("release during wait: %v", err) /* Errorf is fine in goroutines, Fatalf isn't */
			}
		})

		/* Act */
		permit, err := svc.Acquire(ctx, waitingRequest(tenant, product, "req-3", 2000))
		wg.Wait()

		/* Assert */
		if err != nil {
			t.Fatalf("want a permit after waiting, got %v", err)
		}
		if permit.ID == first.ID {
			t.Errorf("want a new permit, got the released one")
		}
		if got := tenantUsage(repo, tenant, product); got != 3 {
			t.Errorf("tenant usage: want 3, got %d", got)
		}
		if got := waiters(repo); got != 0 {
			t.Errorf("waiters after the wait: want 0, got %d", got)
		}
	})

	t.Run("wait times out when no slot frees up", func(t *testing.T) {
		/* Arrange */
		repo, svc := newService()
		tenant, product, _ := fullTenant(t, svc)

		/* Act */
		start := time.Now()
		_, err := svc.Acquire(ctx, waitingRequest(tenant, product, "req-3", 100))
		elapsed := time.Since(start)

		/* Assert: a WAIT_TIMEOUT, and only after actually waiting */
		assertStatus(t, err, http.StatusTooManyRequests)
		assertCode(t, err, apperror.CodeWaitTimeout)
		if elapsed < 100*time.Millisecond {
			t.Errorf("returned after %s, want at least the 100ms wait", elapsed)
		}
		if got := waiters(repo); got != 0 {
			t.Errorf("waiters after timeout: want 0, got %d", got)
		}
	})

	t.Run("cancelling the request stops the wait", func(t *testing.T) {
		/* Arrange: a context we cancel 50ms in, like a client disconnecting */
		repo, svc := newService()
		tenant, product, _ := fullTenant(t, svc)
		cancelCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		time.AfterFunc(50*time.Millisecond, cancel)

		/* Act: asks for a long wait */
		start := time.Now()
		_, err := svc.Acquire(cancelCtx, waitingRequest(tenant, product, "req-3", 2000))
		elapsed := time.Since(start)

		/* Assert: stopped by the cancel, long before the 2s wait */
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}
		if elapsed > time.Second {
			t.Errorf("returned after %s, want soon after the cancel", elapsed)
		}
		if got := waiters(repo); got != 0 {
			t.Errorf("waiters after cancel: want 0, got %d", got)
		}
	})

	t.Run("resource without waiting rejects immediately", func(t *testing.T) {
		/* Arrange: database-export has waiting disabled and a tenant limit of 2 */
		_, svc := newService()
		tenant, product := uuid.New(), uuid.New()
		for i := range 2 {
			if _, err := svc.Acquire(ctx, requestBuilder(tenant, product, "database-export", fmt.Sprint("req-", i))); err != nil {
				t.Fatalf("setup: acquire %d: %v", i, err)
			}
		}
		req := requestBuilder(tenant, product, "database-export", "req-2")
		req.WaitTimeoutMs = 2000

		/* Act */
		start := time.Now()
		_, err := svc.Acquire(ctx, req)
		elapsed := time.Since(start)

		/* Assert: the asked-for wait is ignored */
		assertCode(t, err, apperror.CodeCapacityExceeded)
		if elapsed > 500*time.Millisecond {
			t.Errorf("returned after %s, want an immediate rejection", elapsed)
		}
	})

	t.Run("full waiting line rejects new waiters immediately", func(t *testing.T) {
		/* Arrange: pdf-parsing allows 100 waiters; fill the line with requests we can cancel later */
		repo, svc := newService()
		tenant, product, _ := fullTenant(t, svc)
		waitCtx, cancelWaiters := context.WithCancel(ctx)
		defer cancelWaiters()

		var wg sync.WaitGroup
		for i := range 100 {
			wg.Go(func() {
				svc.Acquire(waitCtx, waitingRequest(tenant, product, fmt.Sprint("waiter-", i), 5000))
			})
		}

		/* Wait (max 2s) until all 100 have taken their slot */
		deadline := time.Now().Add(2 * time.Second)
		for waiters(repo) < 100 {
			if time.Now().After(deadline) {
				cancelWaiters()
				wg.Wait()
				t.Fatalf("setup: only %d of 100 waiters registered", waiters(repo))
			}
			time.Sleep(5 * time.Millisecond)
		}

		/* Act: the 101st wants to wait too */
		start := time.Now()
		_, err := svc.Acquire(ctx, waitingRequest(tenant, product, "waiter-101", 5000))
		elapsed := time.Since(start)

		/* Assert: rejected right away, without waiting */
		assertCode(t, err, apperror.CodeCapacityExceeded)
		if elapsed > 500*time.Millisecond {
			t.Errorf("returned after %s, want an immediate rejection", elapsed)
		}

		/* Cleanup check: once the waiters are cancelled, every slot is given back */
		cancelWaiters()
		wg.Wait()
		if got := waiters(repo); got != 0 {
			t.Errorf("waiters after cancelling all: want 0, got %d", got)
		}
	})
}
