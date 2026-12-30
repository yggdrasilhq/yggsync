package main

import (
	"testing"
	"time"
)

func TestEffectiveLockWait(t *testing.T) {
	for _, c := range []struct {
		flag   time.Duration
		reason string
		want   time.Duration
	}{
		{-1, "scheduled", 20 * time.Minute},
		{-1, "manual", 0},
		{0, "scheduled", 0},
		{time.Minute, "manual", time.Minute},
	} {
		if got := effectiveLockWait(c.flag, c.reason); got != c.want {
			t.Errorf("%s %s: got %s, want %s", c.flag, c.reason, got, c.want)
		}
	}
}
