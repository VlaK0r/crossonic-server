package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/disintegration/imaging"
	"github.com/juho05/crossonic-server/config"
	"github.com/juho05/crossonic-server/repos"
	"github.com/juho05/crossonic-server/theaudiodb"
)

const artistCoverRefreshInterval = 7 * time.Second

func refreshArtistCovers(args []string, db repos.DB, conf config.Config) error {
	flags := flag.NewFlagSet("refresh-artist-covers", flag.ContinueOnError)
	all := flags.Bool("all", false, "refresh all artists")
	artistName := flags.String("artist", "", "refresh one artist by exact name")
	apply := flags.Bool("apply", false, "write downloaded images (default: dry run)")
	if err := flags.Parse(args[2:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}
	if *all == (*artistName != "") {
		return fmt.Errorf("specify exactly one of --all or --artist <name>")
	}

	ctx := context.Background()
	artists, err := db.Artist().FindAll(ctx, repos.FindArtistsParams{}, repos.IncludeArtistInfoBare())
	if err != nil {
		return fmt.Errorf("find artists: %w", err)
	}

	selected := make([]*repos.CompleteArtist, 0, len(artists))
	for _, artist := range artists {
		if *all || strings.EqualFold(strings.TrimSpace(artist.Name), strings.TrimSpace(*artistName)) {
			selected = append(selected, artist)
		}
	}
	if len(selected) == 0 {
		return fmt.Errorf("no artists found matching %q", *artistName)
	}

	localImages, err := findLocalArtistImageNames(conf)
	if err != nil {
		return fmt.Errorf("find local artist images: %w", err)
	}

	mode := "DRY RUN — no files will be changed"
	if *apply {
		mode = "APPLY — matching images will be backed up and replaced"
	}
	fmt.Printf("Artist cover refresh: %s\n", mode)
	fmt.Printf("Artists selected: %d\n", len(selected))

	coverDir := filepath.Join(conf.DataDir, "covers")
	api := theaudiodb.New(conf.TheAudioDBApiKey)

	var (
		localSkipped int
		notFound     int
		updated      int
		failed       int
		requested    int
	)

	for _, artist := range selected {
		if localImages[normalizeArtistName(artist.Name)] {
			fmt.Printf("SKIP local artist.* image: %s (%s)\n", artist.Name, artist.ID)
			localSkipped++
			continue
		}

		coverPath := filepath.Join(coverDir, artist.ID)
		if !*apply {
			_, statErr := os.Stat(coverPath)
			hasExisting := statErr == nil
			fmt.Printf("WOULD QUERY TheAudioDB: %s (%s), existing cover: %t\n", artist.Name, artist.ID, hasExisting)
			continue
		}

		if requested > 0 {
			// A lookup can make multiple API requests (MusicBrainz ID and name fallback).
			// Seven seconds between artists keeps even fallback-heavy batches below the free API limit.
			time.Sleep(artistCoverRefreshInterval)
		}
		requested++

		info, err := api.GetArtist(ctx, artist.Name, artist.MusicBrainzID)
		if err != nil {
			if errors.Is(err, theaudiodb.ErrNotFound) {
				fmt.Printf("NOT FOUND in TheAudioDB: %s (%s)\n", artist.Name, artist.ID)
				notFound++
				continue
			}
			fmt.Printf("ERROR lookup %s (%s): %v\n", artist.Name, artist.ID, err)
			failed++
			continue
		}

		imageURL := info.ImageURL()
		if imageURL == "" && artist.MusicBrainzID != nil && strings.TrimSpace(*artist.MusicBrainzID) != "" {
			// A MusicBrainz match can exist without artwork. Try TheAudioDB's exact-name
			// search as a second chance before deciding that no image is available.
			fallback, fallbackErr := api.GetArtist(ctx, artist.Name, nil)
			if fallbackErr == nil {
				info = fallback
				imageURL = info.ImageURL()
			} else if !errors.Is(fallbackErr, theaudiodb.ErrNotFound) {
				fmt.Printf("ERROR fallback lookup %s (%s): %v\n", artist.Name, artist.ID, fallbackErr)
				failed++
				continue
			}
		}
		if imageURL == "" {
			fmt.Printf("NO IMAGE in TheAudioDB: %s (%s)\n", artist.Name, artist.ID)
			notFound++
			continue
		}

		data, err := api.DownloadImage(ctx, imageURL)
		if err != nil {
			fmt.Printf("ERROR download %s (%s): %v\n", artist.Name, artist.ID, err)
			failed++
			continue
		}

		img, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || img.Width <= 0 || img.Height <= 0 {
			fmt.Printf("ERROR invalid image for %s (%s)\n", artist.Name, artist.ID)
			failed++
			continue
		}
		decoded, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
		if err != nil {
			fmt.Printf("ERROR decode image for %s (%s): %v\n", artist.Name, artist.ID, err)
			failed++
			continue
		}
		if decoded.Bounds().Dx() != decoded.Bounds().Dy() {
			size := min(decoded.Bounds().Dx(), decoded.Bounds().Dy())
			decoded = imaging.CropCenter(decoded, size, size)
		}

		if err := backupExistingArtistCover(coverPath, coverDir); err != nil {
			fmt.Printf("ERROR backup existing cover for %s (%s): %v\n", artist.Name, artist.ID, err)
			failed++
			continue
		}
		if err := writeArtistCoverAtomically(coverPath, decoded); err != nil {
			fmt.Printf("ERROR save cover for %s (%s): %v\n", artist.Name, artist.ID, err)
			failed++
			continue
		}

		marker := filepath.Join(coverDir, ".theaudiodb-not-found", artist.ID)
		_ = os.Remove(marker)
		if err := invalidateArtistCoverCache(filepath.Join(conf.CacheDir, "covers"), artist.ID); err != nil {
			fmt.Printf("WARNING could not remove cached cover for %s (%s): %v\n", artist.Name, artist.ID, err)
		}

		fmt.Printf("UPDATED: %s (%s) from %s\n", artist.Name, artist.ID, imageURL)
		updated++
	}

	fmt.Printf("\nSummary: updated=%d, local_images_skipped=%d, not_found=%d, errors=%d\n",
		updated, localSkipped, notFound, failed)
	if *apply && updated > 0 {
		fmt.Println("Restart crossonic-server before requesting these covers so its in-memory cover cache is reloaded.")
	}
	if failed > 0 {
		return fmt.Errorf("artist cover refresh completed with %d error(s)", failed)
	}
	return nil
}

func findLocalArtistImageNames(conf config.Config) (map[string]bool, error) {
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

func backupExistingArtistCover(coverPath, coverDir string) error {
	data, err := os.ReadFile(coverPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read existing cover: %w", err)
	}
	if len(data) == 0 {
		return nil
	}

	backupDir := filepath.Join(coverDir, ".backups", "theaudiodb")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}
	name := fmt.Sprintf("%s-%s.bak", filepath.Base(coverPath), time.Now().UTC().Format("20060102T150405.000000000"))
	if err := writeBytesAtomically(filepath.Join(backupDir, name), data); err != nil {
		return fmt.Errorf("write backup: %w", err)
	}
	return nil
}

func writeArtistCoverAtomically(path string, img image.Image) error {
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
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	return nil
}

func invalidateArtistCoverCache(cacheDir, artistID string) error {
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
