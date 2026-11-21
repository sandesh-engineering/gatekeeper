package permits

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/redis/go-redis/v9"
	"github.com/sandesh-engineering/gatekeeper.git/internal/shared/apperror"
)

/*
Keys used by the redis repository:

	permit:<id>                               -> permit as JSON
	idempotency:<product>:<idempotency key>   -> permit id
	usage:<resource>[:<product>[:<tenant>]]   -> hash { active_permits, waiters }

Every check-then-write runs as a Lua script: Redis runs a script start to finish without
running any other command in between, which is what the mutex does for the memory repository.
*/
type redisRepository struct {
	client *redis.Client
}

func NewRedisRepository(client *redis.Client) PermitRepository {
	return &redisRepository{
		client: client,
	}
}

func permitKey(id string) string {
	return "permit:" + id
}

/* Idempotency keys are only unique within a product, so the product is part of the key */
func idempotencyRedisKey(productID, key string) string {
	return fmt.Sprintf("idempotency:%s:%s", productID, key)
}

/* Same hierarchy as UsageKey: the resource-level key holds the global count and the waiters */
func usageRedisKey(key UsageKey) string {
	redisKey := "usage:" + key.Resource
	if key.ProductID != "" {
		redisKey += ":" + key.ProductID
	}
	if key.TenantID != "" {
		redisKey += ":" + key.TenantID
	}

	return redisKey
}

/*
KEYS[1] = idempotency key, KEYS[2] = permit key, KEYS[3..] = usage keys, one per limit check
ARGV[1] = permit JSON, ARGV[2] = permit id, ARGV[3..] = limits, in the same order as the usage keys

Returns {2, existing id} on a retry, {0, failed check (1-based), usage} when full, {1} when created
*/
var acquireScript = redis.NewScript(`
local existingID = redis.call('GET', KEYS[1])
if existingID then
	return {2, existingID}
end

for i = 3, #KEYS do
	local usage = tonumber(redis.call('HGET', KEYS[i], 'active_permits') or '0')
	if usage >= tonumber(ARGV[i]) then
		return {0, i - 2, usage}
	end
end

redis.call('SET', KEYS[2], ARGV[1])
redis.call('SET', KEYS[1], ARGV[2])
for i = 3, #KEYS do
	redis.call('HINCRBY', KEYS[i], 'active_permits', 1)
end

return {1}
`)

/*
Checks every limit and stores the permit as one step, so no other request can slip in between.
A retry with the same (product, idempotency key) gets the original permit back and changes nothing,
even when the limits are full now.
*/
func (r *redisRepository) acquirePermit(ctx context.Context, permit Permit, checks []limitCheck) (Permit, error) {
	data, err := json.Marshal(permit)
	if err != nil {
		return Permit{}, fmt.Errorf("encode permit: %w", err)
	}

	keys := []string{idempotencyRedisKey(permit.ProductID, permit.IdempotencyKey), permitKey(permit.ID)}
	args := []any{string(data), permit.ID}
	for _, check := range checks {
		keys = append(keys, usageRedisKey(check.key))
		args = append(args, check.limit)
	}

	result, err := acquireScript.Run(ctx, r.client, keys, args...).Slice()
	if err != nil {
		return Permit{}, fmt.Errorf("acquire permit script: %w", err)
	}

	switch result[0].(int64) {
	case 1:
		return permit, nil
	case 2:
		/* A retry: the permit itself is read outside the script, it can't change identity anyway */
		return r.loadPermit(ctx, result[1].(string))
	default:
		check := checks[result[1].(int64)-1]
		usage := result[2].(int64)
		cause := fmt.Errorf("%s limit reached for %s: usage %d, limit %d", check.scope, permit.Resource, usage, check.limit)

		return Permit{}, apperror.New(http.StatusTooManyRequests, apperror.CodeCapacityExceeded, "No capacity available, retry later", cause, true)
	}
}

/*
KEYS[1] = permit key, KEYS[2..] = usage keys of the permit

Returns the permit JSON after the release, nil if the permit doesn't exist.
The status is checked again inside the script so two concurrent releases free only one slot.
*/
var releaseScript = redis.NewScript(`
local data = redis.call('GET', KEYS[1])
if not data then
	return false
end

local permit = cjson.decode(data)
if permit.status ~= 'active' then
	return data
end

for i = 2, #KEYS do
	redis.call('HINCRBY', KEYS[i], 'active_permits', -1)
end

permit.status = 'released'
data = cjson.encode(permit)
redis.call('SET', KEYS[1], data)

return data
`)

