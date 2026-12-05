# fileio

## locking

Overview: Locking is the domain whose invariants make concurrent Drift processes safe. It is expressed in code by the session spec (the locked transaction that owns the descriptor) and the platform_syscalls spec (the mechanism), and it is documented here so the rules outlive any one caller. The lock is an advisory lock, held on an open handle to the file .drift/drift-session.lock.

The invariants below are stated once, for every supported platform (Linux, macOS, and Windows; see [principles.platform_neutral_specs](../../principles.drift.md#platform_neutral_specs) and ci.test_matrix for the test matrix and scripts/release.sh for the build targets). Where a rule names an operating-system mechanism, it does so only to say that the mechanism maps onto the same invariant on every platform. A platform that cannot satisfy one of these invariants is not supported and MUST be treated as a defect, not a variation.

Defined terms:
  lock anchor — the file .drift/drift-session.lock. It exists only so that one stable file (with one stable identity) can hold the advisory lock; it is not state. Its presence is not "locked" and its absence is not "unlocked".
  lockIfAvailable — the acquisition policy of BeginShared: take a shared lock when the lock anchor exists, and take no lock and create nothing when it does not.
  stable identity — the property that the lock anchor keeps referring to one open file for the life of the lock. On Unix this is the file's inode; on Windows it is the file that the handle refers to (locked by byte range). The invariant is the same; only the identity mechanism differs.

Requirements:
  R1. The lock is keyed on the stable identity of drift-session.lock, not on its path string. The anchor MUST NOT be unlinked (nor renamed nor replaced) while a lock on it is held, and neither Close nor any command MUST delete it. If the path were removed and recreated, a second process could lock a new file at the same path and both processes would hold "the" lock. This holds on every platform: the identity mechanism differs (inode on Unix, open-file byte range on Windows), but replacing the file defeats the lock in the same way everywhere.
  R2. Concurrent separate processes that open the same anchor MUST serialize. This holds because a lock is taken by opening the file and locking the open handle, and all Drift processes open the same path.
  R3. A shared lock MUST exclude an exclusive holder, and an exclusive lock MUST exclude every other holder. Many shared holders MAY hold it at once. Shared is safe for a read-only preview because it blocks a writer, and shared holders do not write. The mechanism per platform:
    Unix (Linux, macOS, the BSDs) — flock(2) with LOCK_SH and LOCK_EX on the open file description.
    Windows — LockFileEx with the LOCKFILE_EXCLUSIVE_LOCK flag clear (shared) or set (exclusive), over a 1-byte range at offset 0. Shared and exclusive ranges on the same file exclude one another exactly as on Unix.
  R4. Scope is per anchor, advisory, and cross-process. The lock is NOT global and NOT path-keyed: two checkouts, worktrees, or mounts of the same repository have different lock files and do not serialize. A process that never calls the lock is not stopped. This is the same on every platform; the platforms differ only in the syscall.
  R5. Acquisition MUST be atomic: two processes that ask at the same instant MUST NOT both succeed. Atomic acquisition alone is not mutual exclusion — the stable identity MUST also stay stable (R1).
  R6. Release MUST happen by Close or by process exit; there MUST be no staleness policy and no cleanup step. The anchor file MUST be left in place. This is the same on every platform; on Unix the kernel releases all locks when the last descriptor closes, and on Windows the lock is released when the handle closes or the process exits.
  R7. A shared lock MUST work in every mode Drift uses. In particular it MUST be a true shared lock, not an exclusive lock in disguise: two BeginShared holders on the same anchor MUST both proceed at the same time on every platform.

See also: fileio.session, fileio.platform_syscalls, principles.no_read_side_effects, ci.test_matrix.

## session

Overview: Session is the sole gateway for reads and writes to files under .drift/. A Session holds an advisory lock acquired at construction and released at Close: exclusive for Begin and BeginCreate, shared for BeginShared, and none when BeginShared finds no lock anchor. The Session abstraction structurally enforces "all .drift/ I/O through one locked handle" on every platform.

Defined terms:
  Session — see [glossary.session](../../glossary.drift.md#session)
  Begin   — the constructor function for state commands; REQUIRES an initialized project (state.xml present), acquires the EXCLUSIVE lock, returns a *Session. Returns ErrNotInitialized and touches nothing when the project is not initialized. NEVER creates .drift/.
  BeginCreate — the constructor for the init path ONLY: same exclusive lock as Begin, but creates .drift/ and drift-session.lock if missing. `drift init` is the sole permitted caller.
  BeginShared — the lockIfAvailable constructor for a read-only preview: acquires a SHARED lock when drift-session.lock exists, and returns a lockless Session (lockFile is nil; Close is a no-op) when it does not. It NEVER creates .drift/ or the lock anchor. REQUIRES an initialized project, like Begin.
  lockMode — the internal value that carries an acquisition policy (create, shared). The public constructors are thin wrappers, so modes are data, not constructor names.
  Close   — the release function; idempotent
  Caller  — the function that invokes Begin or BeginCreate and is responsible for calling Close

Requirements:
  R1. Begin(dir) MUST acquire an exclusive advisory lock on .drift/drift-session.lock before returning. The lock file MUST be created if it does not exist (drift-session.lock is a gitignored runtime artifact inside an already-initialized .drift/). Begin MUST NOT create .drift/ itself: if .drift/state.xml does not exist, Begin MUST return ErrNotInitialized without touching the filesystem. BeginCreate MAY create .drift/ (os.MkdirAll) and the lock file; only the init command path may call it. BeginShared MUST NOT create .drift/ or the lock file: it takes a shared lock when the file exists and returns a lockless Session when it does not (see [locking](#locking)).
  R2. Begin MUST block until the lock is acquired. There MUST be no implicit timeout; callers needing bounded wait MUST wrap in a context-with-deadline at the call site.
  R3. The lock MUST be released when (a) Close is called, OR (b) the process exits (crash or normal termination).
  R4. Concurrent Begin calls from distinct processes MUST serialize. The implementation MUST NOT silently corrupt state under concurrent invocation.
  R5. Concurrent Begin calls within the same process MUST block on each other. The implementation MUST NOT attempt reentrancy across separate file descriptors of the same lock file.
  R6. Close MUST be idempotent: a second call MUST NOT return an error and MUST NOT release a lock not held by this Session.
  R7. There MUST be no public Lock() method on Session or any other type in package fileio. Lock acquisition is exclusively via Begin. This enforces "all I/O through Session" at the API surface.
  R8. Read and Write operations invoked after Close MUST return an error.
  R9. The lock anchor MUST NOT be unlinked while held, and Close MUST NOT delete it. Close releases the lock and closes the descriptor only. See [locking](#locking).R1. This rule is the same on every platform.

Platform behavior (the invariants above hold on every row; the mechanism differs):
  Unix (Linux, macOS, the BSDs): exclusive via unix.Flock(fd, unix.LOCK_EX); shared via unix.Flock(fd, unix.LOCK_SH); released via unix.Flock(fd, unix.LOCK_UN). The lock is on the open file description.
  Windows: exclusive via windows.LockFileEx with LOCKFILE_EXCLUSIVE_LOCK (0x2); shared via windows.LockFileEx with the flag clear. Both lock a 1-byte range at offset 0; release via windows.UnlockFileEx over the same range. The lock is on the file handle.
  Every row MUST satisfy locking.R1–R7: one stable anchor, cross-process serialization, shared excludes exclusive, atomic acquisition, release by close or exit, and a true shared mode.

See also: fileio.read, fileio.write_atomicity, glossary.session, pinstore.load, pinstore.save, principles.no_read_side_effects.

## read

Overview: Session.Read returns the bytes of a file under .drift/.

Defined terms:
  name — the relative path of the file within .drift/ (e.g. "state.xml", "baselines.bin"). MUST be a direct child of .drift/, not a nested subpath.

Requirements:
  R1. Read MUST NOT take a lock per-call; it MUST rely on the lock held since Begin (see fileio.session.R1).
  R2. Read MUST return an error for which os.IsNotExist reports true when the file is absent. Callers use this to distinguish "fresh project" from "corrupt state" (see pinstore.not_found).
  R3. Read MUST reject the following name inputs with a descriptive error: empty string, ".", "..", any name containing a path separator (os.PathSeparator or '/'), any absolute path.
  R4. Read invoked on a closed Session MUST return an error (see fileio.session.R8).

See also: fileio.session, fileio.write_atomicity.

## write_atomicity

Overview: Session.Write atomically writes a file under .drift/ via temp-file plus rename. The atomicity property guarantees that a crash at any point leaves either the prior content or the new content at the target path — never a partial write.

Defined terms:
  atomic   — a write is atomic if a crash at any point leaves either the prior content or the new content at the target path, never a partial write
  temp file — the staging file named &lt;target&gt;.tmp in the same directory as the target, written before the rename

Requirements:
  R1. Write MUST NOT take a lock per-call; it MUST rely on the lock held since Begin (see fileio.session.R1).
  R2. Write MUST create .drift/ if it does not exist (via os.MkdirAll on the directory before writing the temp file).
  R3. Write MUST stage the new content at &lt;target&gt;.tmp in the same directory as the target, then invoke os.Rename to atomically replace the target.
  R4. The temp file MUST live in the same directory as the target. Write MUST NOT cross filesystem boundaries (POSIX rename is only atomic within a filesystem).
  R5. If rename fails, Write MUST attempt to remove the temp file (best-effort, errors suppressed) and MUST return the rename error to the caller.
  R6. Write MUST reject names with the same restrictions as Read (see fileio.read.R3).
  R7. Write invoked on a closed Session MUST return an error (see fileio.session.R8).
  R8. Write MUST overwrite any existing file at the target path. There is no append mode.

See also: fileio.session, fileio.read.

## remove

Session.Remove(name) deletes .drift/&lt;name&gt;. A missing file is not an error, so the call is idempotent. Remove MUST NOT take a lock per-call; it relies on the lock held since Begin (see [session](#session)). It MUST reject names with the same restrictions as Read, and it MUST return an error on a closed Session.

## platform_syscalls

Overview: The platform-specific lock acquisition and release functions translate the cross-platform Session contract (fileio.session) into the actual syscall API of the host operating system. Exactly one of fileio_unix.go or fileio_windows.go is compiled into any given build, selected by Go's build-tag mechanism.

Defined terms:
  lockFileExclusive(f *os.File) — internal helper that takes an exclusive lock on the given open file; blocks until acquired. Unix: flock LOCK_EX. Windows: LockFileEx with LOCKFILE_EXCLUSIVE_LOCK.
  lockFileShared(f *os.File)    — internal helper that takes a shared (read) lock on the given open file; blocks until acquired; many shared holders may coexist. Unix: flock LOCK_SH. Windows: LockFileEx with the exclusive flag clear.
  unlockFile(f *os.File)        — internal helper that releases the lock AND closes the handle. The release MUST match the mode and range that were taken, on every platform.

Requirements:
  R1. fileio_unix.go MUST be compiled only when GOOS != windows. fileio_windows.go MUST be compiled only when GOOS == windows. The two files MUST never both compile into the same binary.
  R2. lockFileExclusive MUST block until the lock is acquired; it MUST NOT return early with a timeout or "would block" error.
  R3. On Unix, lockFileExclusive MUST call unix.Flock(fd, unix.LOCK_EX). The lock is associated with the open file description; closing any duplicated fd releases the lock.
  R4. On Windows, lockFileExclusive MUST call windows.LockFileEx with the LOCKFILE_EXCLUSIVE_LOCK flag (0x2), and lockFileShared MUST call it with the flag clear. Both MUST lock the same range (at least 1 byte at offset 0), and unlockFile MUST call windows.UnlockFileEx over that same range so a shared lock is released as cleanly as an exclusive one.
  R5. unlockFile MUST release the lock (flock LOCK_UN on Unix; UnlockFileEx on Windows) AND close the file descriptor.
  R6. unlockFile MUST release the lock before closing the fd; if release fails, the fd MUST still be closed to avoid leaking descriptors.
  R7. On Unix, lockFileShared MUST call unix.Flock(fd, unix.LOCK_SH) and lockFileExclusive MUST call unix.Flock(fd, unix.LOCK_EX). A shared lock MUST exclude an exclusive holder and MUST coexist with other shared holders. This is the Unix mechanism behind [locking](#locking).R3, and it MUST give the same observable behavior as the Windows mechanism in R4.

See also: fileio.session.

## name_validation

validName(name) is the path-safety check that gates both Session.Read and Session.Write. It rejects the empty string, the literal "." and ".." names, and any name containing a path separator (either os.PathSeparator OR '/' — the explicit '/' check makes the function behave identically on Windows and Unix so a Unix-authored state file with a Windows-illegal name is still rejected). The check guarantees that Read and Write only ever touch direct children of .drift/ — a name like "../state.xml" or "subdir/state.xml" is refused, preventing path traversal and ensuring every .drift/ I/O stays inside the locked directory. validName runs AFTER checkOpen (a closed Session rejects all calls) and BEFORE the os call. The error messages are descriptive (name the offending input) so callers can surface them without translation. See fileio.read.R3, fileio.write_atomicity.R6.
