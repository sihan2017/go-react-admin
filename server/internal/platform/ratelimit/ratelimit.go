package ratelimit

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/time/rate"
)

type Limiter interface {
	Allow(ctx context.Context, key string) (bool, error)
	Driver() string
}

type memEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type MemoryLimiter struct {
	mu      sync.Mutex
	limit   rate.Limit
	burst   int
	entries map[string]*memEntry
}

func NewMemory(rps float64, burst int) *MemoryLimiter {
	return &MemoryLimiter{
		limit:   rate.Limit(rps),
		burst:   burst,
		entries: make(map[string]*memEntry),
	}
}

func (m *MemoryLimiter) Driver() string { return "memory" }

func (m *MemoryLimiter) Allow(_ context.Context, key string) (bool, error) {
	m.mu.Lock()
	e, ok := m.entries[key]
	if !ok {
		e = &memEntry{limiter: rate.NewLimiter(m.limit, m.burst)}
		m.entries[key] = e
	}
	e.lastSeen = time.Now()
	if len(m.entries) > 10000 {
		cutoff := time.Now().Add(-10 * time.Minute)
		for k, v := range m.entries {
			if v.lastSeen.Before(cutoff) {
				delete(m.entries, k)
			}
		}
	}
	m.mu.Unlock()
	return e.limiter.Allow(), nil
}

// RedisLimiter implements a simple fixed-window / sliding token bucket via Redis INCR+EXPIRE.
type RedisLimiter struct {
	client *redis.Client
	prefix string
	limit  int64
}

func NewRedis(client *redis.Client, prefix string, rps float64, burst int) *RedisLimiter {
	lim := int64(rps)
	if int64(burst) > lim {
		lim = int64(burst)
	}
	if lim <= 0 {
		lim = 100
	}
	return &RedisLimiter{client: client, prefix: prefix, limit: lim}
}

func (r *RedisLimiter) Driver() string { return "redis" }

func (r *RedisLimiter) Allow(ctx context.Context, key string) (bool, error) {
	sec := time.Now().Unix()
	rk := r.prefix + key + ":" + strconv.FormatInt(sec%60, 10)
	pipe := r.client.TxPipeline()
	cnt := pipe.Incr(ctx, rk)
	pipe.Expire(ctx, rk, 2*time.Second)
	if _, err := pipe.Exec(ctx); err != nil {
		return true, err // fail-open on transient redis glitch
	}
	return cnt.Val() <= r.limit, nil
}
