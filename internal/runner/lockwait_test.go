package runner

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestWaitForLockTakesOverWhenTheOtherRunEnds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "yggsync.lock")
	unlock, err := acquireLock(path)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(300*time.Millisecond, unlock)
	second, err := waitForLock(context.Background(), path, 10*time.Second)
	if err != nil {
		t.Fatalf("expected the lock after the first run ended: %v", err)
	}
	second()
}

func TestWaitForLockGivesUp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "yggsync.lock")
	unlock, err := acquireLock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	for _, wait := range []time.Duration{0, 200 * time.Millisecond} {
		start := time.Now()
		if _, err := waitForLock(context.Background(), path, wait); !errors.Is(err, errLocked) {
			t.Fatalf("wait %s: expected errLocked, got %v", wait, err)
		}
		if took := time.Since(start); took < wait || took > wait+2*time.Second {
			t.Fatalf("wait %s took %s", wait, took)
		}
	}
}

func TestWaitForLockStopsWithTheContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "yggsync.lock")
	unlock, err := acquireLock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := waitForLock(ctx, path, time.Minute); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected the context error, got %v", err)
	}
}
