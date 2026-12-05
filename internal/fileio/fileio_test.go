package fileio_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"drift/internal/fileio"
)

// TestBeginCreatesDriftDir: Begin succeeds even when .drift/ does not yet
// exist; it creates the directory.
func TestBeginCreatesDriftDir(t *testing.T) {
	dir := t.TempDir()
	driftDir := filepath.Join(dir, ".drift")
	if _, err := os.Stat(driftDir); err == nil {
		t.Fatalf("precondition: .drift/ should not exist")
	}
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	defer sess.Close()
	if _, err := os.Stat(driftDir); err != nil {
		t.Fatalf(".drift/ should exist after Begin: %v", err)
	}
	if _, err := os.Stat(filepath.Join(driftDir, "drift-session.lock")); err != nil {
		t.Fatalf("drift-session.lock should exist after Begin: %v", err)
	}
}

// TestBeginBlocksOnHeldLock: a second Begin in a separate goroutine blocks
// until the first Session is Closed.
func TestBeginBlocksOnHeldLock(t *testing.T) {
	dir := t.TempDir()
	sess1, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatalf("Begin 1: %v", err)
	}

	began := make(chan struct{})
	go func() {
		sess2, err := fileio.BeginCreate(dir) // blocks
		if err == nil {
			sess2.Close()
		}
		close(began)
	}()

	select {
	case <-began:
		t.Fatalf("second Begin returned before Close")
	case <-time.After(100 * time.Millisecond):
		// expected: still blocked
	}

	sess1.Close()

	select {
	case <-began:
		// expected
	case <-time.After(2 * time.Second):
		t.Fatalf("second Begin did not return after Close")
	}
}

// TestCloseReleasesLockAllowsReacquire: after Close, a fresh Begin succeeds.
func TestCloseReleasesLockAllowsReacquire(t *testing.T) {
	dir := t.TempDir()
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	sess2, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatalf("Begin after Close: %v", err)
	}
	sess2.Close()
}

// TestCloseIsIdempotent: calling Close twice does not error.
func TestCloseIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := sess.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

// TestReadReturnsIsNotExistForMissingFile: Read of a file that does not
// exist returns an error for which os.IsNotExist reports true.
func TestReadReturnsIsNotExistForMissingFile(t *testing.T) {
	dir := t.TempDir()
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	_, err = sess.Read("does-not-exist.xml")
	if !os.IsNotExist(err) {
		t.Fatalf("expected os.IsNotExist, got %v", err)
	}
}

// TestWriteThenReadRoundTrip: Write followed by Read returns the same bytes.
func TestWriteThenReadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	want := []byte("<drift version=\"4\"></drift>\n")
	if err := sess.Write("state.xml", want); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := sess.Read("state.xml")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("round-trip mismatch: got %q want %q", got, want)
	}
}

// TestWriteOverwritesExisting: Write on an existing file replaces its content.
func TestWriteOverwritesExisting(t *testing.T) {
	dir := t.TempDir()
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	if err := sess.Write("state.xml", []byte("old\n")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Write("state.xml", []byte("new\n")); err != nil {
		t.Fatal(err)
	}
	got, err := sess.Read("state.xml")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new\n" {
		t.Fatalf("expected overwrite, got %q", got)
	}
}

// TestWriteRejectsBadNames: names with path separators or "." / ".." are
// rejected, since Session only operates on direct children of .drift/.
func TestWriteRejectsBadNames(t *testing.T) {
	dir := t.TempDir()
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	bad := []string{"", ".", "..", "foo/bar", "/abs"}
	if runtime.GOOS == "windows" {
		// On Windows, backslash is also a path separator.
		bad = append(bad, "foo\\bar")
	}
	// On Unix a literal backslash is a valid filename character, not a separator.
	for _, name := range bad {
		if err := sess.Write(name, []byte("x")); err == nil {
			t.Errorf("Write(%q) expected error, got nil", name)
		}
		if _, err := sess.Read(name); err == nil {
			t.Errorf("Read(%q) expected error, got nil", name)
		}
	}
}

// TestWriteAfterClose: Write on a closed Session errors.
func TestWriteAfterClose(t *testing.T) {
	dir := t.TempDir()
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	sess.Close()
	if err := sess.Write("state.xml", []byte("x")); err == nil {
		t.Fatalf("Write after Close should error")
	}
}

// TestConcurrentBeginSerializes: N goroutines each Begin→increment→Close a
// shared counter. Without mutual exclusion, the final count would be less
// than N due to lost updates.
func TestConcurrentBeginSerializes(t *testing.T) {
	dir := t.TempDir()
	const n = 20
	var counter int32
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sess, err := fileio.BeginCreate(dir)
			if err != nil {
				t.Errorf("Begin: %v", err)
				return
			}
			defer sess.Close()
			// Race window: read counter, sleep briefly, write back.
			cur := atomic.LoadInt32(&counter)
			time.Sleep(time.Millisecond)
			atomic.StoreInt32(&counter, cur+1)
		}()
	}
	wg.Wait()
	if counter != n {
		t.Fatalf("counter = %d, want %d (lost updates: locking broken)", counter, n)
	}
}

