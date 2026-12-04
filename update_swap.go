//go:build !js

package mygo

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const updateJournalName = "swap.json"
const stagedUpdateJournalName = "staged.json"
const updateBackupDir = "backup"
const updateLockName = ".mygo-update.lock"

var errUpdateInProgress = errors.New("another update is being installed")

type updateSwap struct {
	Target     string
	Executable string
	Entries    []updateReplacement
}

type updateReplacement struct {
	Name   string
	HadOld bool
}

// swapFiles keeps a recovery record before the first change. The
// executable is replaced in one operation after all other entries, so
// either version can still start if the installing process stops.
func swapFiles(work, dir, target, exe string) (keep bool, err error) {
	lock, err := lockUpdateTarget(target)
	if err != nil {
		return false, err
	}
	defer lock.Close()
	if err := recoverUpdateSwaps(target, false); err != nil {
		return false, err
	}
	swap, err := prepareUpdateSwap(work, dir, target, exe)
	if err != nil {
		return false, err
	}
	if exe != "" && runtime.GOOS == "windows" {
		if err := writeUpdateJournal(work, stagedUpdateJournalName, swap); err != nil {
			return false, err
		}
		return startStagedFileUpdate(work, exe)
	}
	if err := writeUpdateJournal(work, updateJournalName, swap); err != nil {
		return false, err
	}
	return commitUpdateSwap(work, dir, target, swap)
}

func commitUpdateSwap(work, dir, target string, swap updateSwap) (bool, error) {
	if err := swap.apply(work, dir, target); err != nil {
		if recoveryErr := swap.undo(work, dir, target); recoveryErr != nil {
			return true, errors.Join(err, fmt.Errorf("restoring the previous app: %w", recoveryErr))
		}
		return false, err
	}
	// Keep the backups until the replacement starts. A caller updating a
	// directory other than the running app can clear them at once.
	return swap.Executable != "", nil
}

func lockUpdateTarget(target string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(target, updateLockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("%w: %w", errUpdateInProgress, err)
	}
	return f, nil
}

func prepareUpdateSwap(work, dir, target, exe string) (updateSwap, error) {
	swap := updateSwap{Target: filepath.Base(target), Executable: exe}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return swap, err
	}
	if len(entries) == 0 {
		return swap, errors.New("the update is empty")
	}
	backup := filepath.Join(work, updateBackupDir)
	if err := os.Mkdir(backup, 0o700); err != nil {
		return swap, err
	}
	foundExecutable := exe == ""
	for _, incoming := range entries {
		name := incoming.Name()
		if !validUpdateEntry(name) {
			return swap, fmt.Errorf("invalid update entry %q", name)
		}
		dst := filepath.Join(target, name)
		if exe != "" && (name == exe || runtime.GOOS == "windows" && strings.EqualFold(name, exe)) {
			info, err := incoming.Info()
			if err != nil {
				return swap, err
			}
			if !info.Mode().IsRegular() {
				return swap, fmt.Errorf("unexpected update executable %q", name)
			}
			if err := keepUpdateExecutable(dst, filepath.Join(backup, exe)); err != nil {
				return swap, err
			}
			foundExecutable = true
			continue
		}
		_, err := os.Lstat(dst)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return swap, err
		}
		swap.Entries = append(swap.Entries, updateReplacement{Name: name, HadOld: err == nil})
	}
	if !foundExecutable {
		return swap, fmt.Errorf("the update has no %s executable", exe)
	}
	return swap, nil
}

func validUpdateEntry(name string) bool {
	return filepath.IsLocal(name) && filepath.Base(name) == name &&
		!strings.EqualFold(name, updateLockName)
}

func keepUpdateExecutable(path, backup string) error {
	if err := os.Link(path, backup); err == nil {
		return nil
	}
	return copyUpdateExecutable(path, backup)
}

func copyUpdateExecutable(path, backup string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(backup, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, writeErr := io.Copy(out, in)
	if writeErr == nil {
		writeErr = out.Sync()
	}
	return errors.Join(writeErr, out.Close())
}

func writeUpdateJournal(work, name string, swap updateSwap) error {
	temp := filepath.Join(work, "swap.tmp")
	f, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	writeErr := json.MarshalWrite(f, swap)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return rename(temp, filepath.Join(work, name))
}

func (swap updateSwap) apply(work, dir, target string) error {
	for _, entry := range swap.Entries {
		dst := filepath.Join(target, entry.Name)
		if entry.HadOld {
			if err := rename(dst, filepath.Join(work, updateBackupDir, entry.Name)); err != nil {
				return err
			}
		}
		if err := rename(filepath.Join(dir, entry.Name), dst); err != nil {
			return err
		}
	}
	if name := swap.Executable; name != "" {
		return rename(filepath.Join(dir, name), filepath.Join(target, name))
	}
	return nil
}

// undo can be restarted. An old file already restored no longer has a
// backup, and a new file moved into place no longer has a staged copy.
func (swap updateSwap) undo(work, dir, target string) error {
	var result error
	for i := len(swap.Entries) - 1; i >= 0; i-- {
		entry := swap.Entries[i]
		dst := filepath.Join(target, entry.Name)
		backup := filepath.Join(work, updateBackupDir, entry.Name)
		if entry.HadOld {
			if _, err := os.Lstat(backup); err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					result = errors.Join(result, err)
				}
				continue
			}
		} else if _, err := os.Lstat(filepath.Join(dir, entry.Name)); !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				result = errors.Join(result, err)
			}
			continue
		}
		if err := os.RemoveAll(dst); err != nil {
			result = errors.Join(result, err)
			continue
		}
		if entry.HadOld {
			result = errors.Join(result, rename(backup, dst))
		}
	}
	return result
}

