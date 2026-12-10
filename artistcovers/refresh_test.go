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

func TestInvalidateCoverCacheRemovesOnlyMatchingArtist(t *testing.T) {
	cacheDir := t.TempDir()
	files := []string{
		"ar_test-0",
		"ar_test-0-complete",
		"ar_test-300",
		"ar_test2-0",
		"other-0",
	}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(cacheDir, name), []byte("cache"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	if err := invalidateCoverCache(nil, cacheDir, "ar_test"); err != nil {
		t.Fatalf("invalidateCoverCache: %v", err)
	}

	for _, name := range files[:3] {
		if _, err := os.Stat(filepath.Join(cacheDir, name)); !os.IsNotExist(err) {
			t.Errorf("expected %s to be removed, stat error: %v", name, err)
		}
	}
	for _, name := range files[3:] {
		if _, err := os.Stat(filepath.Join(cacheDir, name)); err != nil {
			t.Errorf("expected %s to remain, stat error: %v", name, err)
		}
	}
}

func TestWriteBytesAtomicallyReplacesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "artist-cover")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := writeBytesAtomically(path, []byte("new")); err != nil {
		t.Fatalf("writeBytesAtomically: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Fatalf("got %q, want %q", got, "new")
	}
}