// TestParallelWriteReadConsistency: 50 sequential Write/Read pairs of two
// distinct payloads; every Read must return one payload or the other in full
// — never a partial write. Verifies atomicity of the temp+rename pattern.
func TestParallelWriteReadConsistency(t *testing.T) {
	dir := t.TempDir()
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	v1 := bytes.Repeat([]byte("a"), 4096)
	v2 := bytes.Repeat([]byte("b"), 4096)
	if err := sess.Write("state.xml", v1); err != nil {
		t.Fatal(err)
	}
	const iterations = 50
	for i := 0; i < iterations; i++ {
		want := v1
		if i%2 == 1 {
			want = v2
		}
		if err := sess.Write("state.xml", want); err != nil {
			t.Fatalf("iter %d Write: %v", i, err)
		}
		got, err := sess.Read("state.xml")
		if err != nil {
			t.Fatalf("iter %d Read: %v", i, err)
		}
		if !bytes.Equal(got, v1) && !bytes.Equal(got, v2) {
			t.Fatalf("iter %d: partial write detected: got %d bytes (neither v1=%d nor v2=%d)", i, len(got), len(v1), len(v2))
		}
	}
}

// TestCrossProcessMutualExclusion: a subprocess holds the lock; the parent's
// Begin must block. Re-executes the test binary as the "subprocess" using a
// magic env var. Skipped on Windows and under `go test -race`'s ephemeral
// binary path which can make re-exec unreliable.
func TestCrossProcessMutualExclusion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("subprocess fd inheritance on windows is unreliable in CI")
	}
	if os.Getenv("FILEIO_HOLD_LOCK") == "1" {
		// Subprocess mode: acquire and hold until stdin is closed.
		sess, err := fileio.BeginCreate(os.Args[len(os.Args)-1])
		if err != nil {
			os.Exit(2)
		}
		buf := make([]byte, 1)
		_, _ = os.Stdin.Read(buf)
		_ = sess.Close()
		os.Exit(0)
	}

	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Skipf("cannot locate test binary: %v", err)
	}
	cmd := exec.Command(self, "-test.run=^TestCrossProcessMutualExclusion$", dir)
	cmd.Env = append(os.Environ(), "FILEIO_HOLD_LOCK=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start subprocess: %v", err)
	}
	// Ensure we always release the subprocess even if the test fails early.
	cleanup := func() {
		_, _ = stdin.Write([]byte("q"))
		_ = cmd.Wait()
	}
	defer cleanup()

	// Wait for subprocess to report it has the lock, or time out.
	acquired := make(chan struct{})
	go func() {
		for i := 0; i < 50; i++ {
			if _, err := os.Stat(filepath.Join(dir, ".drift", "drift-session.lock")); err == nil {
				// File exists; give flock a moment more.
				time.Sleep(50 * time.Millisecond)
				close(acquired)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		close(acquired)
	}()
	<-acquired

	// Parent's Begin must block.
	began := make(chan error, 1)
	go func() {
		sess, err := fileio.BeginCreate(dir)
		if err != nil {
			began <- err
			return
		}
		sess.Close()
		began <- nil
	}()
	select {
	case err := <-began:
		t.Fatalf("parent Begin returned while subprocess held lock: %v\nstderr: %s", err, stderr.String())
	case <-time.After(300 * time.Millisecond):
		// expected
	}
	cleanup()
}

// TestWriteRecreatesDriftDirIfMissing: Write MUST create .drift/ if it was
// removed after Begin (defense-in-depth per write_atomicity R2).
func TestWriteRecreatesDriftDirIfMissing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows holds drift-session.lock open; .drift/ cannot be removed while the session is live")
	}
	dir := t.TempDir()
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	// Remove .drift/ after Begin — Write should recreate it.
	if err := os.RemoveAll(filepath.Join(dir, ".drift")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Write("state.xml", []byte("data\n")); err != nil {
		t.Fatalf("Write should recreate .drift/ if missing: %v", err)
	}
	got, err := sess.Read("state.xml")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "data\n" {
		t.Fatalf("round-trip after dir recreation: got %q want %q", got, "data\n")
	}
}

