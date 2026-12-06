// Package gate implements an optional pre-run device gate for scheduled syncs:
// skip (and notify) when the battery is low or the device is hot. It reads
// battery state via Termux's `termux-battery-status` and is a no-op wherever
// that command is unavailable, so the generic engine stays portable.
package gate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"time"
)

var (
	// termuxTimeout bounds every Termux API subprocess so a wedged Termux:API
	// daemon never stalls scheduled syncs indefinitely.
	termuxTimeout   = 15 * time.Second
	termuxWaitDelay = 500 * time.Millisecond
)

// Policy describes when a scheduled run should be skipped. Zero-value fields
// fall back to built-in defaults via WithDefaults when Enabled is true.
type Policy struct {
	Enabled           bool    `toml:"enabled"`
	BatteryMinPercent int     `toml:"battery_min_percent"`
	RequireCharging   bool    `toml:"require_charging"`
	MaxBatteryTempC   float64 `toml:"max_battery_temp_c"`
}

// WithDefaults fills sane thresholds for any unset field.
func (p Policy) WithDefaults() Policy {
	if p.BatteryMinPercent == 0 {
		p.BatteryMinPercent = 20
	}
	if p.MaxBatteryTempC == 0 {
		p.MaxBatteryTempC = 45
	}
	return p
}

// Status is a snapshot of device power state.
type Status struct {
	Percentage int
	TempC      float64
	Charging   bool
}

// Decide is the pure gating decision, separated from I/O for testing.
func Decide(p Policy, s Status) (skip bool, reason string) {
	if !p.Enabled {
		return false, ""
	}
	p = p.WithDefaults()
	if p.MaxBatteryTempC > 0 && s.TempC >= p.MaxBatteryTempC {
		return true, fmt.Sprintf("device hot (%.0f°C ≥ %.0f°C)", s.TempC, p.MaxBatteryTempC)
	}
	if p.RequireCharging && !s.Charging {
		return true, "not charging (require_charging)"
	}
	if p.BatteryMinPercent > 0 && !s.Charging && s.Percentage < p.BatteryMinPercent {
		return true, fmt.Sprintf("battery low (%d%% < %d%%, not charging)", s.Percentage, p.BatteryMinPercent)
	}
	return false, ""
}

// Check reads device state and applies the policy. Unknown battery state
// (missing command, timeout, non-zero exit, or malformed JSON) is treated as
// "proceed only if not explicitly low": Check returns (false, "") so a wedged
// or unavailable Termux API never blocks scheduled syncs.
func Check(p Policy) (skip bool, reason string) {
	if !p.Enabled {
		return false, ""
	}
	s, ok := readBattery()
	if !ok {
		return false, ""
	}
	return Decide(p, s)
}

func runTermuxCommand(name string, args ...string) ([]byte, error) {
	bin, err := exec.LookPath(name)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), termuxTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.WaitDelay = termuxWaitDelay
	out, err := cmd.Output()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("%s timed out after %s: %w", name, termuxTimeout, ctx.Err())
	}
	return out, err
}

func readBattery() (Status, bool) {
	out, err := runTermuxCommand("termux-battery-status")
	if err != nil {
		if !errors.Is(err, exec.ErrNotFound) {
			log.Printf("gate: %v; treating battery state as unknown and proceeding", err)
		}
		return Status{}, false
	}
	var raw struct {
		Percentage  int     `json:"percentage"`
		Temperature float64 `json:"temperature"`
		Plugged     string  `json:"plugged"`
		Status      string  `json:"status"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		log.Printf("gate: invalid termux-battery-status output (%v); treating battery state as unknown and proceeding", err)
		return Status{}, false
	}
	charging := raw.Status == "CHARGING" || raw.Status == "FULL" ||
		(raw.Plugged != "" && raw.Plugged != "UNPLUGGED")
	return Status{Percentage: raw.Percentage, TempC: raw.Temperature, Charging: charging}, true
}

// Notify surfaces a message as a Termux notification; a no-op elsewhere.
// It never blocks the sync run: a hung or dozing Termux:API app must not
// wedge the process (on one phone, runs blocked for days on a notification
// child while still holding the sync lock, so every later run bounced with
// "already running"). The notification command is started detached with a
// short timeout and its exit is ignored.
func Notify(title, msg string) {
	if _, err := runTermuxCommand("termux-notification", "--title", title, "--content", msg, "--id", "yggsync-gate"); err != nil {
		if !errors.Is(err, exec.ErrNotFound) {
			log.Printf("gate: %v; continuing", err)
		}
	}
}
