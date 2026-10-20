// Package ratelimit provides fixed-window rate limiting for the control-plane API.
//
// Keys use the rl: prefix only (e.g. rl:{sub}:{route}), shared by Redis and Memory.
//
// [LimiterFromEnv] selects backends from the environment:
//
//   - Memory when SHIPYARD_MEMORY_STORE is 1/true, or when REDIS_URL is unset
//   - Redis when REDIS_URL is set and memory store is not forced
package ratelimit
