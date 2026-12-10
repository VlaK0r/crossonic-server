package scanner

import (
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/juho05/crossonic-server/audiotags"
	"github.com/juho05/crossonic-server/config"
	"github.com/juho05/log"
)

type albumCover struct {
	id       string
	cover    *string
	songPath string
}

func (s *Scanner) runSetAlbumCoverLoop(ctx context.Context, cancel context.CancelFunc) error {
	var waitGroup sync.WaitGroup
	var setCoverErr firstError
	setError := func(err error) {
		if err == nil {
			return
		}
		setCoverErr.set(err)
		cancel()
	}
	if err := s.createCoverDir(); err != nil {
		// Still launch workers below: they drain the producer queue while
		// skipping file operations after cancellation.
		setError(fmt.Errorf("create cover dir: %w", err))
	}

	embeddedEnabled := slices.Contains(s.conf.CoverArtPriority, config.CoverArtPriorityEmbedded)

	for range setAlbumCoversWorkerCount {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()

			// Continue draining the queue after cancellation or an error. The
			// save-songs worker is the producer and must be able to finish before
			// Scan closes this channel.
			for album := range s.setAlbumCover {
				if ctx.Err() != nil || setCoverErr.get() != nil {
					continue
				}

				if album.cover != nil {
					if err := s.saveCoverFromPath(*album.cover, album.id); err != nil {
						setError(fmt.Errorf("save cover from path: %w", err))
					}
					continue
				}

				if !embeddedEnabled {
					if err := s.removeCover(album.id); err != nil {
						setError(fmt.Errorf("remove cover: %w", err))
					}
					continue
				}

				stat, err := os.Stat(album.songPath)
				if err != nil {
					setError(fmt.Errorf("stat song file: %w", err))
					continue
				}

				err = s.saveCoverFromEmbeddedCover(stat.ModTime(), album.songPath, album.id)
				if errors.Is(err, errNoEmbeddedCover) {
					if err := s.removeCover(album.id); err != nil {
						setError(fmt.Errorf("remove cover: %w", err))
					}
					continue
				}
				if err != nil {
					setError(fmt.Errorf("save cover from embedded image: %w", err))
				}
			}
		}()
	}
	waitGroup.Wait()
	return setCoverErr.get()
}

func (s *Scanner) createCoverDir() error {
	// create cover dir if it doesn't exist
	err := os.MkdirAll(s.coverDir, 0755)
	if err != nil {
		return fmt.Errorf("mkdirall: %w", err)
	}
	return nil
}

func (s *Scanner) saveCoverFromPath(originalPath, id string) error {
	if !s.fullScan {
		originalStat, err := os.Stat(originalPath)
		if err != nil {
			return fmt.Errorf("stat original path: %w", err)
		}
		coverStat, err := os.Stat(s.idToCoverPath(id))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("stat existing cover: %w", err)
		}
		// abort if file was not modified
		if !errors.Is(err, os.ErrNotExist) && !originalStat.ModTime().After(coverStat.ModTime()) {
			return nil
		}
	}

	old, err := os.Open(originalPath)
	if err != nil {
		return fmt.Errorf("open original path: %w", err)
	}
	defer old.Close()

	newFile, err := os.Create(s.idToCoverPath(id))
	if err != nil {
		return fmt.Errorf("create cover file: %w", err)
	}
	defer newFile.Close()

	_, err = io.Copy(newFile, old)
	if err != nil {
		return fmt.Errorf("copy original path to cover file: %w", err)
	}

	s.invalidateCoverCache(id)

	return nil
}

var errNoEmbeddedCover = errors.New("no embedded cover")

func (s *Scanner) saveCoverFromEmbeddedCover(lastModified time.Time, songPath, id string) error {
	if !s.fullScan {
		coverStat, err := os.Stat(s.idToCoverPath(id))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("stat existing cover: %w", err)
		}
		// abort if file was not modified
		if !errors.Is(err, os.ErrNotExist) && !lastModified.After(coverStat.ModTime()) {
			return nil
		}
	}

	newFile, err := os.Create(s.idToCoverPath(id))
	if err != nil {
		return fmt.Errorf("create cover file: %w", err)
	}
	defer newFile.Close()

	img, err := audiotags.ReadImage(songPath)
	if img == nil {
		return errNoEmbeddedCover
	}
	if err != nil {
		return fmt.Errorf("read embedded song cover: %w", err)
	}

	err = jpeg.Encode(newFile, img, nil)
	if err != nil {
		return fmt.Errorf("encode cover image into cover file: %w", err)
	}

	s.invalidateCoverCache(id)

	return nil
}

func (s *Scanner) removeCover(id string) error {
	err := os.Remove(s.idToCoverPath(id))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete cover: %w", err)
	}
	s.invalidateCoverCache(id)
	return nil
}

func (s *Scanner) invalidateCoverCache(id string) {
	for _, key := range s.coverCache.Keys() {
		if strings.HasPrefix(key, id) {
			err := s.coverCache.DeleteObject(key)
			if err != nil {
				log.Errorf("failed to invalidate cover cache for %s: %s", id, err)
			}
		}
	}
}

func (s *Scanner) idToCoverPath(id string) string {
	return filepath.Join(s.coverDir, id)
}
