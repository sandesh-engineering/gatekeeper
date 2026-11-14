---

## Product Requirements Document

**Project type:** Distributed admission control service  
**Primary language:** Go  
**Status:** Proposed  
**Primary focus:** Concurrency, resource management and distributed coordination

---

## 1. Problem Statement

Applications running in shared environments often compete for limited resources such as database connections, worker capacity and external API quotas.

A single tenant or resource-intensive workload can consume disproportionate capacity, causing increased latency, resource exhaustion and degraded service for other tenants.

Traditional rate limiting controls how frequently requests arrive. However, it does not necessarily control how many expensive operations are executing simultaneously.

Gatekeeper provides a centralized admission control service that determines whether an operation should be allowed, wait for capacity or be rejected.

Its primary responsibility is to enforce resource limits consistently across multiple application instances.

## 2. Product Objective

Build a multi-tenant admission control service that:

- Enforces concurrent operation limits per tenant.
- Enforces global concurrency limits across multiple instances.
- Prevents capacity from being exceeded during concurrent requests.
- Supports temporary permits with expiration.
- Handles abandoned permits and duplicate release requests safely.
- Provides bounded waiting and request cancellation.
- Exposes operational metrics for understanding capacity and contention.

The system should prioritize correctness, predictable resource usage and failure handling over feature count.

## 3. Core Concepts

### Admission decisions

Every acquisition request produces one of three decisions:

| Decision | Meaning                                                                                      |
| -------- | -------------------------------------------------------------------------------------------- |
| ALLOW    | Capacity is available and a permit is granted.                                               |
| WAIT     | Capacity is temporarily unavailable and the request may wait within its configured deadline. |
| REJECT   | Capacity is unavailable or the request violates a configured policy.                         |

### Resource limits

Gatekeeper initially supports:

- Global concurrency limit.
- Per-tenant concurrency limit.
- Per-resource concurrency limit.

A request must satisfy every applicable limit before receiving a permit.

### Permits

A permit represents permission to execute one protected operation.

Every permit has:

- Unique permit ID.
- Tenant ID.
- Resource identifier.
- Creation timestamp.
- Expiration timestamp.
- Current status.

Permits must be explicitly released or eventually expire.

## 4. Functional Requirements

### FR-01: Tenant Management

- Support multiple tenants.
- Associate admission policies with individual tenants.
- Prevent one tenant from consuming capacity reserved for another tenant's limits.
- Reject requests from unknown or inactive tenants.

### FR-02: Admission Control

- Accept operation acquisition requests.
- Evaluate global, tenant and resource-level concurrency limits.
- Grant a permit only when all applicable limits allow it.
- Return a clear decision and reason when admission is denied.
- Never exceed configured concurrency limits under concurrent acquisition attempts.

### FR-03: Permit Lifecycle

- Generate a unique permit ID for every successful acquisition.
- Support explicit permit release.
- Make release operations idempotent.
- Automatically expire abandoned permits.
- Prevent a permit from being released more than once in a way that incorrectly increases available capacity.
- Support permit renewal within configured limits.

### FR-04: Bounded Waiting

- Allow requests to wait for available capacity.
- Enforce a maximum waiting duration.
- Support request cancellation through context cancellation.
- Limit the number of waiting requests.
- Reject requests when the waiting capacity is exhausted.

### FR-05: Distributed Coordination

- Support multiple Gatekeeper instances.
- Maintain shared permit accounting across instances.
- Ensure acquisition and release operations are atomic.
- Handle simultaneous acquisition attempts without exceeding global or tenant limits.
- Recover capacity when permits expire.

### FR-06: Policy Management

- Configure global and tenant-level limits.
- Update policies without restarting the service.
- Persist policy configuration.
- Define how policy changes affect existing permits.

## 5. System Requirements

### Consistency and correctness

The following invariant must hold:

**Active permits must never exceed the configured concurrency limit.**

This must remain true across multiple Gatekeeper instances, not merely within one process.

### Failure handling

- Redis unavailability must not silently allow unlimited admissions.
- The initial implementation should fail closed when distributed permit state cannot be verified.
- Expired permits must eventually release capacity.
- Duplicate requests and releases must not corrupt permit accounting.
- Service shutdown must stop new work and handle outstanding requests predictably.

### Performance

- Keep admission decisions lightweight.
- Avoid unbounded queues and goroutine growth.
- Measure acquisition latency, contention and throughput.
- Identify bottlenecks before attempting optimization.

### Observability

Expose metrics for:

- Active permits.
- Available capacity.
- Rejected acquisitions.
- Waiting requests.
- Permit expiration.
- Permit acquisition latency.
- Permit release failures.
- Redis operation failures.

