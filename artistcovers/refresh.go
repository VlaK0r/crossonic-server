package artistcovers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/disintegration/imaging"
	"github.com/juho05/crossonic-server/cache"
	"github.com/juho05/crossonic-server/config"
	"github.com/juho05/crossonic-server/repos"
	"github.com/juho05/crossonic-server/theaudiodb"
	"github.com/juho05/log"
)

const (
	refreshAfter = 30 * 24 * time.Hour
	retryScanEvery = 24 * time.Hour
)

type refreshState struct {
	CheckedAt time.Time `json:"checked_at"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	Status    string    `json:"status"`
	ImageURL  string    `json:"image_url,omitempty"`
}

type Stats struct {
	Selected       int
	Checked        int
	Updated        int
	NotFound       int
	LocalSkip      int
	NotDue         int
	PlannedArtists []string
	Failed         int
}

type RefreshOptions struct {
	All        bool
	ArtistName string
	Force      bool
	DryRun     bool
}

// RunPeriodicRefresh performs an initial backfill and then checks for new or
// stale artist artwork daily. Each artist is queried at most once per refreshAfter
// interval; network failures are deliberately not persisted as completed checks.
func RunPeriodicRefresh(ctx context.Context, db repos.DB, conf config.Config, client *theaudiodb.Client, coverCache *cache.Cache) {
	run := func() {
		stats, err := Refresh(ctx, db, conf, client, coverCache, RefreshOptions{All: true})
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Errorf("TheAudioDB artist cover refresh: %s", err)
		}
		log.Infof("TheAudioDB artist cover refresh: checked=%d updated=%d not_found=%d local_skipped=%d not_due=%d failed=%d",
			stats.Checked, stats.Updated, stats.NotFound, stats.LocalSkip, stats.NotDue, stats.Failed)
	}

	run()
	ticker := time.NewTicker(retryScanEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

func Refresh(ctx context.Context, db repos.DB, conf config.Config, client *theaudiodb.Client, coverCache *cache.Cache, options RefreshOptions) (Stats, error) {
	var stats Stats
	if client == nil {
		return stats, fmt.Errorf("TheAudioDB client is nil")
	}
	if options.All == (options.ArtistName != "") {
		return stats, fmt.Errorf("specify exactly one of All or ArtistName")
	}

	artists, err := db.Artist().FindAll(ctx, repos.FindArtistsParams{}, repos.IncludeArtistInfoBare())
	if err != nil {
		return stats, fmt.Errorf("find artists: %w", err)
	}
	selected := make([]*repos.CompleteArtist, 0, len(artists))
	for _, artist := range artists {
		if options.All || strings.EqualFold(strings.TrimSpace(artist.Name), strings.TrimSpace(options.ArtistName)) {
			selected = append(selected, artist)
		}
	}
	stats.Selected = len(selected)
	if len(selected) == 0 {
		return stats, fmt.Errorf("no artists found matching %q", options.ArtistName)
	}

	localImages, err := findLocalArtistImageNames(ctx, conf)
	if err != nil {
		return stats, fmt.Errorf("find local artist images: %w", err)
	}

	coverDir := filepath.Join(conf.DataDir, "covers")
	stateDir := filepath.Join(coverDir, ".theaudiodb-refresh")
	negativeDir := filepath.Join(coverDir, ".theaudiodb-not-found")

	for _, artist := range selected {
		select {
		case <-ctx.Done():
			return stats, ctx.Err()
		default:
		}

		if localImages[normalizeArtistName(artist.Name)] {
			stats.LocalSkip++
			continue
		}

		statePath := filepath.Join(stateDir, artist.ID+".json")
		if !options.Force {
			due, err := isDueForRefresh(statePath, time.Now())
			if err != nil {
				log.Warnf("TheAudioDB artist cover refresh: read state for %s (%s): %s", artist.Name, artist.ID, err)
				due = true
			}
			if !due {
				stats.NotDue++
				continue
			}
		}
		if options.DryRun {
			stats.PlannedArtists = append(stats.PlannedArtists, artist.Name)
			continue
		}

		stats.Checked++
		info, err := client.GetArtist(ctx, artist.Name, artist.MusicBrainzID)
		if err != nil {
			if errors.Is(err, theaudiodb.ErrNotFound) {
				if saveErr := saveState(statePath, refreshState{CheckedAt: time.Now().UTC(), Status: "not_found"}); saveErr != nil {
					log.Errorf("TheAudioDB artist cover refresh: save state for %s (%s): %s", artist.Name, artist.ID, saveErr)
				}
				if saveErr := saveNegativeMarker(negativeDir, artist.ID); saveErr != nil {
					log.Errorf("TheAudioDB artist cover refresh: save negative marker for %s (%s): %s", artist.Name, artist.ID, saveErr)
				}
				stats.NotFound++
				continue
			}
			log.Errorf("TheAudioDB artist cover refresh: lookup %s (%s): %s", artist.Name, artist.ID, err)
			stats.Failed++
			continue
		}

		imageURL := info.ImageURL()
		if imageURL == "" {
			if saveErr := saveState(statePath, refreshState{CheckedAt: time.Now().UTC(), Status: "no_image"}); saveErr != nil {
				log.Errorf("TheAudioDB artist cover refresh: save state for %s (%s): %s", artist.Name, artist.ID, saveErr)
			}
			if saveErr := saveNegativeMarker(negativeDir, artist.ID); saveErr != nil {
				log.Errorf("TheAudioDB artist cover refresh: save negative marker for %s (%s): %s", artist.Name, artist.ID, saveErr)
			}
			stats.NotFound++
			continue
		}

		data, err := client.DownloadImage(ctx, imageURL)
		if err != nil {
			log.Errorf("TheAudioDB artist cover refresh: download %s (%s): %s", artist.Name, artist.ID, err)
			stats.Failed++
			continue
		}
		img, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
		if err != nil {
			log.Errorf("TheAudioDB artist cover refresh: decode %s (%s): %s", artist.Name, artist.ID, err)
			stats.Failed++
			continue
		}
		if img.Bounds().Dx() != img.Bounds().Dy() {
			size := min(img.Bounds().Dx(), img.Bounds().Dy())
			img = imaging.CropCenter(img, size, size)
		}

		coverPath := filepath.Join(coverDir, artist.ID)
		if err := backupOriginalCover(coverPath, coverDir, artist.ID); err != nil {
			log.Errorf("TheAudioDB artist cover refresh: backup %s (%s): %s", artist.Name, artist.ID, err)
			stats.Failed++
			continue
		}
		if err := writeImageAtomically(coverPath, img); err != nil {
			log.Errorf("TheAudioDB artist cover refresh: save %s (%s): %s", artist.Name, artist.ID, err)
			stats.Failed++
			continue
		}

		_ = os.Remove(filepath.Join(negativeDir, artist.ID))
		if err := saveState(statePath, refreshState{
			CheckedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
			Status:    "updated",
			ImageURL:  imageURL,
		}); err != nil {
			log.Errorf("TheAudioDB artist cover refresh: save state for %s (%s): %s", artist.Name, artist.ID, err)
		}
		if err := invalidateCoverCache(coverCache, filepath.Join(conf.CacheDir, "covers"), artist.ID); err != nil {
			log.Errorf("TheAudioDB artist cover refresh: invalidate cache for %s: %s", artist.ID, err)
		}
		stats.Updated++
		log.Infof("TheAudioDB artist cover refreshed: %s (%s)", artist.Name, artist.ID)
	}

	return stats, nil
}

func findLocalArtistImageNames(ctx context.Context, conf config.Config) (map[string]bool, error) {
	dirs, err := conf.GetMusicDirs()
	if err != nil {
		return nil, err
	}
	localImages := make(map[string]bool)
	for _, musicDir := range dirs {
		err := filepath.WalkDir(musicDir.Path, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			if entry.IsDir() {
				return nil
			}
			switch mime.TypeByExtension(filepath.Ext(entry.Name())) {
			case "image/jpeg", "image/png":
			default:
				return nil
			}
			for _, pattern := range conf.ArtistImagePriority {
				matched, err := filepath.Match(pattern, filepath.Base(path))
				if err != nil {
					return fmt.Errorf("invalid ARTIST_IMAGE_PRIORITY pattern %q: %w", pattern, err)
				}
				if matched {
					name := filepath.Base(filepath.Dir(path))
					if name != "." && name != string(filepath.Separator) {
						localImages[normalizeArtistName(name)] = true
					}
					break
				}
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("scan music directory %q: %w", musicDir.Path, err)
		}
	}
	return localImages, nil
}

func normalizeArtistName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func isDueForRefresh(path string, now time.Time) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	var state refreshState
	if err := json.Unmarshal(data, &state); err != nil {
		return true, nil
	}
	if state.CheckedAt.IsZero() {
		return true, nil
	}
	return !state.CheckedAt.Add(refreshAfter).After(now), nil
}

func saveState(path string, state refreshState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return writeBytesAtomically(path, data)
}

func saveNegativeMarker(dir, artistID string) error {
	return writeBytesAtomically(filepath.Join(dir, artistID), []byte("not found"))
}

// Keep the first pre-TheAudioDB cover as a rollback point. Later monthly
// refreshes do not create an unbounded series of duplicate backups.
func backupOriginalCover(coverPath, coverDir, artistID string) error {
	backupDir := filepath.Join(coverDir, ".backups", "theaudiodb")
	backupPath := filepath.Join(backupDir, artistID+".original")
	if _, err := os.Stat(backupPath); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	data, err := os.ReadFile(coverPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return writeBytesAtomically(backupPath, data)
}

func writeImageAtomically(path string, img image.Image) error {
	return writeFileAtomically(path, func(file *os.File) error {
		return imaging.Encode(file, img, imaging.JPEG)
	})
}

func writeBytesAtomically(path string, data []byte) error {
	return writeFileAtomically(path, func(file *os.File) error {
		_, err := file.Write(data)
		return err
	})
}

func writeFileAtomically(path string, write func(*os.File) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".theaudiodb-*.tmp")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)

	if err := write(file); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Chmod(0644); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

func invalidateCoverCache(coverCache *cache.Cache, cacheDir, artistID string) error {
	if coverCache != nil {
		for _, key := range coverCache.Keys() {
			if !strings.HasPrefix(key, artistID+"-") {
				continue
			}
			if err := coverCache.DeleteObject(key); err != nil {
				return err
			}
		}
		return nil
	}

	entries, err := os.ReadDir(cacheDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	prefix := url.PathEscape(artistID) + "-"
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		if err := os.Remove(filepath.Join(cacheDir, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
