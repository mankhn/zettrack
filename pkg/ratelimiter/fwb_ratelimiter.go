package ratelimiter

import (
	"context"
	"sync"
	"time"
)

type bucket struct {
	tokens int
}

type Config struct {
	Interval  time.Duration
	MaxTokens int
}

// Fixed Window Bucket Rate Limiter
type FWBRateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	config  *Config
}

var (
	instance *FWBRateLimiter
	once     sync.Once
)

func NewFWBRateLimiter(config *Config) *FWBRateLimiter {
	once.Do(func() {
		instance = &FWBRateLimiter{
			buckets: make(map[string]*bucket),
			config:  config,
		}
	})
	return instance
}

func (r *FWBRateLimiter) Setup(ctx context.Context) {
	ticker := time.NewTicker(r.config.Interval)

	go func() {
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				r.reset()
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (r *FWBRateLimiter) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.buckets = make(map[string]*bucket)
}

func (r *FWBRateLimiter) Accept(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	b, ok := r.buckets[id]
	if !ok {
		b = &bucket{}
		r.buckets[id] = b
	}

	b.tokens++
	return b.tokens <= r.config.MaxTokens
}
