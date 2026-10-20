package ratelimit

import (
	"context"

	"github.com/redis/go-redis/v9"
)

// fixedWindowScript atomically increments a counter and sets TTL on first use.
var fixedWindowScript = redis.NewScript(`
local current = redis.call('INCR', KEYS[1])
if current == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return current
`)

// Redis implements fixed-window rate limiting backed by Redis.
type Redis struct {
	cfg Config
	rdb redis.Cmdable
}

// NewRedis returns a Redis-backed fixed-window limiter.
func NewRedis(rdb redis.Cmdable, cfg Config) *Redis {
	return &Redis{
		cfg: normalizeConfig(cfg),
		rdb: rdb,
	}
}

// Allow reports whether the request is within the configured limit.
func (r *Redis) Allow(ctx context.Context, sub, route string) (bool, error) {
	key := Key(sub, route)
	windowMS := r.cfg.Window.Milliseconds()

	count, err := fixedWindowScript.Run(ctx, r.rdb, []string{key}, windowMS).Int64()
	if err != nil {
		return false, err
	}
	return count <= int64(r.cfg.Limit), nil
}
