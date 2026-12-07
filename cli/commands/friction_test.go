package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"drift/internal/fileio"
)

func newFrictionSession(t *testing.T) (*fileio.Session, string) {
	t.Helper()
	dir := t.TempDir()
	driftDir := filepath.Join(dir, ".drift")
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sess.Close() })
	return sess, driftDir
}

func writeFrictionFile(t *testing.T, driftDir string, ff frictionFile) {
	t.Helper()
	data, err := json.Marshal(ff)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(driftDir, frictionFileName), data, 0644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckFriction_PermitsWhenFileMissing(t *testing.T) {
	sess, _ := newFrictionSession(t)
	if err := checkFriction(sess); err != nil {
		t.Fatalf("expected nil for missing file, got: %v", err)
	}
}

func TestCheckFriction_PermitsWhenFileMalformed(t *testing.T) {
	sess, driftDir := newFrictionSession(t)
	if err := os.WriteFile(filepath.Join(driftDir, frictionFileName), []byte("{not json"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := checkFriction(sess); err != nil {
		t.Fatalf("expected nil for malformed file, got: %v", err)
	}
}

func TestCheckFriction_PermitsBelowBurst(t *testing.T) {
	sess, driftDir := newFrictionSession(t)
	now := time.Now().Unix()
	writeFrictionFile(t, driftDir, frictionFile{Resets: []int64{now - 1, now - 2, now - 3, now - 4, now - 5, now - 6}})
	if err := checkFriction(sess); err != nil {
		t.Fatalf("expected nil for 6 recent resets (< burst=7), got: %v", err)
	}
}

func TestCheckFriction_PermitsWhenStale(t *testing.T) {
	sess, driftDir := newFrictionSession(t)
	now := time.Now().Unix()
	old := now - int64((frictionWindow+5*time.Second)/time.Second)
	writeFrictionFile(t, driftDir, frictionFile{Resets: []int64{old, old, old, old, old, old, old, old}})
	if err := checkFriction(sess); err != nil {
		t.Fatalf("expected nil for stale-only timestamps, got: %v", err)
	}
}

func TestCheckFriction_BlocksAtBurst(t *testing.T) {
	sess, driftDir := newFrictionSession(t)
	now := time.Now().Unix()
	writeFrictionFile(t, driftDir, frictionFile{Resets: []int64{now - 1, now - 2, now - 3, now - 4, now - 5, now - 6, now - 7}})
	if err := checkFriction(sess); err == nil {
		t.Fatalf("expected errFrictionBlocked for 7 recent resets, got nil")
	}
}

func TestCheckFriction_BlockMessageDoesNotAdvertiseOverride(t *testing.T) {
	sess, driftDir := newFrictionSession(t)
	now := time.Now().Unix()
	writeFrictionFile(t, driftDir, frictionFile{Resets: []int64{now - 1, now - 2, now - 3, now - 4, now - 5, now - 6, now - 7}})
	err := checkFriction(sess)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	msg := err.Error()
	for _, bad := range []string{"--dangerously-override-friction", "override", "bypass"} {
		if contains(msg, bad) {
			t.Errorf("block message advertises %q (must NOT, per R1): %s", bad, msg)
		}
	}
	for _, want := range []string{"friction", "rubber-stamping", "order of precedence", "instead of sleeping and retrying"} {
		if !contains(msg, want) {
			t.Errorf("block message should contain %q: %s", want, msg)
		}
	}
	// The message states the goal, not the guard: no count, no window.
	// See principles.state_the_goal and cli.accept_friction_block R1.
	for _, bad := range []string{"7 closures", "30s", "30 second", "rate limit:"} {
		if contains(msg, bad) {
			t.Errorf("block message names the guard %q: %s", bad, msg)
		}
	}
	// Workflow neutrality (principles.workflow_neutral): both a human-in-the-loop
	// and a fully autonomous workflow are valid, so the message names neither as
	// required and forbids neither.
	for _, bad := range []string{"tell the user", "ask the user", "ask a human", "consult a person", "do not script", "no loops"} {
		if contains(msg, bad) {
			t.Errorf("block message prescribes a workflow via %q: %s", bad, msg)
		}
	}
}

func TestRecordReset_AppendsTimestamp(t *testing.T) {
	sess, driftDir := newFrictionSession(t)
	before := time.Now().Unix()
	if err := recordAccept(sess); err != nil {
		t.Fatalf("recordAccept: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(driftDir, frictionFileName))
	if err != nil {
		t.Fatal(err)
	}
	var ff frictionFile
	if err := json.Unmarshal(data, &ff); err != nil {
		t.Fatal(err)
	}
	if len(ff.Resets) != 1 {
		t.Fatalf("expected 1 timestamp, got %d", len(ff.Resets))
	}
	if ff.Resets[0] < before {
		t.Errorf("timestamp %d before recordAccept call %d", ff.Resets[0], before)
	}
}

func TestRecordReset_PrunesOldEntries(t *testing.T) {
	sess, driftDir := newFrictionSession(t)
	now := time.Now().Unix()
	pruneCutoff := now - int64(frictionPruneAge/time.Second)
	writeFrictionFile(t, driftDir, frictionFile{Resets: []int64{
		pruneCutoff - 100, // ancient: prune
		pruneCutoff - 50,  // ancient: prune
		now - 5,           // recent: keep
	}})
	if err := recordAccept(sess); err != nil {
		t.Fatalf("recordAccept: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(driftDir, frictionFileName))
	if err != nil {
		t.Fatal(err)
	}
	var ff frictionFile
	if err := json.Unmarshal(data, &ff); err != nil {
		t.Fatal(err)
	}
	if len(ff.Resets) != 2 {
		t.Errorf("expected 2 timestamps after prune (1 kept + 1 new), got %d: %v", len(ff.Resets), ff.Resets)
	}
}

func TestRecordReset_RecoverFromMalformedFile(t *testing.T) {
	sess, driftDir := newFrictionSession(t)
	if err := os.WriteFile(filepath.Join(driftDir, frictionFileName), []byte("{bogus"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := recordAccept(sess); err != nil {
		t.Fatalf("recordAccept on malformed file: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(driftDir, frictionFileName))
	if err != nil {
		t.Fatal(err)
	}
	var ff frictionFile
	if err := json.Unmarshal(data, &ff); err != nil {
		t.Fatalf("file should be valid JSON after recordAccept, got: %v", err)
	}
	if len(ff.Resets) != 1 {
		t.Errorf("expected 1 timestamp (recovered + new), got %d", len(ff.Resets))
	}
}

func TestCheckFriction_ResetsAfterExceedingThenAging(t *testing.T) {
	sess, driftDir := newFrictionSession(t)
	now := time.Now().Unix()
	writeFrictionFile(t, driftDir, frictionFile{Resets: []int64{now - 1, now - 2, now - 3, now - 4, now - 5, now - 6, now - 7}})
	if err := checkFriction(sess); err == nil {
		t.Fatal("expected block at burst")
	}
	// All timestamps now age out of the window (35s old > 30s window).
	writeFrictionFile(t, driftDir, frictionFile{Resets: []int64{
		now - 35,
		now - 36,
		now - 37,
		now - 38,
		now - 39,
		now - 40,
		now - 41,
	}})
	if err := checkFriction(sess); err != nil {
		t.Errorf("expected nil after aging out, got: %v", err)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
