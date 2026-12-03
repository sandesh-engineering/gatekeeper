package permits

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/sandesh-engineering/gatekeeper.git/internal/shared/apperror"
)

/* A service whose clock the test moves by hand. pdf-parsing: ttl 120s, max lifetime 600s */
func newClockedService(policies PolicyReader) (PermitService, *time.Time) {
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	svc := NewPermitService(NewMemoryRepository(), policies).(*permitService)
	svc.now = func() time.Time { return clock }

	return svc, &clock
}

func TestRenew(t *testing.T) {
	ctx := context.Background()

	t.Run("unknown permit is not found", func(t *testing.T) {
		svc, _ := newClockedService(testPolicies)

		_, err := svc.Renew(ctx, uuid.New().String())

		assertStatus(t, err, http.StatusNotFound)
	})

	t.Run("extends the lease to now + ttl", func(t *testing.T) {
		svc, clock := newClockedService(testPolicies)
		permit := mustAcquire(t, svc, uuid.New(), uuid.New(), "req-0")

		*clock = clock.Add(100 * time.Second)
		renewed, err := svc.Renew(ctx, permit.ID)

		if err != nil {
			t.Fatalf("renew: unexpected error %v", err)
		}
		if want := clock.Add(120 * time.Second); !renewed.ExpiresAt.Equal(want) {
			t.Errorf("expires_at: want %s, got %s", want, renewed.ExpiresAt)
		}
		if renewed.RenewalCount != 1 {
			t.Errorf("renewal_count: want 1, got %d", renewed.RenewalCount)
		}
		if renewed.LastRenewedAt == nil || !renewed.LastRenewedAt.Equal(*clock) {
			t.Errorf("last_renewed_at: want %s, got %v", *clock, renewed.LastRenewedAt)
		}

		/* The stored permit changed too, not only the returned copy */
		got, err := svc.Get(ctx, permit.ID)
		if err != nil || !got.ExpiresAt.Equal(renewed.ExpiresAt) {
			t.Errorf("get after renew: want expires_at %s, got %v (err %v)", renewed.ExpiresAt, got, err)
		}
	})

	t.Run("never extends past created_at + max lifetime", func(t *testing.T) {
		svc, clock := newClockedService(testPolicies)
		permit := mustAcquire(t, svc, uuid.New(), uuid.New(), "req-0")
		deadline := permit.CreatedAt.Add(600 * time.Second)

		/* Renew every 100s: the 5th renewal (at 500s) would reach 620s, so it's capped at 600s */
		var last *Permit
		for range 5 {
			*clock = clock.Add(100 * time.Second)
			renewed, err := svc.Renew(ctx, permit.ID)
			if err != nil {
				t.Fatalf("renew at %s: %v", clock.Sub(permit.CreatedAt), err)
			}
			last = renewed
		}
		if !last.ExpiresAt.Equal(deadline) {
			t.Fatalf("capped expires_at: want %s, got %s", deadline, last.ExpiresAt)
		}

		/* Already at the cap: nothing left to extend */
		*clock = clock.Add(50 * time.Second)
		_, err := svc.Renew(ctx, permit.ID)

		assertCode(t, err, apperror.CodeMaxLifetimeReached)
	})

	t.Run("expired lease can't be renewed", func(t *testing.T) {
		svc, clock := newClockedService(testPolicies)
		permit := mustAcquire(t, svc, uuid.New(), uuid.New(), "req-0")

		*clock = permit.ExpiresAt
		_, err := svc.Renew(ctx, permit.ID)

		assertCode(t, err, apperror.CodePermitExpired)
	})

	t.Run("released permit can't be renewed", func(t *testing.T) {
		svc, _ := newClockedService(testPolicies)
		permit := mustAcquire(t, svc, uuid.New(), uuid.New(), "req-0")
		mustRelease(t, svc, permit.ID)

		_, err := svc.Renew(ctx, permit.ID)

		assertCode(t, err, apperror.CodePermitNotActive)
	})

	t.Run("policy without renewal refuses", func(t *testing.T) {
		noRenewal := *testPolicies[testResource]
		noRenewal.AllowRenewal = false
		svc, _ := newClockedService(stubPolicies{testResource: &noRenewal})
		permit := mustAcquire(t, svc, uuid.New(), uuid.New(), "req-0")

		_, err := svc.Renew(ctx, permit.ID)

		assertCode(t, err, apperror.CodeRenewalNotAllowed)
	})

	t.Run("renewal doesn't take capacity", func(t *testing.T) {
		repo := NewMemoryRepository()
		svc := NewPermitService(repo, testPolicies)
		tenant, product := uuid.New(), uuid.New()
		permit := mustAcquire(t, svc, tenant, product, "req-0")

		for range 3 {
			if _, err := svc.Renew(ctx, permit.ID); err != nil {
				t.Fatalf("renew: %v", err)
			}
		}

		if got := tenantUsage(repo, tenant, product); got != 1 {
			t.Errorf("tenant usage: want 1, got %d", got)
		}
	})

	t.Run("concurrent renew and release: released permit stays released", func(t *testing.T) {
		svc, _ := newClockedService(testPolicies)
		permit := mustAcquire(t, svc, uuid.New(), uuid.New(), "req-0")

		var wg sync.WaitGroup
		for range 20 {
			wg.Go(func() { _, _ = svc.Renew(ctx, permit.ID) })
		}
		wg.Go(func() { _, _ = svc.Release(ctx, permit.ID) })
		wg.Wait()

		got, err := svc.Get(ctx, permit.ID)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if got.Status != PermitStatusReleased {
			t.Errorf("status: want %s, got %s", PermitStatusReleased, got.Status)
		}
	})
}

