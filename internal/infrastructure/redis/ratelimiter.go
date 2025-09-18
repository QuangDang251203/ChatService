package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
)

// RedisRateLimiter implements the message.RateLimiter interface
type RedisRateLimiter struct {
	rdb    *redis.Client
	limit  int64
	window time.Duration
	prefix string
}

func NewRedisRateLimiter(rdb *redis.Client, limit int64, window time.Duration, prefix string) *RedisRateLimiter {
	return &RedisRateLimiter{
		rdb:    rdb,
		limit:  limit,
		window: window,
		prefix: prefix,
	}
}

func (rl *RedisRateLimiter) key(userID int64, t time.Time) string {
	bucket := t.Unix() / int64(rl.window.Seconds())
	return fmt.Sprintf("%s:%d:%d", rl.prefix, userID, bucket)
}

// Allow returns (true, nil) if allowed, (false, nil) if rate limited, (false, err) on redis error
func (rl *RedisRateLimiter) Allow(ctx context.Context, userID int64) (bool, error) {
	key := rl.key(userID, time.Now())

	n, err := rl.rdb.Incr(ctx, key).Result()
	if err != nil {
		return false, err
	}

	// set expiry when first created (value == 1)
	if n == 1 {
		_ = rl.rdb.Expire(ctx, key, rl.window).Err() // non-fatal if fails; we already incremented
	}

	if n > rl.limit {
		return false, nil
	}
	return true, nil
}
