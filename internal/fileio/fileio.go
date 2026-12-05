package fileio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Session is the sole gateway for reads and writes to files under .drift/.
// Construction via Begin acquires an exclusive advisory lock on
// .drift/drift-session.lock; the lock is held until Close. All Read/Write calls
// during a transaction must route through the same Session. Close releases
// the lock and is safe to call multiple times.
type Session struct {
	dir      string // project root (parent of .drift/)
	driftDir string // absolute path to .drift/
	lockFile *os.File
	mu       sync.Mutex
	closed   bool
}

// driftSubdir is the name of the drift state directory inside a project.
const driftSubdir = ".drift"

// lockFileName is the name of the lock file inside .drift/.
const lockFileName = "drift-session.lock"

// stateFileName is the state file whose presence marks an initialized project.
const stateFileName = "state.xml"

// d~start(+fbeg, :fileio.session)

// ErrNotInitialized is returned by Begin when the project has no
// .drift/state.xml. Callers surface it as a "run 'drift init' first" error.
// It distinguishes "not a drift project here" from I/O failure.
var ErrNotInitialized = errors.New("fileio: project not initialized (.drift/state.xml not found)")

// Begin acquires an exclusive advisory lock on .drift/drift-session.lock and returns
// a Session through which all .drift/ I/O during the transaction must route.
// Begin NEVER creates .drift/ — only init (via BeginCreate) and Session.Write
// do. If .drift/state.xml does not exist, Begin returns ErrNotInitialized and
// touches nothing. Blocks until the lock is acquired. The lock is
// auto-released when the Session is Closed or the process exits.
//
// Concurrent Begin calls from different processes serialize. Within the same
// process, concurrent Begin calls block on each other (flock is not reentrant
// across separate file descriptors of the same file).
func Begin(dir string) (*Session, error) {
	return beginWithMode(dir, lockExclusive)
}

// BeginCreate acquires the same exclusive advisory lock as Begin, but creates
// .drift/ and .drift/drift-session.lock if they do not exist. Only the init command
// path may call it: it exists so `drift init` can lock a project it is about
// to create. Every other caller MUST use Begin and handle ErrNotInitialized.
func BeginCreate(dir string) (*Session, error) {
	return beginWithMode(dir, lockCreate)
}

// BeginShared acquires a shared (read) advisory lock on an existing
// .drift/drift-session.lock and returns a Session, or returns a lockless
// Session when the lock file is absent. It is the lockIfAvailable
// constructor: a shared holder excludes an exclusive writer, so a read-only
// preview (a --dry-run writer) cannot race a real mutation, while two shared
// holders may run at once. BeginShared NEVER creates .drift/ or the lock
// file: if the lock file is absent it takes no lock and creates nothing, so
// its presence is a precondition, not a side effect. If .drift/state.xml
// does not exist, BeginShared returns ErrNotInitialized and touches nothing.
// See fileio.locking.
func BeginShared(dir string) (*Session, error) {
	return beginWithMode(dir, lockShared)
}

// lockMode is the data form of an acquisition policy. It keeps the growing
// set of lock modes out of the constructor names (see fileio.locking).
type lockMode struct {
	create bool // may create .drift/ and the lock file when absent
	shared bool // shared (read) lock instead of exclusive
}

var (
	lockExclusive = lockMode{}                 // Begin
	lockCreate    = lockMode{create: true}     // BeginCreate
	lockShared    = lockMode{shared: true}     // BeginShared
)

