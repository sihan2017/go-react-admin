package locker

import (
	"context"
	"hash/fnv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Locker interface {
	TryLock(ctx context.Context, key string, ttl time.Duration) (unlock func(context.Context) error, acquired bool, err error)
	Driver() string
}

type PostgresLocker struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *PostgresLocker {
	return &PostgresLocker{pool: pool}
}

func (l *PostgresLocker) Driver() string { return "postgres" }

func (l *PostgresLocker) TryLock(ctx context.Context, key string, _ time.Duration) (func(context.Context) error, bool, error) {
	conn, err := l.pool.Acquire(ctx)
	if err != nil {
		return nil, false, err
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	lockID := int64(h.Sum64())

	var acquired bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", lockID).Scan(&acquired); err != nil {
		conn.Release()
		return nil, false, err
	}
	if !acquired {
		conn.Release()
		return nil, false, nil
	}
	return func(uCtx context.Context) error {
		defer conn.Release()
		_, err := conn.Exec(uCtx, "SELECT pg_advisory_unlock($1)", lockID)
		return err
	}, true, nil
}

type RedisLocker struct {
	client *redis.Client
	prefix string
}

func NewRedis(client *redis.Client, prefix string) *RedisLocker {
	return &RedisLocker{client: client, prefix: prefix}
}

func (l *RedisLocker) Driver() string { return "redis" }

func (l *RedisLocker) TryLock(ctx context.Context, key string, ttl time.Duration) (func(context.Context) error, bool, error) {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	token := uuid.NewString()
	rk := l.prefix + key
	ok, err := l.client.SetNX(ctx, rk, token, ttl).Result()
	if err != nil || !ok {
		return nil, false, err
	}
	script := redis.NewScript(`if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) else return 0 end`)
	return func(uCtx context.Context) error {
		return script.Run(uCtx, l.client, []string{rk}, token).Err()
	}, true, nil
}
