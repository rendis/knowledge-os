package gitsync

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofrs/flock"
)

// Keep concurrent kos commands from checkpointing, reusing a name or sweeping
// a run while another command owns it. The OS releases the lock on process exit.
func lockSync(vault string) (*flock.Flock, error) {
	dir, err := git(vault, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "kos-sync.lock")
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, errors.New("invalid sync lock")
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	lock := flock.New(path)
	// A hung command (a stalled fetch) must not block every later one forever.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	ok, err := lock.TryLockContext(ctx, 100*time.Millisecond)
	if err != nil || !ok {
		_ = lock.Close()
		return nil, errors.New("another kos sync command is running on this vault; retry when it ends")
	}
	return lock, nil
}

func validOID(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}
