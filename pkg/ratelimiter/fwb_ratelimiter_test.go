package ratelimiter_test

import (
	"context"
	"testing"
	"time"

	"github.com/mankhn/zettrack/pkg/ratelimiter"
)

func TestSetupInterval(t *testing.T) {
	interval := time.Millisecond * 100
	maxTokens := 5

	rl := ratelimiter.NewFWBRateLimiter(&ratelimiter.Config{
		Interval:  interval,
		MaxTokens: maxTokens,
	})

	ctx := t.Context()
	rl.Setup(ctx)

	// All requests within a single window should be accepted up to maxTokens
	for i := range maxTokens {
		if ok := rl.Accept("1"); !ok {
			t.Fatalf("request %d should be accepted (within limit)", i+1)
		}
	}

	// The next request should be rejected (over the limit)
	if ok := rl.Accept("1"); ok {
		t.Fatal("request should be rejected after exceeding maxTokens")
	}

	// Wait for the window to reset
	time.Sleep(interval * 2)

	// After reset, requests should be accepted again
	if ok := rl.Accept("1"); !ok {
		t.Fatal("request should be accepted after window reset")
	}
}

func TestAcceptDifferentIDs(t *testing.T) {
	rl := ratelimiter.NewFWBRateLimiter(&ratelimiter.Config{
		Interval:  time.Second,
		MaxTokens: 1,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rl.Setup(ctx)

	// Different IDs should have independent buckets
	if ok := rl.Accept("a"); !ok {
		t.Fatal("first request for 'a' should be accepted")
	}
	if ok := rl.Accept("b"); !ok {
		t.Fatal("first request for 'b' should be accepted")
	}

	// Both should now be at their limit
	if ok := rl.Accept("a"); ok {
		t.Fatal("second request for 'a' should be rejected")
	}
	if ok := rl.Accept("b"); ok {
		t.Fatal("second request for 'b' should be rejected")
	}
}
