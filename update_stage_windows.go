//go:build windows

package mygo

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
)

const fileUpdateHelperName = ".mygo-update-helper.exe"
const fileUpdateHelperArg = "--mygo-apply-staged-update"
const fileUpdateRelaunchName = "relaunch"

type stagedFileUpdate struct {
	work string
	// Keep the lifetime pipe open until the operating system closes it
	// with the parent. The helper waits for EOF before replacing the app.
	lifetime io.WriteCloser
	done     chan struct{}
}

var pendingFileUpdate atomic.Pointer[stagedFileUpdate]

func startStagedFileUpdate(work, exe string) (bool, error) {
	if pendingFileUpdate.Load() != nil {
		return false, errors.New("an update is already waiting for the app to exit")
	}
	helper := filepath.Join(work, fileUpdateHelperName)
	// The current app understands the helper argument even when the
	// downloaded version is older than staged file updates.
	if err := copyUpdateExecutable(filepath.Join(work, updateBackupDir, exe), helper); err != nil {
		return false, err
	}
	args := append([]string{fileUpdateHelperArg, startDir}, os.Args[1:]...)
	cmd := exec.Command(helper, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	lifetime, err := cmd.StdinPipe()
	if err != nil {
		return false, err
	}
	if err := cmd.Start(); err != nil {
		lifetime.Close()
		return false, err
	}
	pending := &stagedFileUpdate{work: work, lifetime: lifetime, done: make(chan struct{})}
	pendingFileUpdate.Store(pending)
	go func() {
		if err := cmd.Wait(); err != nil {
			log.Printf("mygo: update helper: %v", err)
		}
		close(pending.done)
		pendingFileUpdate.CompareAndSwap(pending, nil)
	}()
	return true, nil
}

func relaunchAfterStagedFileUpdate() bool {
	pending := pendingFileUpdate.Load()
	if pending == nil {
		return false
	}
	select {
	case <-pending.done:
		return false
	default:
	}
	if err := os.WriteFile(filepath.Join(pending.work, fileUpdateRelaunchName), nil, 0o600); err != nil {
		log.Printf("mygo: requesting a restart after the update: %v", err)
		return false
	}
	return true
}

func init() {
	if len(os.Args) < 3 || os.Args[1] != fileUpdateHelperArg || filepath.Base(startExe) != fileUpdateHelperName {
		return
	}
	if err := runStagedFileUpdate(filepath.Dir(startExe), os.Args[2], os.Args[3:]); err != nil {
		log.Printf("mygo: installing staged update: %v", err)
		os.Exit(1)
	}
	os.Exit(0)
}

func runStagedFileUpdate(work, appDir string, appArgs []string) error {
	swap, err := readUpdateJournal(work, stagedUpdateJournalName)
	if err != nil {
		return err
	}
	prefix := "." + swap.Target + ".update-"
	if swap.Executable == "" || !strings.HasPrefix(filepath.Base(work), prefix) {
		return errors.New("invalid staged update location")
	}
	target := filepath.Join(filepath.Dir(work), swap.Target)
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		return err
	}
	applyErr := applyStagedFileUpdate(work, target, swap)
	if _, err := os.Stat(filepath.Join(work, fileUpdateRelaunchName)); err == nil {
		cmd := exec.Command(filepath.Join(target, swap.Executable), appArgs...)
		cmd.Dir = appDir
		if err := cmd.Start(); err != nil {
			return errors.Join(applyErr, fmt.Errorf("restarting the app: %w", err))
		}
		_ = cmd.Process.Release()
	}
	return applyErr
}

func applyStagedFileUpdate(work, target string, swap updateSwap) error {
	lock, err := lockUpdateTarget(target)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := recoverUpdateSwaps(target, false); err != nil {
		return err
	}
	if err := rename(filepath.Join(work, stagedUpdateJournalName), filepath.Join(work, updateJournalName)); err != nil {
		return err
	}
	_, err = commitUpdateSwap(work, filepath.Join(work, "app"), target, swap)
	return err
}
