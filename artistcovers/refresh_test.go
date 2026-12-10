package artistcovers

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIsDueForRefresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "artist.json")
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	due, err := isDueForRefresh(path, now)
	if err != nil {
		t.Fatal(err)
	}
	if !due {
		t.Fatal("artist without refresh state should be due")
	}

	if err := saveState(path, refreshState{
		CheckedAt: now.Add(-refreshAfter).Add(time.Hour),
		Status:    "updated",
	}); err != nil {
		t.Fatal(err)
	}
	due, err = isDueForRefresh(path, now)
	if err != nil {
		t.Fatal(err)
	}
	if due {
		t.Fatal("artist checked less than 30 days ago should not be due")
	}

	if err := saveState(path, refreshState{
		CheckedAt: now.Add(-refreshAfter).Add(-time.Hour),
		Status:    "not_found",
	}); err != nil {
		t.Fatal(err)
	}
	due, err = isDueForRefresh(path, now)
	if err != nil {
		t.Fatal(err)
	}
	if !due {
		t.Fatal("artist checked more than 30 days ago should be due")
	}
}

func TestBackupOriginalCoverKeepsFirstBackup(t *testing.T) {
	coverDir := t.TempDir()
	coverPath := filepath.Join(coverDir, "ar_test")
	if err := os.WriteFile(coverPath, []byte("legacy-cover"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := backupOriginalCover(coverPath, coverDir, "ar_test"); err != nil {
		t.Fatalf("first backup: %v", err)
	}
	if err := os.WriteFile(coverPath, []byte("new-cover"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := backupOriginalCover(coverPath, coverDir, "ar_test"); err != nil {
		t.Fatalf("second backup: %v", err)
	}

	backup, err := os.ReadFile(filepath.Join(coverDir, ".backups", "theaudiodb", "ar_test.original"))
	if err != nil {
		t.Fatal(err)
	}
	if string(backup) != "legacy-cover" {
		t.Fatalf("backup changed: got %q, want %q", backup, "legacy-cover")
	}
}