func TestGetAndList(t *testing.T) {
	ctx := context.Background()

	t.Run("get unknown permit is not found", func(t *testing.T) {
		_, svc := newService()

		_, err := svc.Get(ctx, uuid.New().String())

		assertStatus(t, err, http.StatusNotFound)
	})

	t.Run("list filters and orders newest first", func(t *testing.T) {
		svc, clock := newClockedService(testPolicies)
		product := uuid.New()
		tenantA, tenantB := uuid.New(), uuid.New()

		a1 := mustAcquire(t, svc, tenantA, product, "a-1")
		*clock = clock.Add(time.Second)
		a2 := mustAcquire(t, svc, tenantA, product, "a-2")
		*clock = clock.Add(time.Second)
		mustAcquire(t, svc, tenantB, product, "b-1")
		mustRelease(t, svc, a1.ID)

		all, err := svc.List(ctx, PermitFilter{Limit: 10})
		if err != nil || len(all.Permits) != 3 || all.NextCursor != "" {
			t.Fatalf("list all: want 3 permits on one page, got %d next %q (err %v)", len(all.Permits), all.NextCursor, err)
		}

		ofA, _ := svc.List(ctx, PermitFilter{TenantID: tenantA.String(), Limit: 10})
		if len(ofA.Permits) != 2 || ofA.Permits[0].ID != a2.ID || ofA.Permits[1].ID != a1.ID {
			t.Errorf("tenant A: want [a2 a1], got %v", ids(ofA.Permits))
		}

		active, _ := svc.List(ctx, PermitFilter{TenantID: tenantA.String(), Status: PermitStatusActive, Limit: 10})
		if len(active.Permits) != 1 || active.Permits[0].ID != a2.ID {
			t.Errorf("tenant A active: want [a2], got %v", ids(active.Permits))
		}

		/* Walk all pages of size 2: 2 + 1, newest first */
		first, _ := svc.List(ctx, PermitFilter{Limit: 2})
		if len(first.Permits) != 2 || first.NextCursor == "" {
			t.Fatalf("page 1: want 2 permits and a cursor, got %d %q", len(first.Permits), first.NextCursor)
		}
		second, _ := svc.List(ctx, PermitFilter{Limit: 2, Cursor: first.NextCursor})
		if len(second.Permits) != 1 || second.NextCursor != "" || second.Permits[0].ID != a1.ID {
			t.Errorf("page 2: want [a1] and no cursor, got %v %q", ids(second.Permits), second.NextCursor)
		}
	})
}

func ids(permits []Permit) []string {
	out := make([]string, len(permits))
	for i, p := range permits {
		out[i] = p.ID
	}

	return out
}