func findUpdateSwaps(target string) ([]string, error) {
	return findUpdateWorkspaces(target, updateJournalName)
}

func findUpdateWorkspaces(target, journal string) ([]string, error) {
	parent := filepath.Dir(target)
	dirs, err := os.ReadDir(parent)
	if err != nil {
		return nil, err
	}
	prefix := "." + filepath.Base(target) + ".update-"
	var workspaces []string
	for _, dir := range dirs {
		if !dir.IsDir() || !strings.HasPrefix(dir.Name(), prefix) {
			continue
		}
		work := filepath.Join(parent, dir.Name())
		if _, err := os.Stat(filepath.Join(work, journal)); err == nil {
			workspaces = append(workspaces, work)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	return workspaces, nil
}

// recoverUpdateSwaps runs with the target locked. The staged executable
// disappears only when the final replacement commits the update.
func recoverUpdateSwaps(target string, discardCommitted bool) error {
	workspaces, err := findUpdateSwaps(target)
	if err != nil {
		return err
	}
	for _, work := range workspaces {
		if err := recoverUpdateSwap(work, target, discardCommitted); err != nil {
			return err
		}
	}
	return nil
}

func readUpdateJournal(work, name string) (updateSwap, error) {
	var swap updateSwap
	data, err := os.ReadFile(filepath.Join(work, name))
	if err != nil {
		return swap, err
	}
	if err := json.Unmarshal(data, &swap); err != nil {
		return swap, err
	}
	if !validUpdateEntry(swap.Target) || swap.Executable != "" && !validUpdateEntry(swap.Executable) {
		return swap, errors.New("invalid target in update recovery record")
	}
	for _, entry := range swap.Entries {
		if !validUpdateEntry(entry.Name) {
			return swap, errors.New("invalid file in update recovery record")
		}
	}
	return swap, nil
}

func recoverUpdateSwap(work, target string, discardCommitted bool) error {
	swap, err := readUpdateJournal(work, updateJournalName)
	if err != nil {
		return err
	}
	if swap.Target != filepath.Base(target) {
		return errors.New("update recovery record is for another app")
	}
	dir := filepath.Join(work, "app")
	if swap.Executable != "" {
		_, err := os.Lstat(filepath.Join(dir, swap.Executable))
		if errors.Is(err, os.ErrNotExist) {
			if !discardCommitted {
				return nil
			}
			return retryInUse(func() error { return os.RemoveAll(work) })
		}
		if err != nil {
			return err
		}
	}
	if err := swap.undo(work, dir, target); err != nil {
		return err
	}
	return retryInUse(func() error { return os.RemoveAll(work) })
}

// recoverAppUpdates restores interrupted swaps before the backend opens
// resources. Its cleanup only covers backups seen at this startup.
func recoverAppUpdates() (func() error, error) {
	if runtime.GOOS == "darwin" || startExe == "" {
		return nil, nil
	}
	target, err := installTarget()
	if err != nil {
		return nil, nil
	}
	if _, err := os.Stat(filepath.Join(target, updateLockName)); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	workspaces, err := findUpdateSwaps(target)
	if err != nil {
		return nil, err
	}
	var staged []string
	if runtime.GOOS == "windows" {
		staged, err = findUpdateWorkspaces(target, stagedUpdateJournalName)
		if err != nil {
			return nil, err
		}
	}
	if len(workspaces) == 0 && len(staged) == 0 {
		return nil, nil
	}
	lock, err := lockUpdateTarget(target)
	for i := 1; errors.Is(err, errUpdateInProgress) && i <= 9; i++ {
		time.Sleep(time.Duration(i) * 100 * time.Millisecond)
		lock, err = lockUpdateTarget(target)
	}
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err := recoverUpdateSwaps(target, false); err != nil {
		return nil, err
	}
	// An app reopened before the helper got the lock is already running
	// the old executable. Keep it usable by cancelling that pending swap.
	// If the helper finished first, its promoted journal is left in place.
	var cancelled []string
	for _, work := range staged {
		if err := os.Remove(filepath.Join(work, stagedUpdateJournalName)); err == nil {
			cancelled = append(cancelled, work)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	workspaces, err = findUpdateSwaps(target)
	if err != nil {
		return nil, err
	}
	return func() error {
		lock, err := lockUpdateTarget(target)
		if err != nil {
			return err
		}
		defer lock.Close()
		for _, work := range workspaces {
			if err := recoverUpdateSwap(work, target, true); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		for _, work := range cancelled {
			if err := retryInUse(func() error { return os.RemoveAll(work) }); err != nil {
				return err
			}
		}
		return nil
	}, nil
}
