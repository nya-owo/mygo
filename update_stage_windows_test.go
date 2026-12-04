//go:build windows

package mygo

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// The Windows helper waits for a real executing image to close, then
// replaces that image and its resources together.
func TestStagedUpdateWaitsForWindowsExecutable(t *testing.T) {
	const workEnvironment = "MYGO_TEST_WINDOW_UPDATE_STAGE"
	if work := os.Getenv(workEnvironment); work != "" {
		exe := installedUpdateExecutable()
		keep, err := swapFiles(work, filepath.Join(work, "app"), filepath.Dir(exe), filepath.Base(exe))
		if err != nil || !keep {
			t.Fatalf("staging: %v, %v", keep, err)
		}
		fmt.Fprintln(os.Stdout, "staged")
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	target, work, stage := updateSwapFixture(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(target, "app.exe")
	if err := os.WriteFile(oldPath, image, 0o700); err != nil {
		t.Fatal(err)
	}
	// Only the running image can act as the updater. The staged image is
	// intentionally unsuitable as a helper, as an older version would be.
	const newExecutable = "replacement"
	if err := os.WriteFile(filepath.Join(stage, "app.exe"), []byte(newExecutable), 0o700); err != nil {
		t.Fatal(err)
	}
	child := exec.Command(oldPath, "-test.run=^TestStagedUpdateWaitsForWindowsExecutable$")
	child.Env = append(os.Environ(), workEnvironment+"="+work)
	child.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	child.Stderr = os.Stderr
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	t.Cleanup(func() {
		stdin.Close()
		if !waited {
			_ = child.Process.Kill()
			_ = child.Wait()
		}
	})
	var ready string
	if _, err := fmt.Fscanln(stdout, &ready); err != nil || ready != "staged" {
		t.Fatalf("child did not stage an update: %q, %v", ready, err)
	}
	wantUpdateFile(t, target, "resource", "old resource")
	if _, err := os.Stat(filepath.Join(work, updateJournalName)); !os.IsNotExist(err) {
		t.Fatalf("file replacement started while the app was running: %v", err)
	}
	stdin.Close()
	_, _ = io.Copy(io.Discard, stdout)
	err = child.Wait()
	waited = true
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		info, err := os.Stat(oldPath)
		if err == nil && info.Size() == int64(len(newExecutable)) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("helper did not replace the executable: %v, %v", info, err)
		}
		time.Sleep(25 * time.Millisecond)
	}
	wantUpdateFile(t, target, "resource", "new resource")
	if err := recoverUpdateSwaps(target, true); err != nil {
		t.Fatal(err)
	}
}

// A sharing violation partway through replacement leaves the previous
// installation intact and removes files introduced earlier in the swap.
func TestUpdateSwapRollsBackWindowsSharingViolation(t *testing.T) {
	target, work, stage := updateSwapFixture(t)
	busy, err := os.Open(filepath.Join(target, "resource"))
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	swap, err := prepareUpdateSwap(work, stage, target, "main")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeUpdateJournal(work, updateJournalName, swap); err != nil {
		t.Fatal(err)
	}
	keep, err := commitUpdateSwap(work, stage, target, swap)
	if err == nil || keep {
		t.Fatalf("sharing violation: keep recovery record %v, error %v", keep, err)
	}
	wantUpdateFile(t, target, "main", "old executable")
	wantUpdateFile(t, target, "other", "old other")
	wantUpdateFile(t, target, "resource", "old resource")
	if _, err := os.Stat(filepath.Join(target, "added")); !os.IsNotExist(err) {
		t.Fatalf("new entry survived the failed update: %v", err)
	}
}

// A manual reopen that wins the lock keeps the old installation usable
// and prevents a late helper from changing its resources.
func TestStagedUpdateHandlesImmediateReopen(t *testing.T) {
	target, work, stage := updateSwapFixture(t)
	oldExe := startExe
	startExe = filepath.Join(target, "main")
	t.Cleanup(func() { startExe = oldExe })
	lock, err := lockUpdateTarget(target)
	if err != nil {
		t.Fatal(err)
	}
	lock.Close()
	swap, err := prepareUpdateSwap(work, stage, target, "main")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeUpdateJournal(work, stagedUpdateJournalName, swap); err != nil {
		t.Fatal(err)
	}
	cleanup, err := recoverAppUpdates()
	if err != nil || cleanup == nil {
		t.Fatalf("reopening the app: %v", err)
	}
	if err := applyStagedFileUpdate(work, target, swap); !os.IsNotExist(err) {
		t.Fatalf("late helper still could install: %v", err)
	}
	wantUpdateFile(t, target, "main", "old executable")
	wantUpdateFile(t, target, "resource", "old resource")
	if err := cleanup(); err != nil {
		t.Fatal(err)
	}
}
