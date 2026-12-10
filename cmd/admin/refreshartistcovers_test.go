package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInvalidateArtistCoverCacheRemovesOnlyMatchingArtist(t *testing.T) {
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

	if err := invalidateArtistCoverCache(cacheDir, "ar_test"); err != nil {
		t.Fatalf("invalidateArtistCoverCache: %v", err)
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
