package responses

import (
	"os"
	"path/filepath"
	"time"

	"github.com/juho05/crossonic-server"
	"github.com/juho05/crossonic-server/config"
)

func HasCoverArt(id string, conf config.Config) bool {
	idType, ok := crossonic.GetIDType(id)
	if !ok {
		return false
	}
	coverDir := filepath.Join(conf.DataDir, "covers")
	info, err := os.Stat(filepath.Join(coverDir, id))
	if idType == crossonic.IDTypeArtist {
		if err == nil && info.Size() > 0 {
			return true
		}
		// Avoid repeatedly asking for artists that the provider recently missed.
		negativeCache := filepath.Join(coverDir, ".theaudiodb-not-found", id)
		if marker, markerErr := os.Stat(negativeCache); markerErr == nil &&
			time.Since(marker.ModTime()) < 30*24*time.Hour {
			return false
		}
		return true
	}
	return err == nil && info.Size() != 0
}
