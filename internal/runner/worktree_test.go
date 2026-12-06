package runner

import (
	"bytes"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestNotifyConflictsTimeoutKillsProcessGroup(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "runner-notify.pids")
	script := filepath.Join(dir, "termux-notification")
	body := "#!/bin/sh\nsleep 60 &\nchild=$!\nprintf '%s\\n%s\\n' \"$$\" \"$child\" > \"" + pidFile + "\"\nwait \"$child\"\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake termux-notification: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	origTimeout := termuxTimeout
	origWaitDelay := termuxWaitDelay
	termuxTimeout = 150 * time.Millisecond
	termuxWaitDelay = 100 * time.Millisecond
	t.Cleanup(func() {
		termuxTimeout = origTimeout
		termuxWaitDelay = origWaitDelay
	})

	var logs bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(origOut) })

	start := time.Now()
	notifyConflicts("test-job", []string{"a.md", "b.md"})
	elapsed := time.Since(start)

	if elapsed > 2*time.Second {
		t.Fatalf("notifyConflicts took %s; timeout did not abort promptly", elapsed)
	}
	if !strings.Contains(logs.String(), "timed out") {
		t.Fatalf("expected timeout log, got %q", logs.String())
	}

	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("read pidfile %s: %v", pidFile, err)
	}
	lines := strings.Fields(string(data))
	if len(lines) < 2 {
		t.Fatalf("expected at least 2 pids in %s, got %q", pidFile, string(data))
	}
	for _, s := range lines {
		pid, err := strconv.Atoi(s)
		if err != nil {
			t.Fatalf("invalid pid %q: %v", s, err)
		}
		deadline := time.Now().Add(500 * time.Millisecond)
		for {
			err := syscall.Kill(pid, 0)
			if errors.Is(err, syscall.ESRCH) {
				break
			}
			if time.Now().After(deadline) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				t.Fatalf("process %d survived timeout (kill -0 err=%v)", pid, err)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func TestNotifyConflictsWaitDelayLoggedAndCleansUpChild(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "runner-waitdelay.pid")
	script := filepath.Join(dir, "termux-notification")
	// Parent exits immediately while background child keeps stdout open,
	// triggering exec.ErrWaitDelay rather than context.DeadlineExceeded.
	body := "#!/bin/sh\nsleep 60 &\nprintf '%s\\n' \"$!\" > \"" + pidFile + "\"\nexit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake termux-notification: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	origTimeout := termuxTimeout
	origWaitDelay := termuxWaitDelay
	termuxTimeout = 5 * time.Second
	termuxWaitDelay = 100 * time.Millisecond
	t.Cleanup(func() {
		termuxTimeout = origTimeout
		termuxWaitDelay = origWaitDelay
	})

	var logs bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(origOut) })

	start := time.Now()
	notifyConflicts("test-job", []string{"a.md"})
	elapsed := time.Since(start)

	if elapsed > 2*time.Second {
		t.Fatalf("notifyConflicts took %s; WaitDelay did not abort promptly", elapsed)
	}
	if !strings.Contains(logs.String(), "termux-notification") || !strings.Contains(logs.String(), "WaitDelay exceeded") {
		t.Fatalf("expected WaitDelay log with helper name, got %q", logs.String())
	}

	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("read pidfile %s: %v", pidFile, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("invalid pid %q: %v", string(data), err)
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			break
		}
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("child process %d survived WaitDelay cleanup (kill -0 err=%v)", pid, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