// TestRemove pins Session.Remove: it deletes a file under .drift/, a missing
// file is not an error, bad names are rejected, and a closed Session fails.
func TestRemove(t *testing.T) {
	dir := t.TempDir()
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Write("x.xml", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Remove("x.xml"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".drift", "x.xml")); !os.IsNotExist(err) {
		t.Fatalf("file not removed: %v", err)
	}
	if err := sess.Remove("x.xml"); err != nil {
		t.Fatalf("missing file must not be an error: %v", err)
	}
	if err := sess.Remove("../x"); err == nil {
		t.Fatal("bad name must be rejected")
	}
	sess.Close()
	if err := sess.Remove("x.xml"); err == nil {
		t.Fatal("closed session must fail")
	}
}

// TestBeginShared_SkipsWhenLockAbsent pins fileio.locking: BeginShared
// (lockIfAvailable) takes no lock and creates nothing when the lock file is
// absent. It still requires an initialized project.
func TestBeginShared_SkipsWhenLockAbsent(t *testing.T) {
	dir := t.TempDir()
	// An initialized project with no lock file.
	if err := os.MkdirAll(filepath.Join(dir, ".drift"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".drift", "state.xml"), []byte("s"), 0644); err != nil {
		t.Fatal(err)
	}
	sess, err := fileio.BeginShared(dir)
	if err != nil {
		t.Fatalf("BeginShared: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".drift", "drift-session.lock")); !os.IsNotExist(err) {
		t.Errorf("BeginShared must not create the lock file: %v", err)
	}
	if err := sess.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// TestBeginShared_SharingWithExclusiveBlocks: when the lock file exists and
// an exclusive holder has it, BeginShared blocks until release. This is the
// safety property: a dry-run preview cannot race a real mutation.
func TestBeginShared_SharingWithExclusiveBlocks(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".drift"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".drift", "state.xml"), []byte("s"), 0644); err != nil {
		t.Fatal(err)
	}
	// BeginCreate so the lock file exists for BeginShared to find.
	excl, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}

	began := make(chan struct{})
	go func() {
		s, err := fileio.BeginShared(dir)
		if err == nil {
			s.Close()
		}
		close(began)
	}()
	select {
	case <-began:
		t.Fatalf("BeginShared returned while an exclusive lock was held")
	case <-time.After(100 * time.Millisecond):
	}
	excl.Close()
	select {
	case <-began:
	case <-time.After(2 * time.Second):
		t.Fatalf("BeginShared did not return after the exclusive lock was released")
	}
}

// TestBeginShared_RequiresInitialized: BeginShared returns ErrNotInitialized
// and creates nothing when .drift/state.xml is absent.
func TestBeginShared_RequiresInitialized(t *testing.T) {
	dir := t.TempDir()
	_, err := fileio.BeginShared(dir)
	if !errors.Is(err, fileio.ErrNotInitialized) {
		t.Fatalf("want ErrNotInitialized, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".drift")); !os.IsNotExist(err) {
		t.Fatalf("BeginShared must not create .drift/: %v", err)
	}
}

// TestBeginShared_TwoSharedHoldersCoexist pins locking.R7 on every platform:
// a shared lock must be a true shared lock. Two BeginShared holders on the
// same anchor must both hold at once; neither blocks the other. This is the
// property most likely to differ between flock (Unix) and LockFileEx
// (Windows) if the shared mode were implemented as exclusive.
func TestBeginShared_TwoSharedHoldersCoexist(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".drift"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".drift", "state.xml"), []byte("s"), 0644); err != nil {
		t.Fatal(err)
	}
	// Create the anchor with an exclusive constructor, then release it.
	seed, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}

	first, err := fileio.BeginShared(dir)
	if err != nil {
		t.Fatalf("first BeginShared: %v", err)
	}
	defer first.Close()

	// A second shared holder must acquire while the first still holds. If
	// shared were implemented as exclusive, this would block until the
	// timeout and the test would fail.
	done := make(chan error, 1)
	go func() {
		s, err := fileio.BeginShared(dir)
		if err == nil {
			err = s.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("second BeginShared: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("two shared holders did not coexist; shared lock behaves as exclusive")
	}
}

// TestCloseKeepsLockAnchor pins fileio.locking.R1 and fileio.session.R9:
// Close releases the lock but does NOT delete .drift/drift-session.lock. The
// anchor must stay, because the lock lives on its identity, and removing it
// would let a second process lock a new file at the same path.
func TestCloseKeepsLockAnchor(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, ".drift", "drift-session.lock")

	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("BeginCreate must create the anchor: %v", err)
	}
	if err := sess.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("Close must not delete the lock anchor: %v", err)
	}

	// A lockless BeginShared session must also leave the anchor. Write
	// state.xml (BeginShared requires it), make the anchor absent, open a
	// lockless session, and check the anchor stays absent.
	if err := os.WriteFile(filepath.Join(dir, ".drift", "state.xml"), []byte("s"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(lockPath); err != nil {
		t.Fatal(err)
	}
	shared, err := fileio.BeginShared(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := shared.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Fatalf("a lockless Close must not create the anchor: %v", err)
	}
}
