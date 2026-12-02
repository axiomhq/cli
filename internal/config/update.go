package config

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
	"github.com/pelletier/go-toml"
)

// Update applies a change to the current stored config under a shared lock.
// The callback must not prompt or make network requests.
func Update(ctx context.Context, filename string, change func(*toml.Tree) error) error {
	return updateFile(ctx, filename, func(current []byte) ([]byte, error) {
		tree, err := toml.LoadBytes(current)
		if err != nil {
			return nil, err
		}
		if err := change(tree); err != nil {
			return nil, err
		}
		return tree.Marshal()
	})
}

// Replace saves an editor result only if the stored config has not changed.
func Replace(ctx context.Context, filename string, original, edited []byte) error {
	return updateFile(ctx, filename, func(current []byte) ([]byte, error) {
		if !bytes.Equal(current, original) {
			return nil, fmt.Errorf("configuration changed while editing; reopen the editor and reapply your changes")
		}
		return edited, nil
	})
}

func updateFile(ctx context.Context, filename string, change func([]byte) ([]byte, error)) error {
	// Resolve the target so symlink and direct-path writers share the same lock.
	if _, err := os.Lstat(filename); err == nil {
		filename, err = filepath.EvalSymlinks(filename)
		if err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	// Renaming the config changes its inode; keep a stable sidecar lock file.
	lock := flock.New(filename + ".lock")
	defer lock.Close()
	if _, err := lock.TryLockContext(ctx, 100*time.Millisecond); err != nil {
		return err
	}
	current, err := os.ReadFile(filename)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	data, err := change(current)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(filename), ".axiom-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filename)
}
