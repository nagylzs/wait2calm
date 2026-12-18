// Package gap keeps a minimum time between two wait2calm instances that let their caller go on the same host.
//
// The instances share a file. Whoever holds the exclusive lock of the file is the only one that measures, and
// before it exits it writes the time into the file. The next one waits until the gap has passed since that time,
// so it measures when the load of the program the previous one started is already there.
package gap

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// FileName is the name of the default gap file
const FileName = "wait2calm.gap"

// DefaultPaths are the gap files tried when none is given, in this order: in /run/lock (emptied at boot; on
// Debian and Ubuntu every user can write it, elsewhere only root), then in the temporary directory
func DefaultPaths() []string {
	return []string{filepath.Join("/run/lock", FileName), filepath.Join(os.TempDir(), FileName)}
}

// OpenDefault opens the first of the default gap files that can be opened, and returns its path too. Users who
// cannot write /run/lock end up with the file in the temporary directory, so they only keep the gap between
// each other, not with root.
func OpenDefault() (*Gap, string, error) {
	var firstErr error
	for _, path := range DefaultPaths() {
		g, err := Open(path)
		if err == nil {
			return g, path, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return nil, "", firstErr
}

// Gap is an open gap file
type Gap struct {
	file   *os.File
	locked bool
}

// Open opens the gap file, and creates it when it does not exist
func Open(path string) (*Gap, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0666)
	if err != nil {
		return nil, err
	}
	// Other users must be able to lock and write it too, whatever the umask is. It fails when the file is
	// somebody else's, and then it is their file mode that counts.
	_ = file.Chmod(0666)
	return &Gap{file: file}, nil
}

// TryLock takes the exclusive lock of the file if nobody holds it. It does not wait: false means that somebody
// else holds it.
func (g *Gap) TryLock() (bool, error) {
	err := syscall.Flock(int(g.file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		g.locked = true
		return true, nil
	}
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR) {
		return false, nil
	}
	return false, err
}

// Last returns the time written by the previous instance, or the zero time when there is none (a new or an
// unreadable file)
func (g *Gap) Last() time.Time {
	buf := make([]byte, 128)
	n, err := g.file.ReadAt(buf, 0)
	if n == 0 && err != nil {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(buf[:n])))
	if err != nil {
		return time.Time{}
	}
	return t
}

// Remaining tells how long to wait at now, so that minGap passes since the time in the file. A time in the
// future (the clock was set back) does not count: nobody should wait for a clock.
func (g *Gap) Remaining(now time.Time, minGap time.Duration) time.Duration {
	last := g.Last()
	if last.IsZero() || last.After(now) {
		return 0
	}
	if remaining := last.Add(minGap).Sub(now); remaining > 0 {
		return remaining
	}
	return 0
}

// Mark writes the time into the file: the next instance counts the gap from this
func (g *Gap) Mark(t time.Time) error {
	if err := g.file.Truncate(0); err != nil {
		return err
	}
	_, err := g.file.WriteAt([]byte(t.Format(time.RFC3339Nano)+"\n"), 0)
	return err
}

// Close releases the lock and closes the file
func (g *Gap) Close() error {
	if g.locked {
		_ = syscall.Flock(int(g.file.Fd()), syscall.LOCK_UN)
		g.locked = false
	}
	return g.file.Close()
}
