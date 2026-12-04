//go:build !js

package mygo

import (
	"os"
	"path/filepath"
	"testing"
)

// Starting after an interrupted update restores old entries and removes
// newly created ones even if another recovery was interrupted.
func TestUpdateSwapRecoversInterruptedInstallation(t *testing.T) {
	target, work, stage := updateSwapFixture(t)
	swap, err := prepareUpdateSwap(work, stage, target, "main")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeUpdateJournal(work, updateJournalName, swap); err != nil {
		t.Fatal(err)
	}
	move := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
	}
	move(filepath.Join(stage, "added"), filepath.Join(target, "added"))
	move(filepath.Join(target, "resource"), filepath.Join(work, updateBackupDir, "resource"))
	move(filepath.Join(stage, "resource"), filepath.Join(target, "resource"))
	move(filepath.Join(target, "other"), filepath.Join(work, updateBackupDir, "other"))
	// Installation stops after moving an old entry aside. On the first
	// recovery, stop just after the first file was restored.
	move(filepath.Join(work, updateBackupDir, "other"), filepath.Join(target, "other"))
	if err := recoverUpdateSwaps(target, false); err != nil {
		t.Fatal(err)
	}
	wantUpdateFile(t, target, "main", "old executable")
	wantUpdateFile(t, target, "resource", "old resource")
	wantUpdateFile(t, target, "other", "old other")
	if _, err := os.Stat(filepath.Join(target, "added")); !os.IsNotExist(err) {
		t.Fatalf("new entry still installed: %v", err)
	}
	if _, err := os.Stat(work); !os.IsNotExist(err) {
		t.Fatalf("recovery directory still exists: %v", err)
	}
}

// A successful replacement retains its backup until the app has started.
func TestUpdateSwapKeepsBackupUntilNextStart(t *testing.T) {
	target, work, stage := updateSwapFixture(t)
	swap, err := prepareUpdateSwap(work, stage, target, "main")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeUpdateJournal(work, updateJournalName, swap); err != nil {
		t.Fatal(err)
	}
	if keep, err := commitUpdateSwap(work, stage, target, swap); err != nil || !keep {
		t.Fatalf("install: keep %v, err %v", keep, err)
	}
	if err := recoverUpdateSwaps(target, false); err != nil {
		t.Fatal(err)
	}
	wantUpdateFile(t, target, "main", "new executable")
	wantUpdateFile(t, target, "resource", "new resource")
	wantUpdateFile(t, filepath.Join(work, updateBackupDir), "main", "old executable")
	if err := recoverUpdateSwaps(target, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(work); !os.IsNotExist(err) {
		t.Fatalf("backup retained after a successful start: %v", err)
	}
	wantUpdateFile(t, target, "added", "new entry")
}

func updateSwapFixture(t *testing.T) (target, work, stage string) {
	t.Helper()
	root := t.TempDir()
	target = filepath.Join(root, "My App")
	work = filepath.Join(root, ".My App.update-1")
	stage = filepath.Join(work, "app")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	for dir, files := range map[string]map[string]string{
		target: {"main": "old executable", "resource": "old resource", "other": "old other"},
		stage:  {"main": "new executable", "resource": "new resource", "other": "new other", "added": "new entry"},
	} {
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o700); err != nil {
				t.Fatal(err)
			}
		}
	}
	return target, work, stage
}

func wantUpdateFile(t *testing.T, dir, name, want string) {
	t.Helper()
	if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != want {
		t.Fatalf("%s: %q, %v; want %q", name, data, err, want)
	}
}

// A recovery record that cannot be read does not keep the app from
// starting: it is logged, and what the update left stays as it was.
func TestBrokenRecoveryRecordStillStarts(t *testing.T) {
	target, work, _ := updateSwapFixture(t)
	oldExe := startExe
	startExe = filepath.Join(target, "main")
	t.Cleanup(func() { startExe = oldExe })
	lock, err := lockUpdateTarget(target)
	if err != nil {
		t.Fatal(err)
	}
	lock.Close()
	if err := os.WriteFile(filepath.Join(work, updateJournalName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := recoverAppUpdates(); err == nil {
		t.Fatal("a broken record recovered without an error")
	}
	if clean := recoverUpdatesAtStart(); clean != nil {
		t.Fatal("a failed recovery still cleans up")
	}
	wantUpdateFile(t, target, "main", "old executable")
	if _, err := os.Stat(filepath.Join(work, updateJournalName)); err != nil {
		t.Fatalf("the record went: %v", err)
	}
}