Use structured logs and distributed tracing for request-level investigation.

## 6. Proposed Architecture

**Go service**

- HTTP API.
- Admission controller.
- Policy evaluation.
- Permit lifecycle management.
- Bounded waiting.

**PostgreSQL**

- Tenant information.
- Admission policies.
- Policy change history.

**Redis**

- Shared active permit state.
- Atomic acquisition and release operations.
- Permit expiration and recovery.

**Observability**

- Prometheus metrics.
- OpenTelemetry traces.
- Structured logging.

PostgreSQL stores durable configuration. Redis manages short-lived operational state.

## 7. API Requirements

The initial service should expose a small HTTP API.

| Endpoint                        | Purpose                             |
| ------------------------------- | ----------------------------------- |
| `POST /v1/permits/acquire`      | Request admission for an operation. |
| `POST /v1/permits/{id}/release` | Release an acquired permit.         |
| `POST /v1/permits/{id}/renew`   | Extend a permit's lease.            |
| `GET /v1/permits/{id}`          | Inspect permit status.              |
| `GET /v1/policies/{tenantId}`   | Retrieve tenant admission policy.   |
| `PUT /v1/policies/{tenantId}`   | Update tenant admission policy.     |
| `GET /health`                   | Service health check.               |

The API should expose clear response codes and structured error responses.

## 8. Scope and Milestones

### Milestone 1: In-memory admission controller

- Implement acquisition and release.
- Implement global and per-tenant concurrency limits.
- Protect shared state using Go synchronization primitives.
- Implement bounded waiting and cancellation.
- Write deterministic concurrent tests.
- Run the Go race detector.

**Completion criteria:** Concurrent requests cannot violate configured limits within one process.

### Milestone 2: Distributed admission control

- Introduce Redis-backed permit accounting.
- Implement atomic acquisition and release.
- Support permit expiration and renewal.
- Run multiple Gatekeeper instances against the same Redis instance.
- Test simultaneous acquisitions across instances.
- Test duplicate releases and abandoned permits.

**Completion criteria:** The global and tenant concurrency invariants hold across multiple independent service instances.

### Milestone 3: Operational reliability

- Add persistent policy configuration in PostgreSQL.
- Implement policy updates.
- Handle Redis failures explicitly.
- Implement graceful shutdown.
- Add metrics, structured logging and tracing.
- Test resource exhaustion and recovery scenarios.

**Completion criteria:** The service exposes enough operational information to diagnose contention, failures and capacity exhaustion.

### Milestone 4: Validation

- Perform concurrent load tests.
- Compare single-instance and multi-instance behaviour.
- Test permit expiration and recovery.
- Simulate Redis unavailability.
- Profile CPU and memory usage.
- Document performance characteristics and limitations.

**Completion criteria:** Publish reproducible test results and explain the system's correctness guarantees and failure tradeoffs.

## 9. Non-Goals

The initial project will not attempt to implement:

- A general-purpose API gateway.
- A complete distributed job queue.
- A distributed locking framework.
- Weighted fair scheduling.
- Multi-region coordination.
- Kubernetes integration.
- A frontend dashboard.
- A general-purpose rate-limiting platform.
- A replacement for Redis or other infrastructure products.

These features should not be introduced unless a demonstrated requirement justifies them.

## 10. Engineering Questions to Resolve

The implementation should explicitly investigate:

1. How can permit acquisition be atomic across multiple instances?
2. How should permit expiration work when a process crashes?
3. What happens when a permit expires but the original operation is still executing?
4. How should duplicate acquisition and release requests behave?
5. What happens when Redis becomes unavailable?
6. How should policy changes interact with already-active permits?
7. How can waiting requests avoid unbounded memory and goroutine consumption?
8. How can tenant isolation be maintained under contention?

These questions are central to the project. They should drive design decisions and experiments rather than being treated as implementation details.

## 11. Success Criteria

Gatekeeper is successful when it demonstrates:

- Correct concurrency enforcement within one process.
- Correct distributed concurrency enforcement across multiple instances.
- Safe permit lifecycle management.
- Bounded resource consumption.
- Predictable behaviour during dependency failures.
- Measurable performance under concurrent workloads.
- Useful observability for diagnosing system behaviour.

**The project's success is measured by correctness under concurrency and failure, not by the number of features or technologies used.**

**Project 2: Config propagation**

_Distributed configuration control plane_

Demonstrates:

- Control plane and agent architecture
- Long-lived connections
- Configuration versioning
- Event propagation and acknowledgements
- Reconnection and eventual consistency
- Reconciliation after missed updates

**Best aligned with:** Platform engineering, infrastructure software and distributed systems.
