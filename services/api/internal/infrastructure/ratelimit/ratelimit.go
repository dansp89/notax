// Package ratelimit aplica limites por janela fixa no Dragonfly.
package ratelimit

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"notax/api/internal/core/apperr"
)

type Rule struct {
	Name   string
	Limit  int64
	Window time.Duration
}

type Limiter struct {
	client *redis.Client
	mu     sync.Mutex
	local  map[string]window
}

type window struct {
	count   int64
	expires time.Time
}

func New(client *redis.Client) *Limiter {
	return &Limiter{client: client, local: map[string]window{}}
}

var script = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return {n, redis.call('PTTL', KEYS[1])}`)

// Allow conta uma tentativa. Se o Dragonfly falhar, usa contadores locais:
// o limite passa a valer por instância, mas nunca deixa de existir.
func (l *Limiter) Allow(ctx context.Context, rule Rule, subject string) error {
	key := "rl:" + rule.Name + ":" + subject
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	res, err := script.Run(ctx, l.client, []string{key}, rule.Window.Milliseconds()).Int64Slice()
	var count int64
	var ttl time.Duration
	if err == nil && len(res) == 2 {
		count, ttl = res[0], time.Duration(res[1])*time.Millisecond
	} else {
		slog.WarnContext(ctx, "rate limit local em uso", "error", err)
		count, ttl = l.countLocal(key, rule.Window)
	}
	if count > rule.Limit {
		return apperr.RateLimited(max(ttl, time.Second))
	}
	return nil
}

func (l *Limiter) countLocal(key string, d time.Duration) (int64, time.Duration) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.local) > 10_000 {
		for k, w := range l.local {
			if now.After(w.expires) {
				delete(l.local, k)
			}
		}
	}
	w := l.local[key]
	if now.After(w.expires) {
		w = window{expires: now.Add(d)}
	}
	w.count++
	l.local[key] = w
	return w.count, time.Until(w.expires)
}
