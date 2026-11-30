// Package safewrite replaces user config files atomically, keeping a
// timestamped backup of the previous contents.
package safewrite

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ReplaceWithBackup backs up the file at path to
// <path>.hodor-backup-<timestamp> and atomically replaces it with data
// (temp file in the same directory + rename, mode 0600). Symlinks are
// followed so a symlinked config keeps pointing at the updated file. It
// returns the backup path ("" when the file did not exist).
func ReplaceWithBackup(path string, data []byte) (string, error) {
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}

	var backup string
	if orig, err := os.ReadFile(target); err == nil {
		backup = fmt.Sprintf("%s.hodor-backup-%s", path, time.Now().Format("20060102T150405"))
		if err := os.WriteFile(backup, orig, 0o600); err != nil {
			return "", fmt.Errorf("writing backup %s: %w", backup, err)
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("reading %s: %w", target, err)
	}

	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return backup, err
	}
	tmp, err := os.CreateTemp(dir, ".hodor-config-*")
	if err != nil {
		return backup, fmt.Errorf("creating temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return backup, err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return backup, fmt.Errorf("writing temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return backup, err
	}
	if err := tmp.Close(); err != nil {
		return backup, err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return backup, fmt.Errorf("replacing %s: %w", target, err)
	}
	return backup, nil
}