// beginWithMode is the single acquisition path. It opens the lock file, takes
// the mode's lock, and returns a Session that owns the locked descriptor. A
// shared mode without a create flag (lockIfAvailable) that finds no lock file
// returns a lockless Session: Close is then a no-op and nothing was created.
// The project must be initialized when create is false; beginWithMode never
// creates .drift/ for those modes.
func beginWithMode(dir string, mode lockMode) (*Session, error) {
	driftDir := filepath.Join(dir, driftSubdir)
	statePath := filepath.Join(driftDir, stateFileName)
	if !mode.create {
		if _, err := os.Stat(statePath); err != nil {
			if os.IsNotExist(err) {
				return nil, ErrNotInitialized
			}
			return nil, fmt.Errorf("fileio: stat %s: %w", statePath, err)
		}
	}
	if mode.create {
		if err := os.MkdirAll(driftDir, 0755); err != nil {
			return nil, fmt.Errorf("fileio: create %s: %w", driftDir, err)
		}
	}
	lockPath := filepath.Join(driftDir, lockFileName)
	flags := os.O_RDWR
	if mode.create {
		flags |= os.O_CREATE
	}
	f, err := os.OpenFile(lockPath, flags, 0644)
	if os.IsNotExist(err) && mode.shared && !mode.create {
		// lockIfAvailable: no lock file, so no lock to take and nothing to
		// create. The Session is lockless.
		return &Session{dir: dir, driftDir: driftDir}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("fileio: open lock %s: %w", lockPath, err)
	}
	var lockErr error
	if mode.shared {
		lockErr = lockFileShared(f)
	} else {
		lockErr = lockFileExclusive(f)
	}
	if lockErr != nil {
		f.Close()
		return nil, fmt.Errorf("fileio: acquire lock %s: %w", lockPath, lockErr)
	}
	return &Session{
		dir:      dir,
		driftDir: driftDir,
		lockFile: f,
	}, nil
}

// Close releases the lock and closes the lock file descriptor. It is safe to
// call multiple times; subsequent calls are no-ops.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if s.lockFile == nil {
		return nil
	}
	return unlockFile(s.lockFile)
}

// d~end(+fbeg)

// d~start(+fread, :fileio.read)

// Read returns the bytes of .drift/<name>. A missing file returns an error
// for which os.IsNotExist reports true. Read relies on the lock held since
// Begin; it does not take the lock per-call.
func (s *Session) Read(name string) ([]byte, error) {
	if err := s.checkOpen(); err != nil {
		return nil, err
	}
	if err := validName(name); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(s.driftDir, name))
	if err != nil {
		return nil, err
	}
	return data, nil
}

// d~end(+fread)

// d~start(+fwrite, :fileio.write_atomicity)

// Write atomically writes .drift/<name> by writing to a temp file in the same
// directory (so os.Rename never crosses a filesystem boundary) and then
// renaming it over the target. A crash at any point leaves either the old
// content or the new content at the target — never a partial write. Write
// relies on the lock held since Begin; it does not take the lock per-call.
func (s *Session) Write(name string, data []byte) error {
	if err := s.checkOpen(); err != nil {
		return err
	}
	if err := validName(name); err != nil {
		return err
	}
	target := filepath.Join(s.driftDir, name)
	if err := os.MkdirAll(s.driftDir, 0755); err != nil {
		return fmt.Errorf("fileio: create %s: %w", s.driftDir, err)
	}
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return fmt.Errorf("fileio: write temp %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, target); err != nil {
		// Best-effort cleanup of orphan temp file; caller may still see it.
		_ = os.Remove(tmp)
		return fmt.Errorf("fileio: rename %s -> %s: %w", tmp, target, err)
	}
	return nil
}

// d~end(+fwrite)

// d~start(+fremove, :fileio.remove)
// Remove deletes .drift/<name>. A missing file is not an error. Remove
// relies on the lock held since Begin and rejects the same names as Read.
func (s *Session) Remove(name string) error {
	if err := s.checkOpen(); err != nil {
		return err
	}
	if err := validName(name); err != nil {
		return err
	}
	err := os.Remove(filepath.Join(s.driftDir, name))
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("fileio: remove %s: %w", name, err)
	}
	return nil
}

// d~end(+fremove)

// checkOpen returns an error if the Session has been Closed.
func (s *Session) checkOpen() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("fileio: Session already Closed")
	}
	return nil
}

// d~start(+fname, :fileio.name_validation)
// validName rejects empty names, absolute paths, and names containing a path
// separator — Session only reads/writes direct children of .drift/.
func validName(name string) error {
	if name == "" {
		return errors.New("fileio: empty name")
	}
	if name == "." || name == ".." {
		return errors.New("fileio: invalid name " + name)
	}
	for i := 0; i < len(name); i++ {
		if name[i] == os.PathSeparator || name[i] == '/' {
			return errors.New("fileio: name must not contain a path separator: " + name)
		}
	}
	return nil
}
// d~end(+fname)
