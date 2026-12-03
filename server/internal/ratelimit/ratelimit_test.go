package ratelimit

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := New(3, time.Minute)
	l.now = func() time.Time { return now }

	for i := range 3 {
		if !l.Allowed("ip") {
			t.Fatalf("blocked after %d failures, want allowed", i)
		}
		l.Fail("ip")
	}
	if l.Allowed("ip") {
		t.Fatal("allowed after reaching the limit")
	}
	if !l.Allowed("other") {
		t.Fatal("limit leaked to another key")
	}

	now = now.Add(time.Minute + time.Second)
	if !l.Allowed("ip") {
		t.Fatal("still blocked after the window passed")
	}
	if len(l.failures) != 0 {
		t.Fatalf("expired entries not pruned: %v", l.failures)
	}
}
