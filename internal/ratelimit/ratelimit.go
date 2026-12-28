// Package ratelimit bounds how many live player lookups clients can trigger, to
// protect the Ubisoft accounts behind Ubi-Go.
package ratelimit

import (
	"math"
	"sync"
	"time"
)

// bucket is a token bucket: it holds up to a minute's worth of tokens and
// refills continuously, so a client that was idle can burst up to its limit.
type bucket struct {
	tokens float64
	last   time.Time
}

// refill adds the tokens earned since the last call.
func (b *bucket) refill(now time.Time, perMinute int) {
	earned := now.Sub(b.last).Minutes() * float64(perMinute)
	b.tokens = math.Min(float64(perMinute), b.tokens+earned)
	b.last = now
}

// wait is how long until the bucket holds a whole token.
func (b *bucket) wait(perMinute int) time.Duration {
	if b.tokens >= 1 {
		return 0
	}
	return time.Duration((1 - b.tokens) / float64(perMinute) * float64(time.Minute))
}

// Limiter applies a limit per client and one shared by all clients. Counters
// are kept in memory, so they reset on restart.
type Limiter struct {
	perClient int
	global    int
	now       func() time.Time

	mu      sync.Mutex
	clients map[string]*bucket // grows only with the number of API keys
	shared  *bucket
}

// New takes both limits in lookups per minute. Zero or less disables that limit.
func New(perClient, global int) *Limiter {
	return &Limiter{
		perClient: perClient,
		global:    global,
		now:       time.Now,
		clients:   map[string]*bucket{},
	}
}

// Take spends one lookup for client. It returns 0 when allowed, or else how long
// to wait before retrying. A refused lookup spends nothing from either limit.
func (l *Limiter) Take(client string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	var spend []*bucket
	var wait time.Duration

	check := func(b *bucket, perMinute int) *bucket {
		if b == nil {
			b = &bucket{tokens: float64(perMinute), last: now}
		}
		b.refill(now, perMinute)
		wait = max(wait, b.wait(perMinute))
		spend = append(spend, b)
		return b
	}
	if l.perClient > 0 {
		l.clients[client] = check(l.clients[client], l.perClient)
	}
	if l.global > 0 {
		l.shared = check(l.shared, l.global)
	}

	if wait > 0 {
		return wait
	}
	for _, b := range spend {
		b.tokens--
	}
	return 0
}
