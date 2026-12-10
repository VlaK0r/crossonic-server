package responses

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/juho05/crossonic-server/config"
)

func TestHasCoverArtRetriesEmptyArtistPlaceholder(t *testing.T) {
	dataDir := t.TempDir()
	conf := config.Config{DataDir: dataDir}

	if !HasCoverArt("ar_test", conf) {
		t.Fatal("an artist without a cached image should be fetched lazily")
	}

	coverDir := filepath.Join(dataDir, "covers")
	if err := os.MkdirAll(coverDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coverDir, "ar_test"), nil, 0644); err != nil {
		t.Fatal(err)
	}

	if !HasCoverArt("ar_test", conf) {
		t.Fatal("an empty legacy artist placeholder should be treated as missing")
	}

	markerDir := filepath.Join(coverDir, ".theaudiodb-not-found")
	if err := os.MkdirAll(markerDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(markerDir, "ar_test"), []byte("not found"), 0644); err != nil {
		t.Fatal(err)
	}
	if HasCoverArt("ar_test", conf) {
		t.Fatal("a recent negative lookup should be hidden from clients")
	}
}

func TestHasCoverArtDoesNotFetchMissingAlbumCover(t *testing.T) {
	conf := config.Config{DataDir: t.TempDir()}
	if HasCoverArt("al_test", conf) {
		t.Fatal("a missing album cover should not be treated as available")
	}
}