func (r *redisRepository) removePermit(ctx context.Context, id string) (Permit, error) {
	/* Read first only to know which usage keys to pass; resource, product and tenant never change */
	permit, err := r.loadPermit(ctx, id)
	if err != nil {
		return Permit{}, err
	}

	/* Already released: success again, but the slot was freed the first time */
	if permit.Status != PermitStatusActive {
		return permit, nil
	}

	keys := []string{permitKey(id)}
	for _, usageKey := range []UsageKey{
		{Resource: permit.Resource},
		{Resource: permit.Resource, ProductID: permit.ProductID},
		{Resource: permit.Resource, ProductID: permit.ProductID, TenantID: permit.TenantID},
	} {
		keys = append(keys, usageRedisKey(usageKey))
	}

	data, err := releaseScript.Run(ctx, r.client, keys).Text()
	if errors.Is(err, redis.Nil) {
		return Permit{}, apperror.New(http.StatusNotFound, apperror.CodeNotFound, "Permit not found", nil, true)
	}
	if err != nil {
		return Permit{}, fmt.Errorf("release permit script: %w", err)
	}

	var released Permit
	if err := json.Unmarshal([]byte(data), &released); err != nil {
		return Permit{}, fmt.Errorf("decode permit %s: %w", id, err)
	}

	return released, nil
}

func (r *redisRepository) loadPermit(ctx context.Context, id string) (Permit, error) {
	data, err := r.client.Get(ctx, permitKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return Permit{}, apperror.New(http.StatusNotFound, apperror.CodeNotFound, "Permit not found", nil, true)
	}
	if err != nil {
		return Permit{}, fmt.Errorf("get permit %s: %w", id, err)
	}

	var permit Permit
	if err := json.Unmarshal(data, &permit); err != nil {
		return Permit{}, fmt.Errorf("decode permit %s: %w", id, err)
	}

	return permit, nil
}

func (r *redisRepository) getAllPermits(ctx context.Context) {}

func (r *redisRepository) getPermitById(ctx context.Context) {}

func (r *redisRepository) renewPermit(ctx context.Context) {}

/* The interface has no error return, so a failed read counts as 0 */
func (r *redisRepository) getCurrentResourceUsage(ctx context.Context, key UsageKey) int {
	usage, err := r.client.HGet(ctx, usageRedisKey(key), "active_permits").Int()
	if err != nil {
		return 0
	}

	return usage
}

/* KEYS[1] = resource-level usage key, ARGV[1] = max waiters. Returns 1 if a slot was taken */
var addWaiterScript = redis.NewScript(`
local waiters = tonumber(redis.call('HGET', KEYS[1], 'waiters') or '0')
if waiters >= tonumber(ARGV[1]) then
	return 0
end

redis.call('HINCRBY', KEYS[1], 'waiters', 1)

return 1
`)

/* Takes a waiter slot for the resource if one is free. On a Redis error it doesn't wait */
func (r *redisRepository) tryAddWaiter(ctx context.Context, resource string, maxWaiters int) bool {
	added, err := addWaiterScript.Run(ctx, r.client, []string{usageRedisKey(UsageKey{Resource: resource})}, maxWaiters).Int()

	return err == nil && added == 1
}

/* Gives back a slot taken by tryAddWaiter; called once the wait ends for any reason */
func (r *redisRepository) removeWaiter(ctx context.Context, resource string) {
	r.client.HIncrBy(ctx, usageRedisKey(UsageKey{Resource: resource}), "waiters", -1)
}

/* Practice only! */
var simpleLUA = redis.NewScript(
	`
	local name = "Ram"
	local age = 23

	local number = tonumber(ARGV[1])

	if number > 10 then
		return 1
	else 
		return 0
	`,
)

var redisLUA = redis.NewScript(
	`
	local stored = redis.call('GET', KEYS[1])

	if stored then
		return stored
	else
		return "missing"
	end

	redis.call('SET', KEYS[1], ARGV[1])
	return {1}

	local stored = redis.call('HGET', KEYS[1], 'name')

	if stored then
		return stored
	else
		return "missing"
	end

	redis.call('HSET', KEYS[1], 'name', ARGV[1])
	return {1}
	`,
)
